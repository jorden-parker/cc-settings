package tui

import (
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/jorden-parker/cc-settings/internal/catalog"
	"github.com/jorden-parker/cc-settings/internal/settings"
	"github.com/jorden-parker/cc-settings/internal/statusline"
)

type StatusLineOptions struct {
	ConfigPath        string
	CapturePath       string
	ProjectsDirectory string
	BinaryPath        string
	Home              string
	Now               func() time.Time
	Git               func(directory string) (statusline.GitStatus, bool)
	Ponytail          func(claudeConfigDirectory, projectDirectory string) (level string, isInstalled bool)
}

type Options struct {
	Catalog    catalog.Catalog
	Store      *settings.Store
	StatusLine StatusLineOptions
	Refresh    func() (catalog.Catalog, error)

	RefreshAtStart bool
}

type sectionKind int

const (
	sectionTopic sectionKind = iota
	sectionEnvironment
	sectionUnrecognized
	sectionBuilder
)

type section struct {
	title string
	kind  sectionKind
}

type row struct {
	label   string
	path    []string
	kind    catalog.Kind
	summary string
	setting *catalog.Setting
	envVar  *catalog.EnvVar
	tool    *catalog.Tool
	isTool  bool
}

type focusArea int

const (
	focusSidebar focusArea = iota
	focusRows
)

type Model struct {
	catalog        catalog.Catalog
	store          *settings.Store
	refresh        func() (catalog.Catalog, error)
	width          int
	height         int
	sections       []section
	sectionIndex   int
	focus          focusArea
	scope          settings.Scope
	rows           []row
	rowIndex       int
	rowOffset      int
	filter         string
	typingFilter   bool
	editor         editor
	tabs           []settings.Scope
	statusLine     StatusLineOptions
	builder        *builder
	builders       map[string]*builder
	message        string
	messageIsError bool
	confirmingQuit bool
	refreshAtStart bool
}

type tickMsg time.Time

type catalogRefreshedMsg struct {
	refreshed catalog.Catalog
	err       error
	atStart   bool
}

const (
	environmentTitle  = "Environment variables"
	unrecognizedTitle = "Unrecognized keys"
	builderTitle      = "Status line builder"
)

func New(options Options) *Model {
	if options.StatusLine.Now == nil {
		options.StatusLine.Now = time.Now
	}
	model := &Model{
		catalog:        options.Catalog,
		store:          options.Store,
		refresh:        options.Refresh,
		refreshAtStart: options.RefreshAtStart,
		width:          100,
		height:         30,
		tabs:           options.Store.NamedScopes(),
		statusLine:     options.StatusLine,
		builders:       map[string]*builder{},
	}
	if len(model.tabs) == 0 {
		model.tabs = settings.AllScopes
	}
	model.scope = model.tabs[0]
	model.builder = model.builderFor(model.scope)
	model.buildSections()
	model.rebuildRows()
	return model
}

func (m *Model) Init() tea.Cmd {
	if refreshing := m.refreshAtStartCommand(); refreshing != nil {
		return tea.Batch(scheduleTick(), refreshing)
	}
	return scheduleTick()
}

func (m *Model) catalogRefreshCommand(atStart bool) tea.Cmd {
	refresh := m.refresh
	return func() tea.Msg {
		refreshed, err := refresh()
		return catalogRefreshedMsg{refreshed: refreshed, err: err, atStart: atStart}
	}
}

func (m *Model) refreshAtStartCommand() tea.Cmd {
	if !m.refreshAtStart || m.refresh == nil {
		return nil
	}
	return m.catalogRefreshCommand(true)
}

func scheduleTick() tea.Cmd {
	return tea.Tick(2*time.Second, func(moment time.Time) tea.Msg { return tickMsg(moment) })
}

func (m *Model) buildSections() {
	var openSection *section
	if m.sectionIndex < len(m.sections) {
		openSection = &m.sections[m.sectionIndex]
	}
	m.sections = nil
	for _, topic := range m.catalog.Topics {
		m.sections = append(m.sections, section{title: topic, kind: sectionTopic})
	}
	if !slices.Contains(m.catalog.Topics, toolsTitle) {
		m.sections = append(m.sections, section{title: toolsTitle, kind: sectionTopic})
	}
	m.sections = append(m.sections,
		section{title: environmentTitle, kind: sectionEnvironment},
		section{title: unrecognizedTitle, kind: sectionUnrecognized},
		section{title: builderTitle, kind: sectionBuilder},
	)
	if m.sectionIndex >= len(m.sections) {
		m.sectionIndex = 0
	}
	for index, candidate := range m.sections {
		if openSection != nil && candidate == *openSection {
			m.sectionIndex = index
		}
	}
}

