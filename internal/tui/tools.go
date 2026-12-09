package tui

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/jorden-parker/cc-settings/internal/catalog"
	"github.com/jorden-parker/cc-settings/internal/settings"
)

const (
	toolsTitle          = "Disable tools"
	endConversationNote = "Claude Code keeps EndConversation while any other tool remains, so denying it alone changes nothing."
	howToolsAreDisabled = "Disabling a tool adds its bare name to permissions.deny, which removes the tool from Claude's context."
	unlistedToolSummary = "Not in the tools reference: an MCP tool or server, a pattern such as mcp__*, or a tool from a newer release."
	denyRulesAreNotList = "permissions.deny in this file is not a list of strings. Fix it in Permission settings with e first."
)

var denyRulesPath = []string{"permissions", "deny"}

func wholeToolPattern(rule string) (pattern string, coversWholeTool bool) {
	rule = strings.TrimSpace(rule)
	name, specifier, hasSpecifier := strings.Cut(rule, "(")
	if !hasSpecifier {
		return rule, rule != ""
	}
	if specifier == "*)" && name != "" {
		return name, true
	}
	return "", false
}

func ruleNamesTool(rule, tool string) bool {
	pattern, coversWholeTool := wholeToolPattern(rule)
	return coversWholeTool && pattern == tool
}

func patternCoveringTool(rules []string, tool string) string {
	for _, rule := range rules {
		pattern, coversWholeTool := wholeToolPattern(rule)
		if !coversWholeTool || pattern == tool {
			continue
		}
		if matched, err := path.Match(pattern, tool); err == nil && matched {
			return pattern
		}
	}
	return ""
}

func rulesNameTool(rules []string, tool string) bool {
	return slices.ContainsFunc(rules, func(rule string) bool { return ruleNamesTool(rule, tool) })
}

func rulesDisableTool(rules []string, tool string) bool {
	return rulesNameTool(rules, tool) || patternCoveringTool(rules, tool) != ""
}

func withoutRulesNaming(rules []string, tool string) []string {
	var kept []string
	for _, rule := range rules {
		if !ruleNamesTool(rule, tool) {
			kept = append(kept, rule)
		}
	}
	return kept
}

func sameMembers(left, right []string) bool {
	sortedLeft, sortedRight := slices.Sorted(slices.Values(left)), slices.Sorted(slices.Values(right))
	return slices.Equal(sortedLeft, sortedRight)
}

func rulesFrom(value any, isSet bool) (rules []string, isList bool) {
	if !isSet {
		return nil, true
	}
	return stringItems(value)
}

func (m *Model) denyRules(scope settings.Scope) (rules []string, isList bool) {
	return rulesFrom(m.store.Value(scope, denyRulesPath))
}

func (m *Model) savedDenyRules(scope settings.Scope) (rules []string, isList bool) {
	return rulesFrom(m.store.SavedValue(scope, denyRulesPath))
}

func (m *Model) writeDenyRules(scope settings.Scope, rules []string) error {
	saved, savedIsList := m.savedDenyRules(scope)
	_, savedIsSet := m.store.SavedValue(scope, denyRulesPath)
	if savedIsList && sameMembers(rules, saved) {
		rules = saved
	}
	savedListIsEmpty := savedIsSet && savedIsList && len(saved) == 0
	if len(rules) == 0 && !savedListIsEmpty {
		return m.store.Unset(scope, denyRulesPath)
	}
	list := make([]any, len(rules))
	for index, rule := range rules {
		list[index] = rule
	}
	return m.store.Set(scope, denyRulesPath, list)
}

func (m *Model) otherScopesReadWithThisOne() []settings.Scope {
	if m.scope.IsFile() {
		return nil
	}
	var others []settings.Scope
	for _, scope := range settings.AllScopes {
		if scope != m.scope {
			others = append(others, scope)
		}
	}
	return others
}

type toolStanding struct {
	namedHere   bool
	patternHere string
	elsewhere   []settings.Scope
}

func (m *Model) toolStanding(tool string) toolStanding {
	here, _ := m.denyRules(m.scope)
	standing := toolStanding{namedHere: rulesNameTool(here, tool)}
	if !standing.namedHere {
		standing.patternHere = patternCoveringTool(here, tool)
	}
	for _, scope := range m.otherScopesReadWithThisOne() {
		if rules, _ := m.denyRules(scope); rulesDisableTool(rules, tool) {
			standing.elsewhere = append(standing.elsewhere, scope)
		}
	}
	return standing
}

func scopeTitles(scopes []settings.Scope) string {
	titles := make([]string, len(scopes))
	for index, scope := range scopes {
		titles[index] = scope.Title()
	}
	return strings.Join(titles, ", ")
}

func (m *Model) unlistedToolRules(listed map[string]bool) []string {
	here, _ := m.denyRules(m.scope)
	savedHere, _ := m.savedDenyRules(m.scope)
	ruleLists := [][]string{here, savedHere}
	for _, scope := range m.otherScopesReadWithThisOne() {
		rules, _ := m.denyRules(scope)
		ruleLists = append(ruleLists, rules)
	}
	var unlisted []string
	for _, rules := range ruleLists {
		for _, rule := range rules {
			pattern, coversWholeTool := wholeToolPattern(rule)
			if coversWholeTool && !listed[pattern] {
				listed[pattern] = true
				unlisted = append(unlisted, pattern)
			}
		}
	}
	return unlisted
}

