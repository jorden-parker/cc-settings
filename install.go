package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/jorden-parker/cc-settings/internal/install"
	"github.com/jorden-parker/cc-settings/internal/statusline"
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

func movePonytailFromItsBandToTheStatusLine(claudeConfigDirectory, layoutPath string) (isMoved bool, err error) {
	if _, isInstalled := statusline.PonytailIn(claudeConfigDirectory)("", ""); !isInstalled {
		return false, nil
	}
	bandFlag := filepath.Join(claudeConfigDirectory, ".ponytail-band")
	if current, _ := os.ReadFile(bandFlag); strings.TrimSpace(string(current)) == "off" {
		return false, nil
	}
	if err := os.WriteFile(bandFlag, []byte("off"), 0o644); err != nil {
		return false, err
	}
	layout, isSaved, err := statusline.LoadConfig(layoutPath)
	if err != nil || !isSaved || len(layout.Lines) == 0 {
		return true, nil
	}
	for _, line := range layout.Lines {
		for _, segment := range line {
			if segment.Kind == "ponytail" {
				return true, nil
			}
		}
	}
	layout.Lines[0] = append(layout.Lines[0], statusline.Segment{Kind: "ponytail", Color: "auto"})
	return true, statusline.SaveConfig(layoutPath, layout)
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
	changes, err := install.AddToPath(environment, directory)
	if err != nil {
		return fail(err)
	}
	for _, change := range changes {
		fmt.Fprintf(output, "Added %s to PATH in %s\n", directory, change.File)
	}
	shellSetupChanged := len(changes) > 0
	switch {
	case onPath:
		fmt.Fprintf(output, "%s is already on your PATH, so `cc-settings` works from any terminal.\n", directory)
		if first := install.FirstOnPath(environment, installedName()); first != "" && first != target {
			fmt.Fprintf(output, "Note: %s comes earlier on your PATH and runs instead. Remove it to use the new copy.\n", first)
		}
	case len(changes) == 0:
		fmt.Fprintf(output, "%s is not on your PATH and no shell profile needed changing or could be found. Add that folder to PATH to run `cc-settings` by name.\n", directory)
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
	isMoved, err := movePonytailFromItsBandToTheStatusLine(claudeConfigDirectory(), statusline.DefaultConfigPath())
	if err != nil {
		fmt.Fprintln(errorOutput, "warning: could not finish moving Ponytail to the status line:", err)
	}
	if isMoved {
		fmt.Fprintln(output, "The Ponytail plugin is installed, so its band above the prompt is now hidden and the status line's Ponytail segment shows its level. `/ponytail band on` brings the band back.")
	}
	return 0
}
