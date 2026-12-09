package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/jorden-parker/cc-settings/internal/appdir"
	"github.com/jorden-parker/cc-settings/internal/install"
	"github.com/jorden-parker/cc-settings/internal/settings"
	"github.com/jorden-parker/cc-settings/internal/statusline"
)

type uninstallOptions struct {
	assumeYes bool
	purge     bool
}

func uninstallFlagSet(options *uninstallOptions) *flag.FlagSet {
	flags := flag.NewFlagSet("uninstall", flag.ContinueOnError)
	flags.BoolVar(&options.assumeYes, "yes", false, "do not ask for confirmation")
	flags.BoolVar(&options.purge, "purge", false, "also remove the saved status line layout")
	return flags
}

func confirmed(input io.Reader) bool {
	answer, _ := bufio.NewReader(input).ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "yes":
		return true
	}
	return false
}

func clearOwnStatusLine() ([]string, error) {
	store := settings.Open(settings.Locate(settings.DetectEnvironment(".")))
	for _, scope := range settings.EditableScopes {
		if store.CanEdit(scope) != nil {
			continue
		}
		value, _ := store.Value(scope, []string{"statusLine", "command"})
		if configured, isText := value.(string); isText && statusline.IsOwnCommand(configured) {
			if err := store.Unset(scope, []string{"statusLine"}); err != nil {
				return nil, err
			}
		}
	}
	return store.Save()
}

func removeFolder(folder string) (bool, error) {
	if _, err := os.Lstat(folder); errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return true, os.RemoveAll(folder)
}

func installedCopies(environment install.Environment) []string {
	copies := install.AllOnPath(environment, installedName())
	running, err := os.Executable()
	if err != nil {
		return copies
	}
	if resolved, err := filepath.EvalSymlinks(running); err == nil {
		running = resolved
	}
	if filepath.Base(running) != installedName() {
		return copies
	}
	for _, known := range copies {
		if known == running {
			return copies
		}
	}
	return append(copies, running)
}

func runUninstall(arguments []string, input io.Reader, output, errorOutput io.Writer) int {
	options := uninstallOptions{}
	if status, parsed := parseFlags(uninstallFlagSet(&options), arguments, errorOutput); !parsed {
		return status
	}
	if !options.assumeYes {
		fmt.Fprintln(output, "This removes the cc-settings binary, its shell completions, the PATH lines it added, its cache, and any statusLine setting that runs it.")
		fmt.Fprint(output, "Continue? [y/N] ")
		if !confirmed(input) {
			fmt.Fprintln(output, "Nothing was removed.")
			return 1
		}
	}
	exitStatus := 0
	report := func(what string, err error) {
		if err != nil {
			fmt.Fprintf(errorOutput, "could not %s: %v\n", what, err)
			exitStatus = 1
		}
	}

	settingsFiles, err := clearOwnStatusLine()
	report("remove the statusLine setting", err)
	for _, file := range settingsFiles {
		fmt.Fprintf(output, "Removed the statusLine setting from %s\n", file)
	}

	environment := install.Detect()
	removals, err := install.RemoveShellSetup(environment)
	report("remove the shell setup", err)
	for _, removal := range removals {
		if removal.Lines == 0 {
			fmt.Fprintf(output, "Removed %s\n", removal.File)
			continue
		}
		fmt.Fprintf(output, "Removed %d cc-settings line(s) from %s\n", removal.Lines, removal.File)
	}

	cache := appdir.Cache()
	removed, err := removeFolder(cache)
	report("remove "+cache, err)
	if removed && err == nil {
		fmt.Fprintf(output, "Removed %s\n", cache)
	}

	configuration := appdir.Config()
	if options.purge {
		removed, err := removeFolder(configuration)
		report("remove "+configuration, err)
		if removed && err == nil {
			fmt.Fprintf(output, "Removed %s\n", configuration)
		}
	} else if _, err := os.Lstat(configuration); err == nil {
		fmt.Fprintf(output, "Kept your status line layout in %s. Delete that folder, or pass --purge, to remove it too.\n", configuration)
	}

	for _, binary := range installedCopies(environment) {
		err := os.Remove(binary)
		report("remove "+binary, err)
		if err == nil {
			fmt.Fprintf(output, "Removed %s\n", binary)
		}
	}
	if exitStatus == 0 {
		fmt.Fprintln(output, "cc-settings is uninstalled.")
	}
	return exitStatus
}
