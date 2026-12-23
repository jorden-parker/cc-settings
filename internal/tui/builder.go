package tui

import (
	"cmp"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/jorden-parker/cc-settings/internal/jsondoc"
	"github.com/jorden-parker/cc-settings/internal/settings"
	"github.com/jorden-parker/cc-settings/internal/statusline"
)

const (
	sourceCaptured   = "captured"
	sourceTranscript = "transcript"
	sourceExample    = "example"

	installDraftNotice = "The refresh interval is saved with the install: press i, then ctrl+s."
)

var (
	sourceOrder            = []string{sourceCaptured, sourceTranscript, sourceExample}
	refreshIntervalChoices = []int{0, 1, 2, 5, 10, 30, 60}
)

type builder struct {
	options         StatusLineOptions
	store           *settings.Store
	fileScope       settings.Scope
	config          statusline.Config
	dirty           bool
	line            int
	segment         int
	payload         statusline.Payload
	source          string
	sourceLabel     string
	sourceIsLive    bool
	preferredSource string
	padding         int
	refreshInterval int
	installDraft    bool
	saved           statusline.Config
	recorded        layoutSnapshot
	history         []layoutSnapshot
	gitResults      map[string]gitResult
	transcriptPath  string
	transcriptTime  time.Time
	transcriptData  statusline.Payload
}

type gitResult struct {
	status statusline.GitStatus
	found  bool
}

func (b *builder) settingInEffect(path []string) (any, settings.Scope, bool) {
	if b.fileScope != "" {
		value, found := b.store.Value(b.fileScope, path)
		return value, b.fileScope, found
	}
	return b.store.Effective(path)
}

func (b *builder) adopt(source *builder) {
	if b == source {
		return
	}
	b.config = cloneConfig(source.config)
	b.padding, b.refreshInterval = source.padding, source.refreshInterval
	b.dirty = true
	b.clampSelection()
}

func newBuilder(options StatusLineOptions, store *settings.Store, fileScope settings.Scope) *builder {
	built := &builder{options: options, store: store, fileScope: fileScope, preferredSource: sourceCaptured}
	built.config, _, _ = statusline.LoadConfig(options.ConfigPath)
	if len(built.config.Lines) == 0 {
		built.config.Lines = [][]statusline.Segment{{}}
	}
	built.saved = cloneConfig(built.config)
	built.recorded = built.snapshot()
	if value, _, found := built.settingInEffect([]string{"statusLine", "padding"}); found {
		built.padding = numberOf(value)
	}
	if value, _, found := built.settingInEffect([]string{"statusLine", "refreshInterval"}); found {
		built.refreshInterval = numberOf(value)
	}
	built.loadPayload()
	return built
}

func numberOf(value any) int {
	number, isNumber := value.(json.Number)
	if !isNumber {
		return 0
	}
	parsed, err := strconv.Atoi(number.String())
	if err != nil {
		return 0
	}
	return parsed
}

func describeAge(age time.Duration) string {
	switch {
	case age < 5*time.Second:
		return "just now"
	case age < time.Minute:
		return countLabel(int(age.Seconds()), "second", "seconds") + " ago"
	case age < time.Hour:
		return countLabel(int(age.Minutes()), "minute", "minutes") + " ago"
	case age < 48*time.Hour:
		return countLabel(int(age.Hours()), "hour", "hours") + " ago"
	}
	return countLabel(int(age.Hours()/24), "day", "days") + " ago"
}

func shortSession(identifier string) string {
	if len(identifier) > 8 {
		return identifier[:8]
	}
	return identifier
}