func (m *Model) toolRows() []row {
	listed := map[string]bool{}
	var documented []row
	for _, tool := range m.catalog.Tools {
		copied := tool
		listed[tool.Name] = true
		documented = append(documented, row{label: tool.Name, path: denyRulesPath, summary: tool.Summary, tool: &copied, isTool: true})
	}
	var rows []row
	for _, name := range m.unlistedToolRules(listed) {
		rows = append(rows, row{label: name, path: denyRulesPath, summary: unlistedToolSummary, isTool: true})
	}
	return append(rows, documented...)
}

func (m *Model) countToolsDisabledHere() int {
	here, _ := m.denyRules(m.scope)
	count := 0
	for _, candidate := range m.toolRows() {
		if rulesNameTool(here, candidate.label) {
			count++
		}
	}
	return count
}

func (m *Model) toolChangeIsUnsaved(tool string) bool {
	here, _ := m.denyRules(m.scope)
	saved, _ := m.savedDenyRules(m.scope)
	return rulesNameTool(here, tool) != rulesNameTool(saved, tool)
}

func (m *Model) toolValueColumn(tool string) string {
	standing := m.toolStanding(tool)
	switch {
	case standing.namedHere:
		return "disabled"
	case standing.patternHere != "":
		return "disabled" + styleDim.Render("  ← rule "+standing.patternHere)
	case len(standing.elsewhere) > 0:
		return styleDim.Render("disabled  ← " + scopeTitles(standing.elsewhere))
	}
	return styleDim.Render("enabled")
}

func (m *Model) whereToolIsDisabled(tool string) string {
	standing := m.toolStanding(tool)
	if m.scope.IsFile() {
		switch {
		case standing.namedHere:
			return "Disabled in this file."
		case standing.patternHere != "":
			return "Disabled in this file by the rule " + standing.patternHere + "."
		}
		return "Not disabled in this file."
	}
	var disabling []settings.Scope
	for _, scope := range settings.AllScopes {
		if rules, _ := m.denyRules(scope); rulesDisableTool(rules, tool) {
			disabling = append(disabling, scope)
		}
	}
	if len(disabling) == 0 {
		return "Not disabled in any settings file."
	}
	where := "Disabled in " + strings.ReplaceAll(scopeTitles(disabling), ", ", " · ")
	if standing.patternHere != "" {
		where += "  (here by the rule " + standing.patternHere + ")"
	}
	return where
}

func (m *Model) toolDetailLines(current row, width int) []string {
	title := styleHeading.Render(current.label) + styleDim.Render("  tool")
	if current.tool != nil && current.tool.Removed {
		title += "  " + styleWarn.Render("removed from Claude Code")
	}
	blocks := []string{title, styleAccent.Render(wrap(m.whereToolIsDisabled(current.label), width))}
	description := current.summary
	if current.tool != nil {
		if current.tool.Permission != "" {
			blocks = append(blocks, wrap("Permission required: "+current.tool.Permission, width))
		}
		if current.tool.Description != "" {
			description = current.tool.Description
		}
	}
	if description != "" {
		blocks = append(blocks, wrap(description, width))
	}
	if current.label == "EndConversation" {
		blocks = append(blocks, styleWarn.Render(wrap(endConversationNote, width)))
	}
	blocks = append(blocks, styleDim.Render(wrap(howToolsAreDisabled, width)), styleDim.Render(truncate(catalog.ToolsDocsURL, width)))
	if m.catalog.IsSlim && current.tool != nil {
		blocks = append(blocks, styleDim.Render(wrap("Press U to download full descriptions from the official docs.", width)))
	}
	return strings.Split(strings.Join(blocks, "\n"), "\n")
}

func (m *Model) stillDisabledNote(tool string) string {
	standing := m.toolStanding(tool)
	switch {
	case standing.patternHere != "":
		return " The rule " + standing.patternHere + " in this file still disables it."
	case len(standing.elsewhere) > 0:
		return " It stays disabled by " + scopeTitles(standing.elsewhere) + " settings."
	}
	return ""
}

func (m *Model) enableToolHere(tool string, rules []string) {
	if err := m.writeDenyRules(m.scope, withoutRulesNaming(rules, tool)); err != nil {
		m.complain("%v", err)
		return
	}
	m.rebuildRows()
	m.say("Enabled %s in %s (not saved yet).%s", tool, m.scope.Name(), m.stillDisabledNote(tool))
}

func (m *Model) editableDenyRules(current row) (rules []string, editable bool) {
	if reason := m.whyNotEditable(current); reason != "" {
		m.complain("%s", reason)
		return nil, false
	}
	rules, isList := m.denyRules(m.scope)
	if !isList {
		m.complain("%s", denyRulesAreNotList)
		return nil, false
	}
	return rules, true
}

