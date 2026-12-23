package catalog

import (
	"errors"
	"regexp"
	"strings"
)

const ToolsDocsURL = "https://code.claude.com/docs/en/tools-reference"

var (
	toolTableHeading              = regexp.MustCompile(`^\|\s*Tool\s*\|\s*Description\s*\|(\s*Permission)?`)
	toolTableRow                  = regexp.MustCompile("^\\| `([A-Za-z_][A-Za-z0-9_]*)` \\| (.*?) \\|\\s*$")
	toolDescriptionWithPermission = regexp.MustCompile(`^(.*) \| ([^|]*?)$`)
	removalNotice                 = regexp.MustCompile(`^Removed (in|on) `)
)

var errNoToolTable = errors.New("tools reference has no tool table; the page layout may have changed")

func parseTools(markdown string) ([]Tool, error) {
	var tools []Tool
	insideToolTable, hasPermissionColumn := false, false
	for _, line := range strings.Split(markdown, "\n") {
		if heading := toolTableHeading.FindStringSubmatch(line); heading != nil {
			insideToolTable, hasPermissionColumn = true, heading[1] != ""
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
		description, permission := match[2], ""
		if hasPermissionColumn {
			cells := toolDescriptionWithPermission.FindStringSubmatch(description)
			if cells == nil {
				continue
			}
			description, permission = cells[1], cells[2]
		}
		description = stripMarkdown(description)
		tools = append(tools, Tool{
			Name:        match[1],
			Summary:     firstSentence(description),
			Description: description,
			Permission:  stripMarkdown(permission),
			Removed:     removalNotice.MatchString(description),
		})
	}
	if len(tools) == 0 {
		return nil, errNoToolTable
	}
	return tools, nil
}
