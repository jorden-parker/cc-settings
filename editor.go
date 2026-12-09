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

func runEditor(arguments []string, errorOutput io.Writer) int {
	flags := flag.NewFlagSet("cc-settings", flag.ContinueOnError)
	flags.SetOutput(errorOutput)
	project := flags.String("project", ".", "project directory whose .claude settings to edit")
	if err := flags.Parse(arguments); err != nil {
		return 2
	}
	if flags.NArg() > 0 {
		fmt.Fprintf(errorOutput, "unknown command %q\n\n%s", flags.Arg(0), usage)
		return 2
	}
	environment := settings.DetectEnvironment(*project)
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
