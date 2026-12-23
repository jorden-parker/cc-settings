package tui

import (
	"fmt"
	"regexp"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/jorden-parker/cc-settings/internal/catalog"
	"github.com/jorden-parker/cc-settings/internal/jsondoc"
	"github.com/jorden-parker/cc-settings/internal/settings"
)

var (
	styleNormal       = lipgloss.NewStyle()
	styleDim          = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	styleAccent       = lipgloss.NewStyle().Foreground(lipgloss.Color("6"))
	styleSelected     = lipgloss.NewStyle().Foreground(lipgloss.Color("6")).Bold(true)
	styleHeading      = lipgloss.NewStyle().Bold(true)
	styleError        = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
	styleWarn         = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
	styleGood         = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	styleActiveTab    = lipgloss.NewStyle().Bold(true).Reverse(true)
	styleChipSelected = lipgloss.NewStyle().Bold(true).Reverse(true)
	secretNamePattern = regexp.MustCompile(`(?i)(key|token|secret|password|credential|auth)`)
)

func truncate(text string, width int) string {
	if width <= 0 {
		return ""
	}
	return ansi.Truncate(text, width, "…")
}

func keepingTheEnd(text string, width int) string {
	excess := ansi.StringWidth(text) - width
	if excess <= 0 {
		return text
	}
	return ansi.TruncateLeft(text, excess+1, "…")
}

func wrap(text string, width int) string {
	if width <= 4 {
		return text
	}
	return ansi.Wrap(text, width, "")
}

func wrapItems(items []string, width int) []string {
	var lines []string
	for _, item := range items {
		if last := len(lines) - 1; last >= 0 && ansi.StringWidth(lines[last]+" · "+item) <= width {
			lines[last] += " · " + item
			continue
		}
		lines = append(lines, item)
	}
	return lines
}

func wrapIndented(firstLinePrefix, text string, width int) []string {
	indent := strings.Repeat(" ", ansi.StringWidth(firstLinePrefix))
	lines := strings.Split(wrap(text, width-len(indent)), "\n")
	for index := range lines {
		if index == 0 {
			lines[index] = firstLinePrefix + lines[index]
		} else {
			lines[index] = indent + lines[index]
		}
	}
	return lines
}

func padRight(text string, width int) string {
	missing := width - ansi.StringWidth(text)
	if missing <= 0 {
		return text
	}
	return text + strings.Repeat(" ", missing)
}

func fitLines(lines []string, width, height int) []string {
	fitted := make([]string, height)
	for index := range fitted {
		if index < len(lines) {
			fitted[index] = truncate(lines[index], width)
		}
	}
	return fitted
}

func (m *Model) View() tea.View {
	view := tea.NewView(m.render())
	view.AltScreen = true
	view.WindowTitle = "cc-settings"
	return view
}

func (m *Model) render() string {
	width, height := max(m.width, 24), max(m.height, 8)
	bodyHeight := height - 4
	var preview []string
	if _, showsHelp := m.editor.(*helpEditor); m.showingBuilder() && !showsHelp {
		preview = m.builder.previewLines(width, m.focus == focusRows)
		preview = fitLines(preview, width, min(len(preview), bodyHeight/2))
		bodyHeight -= len(preview)
	}
	sidebarWidth := max(16, min(36, width*3/10))
	mainWidth := width - sidebarWidth - 3
	sidebar := fitLines(m.sidebarLines(sidebarWidth, bodyHeight), sidebarWidth, bodyHeight)
	body := fitLines(m.mainLines(mainWidth, bodyHeight), mainWidth, bodyHeight)
	lines := []string{truncate(m.headerLine(width), width), styleDim.Render(strings.Repeat("─", width))}
	divider := styleDim.Render(" │ ")
	for index := 0; index < bodyHeight; index++ {
		lines = append(lines, padRight(sidebar[index], sidebarWidth)+divider+body[index])
	}
	lines = append(lines, preview...)
	lines = append(lines, truncate(styleDim.Render(m.hintLine()), width), truncate(m.messageLine(), width))
	return strings.Join(lines, "\n")
}

type tabShortening int

const (
	tabsInFull tabShortening = iota
	namedFileTabsAsNumbers
	inactiveTabsAsNumbers
	tabsWithoutProgramName
)

const shortestActiveTabTitle = 4

