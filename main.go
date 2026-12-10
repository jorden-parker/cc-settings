package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/jorden-parker/cc-settings/internal/completion"
	"github.com/jorden-parker/cc-settings/internal/selfupdate"
)

const version = "0.5.0"

const programName = "cc-settings"

type command struct {
	name      string
	arguments string
	summary   string
	choices   []string
	flagSet   func() *flag.FlagSet
	run       func(arguments []string, input io.Reader, output, errorOutput io.Writer) int
}

func commands() []command {
	return []command{
		{
			name:    "install",
			summary: "copy this binary into a folder on your PATH and set up shell completions",
			flagSet: func() *flag.FlagSet { return installFlagSet(&installOptions{}) },
			run:     runInstall,
		},
		{
			name:    "update",
			summary: "upgrade cc-settings, then refresh the list of known settings and tools",
			flagSet: func() *flag.FlagSet { return updateFlagSet(&updateOptions{}) },
			run:     runUpdate,
		},
		{
			name:    "uninstall",
			summary: "remove cc-settings and everything it set up",
			flagSet: func() *flag.FlagSet { return uninstallFlagSet(&uninstallOptions{}) },
			run:     runUninstall,
		},
		{
			name:      "completion",
			arguments: "<shell>",
			summary:   "print a completion script for " + strings.Join(completion.Shells, ", "),
			choices:   completion.Shells,
			run:       runCompletion,
		},
		{
			name:    "statusline",
			summary: "render the status line (Claude Code runs this)",
			flagSet: func() *flag.FlagSet { return statuslineFlagSet(&statuslineOptions{}) },
			run:     runStatusline,
		},
		{
			name:    "version",
			summary: "print the version",
			run: func(_ []string, _ io.Reader, output, _ io.Writer) int {
				fmt.Fprintln(output, versionLine(selfupdate.RunningRevision()))
				return 0
			},
		},
		{
			name:    "help",
			summary: "show this help",
			run: func(_ []string, _ io.Reader, output, _ io.Writer) int {
				fmt.Fprint(output, usageText())
				return 0
			},
		},
	}
}

var commandAliases = map[string]string{"--version": "version", "-v": "version", "--help": "help", "-h": "help"}

func versionLine(revision string) string {
	if revision == "" {
		return programName + " " + version
	}
	return programName + " " + version + " (" + selfupdate.ShortRevision(revision) + ")"
}

func parseFlags(flags *flag.FlagSet, arguments []string, errorOutput io.Writer) (exitStatus int, parsed bool) {
	flags.SetOutput(errorOutput)
	err := flags.Parse(arguments)
	if errors.Is(err, flag.ErrHelp) {
		return 0, false
	}
	if err != nil {
		return 2, false
	}
	return 0, true
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(arguments []string, input io.Reader, output, errorOutput io.Writer) int {
	if len(arguments) > 0 {
		wanted := arguments[0]
		if alias, isAlias := commandAliases[wanted]; isAlias {
			wanted = alias
		}
		for _, candidate := range commands() {
			if candidate.name == wanted {
				return candidate.run(arguments[1:], input, output, errorOutput)
			}
		}
	}
	return runEditor(arguments, input, output, errorOutput)
}