func (b *builder) loadSource(name string) bool {
	now := b.options.Now()
	switch name {
	case sourceCaptured:
		payload, capturedAt, err := statusline.LoadCaptured(b.options.CapturePath)
		if err != nil {
			return false
		}
		b.payload = payload
		sent := fmt.Sprintf("the payload Claude Code sent %s (session %s).", describeAge(now.Sub(capturedAt)), shortSession(payload.SessionID))
		installed, saved := b.installState()
		b.sourceIsLive = installed && saved
		switch {
		case b.sourceIsLive:
			b.sourceLabel = "live data: " + sent + " Updates while Claude Code runs."
		case installed:
			b.sourceLabel = "last captured data: " + sent + " It updates again once you save the staged install with ctrl+s."
		default:
			b.sourceLabel = "last captured data: " + sent + " It no longer updates, because this status line is not installed: press i, then ctrl+s."
		}
		if payload.BeforeFirstResponse() {
			b.sourceLabel += " That session has had no response yet, so context reads 0% and the cost, limit and cache segments fill in after the first reply."
		}
	case sourceTranscript:
		path := statusline.NewestTranscript(b.options.ProjectsDirectory)
		if path == "" {
			return false
		}
		payload, err := b.transcriptPayload(path)
		if err != nil {
			return false
		}
		b.payload = payload
		b.sourceLabel = fmt.Sprintf("partial data rebuilt from your latest transcript (session %s). Cost, limits and percentages are not in a transcript; they appear once this status line has run in Claude Code.", shortSession(payload.SessionID))
	default:
		b.payload = statusline.ExamplePayload(now)
		b.sourceLabel = "example values, not your data. Install the status line and use Claude Code once to preview with real data."
	}
	b.source = name
	if name != sourceCaptured {
		b.sourceIsLive = false
	}
	return true
}

func (b *builder) ownsCommand(command string) bool {
	return strings.Contains(command, filepath.Base(b.options.BinaryPath)+" statusline") || strings.Contains(command, b.options.BinaryPath)
}

func (b *builder) installState() (installed, saved bool) {
	value, scope, found := b.settingInEffect([]string{"statusLine", "command"})
	command, _ := value.(string)
	installed = found && b.ownsCommand(command)
	return installed, installed && !b.store.IsModified(scope, []string{"statusLine"})
}

func (b *builder) transcriptPayload(path string) (statusline.Payload, error) {
	modified := statusline.ModifiedTime(path)
	if path == b.transcriptPath && modified.Equal(b.transcriptTime) {
		return b.transcriptData, nil
	}
	payload, err := statusline.PayloadFromTranscript(path)
	if err != nil {
		return statusline.Payload{}, err
	}
	b.transcriptPath, b.transcriptTime, b.transcriptData = path, modified, payload
	return payload, nil
}

func (b *builder) followInstalledSetting() {
	if installed, _ := b.installState(); !installed {
		return
	}
	padding, _, _ := b.settingInEffect([]string{"statusLine", "padding"})
	refreshInterval, _, _ := b.settingInEffect([]string{"statusLine", "refreshInterval"})
	b.padding, b.refreshInterval = numberOf(padding), numberOf(refreshInterval)
	b.installDraft = false
}

func (b *builder) changeRefreshInterval(m *Model, refreshInterval int) {
	previous := b.refreshInterval
	b.refreshInterval = refreshInterval
	if installed, _ := b.installState(); !installed {
		b.installDraft = true
		m.say("%s", installDraftNotice)
		return
	}
	scope, err := b.updateInstalledSetting()
	if err != nil {
		b.refreshInterval = previous
		m.complain("%v", err)
		return
	}
	m.say("Changed for %s. Press ctrl+s to save.", scope.Name())
}

func (b *builder) updateInstalledSetting() (settings.Scope, error) {
	_, scope, _ := b.settingInEffect([]string{"statusLine", "command"})
	current, _ := b.store.Value(scope, []string{"statusLine"})
	setting := jsondoc.Clone(current).(*jsondoc.Object)
	b.writeInstallOptions(setting)
	return scope, b.store.Set(scope, []string{"statusLine"}, setting)
}

func (b *builder) writeInstallOptions(setting *jsondoc.Object) {
	setting.Set("command", b.command())
	setOrDeleteNumber(setting, "padding", b.padding)
	setOrDeleteNumber(setting, "refreshInterval", b.refreshInterval)
}

func setOrDeleteNumber(setting *jsondoc.Object, key string, value int) {
	if value == 0 {
		setting.Delete(key)
		return
	}
	setting.Set(key, json.Number(strconv.Itoa(value)))
}

func nextRefreshInterval(current int) int {
	for _, choice := range refreshIntervalChoices {
		if choice > current {
			return choice
		}
	}
	return refreshIntervalChoices[0]
}