func (m *Model) scopeTabs(shortening tabShortening, activeTitleWidth int) string {
	var parts []string
	if shortening < tabsWithoutProgramName {
		parts = append(parts, styleHeading.Render("cc-settings"))
	}
	for index, scope := range m.tabs {
		title := scope.Title()
		if scope == m.scope {
			if excess := ansi.StringWidth(title) - activeTitleWidth; excess > 0 {
				title = ansi.TruncateLeft(title, excess+1, "…")
			}
			parts = append(parts, styleActiveTab.Render(fmt.Sprintf(" %d %s ", index+1, title)))
			continue
		}
		label := fmt.Sprintf(" %d %s ", index+1, title)
		if shortening >= inactiveTabsAsNumbers || (shortening == namedFileTabsAsNumbers && scope.IsFile()) {
			label = fmt.Sprintf(" %d ", index+1)
		}
		parts = append(parts, styleDim.Render(label))
	}
	return strings.Join(parts, " ")
}

func (m *Model) scopeTabsWithin(width int) string {
	activeTitleWidth := ansi.StringWidth(m.scope.Title())
	tabs := ""
	for _, shortening := range []tabShortening{tabsInFull, namedFileTabsAsNumbers, inactiveTabsAsNumbers, tabsWithoutProgramName} {
		tabs = m.scopeTabs(shortening, activeTitleWidth)
		if ansi.StringWidth(tabs) <= width {
			return tabs
		}
	}
	excess := ansi.StringWidth(tabs) - width
	return m.scopeTabs(tabsWithoutProgramName, max(shortestActiveTabTitle, activeTitleWidth-excess))
}

func (m *Model) editableScopeKeys() string {
	editable := 0
	for _, scope := range m.tabs {
		if scope != settings.ScopeManaged {
			editable++
		}
	}
	if editable < 2 {
		return ""
	}
	return fmt.Sprintf(" (1-%d)", editable)
}

func (m *Model) scopeHint() string {
	if len(m.tabs) < 2 {
		return ""
	}
	return fmt.Sprintf("1-%d scope · ", len(m.tabs))
}

func (m *Model) headerLine(width int) string {
	right := ""
	if count := m.unsavedCount(); count > 0 {
		right = styleWarn.Render("● " + unsavedLabel(count))
	}
	left := m.scopeTabsWithin(width - ansi.StringWidth(right) - 1)
	file := m.store.File(m.scope)
	path := file.Path
	if !file.Exists {
		path += " (new)"
	}
	available := width - ansi.StringWidth(left) - ansi.StringWidth(right) - 4
	middle := ""
	if available > 8 {
		middle = "  " + styleDim.Render(ansi.TruncateLeft(path, max(0, ansi.StringWidth(path)-available), "…"))
	}
	gap := width - ansi.StringWidth(left) - ansi.StringWidth(middle) - ansi.StringWidth(right)
	return left + middle + strings.Repeat(" ", max(1, gap)) + right
}

func (m *Model) hintLine() string {
	switch {
	case m.editor != nil:
		return m.editor.hints()
	case m.typingFilter:
		return "type to search settings, variables and tools · enter keep results · esc clear"
	case m.focus == focusSidebar:
		return "↑↓ section · enter open · " + m.scopeHint() + "/ search · b status line · ctrl+s save · ? help · q quit"
	case m.showingBuilder():
		return "a add · d delete · enter edit · u undo · i install · ctrl+s save · ? all keys"
	}
	return "enter edit · e JSON · x unset · u revert · " + m.scopeHint() + "/ search · ctrl+s save · ? help · q quit"
}

func (m *Model) messageLine() string {
	if m.messageIsError {
		return styleError.Render(m.message)
	}
	return styleGood.Render(m.message)
}

func (m *Model) countSetInSection(current section) int {
	switch current.kind {
	case sectionTopic:
		count := 0
		for _, setting := range m.catalog.SettingsInTopic(current.title) {
			if _, isSet := m.store.Value(m.scope, setting.Path()); isSet {
				count++
			}
		}
		if current.title == toolsTitle {
			count += m.countToolsSetHere()
		}
		return count
	case sectionEnvironment:
		return len(m.store.ObjectKeys(m.scope, []string{"env"}))
	case sectionUnrecognized:
		return len(m.store.UnknownTopLevelKeys(m.scope, m.knownTopLevelKeys()))
	}
	return 0
}

func (m *Model) sidebarLines(width, height int) []string {
	lines := []string{styleHeading.Render("Sections")}
	visible := max(1, height-1)
	first := windowStart(m.sectionIndex, len(m.sections), visible)
	for index := first; index < len(m.sections) && index < first+visible; index++ {
		current := m.sections[index]
		marker, titleStyle := "  ", styleNormal
		if index == m.sectionIndex {
			marker, titleStyle = "› ", styleAccent
			if m.focus == focusSidebar {
				marker, titleStyle = "▸ ", styleSelected
			}
		}
		count := ""
		if set := m.countSetInSection(current); set > 0 {
			count = fmt.Sprintf(" %d", set)
		}
		title := truncate(current.title, width-2-len(count))
		lines = append(lines, titleStyle.Render(marker+title)+styleDim.Render(count))
	}
	return lines
}