func (m *Model) currentSection() section {
	return m.sections[m.sectionIndex]
}

func (m *Model) showingBuilder() bool {
	return m.filter == "" && !m.typingFilter && m.currentSection().kind == sectionBuilder
}

func settingRow(setting catalog.Setting) row {
	copied := setting
	return row{label: setting.Key, path: setting.Path(), kind: setting.Kind, summary: setting.Summary, setting: &copied}
}

func (m *Model) knownTopLevelKeys() map[string]bool {
	known := map[string]bool{"env": true, "$schema": true}
	for _, setting := range m.catalog.Settings {
		known[setting.Path()[0]] = true
	}
	return known
}

func (m *Model) environmentRows() []row {
	var rows []row
	listed := map[string]bool{}
	for _, name := range m.store.ObjectKeys(m.scope, []string{"env"}) {
		listed[name] = true
		entry := row{label: name, path: []string{"env", name}, kind: catalog.KindString}
		if variable, known := m.catalog.EnvVar(name); known {
			copied := variable
			entry.envVar = &copied
			entry.summary = variable.Summary
		}
		rows = append(rows, entry)
	}
	for _, variable := range m.catalog.EnvVars {
		if listed[variable.Name] {
			continue
		}
		copied := variable
		rows = append(rows, row{label: variable.Name, path: []string{"env", variable.Name}, kind: catalog.KindString, summary: variable.Summary, envVar: &copied})
	}
	return rows
}

func (m *Model) rowsForSection(current section) []row {
	switch current.kind {
	case sectionTopic:
		var rows []row
		for _, setting := range m.catalog.SettingsInTopic(current.title) {
			rows = append(rows, settingRow(setting))
		}
		if current.title == toolsTitle {
			rows = append(rows, m.toolRows()...)
		}
		return rows
	case sectionEnvironment:
		return m.environmentRows()
	case sectionUnrecognized:
		var rows []row
		for _, key := range m.store.UnknownTopLevelKeys(m.scope, m.knownTopLevelKeys()) {
			rows = append(rows, row{label: key, path: []string{key}, kind: catalog.KindJSON, summary: "Not in the settings catalog. Run an update, or it may be a typo or a key from a newer release."})
		}
		return rows
	}
	return nil
}

func (m *Model) searchRows() []row {
	var candidates []row
	topics := map[string]string{}
	for _, setting := range m.catalog.Settings {
		candidates = append(candidates, settingRow(setting))
		topics[setting.Key] = setting.Topic
	}
	for _, tool := range m.toolRows() {
		candidates = append(candidates, tool)
		topics[tool.label] = toolsTitle
	}
	candidates = append(candidates, m.environmentRows()...)
	candidates = append(candidates, m.rowsForSection(section{kind: sectionUnrecognized})...)
	const (
		exactName = iota
		namePrefix
		nameContains
		elsewhere
		rankCount
	)
	needle := strings.ToLower(m.filter)
	ranked := make([][]row, rankCount)
	for _, candidate := range candidates {
		description := ""
		switch {
		case candidate.setting != nil:
			description = candidate.setting.Description
		case candidate.envVar != nil:
			description = candidate.envVar.Description
		case candidate.tool != nil:
			description = candidate.tool.Description
		}
		name := strings.ToLower(candidate.label)
		rank := -1
		switch {
		case name == needle:
			rank = exactName
		case strings.HasPrefix(name, needle):
			rank = namePrefix
		case strings.Contains(name, needle):
			rank = nameContains
		case containsFold(needle, candidate.summary, description, topics[candidate.label]):
			rank = elsewhere
		}
		if rank >= 0 {
			ranked[rank] = append(ranked[rank], candidate)
		}
	}
	var rows []row
	for _, group := range ranked {
		rows = append(rows, group...)
	}
	return rows
}

func (m *Model) rebuildRows() {
	selected := ""
	if current, ok := m.currentRow(); ok {
		selected = current.label
	}
	if m.filter != "" {
		m.rows = m.searchRows()
	} else {
		m.rows = m.rowsForSection(m.currentSection())
	}
	for index, candidate := range m.rows {
		if candidate.label == selected {
			m.rowIndex = index
			break
		}
	}
	m.clampRowIndex()
}

func (m *Model) clampRowIndex() {
	m.rowIndex = max(0, min(m.rowIndex, len(m.rows)-1))
}

