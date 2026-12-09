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
	toolsTitle          = "Tools"
	endConversationNote = "Claude Code keeps EndConversation while any other tool remains and never asks before it, so deny and ask change nothing for it alone."
	whereToolRulesLive  = "The value is a rule for the whole tool: its bare name in permissions.allow, permissions.ask or permissions.deny. Rules for part of a tool, such as Bash(rm *), are edited in those lists under Permission settings."
	unlistedToolSummary = "Not in the tools reference: an MCP tool or server, a pattern such as mcp__*, or a tool from a newer release."
)

const (
	permissionDeny  = "deny"
	permissionAsk   = "ask"
	permissionAllow = "allow"
)

var strongestPermissionFirst = []string{permissionDeny, permissionAsk, permissionAllow}

var permissionMeanings = map[string]string{
	permissionDeny:  "remove the tool from Claude's context, so Claude never sees it",
	permissionAsk:   "ask before every use of the tool",
	permissionAllow: "run every use of the tool without asking",
}

var listsThatAcceptPatterns = []string{permissionDeny, permissionAsk}

func rulesPath(permission string) []string {
	return []string{"permissions", permission}
}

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

func rulesNameTool(rules []string, tool string) bool {
	return slices.ContainsFunc(rules, func(rule string) bool { return ruleNamesTool(rule, tool) })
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
	return slices.Equal(slices.Sorted(slices.Values(left)), slices.Sorted(slices.Values(right)))
}

func rulesFrom(value any, isSet bool) (rules []string, isList bool) {
	if !isSet {
		return nil, true
	}
	return stringItems(value)
}

func (m *Model) toolRules(scope settings.Scope, permission string) (rules []string, isList bool) {
	return rulesFrom(m.store.Value(scope, rulesPath(permission)))
}

func (m *Model) savedToolRules(scope settings.Scope, permission string) (rules []string, isList bool) {
	return rulesFrom(m.store.SavedValue(scope, rulesPath(permission)))
}

func (m *Model) writeToolRules(scope settings.Scope, permission string, rules []string) error {
	saved, savedIsList := m.savedToolRules(scope, permission)
	_, savedIsSet := m.store.SavedValue(scope, rulesPath(permission))
	if savedIsList && sameMembers(rules, saved) {
		rules = saved
	}
	savedListIsEmpty := savedIsSet && savedIsList && len(saved) == 0
	if len(rules) == 0 && !savedListIsEmpty {
		return m.store.Unset(scope, rulesPath(permission))
	}
	list := make([]any, len(rules))
	for index, rule := range rules {
		list[index] = rule
	}
	return m.store.Set(scope, rulesPath(permission), list)
}

func (m *Model) toolPermission(scope settings.Scope, tool string) string {
	for _, permission := range strongestPermissionFirst {
		if rules, _ := m.toolRules(scope, permission); rulesNameTool(rules, tool) {
			return permission
		}
	}
	return ""
}

func (m *Model) savedToolPermission(scope settings.Scope, tool string) string {
	for _, permission := range strongestPermissionFirst {
		if rules, _ := m.savedToolRules(scope, permission); rulesNameTool(rules, tool) {
			return permission
		}
	}
	return ""
}

func (m *Model) patternCovering(scope settings.Scope, tool string) (pattern, permission string) {
	for _, accepting := range listsThatAcceptPatterns {
		rules, _ := m.toolRules(scope, accepting)
		if covering := patternCoveringTool(rules, tool); covering != "" {
			return covering, accepting
		}
	}
	return "", ""
}

func (m *Model) setToolPermission(scope settings.Scope, tool, permission string) error {
	rewritten := map[string][]string{}
	for _, list := range strongestPermissionFirst {
		rules, isList := m.toolRules(scope, list)
		if !isList {
			return fmt.Errorf("permissions.%s in %s is not a list of strings. Fix it in Permission settings with e first.", list, scope.Name())
		}
		switch {
		case list != permission:
			rewritten[list] = withoutRulesNaming(rules, tool)
		case rulesNameTool(rules, tool):
			rewritten[list] = rules
		default:
			rewritten[list] = append(rules, tool)
		}
	}
	for _, list := range strongestPermissionFirst {
		if err := m.writeToolRules(scope, list, rewritten[list]); err != nil {
			return err
		}
	}
	return nil
}

func (m *Model) scopesReadTogether() []settings.Scope {
	if m.scope.IsFile() {
		return []settings.Scope{m.scope}
	}
	return settings.AllScopes
}

func (m *Model) toolPermissionInEffect(tool string) (permission string, setBy []settings.Scope) {
	for _, candidate := range strongestPermissionFirst {
		for _, scope := range m.scopesReadTogether() {
			if m.toolPermission(scope, tool) == candidate {
				setBy = append(setBy, scope)
			}
		}
		if len(setBy) > 0 {
			return candidate, setBy
		}
	}
	return "", nil
}

func scopeTitles(scopes []settings.Scope) string {
	titles := make([]string, len(scopes))
	for index, scope := range scopes {
		titles[index] = scope.Title()
	}
	return strings.Join(titles, ", ")
}