func (m *Model) mainLines(width, height int) []string {
	if m.editor != nil {
		return strings.Split(m.editor.view(width, height), "\n")
	}
	if m.showingBuilder() {
		return strings.Split(m.builder.view(m, width, height), "\n")
	}
	detail := m.detailLines(width)
	detailHeight := min(len(detail)+1, max(5, height/2))
	if height < 9 || len(detail) == 0 {
		detailHeight = 0
	}
	listHeight := height - detailHeight
	lines := fitLines(m.listLines(width, listHeight), width, listHeight)
	if detailHeight > 0 {
		lines[listHeight-1] = styleDim.Render(strings.Repeat("─", width))
		if room := detailHeight - 1; len(detail) > room {
			detail = append(detail[:room-1:room-1], styleDim.Render(truncate("… more in the docs: "+m.docsURLForCurrentRow(), width)))
		}
		lines = append(lines, detail...)
	}
	return lines
}

func (m *Model) docsURLForCurrentRow() string {
	current, ok := m.currentRow()
	if ok && current.setting != nil && current.setting.Topic != catalog.SchemaOnlyTopic {
		return current.setting.DocsURL()
	}
	if ok && current.envVar != nil {
		return "https://code.claude.com/docs/en/env-vars"
	}
	if ok && current.isTool {
		return catalog.ToolsDocsURL
	}
	return "https://code.claude.com/docs/en/settings-reference"
}

func displayValue(path []string, value any) string {
	if len(path) == 2 && path[0] == "env" && secretNamePattern.MatchString(path[1]) {
		return "••••••"
	}
	if text, isText := value.(string); isText {
		return text
	}
	return jsondoc.Compact(value)
}

func (m *Model) valueColumn(current row) string {
	if current.isTool {
		return m.toolValueColumn(current.label)
	}
	if current.setting != nil && current.setting.IsGlobalConfig() && !m.scope.IsFile() {
		if value, found := m.store.GlobalConfigValue(current.label); found {
			return styleDim.Render(displayValue(current.path, value) + "  ← ~/.claude.json")
		}
		return styleDim.Render("·")
	}
	if value, isSet := m.store.Value(m.scope, current.path); isSet {
		return displayValue(current.path, value)
	}
	if value, scope, found := m.valueInEffect(current.path); found {
		return styleDim.Render(displayValue(current.path, value) + "  ← " + scope.Title())
	}
	return styleDim.Render("·")
}

func (m *Model) rowIsModified(current row) bool {
	if current.isTool {
		return m.toolChangeIsUnsaved(current.label)
	}
	return m.store.IsModified(m.scope, current.path)
}

func (m *Model) rowTag(current row) string {
	if current.tool != nil && current.tool.Removed {
		return "removed"
	}
	if current.setting == nil {
		return ""
	}
	setting := current.setting
	switch {
	case setting.Removed:
		return "removed"
	case setting.IsGlobalConfig():
		return "global config"
	case len(setting.EditableScopes()) == 0:
		return "managed only"
	case len(setting.EditableScopes()) < 3:
		return strings.Join(setting.EditableScopes(), "/") + " only"
	}
	return ""
}