func (m *Model) currentRow() (row, bool) {
	if m.rowIndex < 0 || m.rowIndex >= len(m.rows) {
		return row{}, false
	}
	return m.rows[m.rowIndex], true
}

func (m *Model) say(format string, arguments ...any) {
	m.message = fmt.Sprintf(format, arguments...)
	m.messageIsError = false
}

func (m *Model) complain(format string, arguments ...any) {
	m.message = fmt.Sprintf(format, arguments...)
	m.messageIsError = true
}

func (m *Model) unsavedCount() int {
	return m.store.PendingCount() + len(m.buildersWhere(func(b *builder) bool { return b.dirty || b.installDraft }))
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch typed := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = typed.Width, typed.Height
		return m, nil
	case tickMsg:
		if m.showingBuilder() {
			m.builder.loadPayload()
		}
		return m, scheduleTick()
	case catalogRefreshedMsg:
		m.applyRefreshedCatalog(typed)
		return m, nil
	case externalEditFinishedMsg:
		if jsonEditing, isJSONEditor := m.editor.(*jsonEditor); isJSONEditor {
			jsonEditing.loadExternalEdit(typed)
		}
		return m, nil
	case tea.PasteMsg:
		if m.editor != nil {
			return m, m.updateEditor(msg)
		}
		if m.typingFilter {
			m.filter += typed.Content
			m.rebuildRows()
		}
		return m, nil
	case tea.KeyPressMsg:
		command := m.handleKey(typed)
		if m.editor == nil {
			m.builder.recordHistory()
		}
		return m, command
	}
	return m, nil
}

func (m *Model) applyRefreshedCatalog(result catalogRefreshedMsg) {
	if result.err != nil && result.atStart {
		m.say("Could not read the official docs for new settings and tools (%v). Press U to try again.", result.err)
		return
	}
	if result.err != nil {
		m.complain("Catalog refresh failed: %v", result.err)
		return
	}
	drift := catalog.Compare(m.catalog, result.refreshed)
	m.catalog = result.refreshed
	m.buildSections()
	m.rebuildRows()
	switch {
	case !drift.IsEmpty():
		m.say("Catalog refreshed from the official docs: %s", strings.Join(drift.Lines(), "; "))
	case !result.atStart:
		m.say("Catalog refreshed: %d settings, %d environment variables and %d tools, with full descriptions", len(result.refreshed.Settings), len(result.refreshed.EnvVars), len(result.refreshed.Tools))
	}
}

func (m *Model) updateEditor(msg tea.Msg) tea.Cmd {
	next, command := m.editor.update(m, msg)
	m.editor = next
	m.rebuildRows()
	return command
}

func (m *Model) handleKey(key tea.KeyPressMsg) tea.Cmd {
	name := key.String()
	if m.confirmingQuit {
		m.confirmingQuit = false
		switch name {
		case "y":
			return tea.Quit
		case "s":
			if m.save() {
				return tea.Quit
			}
			return nil
		}
		m.say("Still here. Unsaved changes are kept.")
		return nil
	}
	if m.editor != nil {
		return m.updateEditor(key)
	}
	if m.typingFilter {
		m.handleFilterKey(key)
		return nil
	}
	m.message = ""
	switch name {
	case "ctrl+c", "q":
		if m.unsavedCount() > 0 {
			m.confirmingQuit = true
			m.complain("%s. Press y to discard and quit, s to save and quit, any other key to stay.", unsavedLabel(m.unsavedCount()))
			return nil
		}
		return tea.Quit
	case "ctrl+s":
		m.save()
		return nil
	case "1", "2", "3", "4", "5", "6", "7", "8", "9":
		if index := int(name[0] - '1'); index < len(m.tabs) && len(m.tabs) > 1 {
			m.switchScope(m.tabs[index])
		}
		return nil
	case "/":
		if m.focus == focusRows && m.showingBuilder() {
			m.editor = m.builder.kindPicker(true)
			return nil
		}
		m.typingFilter = true
		m.filter = ""
		m.rowIndex = 0
		m.focus = focusRows
		m.rebuildRows()
		return nil
	case "?":
		m.editor = &helpEditor{catalogNote: m.catalogNote(), tabKeys: m.tabKeys(), forBuilder: m.showingBuilder()}
		return nil
	case "b":
		m.jumpToBuilder()
		return nil
	case "U":
		return m.startCatalogRefresh()
	case "r":
		m.reload()
		return nil
	case "tab":
		if m.focus == focusSidebar {
			m.focus = focusRows
		} else {
			m.focus = focusSidebar
		}
		return nil
	}
	if m.focus == focusSidebar {
		m.handleSidebarKey(name)
		return nil
	}
	if m.showingBuilder() {
		return m.builder.handleKey(m, name)
	}
	return m.handleRowKey(name)
}

