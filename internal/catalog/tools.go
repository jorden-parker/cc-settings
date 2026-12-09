package catalog

import (
	"errors"
	"regexp"
	"strings"
)

const ToolsDocsURL = "https://code.claude.com/docs/en/tools-reference"

var (
	toolTableHeading = regexp.MustCompile(`^\|\s*Tool\s*\|\s*Description\s*\|`)
	toolTableRow     = regexp.MustCompile("^\\| `([A-Za-z_][A-Za-z0-9_]*)` \\| (.*) \\| ([^|]*?) \\|\\s*$")
)

var errNoToolTable = errors.New("tools reference has no tool table; the page layout may have changed")

func parseTools(markdown string) ([]Tool, error) {
	var tools []Tool
	insideToolTable := false
	for _, line := range strings.Split(markdown, "\n") {
		if toolTableHeading.MatchString(line) {
			insideToolTable = true
			continue
		}
		if !insideToolTable {
			continue
		}
		if !strings.HasPrefix(line, "|") {
			break
		}
		match := toolTableRow.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		description := stripMarkdown(match[2])
		tools = append(tools, Tool{
			Name:        match[1],
			Summary:     firstSentence(description),
			Description: description,
			Permission:  stripMarkdown(match[3]),
			Removed:     strings.HasPrefix(description, "Removed in"),
		})
	}
	if len(tools) == 0 {
		return nil, errNoToolTable
	}
	return tools, nil
}