func (m *Model) listLines(width, height int) []string {
	title := m.currentSection().title
	if m.filter != "" || m.typingFilter {
		cursor := ""
		if m.typingFilter {
			cursor = "▏"
		}
		title = "Search: " + m.filter + cursor
	}
	header := styleHeading.Render(title) + styleDim.Render(fmt.Sprintf("  %d", len(m.rows)))
	if len(m.rows) == 0 {
		empty := "Nothing here."
		switch {
		case m.typingFilter && m.filter == "":
			empty = "Type to search every setting, environment variable and tool."
		case m.filter != "":
			empty = "No setting, environment variable or tool matches. Press esc to clear the search."
		case m.currentSection().kind == sectionUnrecognized:
			empty = "Every top-level key in this file is a known setting."
		}
		return []string{header, styleDim.Render("  " + empty)}
	}
	visible := max(1, height-2)
	if m.rowIndex < m.rowOffset {
		m.rowOffset = m.rowIndex
	}
	if m.rowIndex >= m.rowOffset+visible {
		m.rowOffset = m.rowIndex - visible + 1
	}
	m.rowOffset = max(0, min(m.rowOffset, max(0, len(m.rows)-visible)))
	labelWidth := 12
	for _, candidate := range m.rows {
		labelWidth = max(labelWidth, ansi.StringWidth(candidate.label)+1)
	}
	labelWidth = min(labelWidth, max(12, width*45/100))
	lines := []string{header}
	for index := m.rowOffset; index < len(m.rows) && index < m.rowOffset+visible; index++ {
		current := m.rows[index]
		marker, labelStyle := "  ", styleNormal
		if index == m.rowIndex {
			marker, labelStyle = "› ", styleAccent
			if m.focus == focusRows {
				marker, labelStyle = "▸ ", styleSelected
			}
		}
		modified := " "
		if m.rowIsModified(current) {
			modified = styleWarn.Render("●")
		}
		line := marker + modified + " " + labelStyle.Render(padRight(truncate(current.label, labelWidth), labelWidth)) + " " + m.valueColumn(current)
		if tag := m.rowTag(current); tag != "" {
			line = truncate(line, width-len(tag)-3)
			line = padRight(line, width-len(tag)-1) + " " + styleDim.Render(tag)
		}
		lines = append(lines, line)
	}
	return lines
}

func (m *Model) whereSetLine(current row) string {
	if m.scope.IsFile() {
		if value, isSet := m.store.Value(m.scope, current.path); isSet {
			return "Set in this file: " + truncate(displayValue(current.path, value), 30)
		}
		return "Not set in this file."
	}
	var parts []string
	for _, scope := range settings.AllScopes {
		if value, isSet := m.store.Value(scope, current.path); isSet {
			parts = append(parts, scope.Title()+": "+truncate(displayValue(current.path, value), 30))
		}
	}
	if len(parts) == 0 {
		return "Not set in any settings file."
	}
	line := "Set in " + strings.Join(parts, " · ")
	if _, scope, found := m.store.Effective(current.path); found && len(parts) > 1 {
		line += "  → " + scope.Title() + " wins"
	}
	return line
}

func (m *Model) detailLines(width int) []string {
	current, ok := m.currentRow()
	if !ok {
		return nil
	}
	if current.isTool {
		return m.toolDetailLines(current, width)
	}
	var blocks []string
	title := styleHeading.Render(current.label)
	if current.setting != nil {
		title += styleDim.Render(fmt.Sprintf("  %s · scope: %s", current.setting.Kind, current.setting.Scope))
		if current.setting.Removed {
			title += "  " + styleWarn.Render("removed from Claude Code")
		}
	}
	blocks = append(blocks, title)
	if current.setting == nil || !current.setting.IsGlobalConfig() || m.scope.IsFile() {
		blocks = append(blocks, styleAccent.Render(wrap(m.whereSetLine(current), width)))
	}
	if current.setting != nil {
		blocks = append(blocks, settingFacts(*current.setting, width)...)
	}
	description := current.summary
	if current.setting != nil && current.setting.Description != "" {
		description = current.setting.Description
	}
	if current.envVar != nil && current.envVar.Description != "" {
		description = current.envVar.Description
	}
	if description != "" {
		blocks = append(blocks, wrap(description, width))
	}
	if current.setting != nil && current.setting.Topic != catalog.SchemaOnlyTopic {
		blocks = append(blocks, styleDim.Render(truncate(current.setting.DocsURL(), width)))
	}
	if m.catalog.IsSlim && (current.setting != nil || current.envVar != nil) {
		blocks = append(blocks, styleDim.Render(wrap("Press U to download full descriptions and examples from the official docs.", width)))
	}
	return strings.Split(strings.Join(blocks, "\n"), "\n")
}

func settingFacts(setting catalog.Setting, width int) []string {
	var facts []string
	if len(setting.Options) > 0 {
		described := false
		for _, option := range setting.Options {
			if option.Description != "" {
				described = true
			}
		}
		if described {
			for _, option := range setting.Options {
				facts = append(facts, wrap(styleAccent.Render(option.Value)+": "+option.Description, width))
			}
		} else {
			values := make([]string, len(setting.Options))
			for index, option := range setting.Options {
				values[index] = option.Value
			}
			facts = append(facts, wrap("Values: "+strings.Join(values, " | "), width))
		}
	} else if setting.TypeText != "" {
		facts = append(facts, wrap("Type: "+setting.TypeText, width))
	}
	if setting.Default != "" {
		facts = append(facts, wrap("Default: "+setting.Default, width))
	}
	return facts
}
