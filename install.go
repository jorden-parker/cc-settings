package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"

	"github.com/jorden-parker/cc-settings/internal/install"
)

type installOptions struct {
	directory       string
	skipCompletions bool
}

func installFlagSet(options *installOptions) *flag.FlagSet {
	flags := flag.NewFlagSet("install", flag.ContinueOnError)
	flags.StringVar(&options.directory, "dir", "", "install into this folder instead of choosing one")
	flags.BoolVar(&options.skipCompletions, "no-completions", false, "do not set up shell completions")
	return flags
}

func installedName() string {
	if runtime.GOOS == "windows" {
		return programName + ".exe"
	}
	return programName
}

func describeCompletionSetup(setup install.CompletionSetup) string {
	description := fmt.Sprintf("Installed %s completions to %s", setup.Shell, setup.File)
	switch {
	case setup.Profile != "":
		description += " and added a line to " + setup.Profile + " that loads them"
	case setup.Shell == "bash":
		description += " (loaded by the bash-completion package)"
	}
	return description
}

func runInstall(arguments []string, _ io.Reader, output, errorOutput io.Writer) int {
	options := installOptions{}
	if status, parsed := parseFlags(installFlagSet(&options), arguments, errorOutput); !parsed {
		return status
	}
	fail := func(err error) int {
		fmt.Fprintln(errorOutput, "install failed:", err)
		return 1
	}
	source, err := os.Executable()
	if err != nil {
		return fail(err)
	}
	if resolved, err := filepath.EvalSymlinks(source); err == nil {
		source = resolved
	}
	environment := install.Detect()
	directory, onPath := install.ChooseDirectory(environment)
	if options.directory != "" {
		absolute, err := filepath.Abs(options.directory)
		if err != nil {
			return fail(err)
		}
		directory, onPath = absolute, install.OnPath(environment, absolute)
	}
	target, copied, err := install.CopyExecutable(source, directory, installedName())
	if err != nil {
		return fail(err)
	}
	if copied {
		fmt.Fprintf(output, "Installed %s to %s\n", versionLine(""), target)
	} else {
		fmt.Fprintf(output, "%s is already this binary; nothing to copy.\n", target)
	}
	shellSetupChanged := false
	if onPath {
		fmt.Fprintf(output, "%s is already on your PATH, so `cc-settings` works from any terminal.\n", directory)
		if first := install.FirstOnPath(environment, installedName()); first != "" && first != target {
			fmt.Fprintf(output, "Note: %s comes earlier on your PATH and runs instead. Remove it to use the new copy.\n", first)
		}
	} else {
		changes, err := install.AddToPath(environment, directory)
		if err != nil {
			return fail(err)
		}
		for _, change := range changes {
			fmt.Fprintf(output, "Added %s to PATH in %s\n", directory, change.File)
		}
		if len(changes) == 0 {
			fmt.Fprintf(output, "%s is not on your PATH and no shell profile needed changing or could be found. Add that folder to PATH to run `cc-settings` by name.\n", directory)
		}
		shellSetupChanged = len(changes) > 0
	}
	if !options.skipCompletions {
		setups, err := install.InstallCompletions(environment, completionScript)
		for _, setup := range setups {
			fmt.Fprintln(output, describeCompletionSetup(setup))
		}
		if err != nil {
			return fail(err)
		}
		shellSetupChanged = shellSetupChanged || len(setups) > 0
	}
	if shellSetupChanged {
		fmt.Fprintln(output, "Open a new terminal for the shell changes to take effect.")
	}
	return 0
}