func (b *builder) loadPayload() {
	b.followInstalledSetting()
	b.gitResults = map[string]gitResult{}
	start := 0
	for index, name := range sourceOrder {
		if name == b.preferredSource {
			start = index
		}
	}
	for offset := range sourceOrder {
		if b.loadSource(sourceOrder[(start+offset)%len(sourceOrder)]) {
			return
		}
	}
}

func (b *builder) cycleSource() {
	for index, name := range sourceOrder {
		if name == b.source {
			b.preferredSource = sourceOrder[(index+1)%len(sourceOrder)]
		}
	}
	b.loadPayload()
}

func exampleGit(string) (statusline.GitStatus, bool) {
	return statusline.GitStatus{Branch: "main", Staged: 1, Modified: 2}, true
}

func examplePonytail(string, string) (string, bool) {
	return "full", true
}

func (b *builder) renderedWithExampleData(segment statusline.Segment) string {
	now := b.options.Now()
	return statusline.RenderSegment(segment, statusline.ExamplePayload(now), statusline.Environment{Theme: b.config.Theme, Now: now, Home: "/home/you", Git: exampleGit, Ponytail: examplePonytail})
}

func (b *builder) renderedNow(segment statusline.Segment) string {
	return statusline.RenderSegment(segment, b.payload, b.environment(0))
}

func (b *builder) environment(maxWidth int) statusline.Environment {
	return statusline.Environment{
		Now:      b.options.Now(),
		Home:     b.options.Home,
		MaxWidth: maxWidth,
		Theme:    b.config.Theme,
		Git: func(directory string) (statusline.GitStatus, bool) {
			if b.source == sourceExample {
				return exampleGit(directory)
			}
			if cached, known := b.gitResults[directory]; known {
				return cached.status, cached.found
			}
			var result gitResult
			if b.options.Git != nil {
				result.status, result.found = b.options.Git(directory)
			}
			b.gitResults[directory] = result
			return result.status, result.found
		},
		Ponytail: func(claudeConfigDirectory, projectDirectory string) (string, bool) {
			if b.source == sourceExample {
				return examplePonytail(claudeConfigDirectory, projectDirectory)
			}
			if b.options.Ponytail == nil {
				return "", false
			}
			return b.options.Ponytail(claudeConfigDirectory, projectDirectory)
		},
	}
}

func (b *builder) currentLine() []statusline.Segment {
	return b.config.Lines[b.line]
}

func (b *builder) selected() *statusline.Segment {
	if b.segment < 0 || b.segment >= len(b.currentLine()) {
		return nil
	}
	return &b.config.Lines[b.line][b.segment]
}

func (b *builder) clampSelection() {
	b.line = max(0, min(b.line, len(b.config.Lines)-1))
	b.segment = max(0, min(b.segment, len(b.currentLine())-1))
}

func (b *builder) insert(segment statusline.Segment) {
	line := b.currentLine()
	position := min(b.segment+1, len(line))
	if len(line) == 0 {
		position = 0
	}
	line = append(line, statusline.Segment{})
	copy(line[position+1:], line[position:])
	line[position] = segment
	b.config.Lines[b.line] = line
	b.segment = position
	b.dirty = true
}

func (b *builder) removeSelected() {
	line := b.currentLine()
	if b.selected() == nil {
		if len(b.config.Lines) > 1 {
			b.config.Lines = append(b.config.Lines[:b.line], b.config.Lines[b.line+1:]...)
			b.dirty = true
		}
		return
	}
	b.config.Lines[b.line] = append(line[:b.segment], line[b.segment+1:]...)
	b.dirty = true
}

func (b *builder) moveSelected(offset int) {
	line := b.currentLine()
	target := b.segment + offset
	if b.selected() == nil || target < 0 || target >= len(line) {
		return
	}
	line[b.segment], line[target] = line[target], line[b.segment]
	b.segment = target
	b.dirty = true
}

