package main

import (
	"fmt"
	"io"
	"os"
)

const version = "0.1.0"

const usage = `cc-settings edits Claude Code settings files in a terminal UI.

Usage:
  cc-settings [--project <dir>]   open the settings editor for the current project
  cc-settings statusline          render the status line (Claude Code runs this)
  cc-settings update              refresh the list of known settings from the official docs
  cc-settings install             copy this binary into a folder on your PATH
  cc-settings version             print the version
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(arguments []string, input io.Reader, output, errorOutput io.Writer) int {
	command := ""
	if len(arguments) > 0 {
		command = arguments[0]
	}
	switch command {
	case "install":
		return runInstall(arguments[1:], output, errorOutput)
	case "statusline":
		return runStatusline(arguments[1:], input, output, errorOutput)
	case "update":
		return runUpdate(arguments[1:], output, errorOutput)
	case "version", "--version", "-v":
		fmt.Fprintln(output, "cc-settings", version)
		return 0
	case "help", "--help", "-h":
		fmt.Fprint(output, usage)
		return 0
	}
	return runEditor(arguments, errorOutput)
}
