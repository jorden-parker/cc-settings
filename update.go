package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"time"

	"github.com/jorden-parker/cc-settings/internal/catalog"
	"github.com/jorden-parker/cc-settings/internal/install"
	"github.com/jorden-parker/cc-settings/internal/selfupdate"
)

type updateOptions struct {
	appOnly        bool
	catalogOnly    bool
	checkOnly      bool
	embeddedOutput string
}

func updateFlagSet(options *updateOptions) *flag.FlagSet {
	flags := flag.NewFlagSet("update", flag.ContinueOnError)
	flags.BoolVar(&options.appOnly, "app", false, "only upgrade cc-settings itself")
	flags.BoolVar(&options.catalogOnly, "catalog", false, "only refresh the list of known settings and tools from the official docs")
	flags.BoolVar(&options.checkOnly, "check", false, "change nothing; exit 1 if the catalog no longer matches the official docs")
	flags.StringVar(&options.embeddedOutput, "embedded-output", "", "also write the slim catalog that ships inside the binary to this path")
	return flags
}

func refreshCatalogAndReport(embeddedOutput string, output, errorOutput io.Writer) int {
	previous := catalog.Load()
	refreshed, warnings, err := refreshCatalog(embeddedOutput != "")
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
	fmt.Fprintf(output, "%s saved to %s\n", catalogCounts(refreshed), catalog.CachePath())
	if len(previous.Settings) > 0 {
		drift := catalog.Compare(previous, refreshed)
		for _, line := range drift.Lines() {
			fmt.Fprintln(output, line)
		}
		if drift.IsEmpty() {
			fmt.Fprintln(output, "nothing added, removed or retyped since the previous catalog")
		}
	}
	return 0
}

func catalogCounts(counted catalog.Catalog) string {
	return fmt.Sprintf("%d settings, %d environment variables and %d tools", len(counted.Settings), len(counted.EnvVars), len(counted.Tools))
}

func checkCatalogAgainstTheDocs(output, errorOutput io.Writer) int {
	inUse := catalog.Load()
	documented, warnings, err := catalogFromTheDocs()
	for _, warning := range warnings {
		fmt.Fprintln(errorOutput, "warning:", warning)
	}
	if err != nil {
		fmt.Fprintln(errorOutput, "catalog check failed:", err)
		return 1
	}
	drift := catalog.Compare(inUse, documented)
	if drift.IsEmpty() {
		fmt.Fprintf(output, "The catalog matches the official docs: %s.\n", catalogCounts(inUse))
		return 0
	}
	for _, line := range drift.Lines() {
		fmt.Fprintln(output, line)
	}
	fmt.Fprintf(output, "The catalog is out of date. Run %s update --catalog to refresh it.\n", programName)
	return 1
}

func runUpdate(arguments []string, _ io.Reader, output, errorOutput io.Writer) int {
	options := updateOptions{}
	if status, parsed := parseFlags(updateFlagSet(&options), arguments, errorOutput); !parsed {
		return status
	}
	if options.checkOnly {
		return checkCatalogAgainstTheDocs(output, errorOutput)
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