func (b *builder) moveSelectedToLine(offset int) {
	target := b.line + offset
	segment := b.selected()
	if segment == nil || target < 0 || target >= len(b.config.Lines) {
		return
	}
	moved := *segment
	position := min(b.segment, len(b.config.Lines[target]))
	b.config.Lines[b.line] = slices.Delete(b.currentLine(), b.segment, b.segment+1)
	b.config.Lines[target] = slices.Insert(b.config.Lines[target], position, moved)
	b.line, b.segment = target, position
	b.dirty = true
}

func stepped(choices []string, current string, offset int) string {
	index := slices.Index(choices, current)
	if index < 0 {
		return choices[0]
	}
	return choices[(index+offset+len(choices))%len(choices)]
}

func (b *builder) stepStyle(offset int) {
	segment := b.selected()
	if segment == nil {
		return
	}
	names := styleNames(*segment)
	if len(names) < 2 {
		return
	}
	segment.Style = stepped(names, segment.Style, offset)
	b.dirty = true
}

func (b *builder) stepColor(offset int) {
	segment := b.selected()
	if segment == nil {
		return
	}
	segment.Color = stepped(colorChoices(*segment), segment.Color, offset)
	b.dirty = true
}

func (b *builder) toggleBold() {
	segment := b.selected()
	if segment == nil {
		return
	}
	segment.Bold = !segment.Bold
	b.dirty = true
}

func (b *builder) valueNowDescription(segment statusline.Segment) string {
	current := statusline.StripControlSequences(b.renderedNow(segment))
	if current == "" {
		return "no data right now"
	}
	return "now: " + current
}

func (b *builder) kindPicker(startSearching bool) editor {
	kinds := statusline.Kinds()
	options := make([]pickerOption, len(kinds))
	for index, kind := range kinds {
		description := b.valueNowDescription(statusline.Segment{Kind: kind.Name, Text: "your text"})
		options[index] = pickerOption{label: kind.Title, description: description + " · " + kind.Source}
	}
	picker := &pickerEditor{heading: "Add a segment", options: options, choose: func(m *Model, index int) editor {
		segment := statusline.Segment{Kind: kinds[index].Name}
		if kinds[index].AutoColor {
			segment.Color = "auto"
		}
		b.insert(segment)
		if segment.Kind == "text" {
			return b.customTextInput(nil)
		}
		return nil
	}}
	picker.search.typing = startSearching
	return picker
}

func (b *builder) segmentInput(heading, initial string, returnTo editor, assign func(target *statusline.Segment, text string)) editor {
	input := newInputEditor(heading, "Spaces count. Leave empty and press enter to clear.", initial, func(m *Model, text string) (editor, error) {
		if segment := b.selected(); segment != nil {
			assign(segment, text)
			b.dirty = true
		}
		return returnTo, nil
	})
	input.returnTo = returnTo
	return input
}

func (b *builder) customTextInput(returnTo editor) editor {
	return b.segmentInput("Text to show", b.selected().Text, returnTo, func(target *statusline.Segment, text string) { target.Text = text })
}

func (b *builder) prefixInput(returnTo editor) editor {
	return b.segmentInput("Prefix shown before the value, such as an icon or a label", b.selected().Prefix, returnTo, func(target *statusline.Segment, text string) { target.Prefix = text })
}

func (b *builder) handleKey(m *Model, name string) tea.Cmd {
	switch name {
	case "esc":
		m.focus = focusSidebar
	case "left", "h":
		b.segment--
	case "right", "l":
		b.segment++
	case "up", "k":
		b.line--
	case "down", "j":
		b.line++
	case "a":
		m.editor = b.kindPicker(false)
	case "d", "x", "delete", "backspace":
		b.removeSelected()
	case "H", "shift+left":
		b.moveSelected(-1)
	case "L", "shift+right":
		b.moveSelected(1)
	case "K", "shift+up":
		b.moveSelectedToLine(-1)
	case "J", "shift+down":
		b.moveSelectedToLine(1)
	case "n":
		lines := append(b.config.Lines, nil)
		copy(lines[b.line+2:], lines[b.line+1:])
		lines[b.line+1] = []statusline.Segment{}
		b.config.Lines = lines
		b.line++
		b.segment = 0
		b.dirty = true
	case "s":
		b.stepStyle(1)
	case "enter":
		if b.selected() != nil {
			m.editor = &segmentEditor{builder: b}
		}
	case "c":
		b.stepColor(1)
	case "B":
		b.toggleBold()
	case "u":
		b.undo(m)
	case "p":
		if b.selected() != nil {
			m.editor = b.prefixInput(nil)
		}
	case "S":
		m.editor = b.separatorPicker()
	case "t":
		m.editor = b.themePicker()
	case "v":
		m.editor = &spacingEditor{builder: b}
	case "D":
		b.cycleSource()
	case "+", "=":
		b.changePadding(m, sideLeft, 1, true)
	case "-", "_":
		b.changePadding(m, sideLeft, -1, true)
	case "R":
		b.changeRefreshInterval(m, nextRefreshInterval(b.refreshInterval))
	case "i":
		b.install(m)
	case "A":
		m.offerStatusLineForAllConfigs()
	}
	b.clampSelection()
	return nil
}

