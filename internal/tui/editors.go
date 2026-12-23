package tui

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/jorden-parker/cc-settings/internal/catalog"
	"github.com/jorden-parker/cc-settings/internal/jsondoc"
)

type editor interface {
	update(m *Model, msg tea.Msg) (editor, tea.Cmd)
	view(width, height int) string
	hints() string
}

type pickerOption struct {
	label       string
	description string
}

type pickerEditor struct {
	heading string
	options []pickerOption
	cursor  int
	search  listSearch
	choose  func(m *Model, index int) editor

	highlight func(index int)
	cancel    func()
	returnTo  editor
}

func (p *pickerEditor) shownOptions() []int {
	return visibleIndices(len(p.options), &p.search, func(index int) []string {
		return []string{p.options[index].label, p.options[index].description}
	})
}

func (p *pickerEditor) clearSearch() {
	shown := p.shownOptions()
	highlighted := 0
	if p.cursor < len(shown) {
		highlighted = shown[p.cursor]
	}
	p.search.clear()
	p.cursor = highlighted
}

func (p *pickerEditor) chooseShown(m *Model, shown []int) (editor, tea.Cmd) {
	if p.cursor >= len(shown) {
		return p, nil
	}
	return p.choose(m, shown[p.cursor]), nil
}

func (p *pickerEditor) update(m *Model, msg tea.Msg) (editor, tea.Cmd) {
	next, command := p.handle(m, msg)
	if shown := p.shownOptions(); next == editor(p) && p.highlight != nil && p.cursor < len(shown) {
		p.highlight(shown[p.cursor])
	}
	return next, command
}

func (p *pickerEditor) handle(m *Model, msg tea.Msg) (editor, tea.Cmd) {
	if pasted, isPaste := msg.(tea.PasteMsg); isPaste && p.search.typing {
		p.search.term += pasted.Content
		p.cursor = 0
		return p, nil
	}
	key, isKey := msg.(tea.KeyPressMsg)
	if !isKey {
		return p, nil
	}
	shown := p.shownOptions()
	if p.search.typing {
		switch key.String() {
		case "enter":
			return p.chooseShown(m, shown)
		case "esc":
			p.clearSearch()
		case "up":
			p.cursor = max(0, p.cursor-1)
		case "down":
			p.cursor = max(0, min(len(shown)-1, p.cursor+1))
		default:
			if p.search.typeKey(key) {
				p.cursor = 0
			}
		}
		return p, nil
	}
	switch key.String() {
	case "up", "k":
		p.cursor = max(0, p.cursor-1)
	case "down", "j":
		p.cursor = max(0, min(len(shown)-1, p.cursor+1))
	case "home", "g":
		p.cursor = 0
	case "end", "G":
		p.cursor = max(0, len(shown)-1)
	case "/":
		p.search.typing = true
	case "enter", "space":
		return p.chooseShown(m, shown)
	case "esc", "q":
		if p.search.active() {
			p.clearSearch()
			return p, nil
		}
		if p.cancel != nil {
			p.cancel()
		}
		return p.returnTo, nil
	}
	return p, nil
}

func (p *pickerEditor) hints() string {
	if p.search.typing {
		return "type to search · ↑↓ move · enter choose · esc clear the search"
	}
	return "↑↓ move · enter choose · / search · esc cancel"
}

