package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/jorden-parker/cc-settings/internal/catalog"
	"github.com/jorden-parker/cc-settings/internal/settings"
	"github.com/jorden-parker/cc-settings/internal/tui"
)

func refreshCatalog() (catalog.Catalog, []string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	sources, warnings, err := catalog.Fetch(ctx, http.DefaultClient, catalog.DefaultEndpoints)
	if err != nil {
		return catalog.Catalog{}, warnings, err
	}
	refreshed, err := catalog.Build(sources, time.Now())
	if err != nil {
		return catalog.Catalog{}, warnings, err
	}
	if err := catalog.WriteFile(catalog.CachePath(), refreshed); err != nil {
		return catalog.Catalog{}, warnings, err
	}
	return refreshed, warnings, nil
}

type pathList []string

func (l *pathList) String() string {
	return strings.Join(*l, ", ")
}

func (l *pathList) Set(path string) error {
	*l = append(*l, path)
	return nil
}

type editorOptions struct {
	project string
	files   pathList
}

const mostNamedFiles = 5

func editorFlagSet(options *editorOptions) *flag.FlagSet {
	flags := flag.NewFlagSet(programName, flag.ContinueOnError)
	flags.StringVar(&options.project, "project", ".", "project directory whose .claude settings to edit")
	flags.Var(&options.files, "file", "also open this settings file, wherever it is; repeat for more files")
	return flags
}

func absoluteFilePath(named, home string) (string, error) {
	if named == "" {
		return "", errors.New("--file needs a path")
	}
	if named == "~" || strings.HasPrefix(named, "~/") {
		named = filepath.Join(home, strings.TrimPrefix(named, "~"))
	}
	return filepath.Abs(named)
}

func buildEditor(arguments []string, errorOutput io.Writer) (model *tui.Model, exitStatus int) {
	options := editorOptions{}
	flags := editorFlagSet(&options)
	if status, parsed := parseFlags(flags, arguments, errorOutput); !parsed {
		return nil, status
	}
	if flags.NArg() > 0 {
		fmt.Fprintf(errorOutput, "unknown command %q\n\n%s", flags.Arg(0), usageText())
		return nil, 2
	}
	environment := settings.DetectEnvironment(options.project)
	configDirectory := environment.ConfigDirectory
	if configDirectory == "" {
		configDirectory = filepath.Join(environment.Home, ".claude")
	}
	locations := settings.Locate(environment)
	for _, named := range options.files {
		path, err := absoluteFilePath(named, environment.Home)
		if err != nil {
			fmt.Fprintln(errorOutput, "cc-settings:", err)
			return nil, 2
		}
		locations.Files = append(locations.Files, path)
	}
	store := settings.Open(locations)
	if len(store.Scopes()) > len(settings.AllScopes)+mostNamedFiles {
		fmt.Fprintf(errorOutput, "cc-settings: --file opens at most %d files at once\n", mostNamedFiles)
		return nil, 2
	}
	initialScope := settings.ScopeUser
	for index, path := range locations.Files {
		scope := store.ScopeForFile(path)
		if err := store.File(scope).Err; err != nil {
			fmt.Fprintln(errorOutput, "cc-settings:", err)
			return nil, 1
		}
		if index == 0 {
			initialScope = scope
		}
	}
	return tui.New(tui.Options{
		Catalog:      catalog.Load(),
		Store:        store,
		StatusLine:   tui.DefaultStatusLineOptions(environment.Home, configDirectory),
		InitialScope: initialScope,
		Refresh: func() (catalog.Catalog, error) {
			refreshed, _, err := refreshCatalog()
			return refreshed, err
		},
	}), 0
}

func runEditor(arguments []string, errorOutput io.Writer) int {
	model, status := buildEditor(arguments, errorOutput)
	if model == nil {
		return status
	}
	if _, err := tea.NewProgram(model).Run(); err != nil {
		fmt.Fprintln(errorOutput, "cc-settings:", err)
		return 1
	}
	return 0
}