func (m *Model) catalogNote() string {
	detail := "with full descriptions"
	if m.catalog.IsSlim {
		detail = "the built-in short form"
	}
	return fmt.Sprintf("Settings catalog: %d settings, %d environment variables and %d tools, read from the official docs on %s (%s). It is read again at start when it is more than a day old; press U to refresh now.",
		len(m.catalog.Settings), len(m.catalog.EnvVars), len(m.catalog.Tools), m.catalog.GeneratedTime().Local().Format("2 Jan 2006"), detail)
}

func unsavedLabel(count int) string {
	if count == 1 {
		return "1 unsaved change"
	}
	return fmt.Sprintf("%d unsaved changes", count)
}

func (m *Model) handleFilterKey(key tea.KeyPressMsg) {
	switch key.String() {
	case "enter":
		m.typingFilter = false
	case "esc":
		m.typingFilter = false
		m.filter = ""
	case "backspace":
		m.filter = withoutLastRune(m.filter)
	default:
		if key.Text != "" {
			m.filter += key.Text
		}
	}
	m.rowIndex = 0
	m.rebuildRows()
}

func (m *Model) showsClaudeCodesOwnTabs() bool {
	return len(m.store.NamedScopes()) == 0
}

func (m *Model) tabKeys() [][2]string {
	if m.showsClaudeCodesOwnTabs() {
		return [][2]string{{"1 2 3 4", "edit User, Project, Local settings; view Managed"}}
	}
	var keys [][2]string
	for index, scope := range m.tabs {
		keys = append(keys, [2]string{strconv.Itoa(index + 1), "edit " + scope.Name() + ", opened with --file"})
	}
	return keys
}

func (m *Model) allConfigs() []settings.Scope {
	configs := []settings.Scope{settings.ScopeUser}
	for _, scope := range m.tabs {
		if scope.IsFile() {
			configs = append(configs, scope)
		}
	}
	return configs
}

const onlyOneConfigOpen = "Only Claude Code's own config is open. Start with --file <path> to open another config; then A applies to all of them."

func (m *Model) configPaths(configs []settings.Scope) []string {
	paths := make([]string, len(configs))
	for index, config := range configs {
		paths[index] = m.store.File(config).Path
	}
	return paths
}

func (m *Model) offerSettingForAllConfigs() {
	current, ok := m.currentRow()
	if !ok {
		return
	}
	configs := m.allConfigs()
	if len(configs) < 2 {
		m.say("%s", onlyOneConfigOpen)
		return
	}
	value, isSet := m.store.Value(m.scope, current.path)
	if !isSet {
		m.complain("%s is not set in %s, so there is no value to apply to the other configs.", current.label, m.scope.Name())
		return
	}
	for _, config := range configs {
		if reason := m.whyNotEditableIn(config, current); reason != "" {
			m.complain("%s cannot go into %s: %s", current.label, config.Name(), reason)
			return
		}
	}
	path, label := current.path, current.label
	m.editor = &confirmEditor{
		heading: fmt.Sprintf("Set %s in all %d configs?", label, len(configs)),
		detail:  "The value in " + m.scope.Name() + " is copied into each of these files. Nothing is written until you save with ctrl+s.",
		files:   m.configPaths(configs),
		apply: func(m *Model) {
			for _, config := range configs {
				if err := m.store.Set(config, path, value); err != nil {
					m.complain("%v", err)
					return
				}
			}
			m.say("Set %s in %d configs (not saved yet). Press ctrl+s to save.", label, len(configs))
		},
	}
}

func (m *Model) offerStatusLineForAllConfigs() {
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
	}
	source := m.builder
	m.editor = &confirmEditor{
		heading: fmt.Sprintf("Use this status line in all %d configs?", len(configs)),
		detail:  "Each of these files gets the status line installed with its own copy of this layout. Nothing is written until you save with ctrl+s.",
		files:   m.configPaths(configs),
		apply: func(m *Model) {
			for _, config := range configs {
				target := m.builderFor(config)
				target.adopt(source)
				if err := target.stageInstall(m.store, config); err != nil {
					m.complain("%v", err)
					return
				}
			}
			m.say("Status line staged for %d configs. Press ctrl+s to save.", len(configs))
		},
	}
}

