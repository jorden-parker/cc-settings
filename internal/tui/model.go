package tui

import (
	"fmt"
	"os"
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
}

type Options struct {
	Catalog      catalog.Catalog
	Store        *settings.Store
	StatusLine   StatusLineOptions
	Refresh      func() (catalog.Catalog, error)
	InitialScope settings.Scope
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
	builder        *builder
	message        string
	messageIsError bool
	confirmingQuit bool
}

type tickMsg time.Time

type catalogRefreshedMsg struct {
	refreshed catalog.Catalog
	err       error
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
		catalog: options.Catalog,
		store:   options.Store,
		refresh: options.Refresh,
		scope:   settings.ScopeUser,
		width:   100,
		height:  30,
	}
	if options.Store.File(options.InitialScope) != nil {
		model.scope = options.InitialScope
	}
	model.builder = newBuilder(options.StatusLine, options.Store)
	model.buildSections()
	model.rebuildRows()
	return model
}

func (m *Model) Init() tea.Cmd {
	return scheduleTick()
}

func scheduleTick() tea.Cmd {
	return tea.Tick(2*time.Second, func(moment time.Time) tea.Msg { return tickMsg(moment) })
}

func (m *Model) buildSections() {
	m.sections = nil
	for _, topic := range m.catalog.Topics {
		m.sections = append(m.sections, section{title: topic, kind: sectionTopic})
	}
	m.sections = append(m.sections,
		section{title: environmentTitle, kind: sectionEnvironment},
		section{title: unrecognizedTitle, kind: sectionUnrecognized},
		section{title: builderTitle, kind: sectionBuilder},
	)
	if m.sectionIndex >= len(m.sections) {
		m.sectionIndex = 0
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
	count := m.store.PendingCount()
	if m.builder.dirty {
		count++
	}
	return count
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
		return m, m.handleKey(typed)
	}
	return m, nil
}

func (m *Model) applyRefreshedCatalog(result catalogRefreshedMsg) {
	if result.err != nil {
		m.complain("Catalog refresh failed: %v", result.err)
		return
	}
	added, _ := catalog.Diff(m.catalog, result.refreshed)
	m.catalog = result.refreshed
	m.buildSections()
	m.rebuildRows()
	if len(added) > 0 {
		m.say("Catalog refreshed: %d settings, new: %s", len(result.refreshed.Settings), strings.Join(added, ", "))
		return
	}
	m.say("Catalog refreshed: %d settings, %d environment variables, with full descriptions", len(result.refreshed.Settings), len(result.refreshed.EnvVars))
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
		if scopes, index := m.store.Scopes(), int(name[0]-'1'); index < len(scopes) {
			m.switchScope(scopes[index])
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
		m.editor = &helpEditor{catalogNote: m.catalogNote(), namedFiles: m.namedFileKeys()}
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
	return fmt.Sprintf("Settings catalog: %d settings and %d environment variables, read from the official docs on %s (%s). Press U to refresh.",
		len(m.catalog.Settings), len(m.catalog.EnvVars), m.catalog.GeneratedTime().Local().Format("2 Jan 2006"), detail)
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

func (m *Model) namedFileKeys() [][2]string {
	var keys [][2]string
	for index, scope := range m.store.Scopes() {
		if scope.IsFile() {
			keys = append(keys, [2]string{strconv.Itoa(index + 1), scope.Title()})
		}
	}
	return keys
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
	refresh := m.refresh
	return func() tea.Msg {
		refreshed, err := refresh()
		return catalogRefreshedMsg{refreshed: refreshed, err: err}
	}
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
	if m.builder.dirty {
		if err := m.builder.saveLayout(); err != nil {
			m.complain("Saving the status line layout failed: %v", err)
			return false
		}
		written = append(written, m.builder.options.ConfigPath)
	}
	m.rebuildRows()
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
		if m.currentSection().kind == sectionEnvironment && m.filter == "" {
			m.addEnvironmentVariable()
		}
	}
	m.clampRowIndex()
	return nil
}

func (m *Model) whyNotEditable(current row) string {
	if m.scope == settings.ScopeManaged {
		return "Managed settings are read-only here; your organization deploys them."
	}
	if current.setting != nil && !m.scope.IsFile() {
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
			if scope == string(m.scope) {
				permitted = true
			}
		}
		if !permitted {
			return fmt.Sprintf("%s is only read from %s settings (scope: %s). Switch scope with 1-3.", current.label, strings.Join(allowed, " or "), setting.Scope)
		}
	}
	if err := m.store.CanEdit(m.scope); err != nil {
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
	}
}
