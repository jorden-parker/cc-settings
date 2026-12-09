package tui

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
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
	choose  func(m *Model, index int) editor
}

func (p *pickerEditor) update(m *Model, msg tea.Msg) (editor, tea.Cmd) {
	key, isKey := msg.(tea.KeyPressMsg)
	if !isKey {
		return p, nil
	}
	switch key.String() {
	case "up", "k":
		p.cursor = max(0, p.cursor-1)
	case "down", "j":
		p.cursor = min(len(p.options)-1, p.cursor+1)
	case "home", "g":
		p.cursor = 0
	case "end", "G":
		p.cursor = len(p.options) - 1
	case "enter", "space":
		return p.choose(m, p.cursor), nil
	case "esc", "q":
		return nil, nil
	}
	return p, nil
}

func (p *pickerEditor) hints() string {
	return "↑↓ move · enter choose · esc cancel"
}

func (p *pickerEditor) view(width, height int) string {
	lines := []string{styleHeading.Render(p.heading), ""}
	visible := max(1, height-len(lines))
	first := windowStart(p.cursor, len(p.options), visible)
	for index := first; index < len(p.options) && index < first+visible; index++ {
		option := p.options[index]
		marker, labelStyle := "  ", styleNormal
		if index == p.cursor {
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
	apply   func(m *Model, items []string)
}

func (l *listEditor) editItem(heading, initial string, index int) editor {
	child := newInputEditor(heading, "", initial, func(m *Model, text string) (editor, error) {
		if strings.TrimSpace(text) == "" {
			return nil, errors.New("an empty entry is not allowed; press esc to cancel")
		}
		if index == len(l.items) {
			l.items = append(l.items, text)
		} else {
			l.items[index] = text
		}
		l.cursor = index
		l.apply(m, l.items)
		return l, nil
	})
	child.returnTo = l
	return child
}

func (l *listEditor) update(m *Model, msg tea.Msg) (editor, tea.Cmd) {
	key, isKey := msg.(tea.KeyPressMsg)
	if !isKey {
		return l, nil
	}
	switch key.String() {
	case "up", "k":
		l.cursor = max(0, l.cursor-1)
	case "down", "j":
		l.cursor = min(len(l.items)-1, l.cursor+1)
	case "a":
		return l.editItem("Add an entry to "+l.heading, "", len(l.items)), nil
	case "enter", "e":
		if len(l.items) == 0 {
			return l.editItem("Add an entry to "+l.heading, "", 0), nil
		}
		return l.editItem("Edit entry of "+l.heading, l.items[l.cursor], l.cursor), nil
	case "d", "x", "delete", "backspace":
		if len(l.items) > 0 {
			l.items = append(l.items[:l.cursor], l.items[l.cursor+1:]...)
			l.cursor = max(0, min(l.cursor, len(l.items)-1))
			l.apply(m, l.items)
		}
	case "K", "shift+up":
		l.swap(m, l.cursor-1)
	case "J", "shift+down":
		l.swap(m, l.cursor+1)
	case "esc", "q":
		return nil, nil
	}
	return l, nil
}

func (l *listEditor) swap(m *Model, target int) {
	if target < 0 || target >= len(l.items) {
		return
	}
	l.items[l.cursor], l.items[target] = l.items[target], l.items[l.cursor]
	l.cursor = target
	l.apply(m, l.items)
}

func (l *listEditor) hints() string {
	return "a add · enter edit · d delete · J/K reorder · esc done"
}

func (l *listEditor) view(width, height int) string {
	lines := []string{styleHeading.Render(l.heading), ""}
	if len(l.items) == 0 {
		lines = append(lines, styleDim.Render("(empty list: press a to add an entry)"))
	}
	visible := max(1, height-len(lines))
	first := windowStart(l.cursor, len(l.items), visible)
	for index := first; index < len(l.items) && index < first+visible; index++ {
		marker, itemStyle := "  ", styleNormal
		if index == l.cursor {
			marker, itemStyle = styleAccent.Render("▸ "), styleSelected
		}
		lines = append(lines, marker+itemStyle.Render(l.items[index]))
	}
	return strings.Join(lines, "\n")
}

type externalEditFinishedMsg struct {
	path string
	err  error
}

type jsonEditor struct {
	heading string
	area    textarea.Model
	problem string
	apply   func(m *Model, value any) error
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

func (j *jsonEditor) update(m *Model, msg tea.Msg) (editor, tea.Cmd) {
	if key, isKey := msg.(tea.KeyPressMsg); isKey {
		switch key.String() {
		case "esc":
			return nil, nil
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
	return "ctrl+s apply · ctrl+e open in $EDITOR · esc cancel"
}

func (j *jsonEditor) view(width, height int) string {
	footer := ""
	if j.problem != "" {
		footer = styleError.Render(truncate(j.problem, width))
	}
	j.area.SetWidth(max(10, width))
	j.area.SetHeight(max(1, height-3))
	return strings.Join([]string{styleHeading.Render(j.heading), j.area.View(), footer}, "\n")
}

type helpEditor struct {
	catalogNote string
	namedFiles  [][2]string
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
	entries := [][2]string{
		{"1 2 3 4", "edit User, Project, Local settings; view Managed"},
	}
	for _, namedFile := range h.namedFiles {
		entries = append(entries, [2]string{namedFile[0], "edit " + namedFile[1] + ", opened with --file"})
	}
	entries = append(entries, [][2]string{
		{"tab ← →", "move between the section list and the settings"},
		{"↑ ↓ pgup pgdn", "move"},
		{"enter", "edit the selected setting with an editor that fits its type"},
		{"e", "edit the selected setting as raw JSON"},
		{"x", "unset the setting in the active scope"},
		{"u", "revert the unsaved change on the selected setting"},
		{"/", "search every setting and environment variable"},
		{"ctrl+s", "save all changes"},
		{"r", "reload the files from disk"},
		{"U", "refresh the settings catalog from the official docs"},
		{"b", "open the status line builder"},
		{"q", "quit"},
	}...)
	lines := []string{styleHeading.Render("Keys"), ""}
	for _, entry := range entries {
		lines = append(lines, styleAccent.Render(fmt.Sprintf("%-14s", entry[0]))+" "+entry[1])
	}
	lines = append(lines, "", styleDim.Render(wrap("Values shown dimmed with a scope name come from another settings file. Precedence, highest first: managed, local, project, user. A file opened with --file shows only its own values.", width)))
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
					if m.setValue(path, text) {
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
			if m.setValue(path, text) {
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
		if m.setValue([]string{"env", name}, value) {
			m.say("Set %s in %s (not saved yet).", name, m.scope.Name())
		}
		return nil, nil
	})
}