func (p *pickerEditor) view(width, height int) string {
	shown := p.shownOptions()
	lines := []string{styleHeading.Render(p.heading), ""}
	if p.search.active() {
		lines[1] = p.search.line(len(shown))
	}
	if len(shown) == 0 {
		lines = append(lines, styleDim.Render("  No match. Press esc to clear the search."))
	}
	visible := max(1, height-len(lines))
	first := windowStart(p.cursor, len(shown), visible)
	for position := first; position < len(shown) && position < first+visible; position++ {
		option := p.options[shown[position]]
		marker, labelStyle := "  ", styleNormal
		if position == p.cursor {
			marker, labelStyle = styleAccent.Render("▸ "), styleSelected
		}
		line := marker + labelStyle.Render(option.label)
		if option.description != "" {
			line += "  " + styleDim.Render(option.description)
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

func windowStart(cursor, total, visible int) int {
	if total <= visible {
		return 0
	}
	start := cursor - visible/2
	return max(0, min(start, total-visible))
}

type inputEditor struct {
	heading  string
	hint     string
	input    textinput.Model
	problem  string
	submit   func(m *Model, text string) (editor, error)
	returnTo editor
}

func newInputEditor(heading, hint, initial string, submit func(m *Model, text string) (editor, error)) *inputEditor {
	input := textinput.New()
	input.Prompt = "› "
	input.SetValue(initial)
	input.CursorEnd()
	input.Focus()
	return &inputEditor{heading: heading, hint: hint, input: input, submit: submit}
}

func withoutSurroundingQuotes(text string) string {
	trimmed := strings.TrimSpace(text)
	if len(trimmed) < 2 {
		return text
	}
	opening, closing := trimmed[0], trimmed[len(trimmed)-1]
	if opening != closing || (opening != '"' && opening != '\'') {
		return text
	}
	return trimmed[1 : len(trimmed)-1]
}

func (i *inputEditor) update(m *Model, msg tea.Msg) (editor, tea.Cmd) {
	if key, isKey := msg.(tea.KeyPressMsg); isKey {
		switch key.String() {
		case "esc":
			return i.returnTo, nil
		case "enter":
			next, err := i.submit(m, i.input.Value())
			if err != nil {
				i.problem = err.Error()
				return i, nil
			}
			return next, nil
		}
		i.problem = ""
	}
	var command tea.Cmd
	i.input, command = i.input.Update(msg)
	return i, command
}

func (i *inputEditor) hints() string {
	return "enter confirm · esc cancel"
}

func (i *inputEditor) view(width, height int) string {
	i.input.SetWidth(max(8, width-4))
	lines := []string{styleHeading.Render(i.heading), "", i.input.View()}
	if i.problem != "" {
		lines = append(lines, "", styleError.Render(i.problem))
	}
	if i.hint != "" {
		lines = append(lines, "", styleDim.Render(wrap(i.hint, width)))
	}
	return strings.Join(lines, "\n")
}

type listEditor struct {
	heading string
	items   []string
	cursor  int
	search  listSearch
	note    string
	apply   func(m *Model, items []string)
}

func (l *listEditor) shownItems() []int {
	return visibleIndices(len(l.items), &l.search, func(index int) []string {
		return []string{l.items[index]}
	})
}

func (l *listEditor) clearSearch() {
	shown := l.shownItems()
	highlighted := 0
	if l.cursor < len(shown) {
		highlighted = shown[l.cursor]
	}
	l.search.clear()
	l.cursor = highlighted
}

func (l *listEditor) clampCursor() {
	l.cursor = max(0, min(l.cursor, len(l.shownItems())-1))
}

func (l *listEditor) editItem(heading, initial string, index int) editor {
	child := newInputEditor(heading, "", initial, func(m *Model, text string) (editor, error) {
		if strings.TrimSpace(text) == "" {
			return nil, errors.New("an empty entry is not allowed; press esc to cancel")
		}
		if index == len(l.items) {
			l.items = append(l.items, text)
			l.search.clear()
			l.cursor = index
		} else {
			l.items[index] = text
			l.clampCursor()
		}
		l.apply(m, l.items)
		return l, nil
	})
	child.returnTo = l
	return child
}

func (l *listEditor) update(m *Model, msg tea.Msg) (editor, tea.Cmd) {
	if pasted, isPaste := msg.(tea.PasteMsg); isPaste && l.search.typing {
		l.search.term += pasted.Content
		l.cursor = 0
		return l, nil
	}
	key, isKey := msg.(tea.KeyPressMsg)
	if !isKey {
		return l, nil
	}
	l.note = ""
	shown := l.shownItems()
	if l.search.typing {
		switch key.String() {
		case "enter":
			l.search.typing = false
		case "esc":
			l.clearSearch()
		case "up":
			l.cursor = max(0, l.cursor-1)
		case "down":
			l.cursor = max(0, min(len(shown)-1, l.cursor+1))
		default:
			if l.search.typeKey(key) {
				l.cursor = 0
			}
		}
		return l, nil
	}
	switch key.String() {
	case "up", "k":
		l.cursor = max(0, l.cursor-1)
	case "down", "j":
		l.cursor = max(0, min(len(shown)-1, l.cursor+1))
	case "/":
		l.clearSearch()
		l.search.typing = true
	case "a":
		return l.editItem("Add an entry to "+l.heading, "", len(l.items)), nil
	case "enter", "e":
		if len(l.items) == 0 {
			return l.editItem("Add an entry to "+l.heading, "", 0), nil
		}
		if l.cursor < len(shown) {
			return l.editItem("Edit entry of "+l.heading, l.items[shown[l.cursor]], shown[l.cursor]), nil
		}
	case "d", "x", "delete", "backspace":
		if l.cursor < len(shown) {
			removed := shown[l.cursor]
			l.items = append(l.items[:removed], l.items[removed+1:]...)
			l.clampCursor()
			l.apply(m, l.items)
		}
	case "K", "shift+up":
		l.swap(m, l.cursor-1)
	case "J", "shift+down":
		l.swap(m, l.cursor+1)
	case "esc", "q":
		if l.search.active() {
			l.clearSearch()
			return l, nil
		}
		return nil, nil
	}
	return l, nil
}

func (l *listEditor) swap(m *Model, target int) {
	if l.search.active() {
		l.note = "Clear the search with esc before reordering entries."
		return
	}
	if target < 0 || target >= len(l.items) {
		return
	}
	l.items[l.cursor], l.items[target] = l.items[target], l.items[l.cursor]
	l.cursor = target
	l.apply(m, l.items)
}

func (l *listEditor) hints() string {
	if l.search.typing {
		return "type to search · ↑↓ move · enter keep results · esc clear the search"
	}
	return "a add · enter edit · d delete · J/K reorder · / search · esc done"
}

func (l *listEditor) view(width, height int) string {
	shown := l.shownItems()
	lines := []string{styleHeading.Render(l.heading), ""}
	if l.search.active() {
		lines[1] = l.search.line(len(shown))
	}
	switch {
	case len(l.items) == 0:
		lines = append(lines, styleDim.Render("(empty list: press a to add an entry)"))
	case len(shown) == 0:
		lines = append(lines, styleDim.Render("  No match. Press esc to clear the search."))
	}
	reserved := len(lines)
	if l.note != "" {
		reserved++
	}
	visible := max(1, height-reserved)
	first := windowStart(l.cursor, len(shown), visible)
	for position := first; position < len(shown) && position < first+visible; position++ {
		marker, itemStyle := "  ", styleNormal
		if position == l.cursor {
			marker, itemStyle = styleAccent.Render("▸ "), styleSelected
		}
		lines = append(lines, marker+itemStyle.Render(l.items[shown[position]]))
	}
	if l.note != "" {
		lines = append(lines, styleWarn.Render(l.note))
	}
	return strings.Join(lines, "\n")
}

type externalEditFinishedMsg struct {
	path string
	err  error
}

type jsonEditor struct {
	heading          string
	area             textarea.Model
	problem          string
	find             listSearch
	findReplacesTerm bool
	apply            func(m *Model, value any) error
}

func newJSONEditor(heading, initial string, apply func(m *Model, value any) error) *jsonEditor {
	area := textarea.New()
	area.MaxHeight = 0
	area.MaxWidth = 0
	area.CharLimit = 0
	area.ShowLineNumbers = true
	area.Prompt = ""
	area.SetValue(initial)
	area.MoveToBegin()
	area.Focus()
	return &jsonEditor{heading: heading, area: area, apply: apply}
}

func (j *jsonEditor) typeFindTerm(text string) {
	if j.findReplacesTerm {
		j.find.term = ""
		j.findReplacesTerm = false
	}
	j.find.term += text
}

func (j *jsonEditor) updateFind(msg tea.Msg) (handled bool) {
	switch typed := msg.(type) {
	case tea.PasteMsg:
		j.typeFindTerm(typed.Content)
		return true
	case tea.KeyPressMsg:
		switch typed.String() {
		case "esc":
			j.find.typing = false
		case "enter", "ctrl+f":
			j.find.typing = false
			j.jumpToNextMatch()
		case "backspace":
			j.findReplacesTerm = false
			j.find.term = withoutLastRune(j.find.term)
		default:
			if typed.Text != "" {
				j.typeFindTerm(typed.Text)
			}
		}
		return true
	}
	return false
}

func (j *jsonEditor) jumpToNextMatch() {
	needle := []rune(strings.ToLower(j.find.term))
	if len(needle) == 0 {
		return
	}
	lines := strings.Split(j.area.Value(), "\n")
	cursorLine, cursorColumn := j.area.Line(), j.area.Column()
	for offset := 0; offset <= len(lines); offset++ {
		lineNumber := (cursorLine + offset) % len(lines)
		searchFrom := 0
		if offset == 0 {
			searchFrom = cursorColumn + 1
		}
		column := indexOfRunes([]rune(strings.ToLower(lines[lineNumber])), needle, searchFrom)
		if column < 0 {
			continue
		}
		j.moveCursorTo(lineNumber, column)
		j.problem = ""
		return
	}
	j.problem = fmt.Sprintf("No match for %q.", j.find.term)
}

func (j *jsonEditor) moveCursorTo(lineNumber, column int) {
	j.area.MoveToBegin()
	for attempts := j.area.Length() + j.area.LineCount(); j.area.Line() < lineNumber && attempts > 0; attempts-- {
		j.area.CursorDown()
	}
	j.area.SetCursorColumn(column)
}

func (j *jsonEditor) update(m *Model, msg tea.Msg) (editor, tea.Cmd) {
	if j.find.typing && j.updateFind(msg) {
		return j, nil
	}
	if key, isKey := msg.(tea.KeyPressMsg); isKey {
		switch key.String() {
		case "esc":
			return nil, nil
		case "ctrl+f":
			j.find.typing = true
			j.findReplacesTerm = true
			j.problem = ""
			return j, nil
		case "ctrl+s":
			value, err := jsondoc.Parse([]byte(j.area.Value()))
			if err != nil {
				j.problem = "Not valid JSON: " + err.Error()
				return j, nil
			}
			if err := j.apply(m, value); err != nil {
				j.problem = err.Error()
				return j, nil
			}
			return nil, nil
		case "ctrl+e":
			return j, j.openExternally()
		}
		j.problem = ""
	}
	var command tea.Cmd
	j.area, command = j.area.Update(msg)
	return j, command
}

func (j *jsonEditor) openExternally() tea.Cmd {
	file, err := os.CreateTemp("", "cc-settings-*.json")
	if err != nil {
		j.problem = err.Error()
		return nil
	}
	file.WriteString(j.area.Value())
	file.Close()
	program := os.Getenv("VISUAL")
	if program == "" {
		program = os.Getenv("EDITOR")
	}
	if program == "" {
		program = "vi"
	}
	parts := append(strings.Fields(program), file.Name())
	path := file.Name()
	return tea.ExecProcess(exec.Command(parts[0], parts[1:]...), func(err error) tea.Msg {
		return externalEditFinishedMsg{path: path, err: err}
	})
}

func (j *jsonEditor) loadExternalEdit(result externalEditFinishedMsg) {
	defer os.Remove(result.path)
	if result.err != nil {
		j.problem = "The external editor failed: " + result.err.Error()
		return
	}
	content, err := os.ReadFile(result.path)
	if err != nil {
		j.problem = err.Error()
		return
	}
	j.area.SetValue(strings.TrimRight(string(content), "\n"))
	j.problem = ""
}

func (j *jsonEditor) hints() string {
	if j.find.typing {
		return "type the text to find · enter next match · esc cancel"
	}
	return "ctrl+s apply · ctrl+f find · ctrl+e open in $EDITOR · esc cancel"
}

func (j *jsonEditor) view(width, height int) string {
	footer := ""
	switch {
	case j.find.typing:
		footer = truncate(styleAccent.Render("Find: "+j.find.term+"▏"), width)
	case j.problem != "":
		footer = styleError.Render(truncate(j.problem, width))
	}
	j.area.SetWidth(max(10, width))
	j.area.SetHeight(max(1, height-3))
	return strings.Join([]string{styleHeading.Render(j.heading), j.area.View(), footer}, "\n")
}

type helpEditor struct {
	forBuilder  bool
	catalogNote string
	tabKeys     [][2]string
}

type confirmEditor struct {
	heading  string
	detail   string
	files    []string
	apply    func(m *Model)
	declined string
}

func (c *confirmEditor) update(m *Model, msg tea.Msg) (editor, tea.Cmd) {
	key, isKey := msg.(tea.KeyPressMsg)
	if !isKey {
		return c, nil
	}
	if key.String() == "y" {
		c.apply(m)
		return nil, nil
	}
	m.say("%s", cmp.Or(c.declined, "Cancelled. Nothing was changed."))
	return nil, nil
}

func (c *confirmEditor) hints() string {
	return "y apply to every file listed · any other key cancels"
}

func (c *confirmEditor) view(width, height int) string {
	lines := []string{styleHeading.Render(c.heading), ""}
	for _, file := range c.files {
		lines = append(lines, "  "+keepingTheEnd(file, width-2))
	}
	lines = append(lines, "", wrap(c.detail, width), "", styleWarn.Render("Press y to apply, any other key to cancel."))
	return strings.Join(lines, "\n")
}

var builderKeys = [][2]string{
	{"← → ↑ ↓", "select a segment, select a line"},
	{"a  /", "add a segment, search the segments you can add"},
	{"d", "delete the segment, or the line when it is empty"},
	{"shift+arrows", "move the segment"},
	{"n", "add a line"},
	{"enter", "edit the segment: style, colour, prefix, text styles, letters"},
	{"s c B p", "next style, next colour, bold, prefix"},
	{"t", "choose a theme"},
	{"S", "choose the separator and its colour"},
	{"u", "undo the last layout change"},
	{"v", "spacing: left, right, above, below"},
	{"+ -", "padding on the left and right together"},
	{"R", "refresh interval"},
	{"D", "switch the preview's data source"},
	{"i", "stage the install in the active tab's file"},
	{"A", "use this status line in all configs; asks first"},
	{"ctrl+s", "save"},
	{"esc  q", "back to the sections, quit"},
}

func keyLines(entries [][2]string) []string {
	lines := make([]string, len(entries))
	for index, entry := range entries {
		lines[index] = styleAccent.Render(fmt.Sprintf("%-14s", entry[0])) + " " + entry[1]
	}
	return lines
}

func (h *helpEditor) update(m *Model, msg tea.Msg) (editor, tea.Cmd) {
	if _, isKey := msg.(tea.KeyPressMsg); isKey {
		return nil, nil
	}
	return h, nil
}

func (h *helpEditor) hints() string {
	return "any key closes help"
}

func (h *helpEditor) view(width, height int) string {
	entries := append([][2]string{}, h.tabKeys...)
	if h.forBuilder {
		return strings.Join(append([]string{styleHeading.Render("Status line builder keys"), ""}, keyLines(slices.Concat(builderKeys, entries))...), "\n")
	}
	entries = append(entries, [][2]string{
		{"tab ← →", "move between the section list and the settings"},
		{"↑ ↓ pgup pgdn", "move"},
		{"enter", "edit the selected setting with an editor that fits its type"},
		{"e", "edit the selected setting as raw JSON"},
		{"x", "unset the setting in the active scope"},
		{"u", "revert the unsaved change on the selected setting"},
		{"A", "apply the selected setting, or the status line, to all configs; asks first"},
		{"a", "add an environment variable, or a rule for a tool that is not listed"},
		{"/", "search settings, environment variables and tools by name, description or topic"},
		{"/ in a picker", "narrow its options; in a list editor, its entries"},
		{"/ in builder", "search the segments you can add; ? in the builder lists all its keys"},
		{"ctrl+f", "find text in the JSON editor; ctrl+f then enter repeats"},
		{"ctrl+s", "save all changes"},
		{"r", "reload the files from disk"},
		{"U", "refresh the settings catalog from the official docs"},
		{"b", "open the status line builder"},
		{"q", "quit"},
	}...)
	lines := append([]string{styleHeading.Render("Keys"), ""}, keyLines(entries)...)
	lines = append(lines, "", styleDim.Render(wrap("Values shown dimmed with a scope name come from another settings file. Precedence, highest first: managed, local, project, user. A file opened with --file shows only its own values, has its own status line, and hides Claude Code's own tabs.", width)))
	lines = append(lines, styleDim.Render(wrap("In Tools, a tool's value is its rule for the whole tool: allow, ask or deny, kept as the tool's name in permissions.allow, permissions.ask or permissions.deny. Deny removes the tool from Claude's context and its allow rules from the file.", width)))
	lines = append(lines, styleDim.Render(wrap(h.catalogNote, width)))
	return strings.Join(lines, "\n")
}

func stringItems(value any) ([]string, bool) {
	list, isList := value.([]any)
	if !isList {
		return nil, false
	}
	items := make([]string, len(list))
	for index, item := range list {
		text, isString := item.(string)
		if !isString {
			return nil, false
		}
		items[index] = text
	}
	return items, true
}

func (m *Model) exampleValueText(current row) string {
	if current.setting == nil {
		return ""
	}
	if current.setting.Example != "" {
		if document, err := jsondoc.ParseObject([]byte(current.setting.Example)); err == nil {
			if value, found := jsondoc.Lookup(document, current.path); found {
				return strings.TrimRight(string(jsondoc.Format(value)), "\n")
			}
		}
	}
	if strings.HasPrefix(strings.ToLower(current.setting.TypeText), "array") {
		return "[]"
	}
	return ""
}

func (m *Model) openJSONEditor(current row, value any, isSet bool) {
	initial := "{}"
	heading := current.label + " as JSON, in " + m.scope.Name()
	switch {
	case isSet:
		initial = strings.TrimRight(string(jsondoc.Format(value)), "\n")
	case m.exampleValueText(current) != "":
		initial = m.exampleValueText(current)
		heading += " (starting from an example; nothing is set yet)"
	case current.kind != catalog.KindJSON:
		initial = `""`
	}
	path := current.path
	label := current.label
	m.editor = newJSONEditor(heading, initial, func(m *Model, parsed any) error {
		if !m.setValue(path, parsed) {
			return errors.New(m.message)
		}
		m.say("Set %s in %s (not saved yet).", label, m.scope.Name())
		return nil
	})
}

func (m *Model) editCurrentRow(asRawJSON bool) {
	current, ok := m.currentRow()
	if !ok {
		return
	}
	if reason := m.whyNotEditable(current); reason != "" {
		m.complain("%s", reason)
		return
	}
	value, isSet := m.store.Value(m.scope, current.path)
	path, label := current.path, current.label
	announce := func(m *Model) {
		m.say("Set %s in %s (not saved yet).", label, m.scope.Name())
	}
	unsetOption := pickerOption{label: "Unset", description: "remove the key from this file and use the default"}
	unset := func(m *Model) {
		m.store.Unset(m.scope, path)
		m.rebuildRows()
		m.say("Unset %s in %s.", label, m.scope.Name())
	}
	textValue, valueIsText := value.(string)
	switch {
	case asRawJSON || current.kind == catalog.KindJSON:
		m.openJSONEditor(current, value, isSet)
	case current.kind == catalog.KindBoolean:
		options := []pickerOption{{label: "true"}, {label: "false"}, unsetOption}
		if current.setting != nil {
			for _, documented := range current.setting.Options {
				for index := range options[:2] {
					if options[index].label == documented.Value {
						options[index].description = documented.Description
					}
				}
			}
		}
		cursor := 0
		if value == false {
			cursor = 1
		}
		m.editor = &pickerEditor{heading: label, options: options, cursor: cursor, choose: func(m *Model, index int) editor {
			if index == 2 {
				unset(m)
				return nil
			}
			if m.setValue(path, index == 0) {
				announce(m)
			}
			return nil
		}}
	case current.kind == catalog.KindEnum && (!isSet || valueIsText):
		var options []pickerOption
		cursor := 0
		customValue := textValue
		for index, documented := range current.setting.Options {
			options = append(options, pickerOption{label: documented.Value, description: documented.Description})
			if isSet && documented.Value == textValue {
				cursor = index
				customValue = ""
			}
		}
		otherIndex := len(options)
		if customValue != "" {
			cursor = otherIndex
		}
		options = append(options, pickerOption{label: "Other value…", description: "type a value that is not listed"}, unsetOption)
		m.editor = &pickerEditor{heading: label, options: options, cursor: cursor, choose: func(m *Model, index int) editor {
			switch index {
			case otherIndex:
				return newInputEditor(label, "Type the value and press enter.", customValue, func(m *Model, text string) (editor, error) {
					if m.setValue(path, withoutSurroundingQuotes(text)) {
						announce(m)
					}
					return nil, nil
				})
			case otherIndex + 1:
				unset(m)
				return nil
			}
			if m.setValue(path, options[index].label) {
				announce(m)
			}
			return nil
		}}
	case current.kind == catalog.KindString && (!isSet || valueIsText):
		m.editor = newInputEditor(label, current.summary, textValue, func(m *Model, text string) (editor, error) {
			if m.setValue(path, withoutSurroundingQuotes(text)) {
				announce(m)
			}
			return nil, nil
		})
	case current.kind == catalog.KindNumber:
		initial := ""
		if number, isNumber := value.(json.Number); isNumber {
			initial = number.String()
		}
		m.editor = newInputEditor(label, current.summary, initial, func(m *Model, text string) (editor, error) {
			trimmed := strings.TrimSpace(text)
			if _, err := strconv.ParseFloat(trimmed, 64); err != nil {
				return nil, fmt.Errorf("%q is not a number", text)
			}
			if m.setValue(path, json.Number(trimmed)) {
				announce(m)
			}
			return nil, nil
		})
	case current.kind == catalog.KindStringList:
		items, isStringList := stringItems(value)
		if isSet && !isStringList {
			m.openJSONEditor(current, value, isSet)
			return
		}
		m.editor = &listEditor{heading: label, items: items, apply: func(m *Model, items []string) {
			list := make([]any, len(items))
			for index, item := range items {
				list[index] = item
			}
			if m.setValue(path, list) {
				announce(m)
			}
		}}
	default:
		m.openJSONEditor(current, value, isSet)
	}
}

func (m *Model) addEnvironmentVariable() {
	if err := m.store.CanEdit(m.scope); err != nil {
		m.complain("%v", err)
		return
	}
	m.editor = newInputEditor("Add an environment variable to "+m.scope.Name(), "Type NAME=value and press enter.", "", func(m *Model, text string) (editor, error) {
		name, value, hasSeparator := strings.Cut(text, "=")
		name = strings.TrimSpace(name)
		if !hasSeparator || name == "" {
			return nil, errors.New("write it as NAME=value")
		}
		if m.setValue([]string{"env", name}, withoutSurroundingQuotes(value)) {
			m.say("Set %s in %s (not saved yet).", name, m.scope.Name())
		}
		return nil, nil
	})
}
