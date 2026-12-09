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

func installedName() string {
	if runtime.GOOS == "windows" {
		return "cc-settings.exe"
	}
	return "cc-settings"
}

func runInstall(arguments []string, output, errorOutput io.Writer) int {
	flags := flag.NewFlagSet("install", flag.ContinueOnError)
	flags.SetOutput(errorOutput)
	requestedDirectory := flags.String("dir", "", "install into this folder instead of choosing one")
	if err := flags.Parse(arguments); err != nil {
		return 2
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
	if *requestedDirectory != "" {
		absolute, err := filepath.Abs(*requestedDirectory)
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
		fmt.Fprintf(output, "Installed cc-settings %s to %s\n", version, target)
	} else {
		fmt.Fprintf(output, "%s is already this binary; nothing to copy.\n", target)
	}
	if onPath {
		fmt.Fprintf(output, "%s is already on your PATH, so `cc-settings` works from any terminal.\n", directory)
		if first := install.FirstOnPath(environment, installedName()); first != "" && first != target {
			fmt.Fprintf(output, "Note: %s comes earlier on your PATH and runs instead. Remove it to use the new copy.\n", first)
		}
		return 0
	}
	changes, err := install.AddToPath(environment, directory)
	if err != nil {
		return fail(err)
	}
	for _, change := range changes {
		fmt.Fprintf(output, "Added %s to PATH in %s\n", directory, change.File)
	}
	if len(changes) == 0 {
		fmt.Fprintf(output, "%s is not on your PATH and no shell profile needed changing or could be found. Add that folder to PATH to run `cc-settings` by name.\n", directory)
		return 0
	}
	fmt.Fprintln(output, "Open a new terminal for the PATH change to take effect.")
	return 0
}
