package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/jorden-parker/cc-settings/internal/catalog"
)

func runUpdate(arguments []string, output, errorOutput io.Writer) int {
	flags := flag.NewFlagSet("update", flag.ContinueOnError)
	flags.SetOutput(errorOutput)
	embeddedOutput := flags.String("embedded-output", "", "also write the slim catalog that ships inside the binary to this path")
	if err := flags.Parse(arguments); err != nil {
		return 2
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	previous := catalog.Load()
	sources, warnings, err := catalog.Fetch(ctx, http.DefaultClient, catalog.DefaultEndpoints)
	if err != nil {
		fmt.Fprintln(errorOutput, "update failed:", err)
		return 1
	}
	for _, warning := range warnings {
		fmt.Fprintln(errorOutput, "warning:", warning)
	}
	refreshed, err := catalog.Build(sources, time.Now())
	if err != nil {
		fmt.Fprintln(errorOutput, "update failed:", err)
		return 1
	}
	if err := catalog.WriteFile(catalog.CachePath(), refreshed); err != nil {
		fmt.Fprintln(errorOutput, "update failed:", err)
		return 1
	}
	if *embeddedOutput != "" {
		if err := catalog.WriteFile(*embeddedOutput, refreshed.Slim()); err != nil {
			fmt.Fprintln(errorOutput, "update failed:", err)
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