func (b *builder) command() string {
	binary := b.options.BinaryPath
	if strings.ContainsAny(binary, " \t") {
		binary = `"` + binary + `"`
	}
	command := binary + " statusline"
	if b.fileScope != "" {
		layout := b.options.ConfigPath
		if strings.ContainsAny(layout, " \t") {
			layout = `"` + layout + `"`
		}
		command += " --config " + layout
	}
	if b.padding > 0 {
		command += " --padding " + strconv.Itoa(b.padding)
	}
	return command
}

func (b *builder) usesKind(kind string) bool {
	for _, line := range b.config.Lines {
		for _, segment := range line {
			if segment.Kind == kind {
				return true
			}
		}
	}
	return false
}

func (b *builder) install(m *Model) {
	if err := b.stageInstall(m.store, m.scope); err != nil {
		m.complain("%v", err)
		return
	}
	if strings.Contains(b.options.BinaryPath, "go-build") {
		m.complain("Staged, but this binary runs from a temporary build folder. Install it with `go install` and run the builder from there, or the command will stop working.")
		return
	}
	m.say("Status line staged for %s. Press ctrl+s to save; Claude Code uses it from its next status line update.", m.scope.Name())
}

func (b *builder) stageInstall(store *settings.Store, scope settings.Scope) error {
	if err := store.CanEdit(scope); err != nil {
		return err
	}
	setting := jsondoc.NewObject()
	setting.Set("type", "command")
	b.writeInstallOptions(setting)
	if b.usesKind("vim") {
		setting.Set("hideVimModeIndicator", true)
	}
	if err := store.Set(scope, []string{"statusLine"}, setting); err != nil {
		return err
	}
	b.dirty = true
	b.installDraft = false
	return nil
}

func (b *builder) saveLayout() error {
	var kept [][]statusline.Segment
	for _, line := range b.config.Lines {
		if len(line) > 0 {
			kept = append(kept, line)
		}
	}
	saved := b.config
	saved.Lines = kept
	if err := statusline.SaveConfig(b.options.ConfigPath, saved); err != nil {
		return err
	}
	b.dirty = false
	b.saved = cloneConfig(b.config)
	return nil
}

func (b *builder) installStatus(m *Model) string {
	value, scope, found := b.settingInEffect([]string{"statusLine", "command"})
	command, _ := value.(string)
	switch {
	case !found:
		return "not installed. Press i to stage it for " + m.scope.Name() + "."
	case b.ownsCommand(command):
		state := "installed in " + scope.Name()
		if m.store.IsModified(scope, []string{"statusLine"}) {
			state += " (staged, not saved yet)"
		}
		if command != b.command() {
			state += ". Its command is out of date: press i to update it"
		}
		return state
	}
	return "another status line command is set in " + scope.Name() + " (" + command + "). Press i to replace it in " + m.scope.Name() + "."
}

func droppedSegmentLabel(segment statusline.Segment) string {
	if segment.Kind == "text" {
		return strconv.Quote(segment.Text)
	}
	return segmentTitle(segment)
}

