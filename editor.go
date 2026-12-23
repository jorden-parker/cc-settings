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

var catalogEndpoints = catalog.DefaultEndpoints

func catalogFromTheDocs() (catalog.Catalog, []string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	sources, warnings, err := catalog.Fetch(ctx, http.DefaultClient, catalogEndpoints)
	if err != nil {
		return catalog.Catalog{}, warnings, err
	}
	built, err := catalog.Build(sources, time.Now())
	return built, warnings, err
}

func refreshCatalog(everyPageMustBeRead bool) (catalog.Catalog, []string, error) {
	known := catalog.Load()
	refreshed, warnings, err := catalogFromTheDocs()
	nothingWasRead := len(refreshed.Settings) == 0
	if err != nil && (everyPageMustBeRead || nothingWasRead) {
		return catalog.Catalog{}, warnings, err
	}
	if err != nil {
		warnings = append(warnings, fmt.Sprintf("%v; kept the entries already known", err))
	}
	if !everyPageMustBeRead {
		refreshed.KeepMissingFrom(known)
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
	offline bool
	pick    bool
}

const mostNamedFiles = 9

func editorFlagSet(options *editorOptions) *flag.FlagSet {
	flags := flag.NewFlagSet(programName, flag.ContinueOnError)
	flags.StringVar(&options.project, "project", ".", "project directory whose .claude settings to edit")
	flags.Var(&options.files, "file", "edit only this settings file, wherever it is; repeat for more files")
	flags.BoolVar(&options.pick, "pick", false, "list the Claude Code settings files found on this computer and open the ones you choose")
	flags.BoolVar(&options.offline, "offline", false, "do not check the official docs for new settings and tools at start")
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

func buildEditor(arguments []string, input io.Reader, output, errorOutput io.Writer) (model *tui.Model, exitStatus int) {
	options := editorOptions{}
	flags := editorFlagSet(&options)
	if status, parsed := parseFlags(flags, arguments, errorOutput); !parsed {
		return nil, status
	}
	if flags.NArg() > 0 {
		fmt.Fprintf(errorOutput, "unknown command %q\n\n%s", flags.Arg(0), usageText())
		return nil, 2
	}
	if options.pick {
		picked, err := pickSettingsFiles(options.project, input, output)
		if err != nil {
			fmt.Fprintln(errorOutput, "cc-settings:", err)
			return nil, 2
		}
		options.files = append(options.files, picked...)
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
	if len(store.NamedScopes()) > mostNamedFiles {
		fmt.Fprintf(errorOutput, "cc-settings: --file opens at most %d files at once\n", mostNamedFiles)
		return nil, 2
	}
	for _, scope := range store.NamedScopes() {
		if err := store.File(scope).Err; err != nil {
			fmt.Fprintln(errorOutput, "cc-settings:", err)
			return nil, 1
		}
	}
	loaded := catalog.Load()
	return tui.New(tui.Options{
		Catalog:        loaded,
		Store:          store,
		StatusLine:     tui.DefaultStatusLineOptions(environment.Home, configDirectory),
		RefreshAtStart: !options.offline && loaded.IsOlderThan(catalog.FreshFor, time.Now()),
		Refresh: func() (catalog.Catalog, error) {
			refreshed, _, err := refreshCatalog(false)
			return refreshed, err
		},
	}), 0
}

func runEditor(arguments []string, input io.Reader, output, errorOutput io.Writer) int {
	model, status := buildEditor(arguments, input, output, errorOutput)
	if model == nil {
		return status
	}
	if _, err := tea.NewProgram(model).Run(); err != nil {
		fmt.Fprintln(errorOutput, "cc-settings:", err)
		return 1
	}
	return 0
}