func (m *Model) builderFor(scope settings.Scope) *builder {
	options, fileScope := m.statusLine, settings.Scope("")
	if scope.IsFile() {
		fileScope = scope
		options.ConfigPath = statusline.NamedConfigPath(m.statusLine.ConfigPath, m.store.File(scope).Path)
		options.CapturePath = statusline.CapturePathFor(m.statusLine.ConfigPath, m.statusLine.CapturePath, options.ConfigPath)
	}
	if existing, found := m.builders[options.ConfigPath]; found {
		return existing
	}
	built := newBuilder(options, m.store, fileScope)
	m.builders[options.ConfigPath] = built
	return built
}

func (m *Model) buildersWhere(matches func(*builder) bool) []*builder {
	var matching []*builder
	for _, built := range m.builders {
		if matches(built) {
			matching = append(matching, built)
		}
	}
	slices.SortFunc(matching, func(left, right *builder) int {
		return strings.Compare(left.options.ConfigPath, right.options.ConfigPath)
	})
	return matching
}

func (m *Model) valueInEffect(path []string) (any, settings.Scope, bool) {
	if m.scope.IsFile() {
		value, found := m.store.Value(m.scope, path)
		return value, m.scope, found
	}
	return m.store.Effective(path)
}

func (m *Model) switchScope(scope settings.Scope) {
	m.scope = scope
	m.builder = m.builderFor(scope)
	m.builder.loadPayload()
	m.rebuildRows()
	file := m.store.File(scope)
	switch {
	case file.Unavailable != "":
		m.complain("%s settings are unavailable: %s", scope.Title(), file.Unavailable)
	case file.Err != nil:
		m.complain("%v", file.Err)
	case scope == settings.ScopeManaged && !file.Exists:
		m.say("No managed settings file at %s. Policies delivered by a server or MDM are not visible here.", file.Path)
	case scope == settings.ScopeManaged:
		m.say("Managed settings are read-only: %s", file.Path)
	case !file.Exists:
		m.say("%s does not exist yet; it is created when you save a change.", file.Path)
	default:
		m.say("Editing %s", file.Path)
	}
}

func (m *Model) jumpToBuilder() {
	for index, candidate := range m.sections {
		if candidate.kind == sectionBuilder {
			m.sectionIndex = index
		}
	}
	m.filter = ""
	m.focus = focusRows
	m.rebuildRows()
	m.builder.loadPayload()
}

func (m *Model) startCatalogRefresh() tea.Cmd {
	if m.refresh == nil {
		m.complain("Catalog refresh is not available in this build.")
		return nil
	}
	m.say("Refreshing the settings catalog from the official docs…")
	return m.catalogRefreshCommand(false)
}

func (m *Model) reload() {
	if m.store.PendingCount() > 0 {
		m.complain("Reload would drop %s. Save with ctrl+s or revert rows with u first.", unsavedLabel(m.store.PendingCount()))
		return
	}
	m.store.Reload()
	m.rebuildRows()
	m.say("Reloaded settings files from disk.")
}

func (m *Model) save() bool {
	written, err := m.store.Save()
	if err != nil {
		m.complain("Save failed: %v", err)
		return false
	}
	for _, unsaved := range m.buildersWhere(func(b *builder) bool { return b.dirty }) {
		if err := unsaved.saveLayout(); err != nil {
			m.complain("Saving the status line layout failed: %v", err)
			return false
		}
		written = append(written, unsaved.options.ConfigPath)
	}
	m.rebuildRows()
	if drafts := m.buildersWhere(func(b *builder) bool { return b.installDraft }); len(drafts) > 0 {
		if len(written) == 0 {
			m.complain("%s", installDraftNotice)
		} else {
			m.complain("Saved %s. %s", strings.Join(written, ", "), installDraftNotice)
		}
		return false
	}
	if len(written) == 0 {
		m.say("Nothing to save.")
		return true
	}
	m.say("Saved %s", strings.Join(written, ", "))
	return true
}

func (m *Model) handleSidebarKey(name string) {
	switch name {
	case "up", "k":
		m.selectSection(m.sectionIndex - 1)
	case "down", "j":
		m.selectSection(m.sectionIndex + 1)
	case "home", "g":
		m.selectSection(0)
	case "end", "G":
		m.selectSection(len(m.sections) - 1)
	case "enter", "right", "l":
		m.focus = focusRows
		if m.showingBuilder() {
			m.builder.loadPayload()
		}
	}
}