func (b *builder) defaultTextCode() string {
	value, _, found := b.settingInEffect([]string{"theme"})
	if !found {
		value, _, found = b.store.Effective([]string{"theme"})
	}
	if !found {
		value, _ = b.store.GlobalConfigValue("theme")
	}
	theme, _ := value.(string)
	switch {
	case theme == "dark-ansi":
		return "2;37"
	case theme == "light-ansi":
		return "90"
	case strings.HasPrefix(theme, "light"):
		return "38;5;240"
	}
	return "38;5;248"
}

func onBaseColor(text, code string) string {
	const reset = "\x1b[0m"
	base := "\x1b[" + code + "m"
	return base + strings.ReplaceAll(text, reset, reset+base) + reset
}

func (b *builder) previewLines(terminalWidth int, marksSelection bool) []string {
	contentWidth := statusline.MaxWidthFromColumns(strconv.Itoa(terminalWidth), b.padding)
	fitted := statusline.Fit(b.config, b.payload, b.environment(contentWidth))
	title := fmt.Sprintf("─ Preview · %d columns wide ", terminalWidth)
	lines := []string{styleDim.Render(title + strings.Repeat("─", max(0, terminalWidth-statusline.DisplayWidth(title))))}
	if len(fitted.Lines) == 0 {
		return append(lines, styleDim.Render("  (nothing to show: every segment is hidden with this data)"))
	}
	indent := strings.Repeat(" ", statusline.BuiltInSpacing+b.paddingBySide()[sideLeft])
	insideWidth := b.config.WidthInside(contentWidth)
	lines = append(lines, statusline.BlankRows(b.config.PaddingAbove)...)
	baseCode := b.defaultTextCode()
	fitInside := func(text string) string {
		if insideWidth > 0 {
			return truncate(text, insideWidth)
		}
		return text
	}
	if fitted.EdgeAbove != "" {
		lines = append(lines, indent+fitInside(fitted.EdgeAbove))
	}
	for index, line := range fitted.Lines {
		text := fitInside(line.Text)
		lines = append(lines, indent+onBaseColor(text, baseCode))
		if index == len(fitted.Lines)-1 && fitted.EdgeBelow != "" {
			lines = append(lines, indent+fitInside(fitted.EdgeBelow))
		}
		for _, shown := range line.Shown {
			if marksSelection && line.Index == b.line && shown.Index == b.segment {
				width := min(shown.Width, statusline.DisplayWidth(text)-shown.Start)
				lines = append(lines, indent+strings.Repeat(" ", shown.Start)+styleAccent.Render(strings.Repeat("▔", width)))
			}
		}
	}
	lines = append(lines, statusline.BlankRows(b.config.PaddingBelow)...)
	if len(fitted.Dropped) > 0 {
		labels := make([]string, len(fitted.Dropped))
		for index, segment := range fitted.Dropped {
			labels[index] = droppedSegmentLabel(segment)
		}
		lines = append(lines, styleWarn.Render("Doesn't fit: "+strings.Join(labels, ", ")))
	}
	return lines
}

func (b *builder) view(m *Model, width, height int) string {
	lines := []string{styleHeading.Render("Status line builder")}
	for _, labelLine := range strings.Split(wrap(b.sourceLabel, width), "\n") {
		labelStyle := styleWarn
		if b.sourceIsLive {
			labelStyle = styleGood
		}
		lines = append(lines, labelStyle.Render(labelLine))
	}
	lines = append(lines, "")
	const layoutHeading = "Layout   "
	layoutOptions := wrapItems([]string{"theme " + statusline.ThemeNamed(b.config.Theme).Title + " (t)", b.separatorSummary(), "spacing " + b.paddingSummary() + " (v)", "dimmed: no data now"}, width-len(layoutHeading))
	for index, optionLine := range layoutOptions {
		heading := strings.Repeat(" ", len(layoutHeading))
		if index == 0 {
			heading = styleHeading.Render(layoutHeading)
		}
		lines = append(lines, heading+styleDim.Render(optionLine))
	}
	for lineIndex, line := range b.config.Lines {
		lines = append(lines, b.layoutLines(lineIndex, line, width, m.focus == focusRows)...)
	}
	lines = append(lines, "")
	lines = append(lines, b.selectionLines(width)...)
	lines = append(lines, "", styleHeading.Render("Install"))
	refresh := "on events only"
	if b.refreshInterval > 0 {
		refresh = fmt.Sprintf("events and every %ds", b.refreshInterval)
	}
	installOptions := wrapItems([]string{"scope " + m.scope.Title() + m.editableScopeKeys(), "refresh " + refresh + " (R)"}, width-2)
	for _, optionLine := range installOptions {
		lines = append(lines, "  "+optionLine)
	}
	for _, statusLineText := range strings.Split(wrap("  "+b.installStatus(m), width), "\n") {
		lines = append(lines, styleDim.Render(statusLineText))
	}
	if configs := m.allConfigs(); len(configs) > 1 {
		lines = append(lines, styleDim.Render(truncate(fmt.Sprintf("  This layout belongs to %s alone. A uses it in all %d configs, after asking.", m.scope.Name(), len(configs)), width)))
	}
	keys := wrapItems([]string{
		"←→ segment", "↑↓ line", "a add", "/ search segments", "d delete", "shift+←→↑↓ move", "n new line", "enter edit",
		"t theme", "S separator", "v spacing", "u undo", "D data source", "i install", "? all keys",
	}, width)
	if len(lines)+len(keys)+1 <= height {
		lines = append(lines, "")
		for _, keyLine := range keys {
			lines = append(lines, styleDim.Render(keyLine))
		}
	}
	return strings.Join(lines, "\n")
}

