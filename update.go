package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/jorden-parker/cc-settings/internal/catalog"
	"github.com/jorden-parker/cc-settings/internal/install"
	"github.com/jorden-parker/cc-settings/internal/selfupdate"
)

type updateOptions struct {
	appOnly        bool
	catalogOnly    bool
	embeddedOutput string
}

func updateFlagSet(options *updateOptions) *flag.FlagSet {
	flags := flag.NewFlagSet("update", flag.ContinueOnError)
	flags.BoolVar(&options.appOnly, "app", false, "only upgrade cc-settings itself")
	flags.BoolVar(&options.catalogOnly, "catalog", false, "only refresh the list of known settings from the official docs")
	flags.StringVar(&options.embeddedOutput, "embedded-output", "", "also write the slim catalog that ships inside the binary to this path")
	return flags
}

func refreshCatalogAndReport(embeddedOutput string, output, errorOutput io.Writer) int {
	previous := catalog.Load()
	refreshed, warnings, err := refreshCatalog()
	for _, warning := range warnings {
		fmt.Fprintln(errorOutput, "warning:", warning)
	}
	if err != nil {
		fmt.Fprintln(errorOutput, "catalog refresh failed:", err)
		return 1
	}
	if embeddedOutput != "" {
		if err := catalog.WriteFile(embeddedOutput, refreshed.Slim()); err != nil {
			fmt.Fprintln(errorOutput, "catalog refresh failed:", err)
			return 1
		}
	}
	fmt.Fprintf(output, "%d settings and %d environment variables saved to %s\n", len(refreshed.Settings), len(refreshed.EnvVars), catalog.CachePath())
	added, removed := catalog.Diff(previous, refreshed)
	if len(previous.Settings) > 0 {
		if len(added) > 0 {
			fmt.Fprintln(output, "new keys:", strings.Join(added, ", "))
		}
		if len(removed) > 0 {
			fmt.Fprintln(output, "no longer documented:", strings.Join(removed, ", "))
		}
		if len(added) == 0 && len(removed) == 0 {
			fmt.Fprintln(output, "no keys added or removed since the previous catalog")
		}
	}
	return 0
}

func runUpdate(arguments []string, _ io.Reader, output, errorOutput io.Writer) int {
	options := updateOptions{}
	if status, parsed := parseFlags(updateFlagSet(&options), arguments, errorOutput); !parsed {
		return status
	}
	upgradeApp := options.embeddedOutput == "" && (options.appOnly || !options.catalogOnly)
	refresh := options.embeddedOutput != "" || options.catalogOnly || !options.appOnly
	exitStatus := 0
	if upgradeApp {
		environment := install.Detect()
		request := selfupdate.Request{
			CurrentRevision: selfupdate.RunningRevision(),
			SkipCompletions: !install.CompletionsInstalled(environment),
		}
		if installed := install.FirstOnPath(environment, installedName()); installed != "" {
			request.InstallDirectory = filepath.Dir(installed)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		tools := selfupdate.SystemTools(output, errorOutput)
		result, err := selfupdate.Upgrade(ctx, tools, request)
		switch {
		case err != nil:
			fmt.Fprintln(errorOutput, "upgrade failed:", err)
			exitStatus = 1
		case !result.Upgraded:
			fmt.Fprintf(output, "%s is already the latest version.\n", versionLine(request.CurrentRevision))
		case refresh && request.InstallDirectory != "":
			upgraded := filepath.Join(request.InstallDirectory, installedName())
			if err := tools.Stream(ctx, upgraded, "update", "--catalog"); err != nil {
				fmt.Fprintln(errorOutput, "catalog refresh failed:", err)
				return 1
			}
			return 0
		}
	}
	if refresh {
		if status := refreshCatalogAndReport(options.embeddedOutput, output, errorOutput); status != 0 {
			exitStatus = status
		}
	}
	return exitStatus
}
