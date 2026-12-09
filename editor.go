package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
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

type editorOptions struct {
	project string
}

func editorFlagSet(options *editorOptions) *flag.FlagSet {
	flags := flag.NewFlagSet(programName, flag.ContinueOnError)
	flags.StringVar(&options.project, "project", ".", "project directory whose .claude settings to edit")
	return flags
}

func runEditor(arguments []string, errorOutput io.Writer) int {
	options := editorOptions{}
	flags := editorFlagSet(&options)
	if status, parsed := parseFlags(flags, arguments, errorOutput); !parsed {
		return status
	}
	if flags.NArg() > 0 {
		fmt.Fprintf(errorOutput, "unknown command %q\n\n%s", flags.Arg(0), usageText())
		return 2
	}
	environment := settings.DetectEnvironment(options.project)
	configDirectory := environment.ConfigDirectory
	if configDirectory == "" {
		configDirectory = filepath.Join(environment.Home, ".claude")
	}
	model := tui.New(tui.Options{
		Catalog:    catalog.Load(),
		Store:      settings.Open(settings.Locate(environment)),
		StatusLine: tui.DefaultStatusLineOptions(environment.Home, configDirectory),
		Refresh: func() (catalog.Catalog, error) {
			refreshed, _, err := refreshCatalog()
			return refreshed, err
		},
	})
	if _, err := tea.NewProgram(model).Run(); err != nil {
		fmt.Fprintln(errorOutput, "cc-settings:", err)
		return 1
	}
	return 0
}