func (b *builder) layoutLines(lineIndex int, line []statusline.Segment, width int, focused bool) []string {
	prefix := fmt.Sprintf(" %d  ", lineIndex+1)
	if len(line) == 0 {
		text := "(empty line: press a to add a segment)"
		if lineIndex == b.line && focused {
			return []string{styleAccent.Render(prefix) + styleSelected.Render(text)}
		}
		return []string{styleDim.Render(prefix + text)}
	}
	var rows []string
	current := prefix
	currentWidth := len(prefix)
	for segmentIndex, segment := range line {
		label := segment.Kind
		if segment.Style != "" {
			label += ":" + segment.Style
		}
		chip := "[" + label + "]"
		chipWidth := statusline.DisplayWidth(chip) + 1
		if currentWidth+chipWidth > width && currentWidth > len(prefix) {
			rows = append(rows, current)
			current = strings.Repeat(" ", len(prefix))
			currentWidth = len(prefix)
		}
		switch {
		case lineIndex == b.line && segmentIndex == b.segment && focused:
			current += styleChipSelected.Render(chip) + " "
		case lineIndex == b.line && segmentIndex == b.segment:
			current += styleAccent.Render(chip) + " "
		case b.renderedNow(segment) == "":
			current += styleDim.Render(chip) + " "
		default:
			current += chip + " "
		}
		currentWidth += chipWidth
	}
	return append(rows, current)
}

func (b *builder) selectionLines(width int) []string {
	segment := b.selected()
	if segment == nil {
		return []string{styleHeading.Render("Selected segment"), styleDim.Render("  none: this line is empty")}
	}
	kind, _ := statusline.KindNamed(segment.Kind)
	lines := []string{styleHeading.Render("Selected segment") + "  " + styleAccent.Render(segmentTitle(*segment))}
	options := fmt.Sprintf("style: %s · colour: %s · text: %s · prefix: %q", cmp.Or(styleTitle(*segment), "none"), cmp.Or(segment.Color, "default"), cmp.Or(textStylesInUse(*segment), "normal"), segment.Prefix)
	lines = append(lines, wrapIndented("  ", options, width)...)
	for _, sourceLine := range wrapIndented("  data: ", kind.Source, width) {
		lines = append(lines, styleDim.Render(sourceLine))
	}
	now := b.renderedNow(*segment)
	if now != "" {
		return append(lines, "  now:  "+now)
	}
	reason := kind.Absent
	if reason == "" {
		reason = "This data source has no value for it."
	}
	for _, reasonLine := range wrapIndented("  now:  ", "hidden. "+reason, width) {
		lines = append(lines, styleWarn.Render(reasonLine))
	}
	if sample := b.renderedWithExampleData(*segment); sample != "" {
		lines = append(lines, styleDim.Render("  with example data: ")+sample)
	}
	return lines
}
