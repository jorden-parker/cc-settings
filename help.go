package main

import (
	"flag"
	"fmt"
	"strings"

	"github.com/jorden-parker/cc-settings/internal/completion"
)

var pathArguments = map[string]completion.ArgumentKind{
	"project": completion.ArgumentDirectory,
	"file":    completion.ArgumentFile,
	"dir":     completion.ArgumentDirectory,
	"config":  completion.ArgumentFile,
}

var maintainerFlags = map[string]bool{"embedded-output": true}

func offeredFlags(flags *flag.FlagSet) []completion.Flag {
	var offered []completion.Flag
	flags.VisitAll(func(defined *flag.Flag) {
		if maintainerFlags[defined.Name] {
			return
		}
		kind := completion.ArgumentValue
		if boolean, isBoolean := defined.Value.(interface{ IsBoolFlag() bool }); isBoolean && boolean.IsBoolFlag() {
			kind = completion.ArgumentNone
		}
		if pathKind, isPath := pathArguments[defined.Name]; isPath {
			kind = pathKind
		}
		_, repeatable := defined.Value.(*pathList)
		offered = append(offered, completion.Flag{Name: defined.Name, Summary: defined.Usage, Argument: kind, Repeatable: repeatable})
	})
	return offered
}

func completionSpec() completion.Spec {
	spec := completion.Spec{Program: programName, Flags: offeredFlags(editorFlagSet(&editorOptions{}))}
	for _, known := range commands() {
		described := completion.Command{Name: known.name, Summary: known.summary, Choices: known.choices}
		if known.flagSet != nil {
			described.Flags = offeredFlags(known.flagSet())
		}
		spec.Commands = append(spec.Commands, described)
	}
	return spec
}

func flagPlaceholder(kind completion.ArgumentKind) string {
	switch kind {
	case completion.ArgumentDirectory:
		return " <folder>"
	case completion.ArgumentFile:
		return " <file>"
	case completion.ArgumentValue:
		return " <value>"
	}
	return ""
}

type usageLine struct {
	synopsis string
	summary  string
}

func usageLines() []usageLine {
	spec := completionSpec()
	flagLines := func(flags []completion.Flag) []usageLine {
		var lines []usageLine
		for _, offered := range flags {
			lines = append(lines, usageLine{"    --" + offered.Name + flagPlaceholder(offered.Argument), offered.Summary})
		}
		return lines
	}
	editorSynopsis := programName
	for _, offered := range spec.Flags {
		editorSynopsis += " [--" + offered.Name + flagPlaceholder(offered.Argument) + "]"
		if offered.Repeatable {
			editorSynopsis += "..."
		}
	}
	lines := []usageLine{{editorSynopsis, "open the settings editor"}}
	for index, known := range commands() {
		synopsis := programName + " " + known.name
		if known.arguments != "" {
			synopsis += " " + known.arguments
		}
		lines = append(lines, usageLine{synopsis, known.summary})
		lines = append(lines, flagLines(spec.Commands[index].Flags)...)
	}
	return lines
}

func usageText() string {
	lines := usageLines()
	widest := 0
	for _, line := range lines {
		widest = max(widest, len(line.synopsis))
	}
	var text strings.Builder
	text.WriteString(programName + " edits Claude Code settings files in a terminal UI.\n\nUsage:\n")
	for _, line := range lines {
		fmt.Fprintf(&text, "  %-*s  %s\n", widest, line.synopsis, line.summary)
	}
	return text.String()
}