func (m *Model) unlistedToolRules(listed map[string]bool) []string {
	var ruleLists [][]string
	for _, permission := range strongestPermissionFirst {
		saved, _ := m.savedToolRules(m.scope, permission)
		ruleLists = append(ruleLists, saved)
		for _, scope := range m.scopesReadTogether() {
			rules, _ := m.toolRules(scope, permission)
			ruleLists = append(ruleLists, rules)
		}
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
	slices.Sort(unlisted)
	return unlisted
}

func (m *Model) toolRows() []row {
	listed := map[string]bool{}
	var rows []row
	for _, tool := range m.catalog.Tools {
		copied := tool
		listed[tool.Name] = true
		rows = append(rows, row{label: tool.Name, summary: tool.Summary, tool: &copied, isTool: true})
	}
	for _, name := range m.unlistedToolRules(listed) {
		rows = append(rows, row{label: name, summary: unlistedToolSummary, isTool: true})
	}
	return rows
}

func (m *Model) countToolsSetHere() int {
	count := 0
	for _, candidate := range m.toolRows() {
		if m.toolPermission(m.scope, candidate.label) != "" {
			count++
		}
	}
	return count
}

func (m *Model) toolChangeIsUnsaved(tool string) bool {
	return m.toolPermission(m.scope, tool) != m.savedToolPermission(m.scope, tool)
}

func (m *Model) toolValueColumn(tool string) string {
	if here := m.toolPermission(m.scope, tool); here != "" {
		return here
	}
	if pattern, permission := m.patternCovering(m.scope, tool); pattern != "" {
		return styleDim.Render(permission + "  ← rule " + pattern)
	}
	if permission, setBy := m.toolPermissionInEffect(tool); permission != "" {
		return styleDim.Render(permission + "  ← " + scopeTitles(setBy))
	}
	return styleDim.Render("·")
}

func (m *Model) whereToolIsSet(tool string) string {
	var line string
	if m.scope.IsFile() {
		line = "Not set in this file."
		if here := m.toolPermission(m.scope, tool); here != "" {
			line = "Set in this file: " + here
		}
	} else {
		var parts []string
		for _, scope := range settings.AllScopes {
			if permission := m.toolPermission(scope, tool); permission != "" {
				parts = append(parts, scope.Title()+": "+permission)
			}
		}
		line = "Not set in any settings file."
		if len(parts) > 0 {
			line = "Set in " + strings.Join(parts, " · ")
		}
		if winner, _ := m.toolPermissionInEffect(tool); len(parts) > 1 {
			line += "  → " + winner + " wins"
		}
	}
	if pattern, permission := m.patternCovering(m.scope, tool); pattern != "" {
		line += "  Covered here by the " + permission + " rule " + pattern + "."
	}
	return line
}

func (m *Model) toolDetailLines(current row, width int) []string {
	title := styleHeading.Render(current.label) + styleDim.Render("  tool · scope: Any file")
	if current.tool != nil && current.tool.Removed {
		title += "  " + styleWarn.Render("removed from Claude Code")
	}
	blocks := []string{title, styleAccent.Render(wrap(m.whereToolIsSet(current.label), width))}
	for _, permission := range strongestPermissionFirst {
		blocks = append(blocks, wrap(styleAccent.Render(permission)+": "+permissionMeanings[permission], width))
	}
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
	blocks = append(blocks, styleDim.Render(wrap(whereToolRulesLive, width)), styleDim.Render(truncate(catalog.ToolsDocsURL, width)))
	if m.catalog.IsSlim && current.tool != nil {
		blocks = append(blocks, styleDim.Render(wrap("Press U to download full descriptions and examples from the official docs.", width)))
	}
	return strings.Split(strings.Join(blocks, "\n"), "\n")
}

func (m *Model) strongerRuleNote(tool, permission string) string {
	winner, setBy := m.toolPermissionInEffect(tool)
	if winner == "" || winner == permission {
		return ""
	}
	return fmt.Sprintf(" %s settings say %s, which wins.", scopeTitles(setBy), winner)
}

func (m *Model) editToolPermission(current row) {
	if reason := m.whyNotEditable(current); reason != "" {
		m.complain("%s", reason)
		return
	}
	tool := current.label
	here := m.toolPermission(m.scope, tool)
	var options []pickerOption
	cursor := 0
	for index, permission := range strongestPermissionFirst {
		options = append(options, pickerOption{label: permission, description: permissionMeanings[permission]})
		if permission == here {
			cursor = index
		}
	}
	unsetIndex := len(options)
	options = append(options, pickerOption{label: "Unset", description: "remove the tool's rule from this file and use the default"})
	m.editor = &pickerEditor{heading: tool, options: options, cursor: cursor, choose: func(m *Model, index int) editor {
		if index == unsetIndex {
			m.unsetTool(tool)
			return nil
		}
		permission := options[index].label
		if err := m.setToolPermission(m.scope, tool, permission); err != nil {
			m.complain("%v", err)
			return nil
		}
		m.rebuildRows()
		m.say("Set %s to %s in %s (not saved yet).%s", tool, permission, m.scope.Name(), m.strongerRuleNote(tool, permission))
		return nil
	}}
}

func (m *Model) unsetTool(tool string) {
	if m.toolPermission(m.scope, tool) == "" {
		m.say("%s is not set in %s.", tool, m.scope.Name())
		return
	}
	if err := m.setToolPermission(m.scope, tool, ""); err != nil {
		m.complain("%v", err)
		return
	}
	m.rebuildRows()
	m.say("Unset %s in %s. Press u to bring it back.", tool, m.scope.Name())
}

func (m *Model) unsetCurrentTool(current row) {
	if reason := m.whyNotEditable(current); reason != "" {
		m.complain("%s", reason)
		return
	}
	m.unsetTool(current.label)
}

func (m *Model) revertTool(current row) {
	tool := current.label
	for _, permission := range strongestPermissionFirst {
		rules, isList := m.toolRules(m.scope, permission)
		saved, savedIsList := m.savedToolRules(m.scope, permission)
		if !isList || !savedIsList {
			m.store.Revert(m.scope, rulesPath(permission))
			continue
		}
		restored := withoutRulesNaming(rules, tool)
		for _, rule := range saved {
			if ruleNamesTool(rule, tool) {
				restored = append(restored, rule)
			}
		}
		if err := m.writeToolRules(m.scope, permission, restored); err != nil {
			m.complain("%v", err)
			return
		}
	}
	m.rebuildRows()
	m.say("Reverted %s to what is saved.", tool)
}

func (m *Model) selectRowLabelled(label string) {
	for index, candidate := range m.rows {
		if candidate.label == label {
			m.rowIndex = index
		}
	}
}

func (m *Model) addToolRule() {
	if err := m.store.CanEdit(m.scope); err != nil {
		m.complain("%v", err)
		return
	}
	hint := "Type NAME=value and press enter. The value is allow, ask or deny. NAME is a tool such as mcp__github__create_issue, an MCP server such as mcp__github, or a pattern such as mcp__* (ask and deny only)."
	m.editor = newInputEditor("Add a rule for a tool to "+m.scope.Name(), hint, "", func(m *Model, text string) (editor, error) {
		tool, permission, hasSeparator := strings.Cut(text, "=")
		tool, permission = strings.TrimSpace(tool), strings.TrimSpace(permission)
		switch {
		case !hasSeparator || tool == "":
			return nil, errors.New("write it as NAME=value")
		case strings.ContainsAny(tool, "() \t"):
			return nil, errors.New("NAME is only the tool's name, without parentheses or spaces")
		case !slices.Contains(strongestPermissionFirst, permission):
			return nil, errors.New("the value is allow, ask or deny")
		case strings.ContainsAny(tool, "*?[") && !slices.Contains(listsThatAcceptPatterns, permission):
			return nil, errors.New("Claude Code accepts a pattern in ask and deny rules only")
		}
		if err := m.setToolPermission(m.scope, tool, permission); err != nil {
			return nil, err
		}
		m.rebuildRows()
		m.selectRowLabelled(tool)
		m.say("Set %s to %s in %s (not saved yet).", tool, permission, m.scope.Name())
		return nil, nil
	})
}

func (m *Model) offerToolForAllConfigs(current row) {
	configs := m.allConfigs()
	if len(configs) < 2 {
		m.say("%s", onlyOneConfigOpen)
		return
	}
	tool := current.label
	permission := m.toolPermission(m.scope, tool)
	if permission == "" {
		m.complain("%s is not set in %s, so there is no value to apply to the other configs.", tool, m.scope.Name())
		return
	}
	for _, config := range configs {
		if reason := m.whyNotEditableIn(config, current); reason != "" {
			m.complain("%s cannot go into %s: %s", tool, config.Name(), reason)
			return
		}
	}
	m.editor = &confirmEditor{
		heading: fmt.Sprintf("Set %s to %s in all %d configs?", tool, permission, len(configs)),
		detail:  "The value in " + m.scope.Name() + " is copied into each of these files. Nothing is written until you save with ctrl+s.",
		files:   m.configPaths(configs),
		apply: func(m *Model) {
			for _, config := range configs {
				if err := m.setToolPermission(config, tool, permission); err != nil {
					m.complain("%v", err)
					return
				}
			}
			m.say("Set %s to %s in %d configs (not saved yet). Press ctrl+s to save.", tool, permission, len(configs))
		},
	}
}

func (m *Model) handleToolKey(name string, current row) (handled bool) {
	switch name {
	case "enter", "space":
		m.editToolPermission(current)
	case "x", "delete", "backspace":
		m.unsetCurrentTool(current)
	case "u":
		m.revertTool(current)
	case "e":
		m.say("A tool's value is not JSON of its own. Edit permissions.allow, permissions.ask or permissions.deny under Permission settings.")
	case "A":
		m.offerToolForAllConfigs(current)
	default:
		return false
	}
	return true
}