func (m *Model) switchTool(current row) {
	rules, editable := m.editableDenyRules(current)
	if !editable {
		return
	}
	tool := current.label
	standing := m.toolStanding(tool)
	switch {
	case standing.namedHere:
		m.enableToolHere(tool, rules)
	case standing.patternHere != "":
		m.complain("%s is disabled by the rule %s in this file. Select %s in this list and press enter to remove it.", tool, standing.patternHere, standing.patternHere)
	default:
		if err := m.writeDenyRules(m.scope, append(rules, tool)); err != nil {
			m.complain("%v", err)
			return
		}
		m.rebuildRows()
		m.say("Disabled %s in %s (not saved yet). Claude no longer sees the tool.", tool, m.scope.Name())
	}
}

func (m *Model) enableCurrentTool(current row) {
	rules, editable := m.editableDenyRules(current)
	if !editable {
		return
	}
	if !rulesNameTool(rules, current.label) {
		m.say("%s is not disabled in %s.%s", current.label, m.scope.Name(), m.stillDisabledNote(current.label))
		return
	}
	m.enableToolHere(current.label, rules)
}

func (m *Model) revertTool(current row) {
	rules, isList := m.denyRules(m.scope)
	saved, savedIsList := m.savedDenyRules(m.scope)
	if !isList || !savedIsList {
		m.store.Revert(m.scope, denyRulesPath)
	} else {
		restored := withoutRulesNaming(rules, current.label)
		for _, rule := range saved {
			if ruleNamesTool(rule, current.label) {
				restored = append(restored, rule)
			}
		}
		if err := m.writeDenyRules(m.scope, restored); err != nil {
			m.complain("%v", err)
			return
		}
	}
	m.rebuildRows()
	m.say("Reverted %s to what is saved.", current.label)
}

func (m *Model) addToolByName() {
	if err := m.store.CanEdit(m.scope); err != nil {
		m.complain("%v", err)
		return
	}
	hint := "Type a tool name such as mcp__github__create_issue, an MCP server such as mcp__github, or a pattern such as mcp__*. Rules for part of a tool, such as Bash(rm *), go in permissions.deny under Permission settings."
	m.editor = newInputEditor("Disable a tool by name in "+m.scope.Name(), hint, "", func(m *Model, text string) (editor, error) {
		tool := strings.TrimSpace(text)
		if tool == "" || strings.ContainsAny(tool, "() \t") {
			return nil, errors.New("write only the tool's name, without parentheses or spaces")
		}
		rules, isList := m.denyRules(m.scope)
		if !isList {
			return nil, errors.New(denyRulesAreNotList)
		}
		if rulesNameTool(rules, tool) {
			m.say("%s is already disabled in %s.", tool, m.scope.Name())
			return nil, nil
		}
		if err := m.writeDenyRules(m.scope, append(rules, tool)); err != nil {
			return nil, err
		}
		m.say("Disabled %s in %s (not saved yet).", tool, m.scope.Name())
		return nil, nil
	})
}

func (m *Model) offerToolForAllConfigs(current row) {
	configs := m.allConfigs()
	if len(configs) < 2 {
		m.say("%s", onlyOneConfigOpen)
		return
	}
	for _, config := range configs {
		if err := m.store.CanEdit(config); err != nil {
			m.complain("%v", err)
			return
		}
		if _, isList := m.denyRules(config); !isList {
			m.complain("permissions.deny in %s is not a list of strings, so the tool cannot be switched there.", config.Name())
			return
		}
	}
	tool := current.label
	disable := m.toolStanding(tool).namedHere
	action, detail := "Enable", "The tool's name is removed from permissions.deny in each of these files."
	if disable {
		action, detail = "Disable", "Each of these files gets the tool's name in permissions.deny."
	}
	m.editor = &confirmEditor{
		heading: fmt.Sprintf("%s %s in all %d configs?", action, tool, len(configs)),
		detail:  detail + " Nothing is written until you save with ctrl+s.",
		files:   m.configPaths(configs),
		apply: func(m *Model) {
			for _, config := range configs {
				rules, _ := m.denyRules(config)
				switch {
				case !disable:
					rules = withoutRulesNaming(rules, tool)
				case !rulesNameTool(rules, tool):
					rules = append(rules, tool)
				}
				if err := m.writeDenyRules(config, rules); err != nil {
					m.complain("%v", err)
					return
				}
			}
			m.say("%sd %s in %d configs (not saved yet). Press ctrl+s to save.", action, tool, len(configs))
		},
	}
}

func (m *Model) handleToolKey(name string, current row) (handled bool) {
	switch name {
	case "enter", "space":
		m.switchTool(current)
	case "x", "delete", "backspace":
		m.enableCurrentTool(current)
	case "u":
		m.revertTool(current)
	case "e":
		m.say("Tools are switched with enter. Rules for part of a tool, such as Bash(rm *), go in permissions.deny under Permission settings.")
	case "A":
		m.offerToolForAllConfigs(current)
	default:
		return false
	}
	return true
}