func (m *Model) selectSection(index int) {
	m.sectionIndex = max(0, min(index, len(m.sections)-1))
	m.filter = ""
	m.rowIndex = 0
	m.rowOffset = 0
	m.rebuildRows()
	if m.showingBuilder() {
		m.builder.loadPayload()
	}
}

func (m *Model) handleRowKey(name string) tea.Cmd {
	if current, ok := m.currentRow(); ok && current.isTool && m.handleToolKey(name, current) {
		m.clampRowIndex()
		return nil
	}
	switch name {
	case "esc":
		if m.filter != "" {
			m.filter = ""
			m.rowIndex = 0
			m.rebuildRows()
			return nil
		}
		m.focus = focusSidebar
	case "left", "h":
		m.focus = focusSidebar
	case "up", "k":
		m.rowIndex--
	case "down", "j":
		m.rowIndex++
	case "pgup":
		m.rowIndex -= 10
	case "pgdown":
		m.rowIndex += 10
	case "home", "g":
		m.rowIndex = 0
	case "end", "G":
		m.rowIndex = len(m.rows) - 1
	case "enter", "space":
		m.editCurrentRow(false)
	case "e":
		m.editCurrentRow(true)
	case "x", "delete", "backspace":
		m.unsetCurrentRow()
	case "u":
		if current, ok := m.currentRow(); ok {
			m.store.Revert(m.scope, current.path)
			m.rebuildRows()
			m.say("Reverted %s to what is saved.", current.label)
		}
	case "a":
		switch {
		case m.filter != "":
		case m.currentSection().kind == sectionEnvironment:
			m.addEnvironmentVariable()
		case m.currentSection() == section{title: toolsTitle, kind: sectionTopic}:
			m.addToolRule()
		}
	case "A":
		m.offerSettingForAllConfigs()
	}
	m.clampRowIndex()
	return nil
}

func (m *Model) whyNotEditable(current row) string {
	return m.whyNotEditableIn(m.scope, current)
}

func (m *Model) whyNotEditableIn(target settings.Scope, current row) string {
	if target == settings.ScopeManaged {
		return "Managed settings are read-only here; your organization deploys them."
	}
	if current.setting != nil && !target.IsFile() {
		setting := current.setting
		if setting.IsGlobalConfig() {
			return current.label + " lives in ~/.claude.json, which Claude Code writes itself; change it with /config inside Claude Code."
		}
		allowed := setting.EditableScopes()
		if len(allowed) == 0 {
			return current.label + " is a managed-only key; Claude Code ignores it in your own settings files."
		}
		permitted := false
		for _, scope := range allowed {
			if scope == string(target) {
				permitted = true
			}
		}
		if !permitted {
			return fmt.Sprintf("%s is only read from %s settings (scope: %s). Switch scope with 1-3.", current.label, strings.Join(allowed, " or "), setting.Scope)
		}
	}
	if err := m.store.CanEdit(target); err != nil {
		return err.Error()
	}
	return ""
}

func (m *Model) setValue(path []string, value any) bool {
	if err := m.store.Set(m.scope, path, value); err != nil {
		m.complain("%v", err)
		return false
	}
	m.rebuildRows()
	return true
}

func (m *Model) unsetCurrentRow() {
	current, ok := m.currentRow()
	if !ok {
		return
	}
	if reason := m.whyNotEditable(current); reason != "" {
		m.complain("%s", reason)
		return
	}
	if _, isSet := m.store.Value(m.scope, current.path); !isSet {
		m.say("%s is not set in %s.", current.label, m.scope.Name())
		return
	}
	if err := m.store.Unset(m.scope, current.path); err != nil {
		m.complain("%v", err)
		return
	}
	m.rebuildRows()
	m.say("Unset %s in %s. Press u to bring it back.", current.label, m.scope.Name())
}

func resolveBinaryPath() string {
	executable, err := os.Executable()
	if err != nil {
		return "cc-settings"
	}
	return executable
}

func DefaultStatusLineOptions(home, configDirectory string) StatusLineOptions {
	return StatusLineOptions{
		ConfigPath:        statusline.DefaultConfigPath(),
		CapturePath:       statusline.DefaultCapturePath(),
		ProjectsDirectory: configDirectory + string(os.PathSeparator) + "projects",
		BinaryPath:        resolveBinaryPath(),
		Home:              home,
		Now:               time.Now,
		Git:               statusline.QueryGit,
		Ponytail:          statusline.PonytailIn(configDirectory),
	}
}
