package tui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/jorden-parker/cc-settings/internal/catalog"
	"github.com/jorden-parker/cc-settings/internal/jsondoc"
	"github.com/jorden-parker/cc-settings/internal/settings"
	"github.com/jorden-parker/cc-settings/internal/statusline"
)

func testCatalog() catalog.Catalog {
	return catalog.Catalog{
		GeneratedAt: "2026-12-09T10:00:00Z",
		Topics:      []string{"Model and responses", "Permission settings", "Enterprise and managed settings", "Global config settings"},
		Settings: []catalog.Setting{
			{Key: "model", Topic: "Model and responses", Scope: "Any file", Kind: catalog.KindString, Summary: "Choose the model",
				Description: "Choose the model. Accepts an alias such as sonnet or haiku."},
			{Key: "alwaysThinkingEnabled", Topic: "Model and responses", Scope: "Any file", Kind: catalog.KindBoolean, Summary: "Turn thinking off"},
			{Key: "effortLevel", Topic: "Model and responses", Scope: "Any file", Kind: catalog.KindEnum, Summary: "Set the effort level",
				Options: []catalog.Option{{Value: "low"}, {Value: "medium"}, {Value: "high"}}},
			{Key: "cleanupPeriodDays", Topic: "Model and responses", Scope: "Any file", Kind: catalog.KindNumber, Summary: "Days to keep transcripts"},
			{Key: "askUserQuestionTimeout", Topic: "Model and responses", Scope: "User or managed", Kind: catalog.KindEnum, Summary: "Auto-continue questions",
				Options: []catalog.Option{{Value: "60s"}, {Value: "never"}}},
			{Key: "permissions.allow", Topic: "Permission settings", Scope: "Any file", Kind: catalog.KindStringList, Summary: "Allow rules"},
			{Key: "disableAllHooks", Topic: "Permission settings", Scope: "Any file", Kind: catalog.KindBoolean, Summary: "Turn every hook off"},
			{Key: "hooks", Topic: "Permission settings", Scope: "Any file", Kind: catalog.KindJSON, Summary: "Run commands on events"},
			{Key: "hooksTimeout", Topic: "Permission settings", Scope: "Any file", Kind: catalog.KindNumber, Summary: "Seconds a hook may run"},
			{Key: "statusLine", Topic: "Permission settings", Scope: "Any file", Kind: catalog.KindJSON, Summary: "Show a custom status line"},
			{Key: "claudeMd", Topic: "Enterprise and managed settings", Scope: "Managed", Kind: catalog.KindString, Summary: "Inject instructions"},
			{Key: "autoConnectIde", Topic: "Global config settings", Scope: "Global config", Kind: catalog.KindBoolean, Summary: "Connect to the IDE"},
		},
		EnvVars: []catalog.EnvVar{
			{Name: "API_TIMEOUT_MS", Summary: "Set the API timeout."},
			{Name: "DISABLE_TELEMETRY", Summary: "Turn telemetry off."},
		},
	}
}

type fixture struct {
	model       *Model
	home        string
	project     string
	userPath    string
	projectPath string
	configPath  string
	capturePath string
	namedFiles  []string
	startScope  settings.Scope
}

func newFixture(t *testing.T, userContent string) fixture {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	built := fixture{
		home:        filepath.Join(root, "home"),
		project:     filepath.Join(root, "work", "app"),
		configPath:  filepath.Join(root, "config", "statusline.json"),
		capturePath: filepath.Join(root, "cache", "last-payload.json"),
	}
	built.userPath = filepath.Join(built.home, ".claude", "settings.json")
	built.projectPath = filepath.Join(built.project, ".claude", "settings.json")
	os.MkdirAll(built.project, 0o755)
	os.MkdirAll(filepath.Dir(built.userPath), 0o755)
	if userContent != "" {
		os.WriteFile(built.userPath, []byte(userContent), 0o644)
	}
	return built
}

func (f fixture) start(t *testing.T) fixture {
	t.Helper()
	locations := settings.Locate(settings.Environment{Home: f.home, ProjectDirectory: f.project, OperatingSystem: "linux"})
	locations.Files = f.namedFiles
	store := settings.Open(locations)
	f.model = New(Options{
		Catalog:      testCatalog(),
		Store:        store,
		InitialScope: f.startScope,
		StatusLine: StatusLineOptions{
			ConfigPath:        f.configPath,
			CapturePath:       f.capturePath,
			ProjectsDirectory: filepath.Join(f.home, ".claude", "projects"),
			BinaryPath:        "/opt/tools/cc-settings",
			Home:              f.home,
			Now:               func() time.Time { return time.Unix(1800000000, 0) },
			Git: func(string) (statusline.GitStatus, bool) {
				return statusline.GitStatus{Branch: "main"}, true
			},
		},
	})
	f.model.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	return f
}

func startFixture(t *testing.T, userContent string) fixture {
	t.Helper()
	return newFixture(t, userContent).start(t)
}

func keyNamed(name string) tea.KeyPressMsg {
	special := map[string]tea.KeyPressMsg{
		"enter":       {Code: tea.KeyEnter},
		"esc":         {Code: tea.KeyEscape},
		"tab":         {Code: tea.KeyTab},
		"up":          {Code: tea.KeyUp},
		"down":        {Code: tea.KeyDown},
		"left":        {Code: tea.KeyLeft},
		"right":       {Code: tea.KeyRight},
		"backspace":   {Code: tea.KeyBackspace},
		"space":       {Code: tea.KeySpace, Text: " "},
		"ctrl+s":      {Code: 's', Mod: tea.ModCtrl},
		"ctrl+f":      {Code: 'f', Mod: tea.ModCtrl},
		"shift+right": {Code: tea.KeyRight, Mod: tea.ModShift},
	}
	if known, found := special[name]; found {
		return known
	}
	runes := []rune(name)
	return tea.KeyPressMsg{Code: runes[0], Text: name}
}

func press(m *Model, names ...string) tea.Cmd {
	var last tea.Cmd
	for _, name := range names {
		_, last = m.Update(keyNamed(name))
	}
	return last
}

func typeText(m *Model, text string) {
	for _, character := range text {
		m.Update(keyNamed(string(character)))
	}
}

func screen(m *Model) string {
	return statusline.StripControlSequences(m.View().Content)
}

func selectSection(t *testing.T, m *Model, title string) {
	t.Helper()
	press(m, "esc", "esc")
	for attempt := 0; attempt < len(m.sections)*2; attempt++ {
		if m.sections[m.sectionIndex].title == title {
			press(m, "enter")
			return
		}
		if m.sectionIndex == len(m.sections)-1 {
			for range m.sections {
				press(m, "up")
			}
			continue
		}
		press(m, "down")
	}
	t.Fatalf("section %q not found", title)
}

func selectRow(t *testing.T, m *Model, label string) {
	t.Helper()
	for range m.rows {
		press(m, "up")
	}
	for range m.rows {
		if current, ok := m.currentRow(); ok && current.label == label {
			return
		}
		press(m, "down")
	}
	t.Fatalf("row %q not found in %q", label, m.sections[m.sectionIndex].title)
}

func choosePickerOption(t *testing.T, m *Model, label string) {
	t.Helper()
	picker, isPicker := m.editor.(*pickerEditor)
	if !isPicker {
		t.Fatalf("expected an open picker, editor is %T", m.editor)
	}
	for range picker.options {
		press(m, "up")
	}
	for range picker.options {
		if strings.Contains(picker.options[picker.cursor].label, label) {
			press(m, "enter")
			return
		}
		press(m, "down")
	}
	t.Fatalf("picker has no option %q", label)
}

func userValue(m *Model, key string) (any, bool) {
	return m.store.Value(settings.ScopeUser, strings.Split(key, "."))
}

func TestInitialScreenShowsTopicsAndTheFirstTopicsSettings(t *testing.T) {
	f := startFixture(t, `{"model": "opus"}`)
	view := screen(f.model)
	for _, expected := range []string{"Model and responses", "Permission settings", "Environment variables", "Status line builder", "alwaysThinkingEnabled", "opus", "User", "Project", "Local", "Managed"} {
		if !strings.Contains(view, expected) {
			t.Errorf("screen lacks %q", expected)
		}
	}
	if !f.model.View().AltScreen {
		t.Error("the editor should use the alternate screen")
	}
}

func TestBooleanPickerSetsAPendingChangeAndSaveWritesTheFile(t *testing.T) {
	f := startFixture(t, `{"model": "opus"}`+"\n")
	selectSection(t, f.model, "Model and responses")
	selectRow(t, f.model, "alwaysThinkingEnabled")
	press(f.model, "enter")
	choosePickerOption(t, f.model, "false")
	if value, found := userValue(f.model, "alwaysThinkingEnabled"); !found || value != false {
		t.Fatalf("got %v %v", value, found)
	}
	if !strings.Contains(screen(f.model), "1 unsaved") {
		t.Fatalf("pending change is not announced:\n%s", screen(f.model))
	}
	press(f.model, "ctrl+s")
	saved, _ := os.ReadFile(f.userPath)
	if string(saved) != "{\n  \"model\": \"opus\",\n  \"alwaysThinkingEnabled\": false\n}\n" {
		t.Fatalf("file content:\n%s", saved)
	}
	if f.model.store.PendingCount() != 0 {
		t.Fatal("pending changes remain after saving")
	}
}

func TestEnumPickerOffersListedValuesAndAFreeFormValue(t *testing.T) {
	f := startFixture(t, "")
	selectSection(t, f.model, "Model and responses")
	selectRow(t, f.model, "effortLevel")
	press(f.model, "enter")
	choosePickerOption(t, f.model, "medium")
	if value, _ := userValue(f.model, "effortLevel"); value != "medium" {
		t.Fatalf("got %v", value)
	}
	press(f.model, "enter")
	choosePickerOption(t, f.model, "Other value")
	typeText(f.model, "max")
	press(f.model, "enter")
	if value, _ := userValue(f.model, "effortLevel"); value != "max" {
		t.Fatalf("got %v", value)
	}
	press(f.model, "enter")
	choosePickerOption(t, f.model, "Unset")
	if _, found := userValue(f.model, "effortLevel"); found {
		t.Fatal("unset did not remove the value")
	}
}

func TestStringInputStartsFromTheCurrentValue(t *testing.T) {
	f := startFixture(t, `{"model": "opus"}`)
	selectSection(t, f.model, "Model and responses")
	selectRow(t, f.model, "model")
	press(f.model, "enter")
	typeText(f.model, "plan")
	press(f.model, "enter")
	if value, _ := userValue(f.model, "model"); value != "opusplan" {
		t.Fatalf("got %v", value)
	}
}

func TestNumberInputRejectsTextAndStoresNumbers(t *testing.T) {
	f := startFixture(t, "")
	selectSection(t, f.model, "Model and responses")
	selectRow(t, f.model, "cleanupPeriodDays")
	press(f.model, "enter")
	typeText(f.model, "abc")
	press(f.model, "enter")
	if f.model.editor == nil {
		t.Fatal("an invalid number must keep the input open")
	}
	if _, found := userValue(f.model, "cleanupPeriodDays"); found {
		t.Fatal("an invalid number was stored")
	}
	press(f.model, "backspace", "backspace", "backspace")
	typeText(f.model, "30")
	press(f.model, "enter")
	if value, _ := userValue(f.model, "cleanupPeriodDays"); value != json.Number("30") {
		t.Fatalf("got %#v", value)
	}
}

func TestStringListEditorAddsEditsAndDeletesItems(t *testing.T) {
	f := startFixture(t, "")
	selectSection(t, f.model, "Permission settings")
	selectRow(t, f.model, "permissions.allow")
	press(f.model, "enter", "a")
	typeText(f.model, "Bash(npm test)")
	press(f.model, "enter", "a")
	typeText(f.model, "Read")
	press(f.model, "enter")
	value, _ := userValue(f.model, "permissions.allow")
	if got := jsondoc.Compact(value); got != `["Bash(npm test)","Read"]` {
		t.Fatalf("got %s", got)
	}
	press(f.model, "up", "d")
	value, _ = userValue(f.model, "permissions.allow")
	if got := jsondoc.Compact(value); got != `["Read"]` {
		t.Fatalf("after delete got %s", got)
	}
	press(f.model, "esc")
	if f.model.editor != nil {
		t.Fatal("esc should close the list editor")
	}
}

func TestJSONEditorAppliesValidJSONAndKeepsInvalidInputOpen(t *testing.T) {
	f := startFixture(t, "")
	selectSection(t, f.model, "Permission settings")
	selectRow(t, f.model, "hooks")
	press(f.model, "enter")
	editor, isJSONEditor := f.model.editor.(*jsonEditor)
	if !isJSONEditor {
		t.Fatalf("expected the JSON editor, got %T", f.model.editor)
	}
	editor.area.SetValue(`{"Stop": [`)
	press(f.model, "ctrl+s")
	if f.model.editor == nil {
		t.Fatal("invalid JSON must keep the editor open")
	}
	editor.area.SetValue(`{"Stop": []}`)
	press(f.model, "ctrl+s")
	if f.model.editor != nil {
		t.Fatal("valid JSON should close the editor")
	}
	value, _ := userValue(f.model, "hooks")
	if got := jsondoc.Compact(value); got != `{"Stop":[]}` {
		t.Fatalf("got %s", got)
	}
}

func TestRawJSONEditIsAvailableForAnyKind(t *testing.T) {
	f := startFixture(t, `{"model": "opus"}`)
	selectSection(t, f.model, "Model and responses")
	selectRow(t, f.model, "model")
	press(f.model, "e")
	editor, isJSONEditor := f.model.editor.(*jsonEditor)
	if !isJSONEditor {
		t.Fatalf("expected the JSON editor, got %T", f.model.editor)
	}
	if strings.TrimSpace(editor.area.Value()) != `"opus"` {
		t.Fatalf("editor starts with %q", editor.area.Value())
	}
}

func TestUnsetAndRevert(t *testing.T) {
	f := startFixture(t, `{"model": "opus"}`)
	selectSection(t, f.model, "Model and responses")
	selectRow(t, f.model, "model")
	press(f.model, "x")
	if _, found := userValue(f.model, "model"); found {
		t.Fatal("x should unset the value")
	}
	press(f.model, "u")
	if value, _ := userValue(f.model, "model"); value != "opus" || f.model.store.PendingCount() != 0 {
		t.Fatalf("revert failed: %v pending %d", value, f.model.store.PendingCount())
	}
}

func TestScopeSwitchingStoresValuesInTheChosenFile(t *testing.T) {
	f := startFixture(t, "")
	press(f.model, "2")
	selectSection(t, f.model, "Model and responses")
	selectRow(t, f.model, "model")
	press(f.model, "enter")
	typeText(f.model, "sonnet")
	press(f.model, "enter", "ctrl+s")
	saved, err := os.ReadFile(f.projectPath)
	if err != nil || !strings.Contains(string(saved), `"model": "sonnet"`) {
		t.Fatalf("project file: %q %v", saved, err)
	}
	if _, err := os.Stat(f.userPath); err == nil {
		t.Fatal("the user file must not be created")
	}
}

func TestKeysAreRefusedInScopesThatCannotHoldThem(t *testing.T) {
	f := startFixture(t, "")
	press(f.model, "2")
	selectSection(t, f.model, "Model and responses")
	selectRow(t, f.model, "askUserQuestionTimeout")
	press(f.model, "enter")
	if f.model.editor != nil || !strings.Contains(strings.ToLower(f.model.message), "user") {
		t.Fatalf("a user-or-managed key must be refused in project scope: editor %T message %q", f.model.editor, f.model.message)
	}
	press(f.model, "1")
	selectSection(t, f.model, "Enterprise and managed settings")
	selectRow(t, f.model, "claudeMd")
	press(f.model, "enter")
	if f.model.editor != nil || !strings.Contains(strings.ToLower(f.model.message), "managed") {
		t.Fatalf("managed-only key: editor %T message %q", f.model.editor, f.model.message)
	}
	selectSection(t, f.model, "Global config settings")
	selectRow(t, f.model, "autoConnectIde")
	press(f.model, "enter")
	if f.model.editor != nil || !strings.Contains(f.model.message, "/config") {
		t.Fatalf("global config key: editor %T message %q", f.model.editor, f.model.message)
	}
	press(f.model, "4")
	selectSection(t, f.model, "Model and responses")
	selectRow(t, f.model, "model")
	press(f.model, "enter")
	if f.model.editor != nil {
		t.Fatal("the managed scope is read-only")
	}
}

func TestSearchFiltersAcrossTopics(t *testing.T) {
	f := startFixture(t, "")
	press(f.model, "/")
	typeText(f.model, "allow")
	press(f.model, "enter")
	if len(f.model.rows) != 1 || f.model.rows[0].label != "permissions.allow" {
		t.Fatalf("rows %+v", f.model.rows)
	}
	press(f.model, "esc")
	if f.model.filter != "" || len(f.model.rows) < 2 {
		t.Fatalf("esc should clear the search: filter %q rows %d", f.model.filter, len(f.model.rows))
	}
}

func isQuit(command tea.Cmd) bool {
	if command == nil {
		return false
	}
	_, quits := command().(tea.QuitMsg)
	return quits
}

func TestQuitAsksBeforeDiscardingChanges(t *testing.T) {
	f := startFixture(t, `{"model": "opus"}`)
	selectSection(t, f.model, "Model and responses")
	selectRow(t, f.model, "model")
	press(f.model, "x")
	if isQuit(press(f.model, "q")) {
		t.Fatal("quit must ask first when changes are unsaved")
	}
	if isQuit(press(f.model, "n")) {
		t.Fatal("any other key should stay in the editor")
	}
	press(f.model, "q")
	if !isQuit(press(f.model, "y")) {
		t.Fatal("y should discard and quit")
	}
	clean := startFixture(t, "")
	if !isQuit(press(clean.model, "q")) {
		t.Fatal("quit without changes should exit immediately")
	}
}

func TestEnvironmentVariablesSection(t *testing.T) {
	f := startFixture(t, `{"env": {"CUSTOM_ONE": "1"}}`)
	selectSection(t, f.model, "Environment variables")
	selectRow(t, f.model, "API_TIMEOUT_MS")
	press(f.model, "enter")
	typeText(f.model, "5000")
	press(f.model, "enter")
	if value, _ := userValue(f.model, "env.API_TIMEOUT_MS"); value != "5000" {
		t.Fatalf("got %#v", value)
	}
	selectRow(t, f.model, "CUSTOM_ONE")
	press(f.model, "a")
	typeText(f.model, "MY_FLAG=yes")
	press(f.model, "enter")
	if value, _ := userValue(f.model, "env.MY_FLAG"); value != "yes" {
		t.Fatalf("got %#v", value)
	}
}

func TestUnrecognizedKeysAreListedAndEditable(t *testing.T) {
	f := startFixture(t, `{"model": "opus", "mysteryKey": {"a": 1}}`)
	selectSection(t, f.model, "Unrecognized keys")
	selectRow(t, f.model, "mysteryKey")
	press(f.model, "enter")
	if _, isJSONEditor := f.model.editor.(*jsonEditor); !isJSONEditor {
		t.Fatalf("expected the JSON editor, got %T", f.model.editor)
	}
}

func assertFits(t *testing.T, m *Model, width, height int, state string) {
	t.Helper()
	lines := strings.Split(m.View().Content, "\n")
	if len(lines) > height {
		t.Errorf("%s at %dx%d: %d lines", state, width, height, len(lines))
	}
	for number, line := range lines {
		if got := statusline.DisplayWidth(line); got > width {
			t.Errorf("%s at %dx%d: line %d is %d columns wide", state, width, height, number+1, got)
		}
	}
}

func TestViewFitsTheTerminalInEveryState(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {120, 40}, {58, 16}, {200, 60}} {
		f := startFixture(t, `{"model": "opus", "permissions": {"allow": ["Read", "Bash(npm run test:*)"]}}`)
		f.model.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		assertFits(t, f.model, size[0], size[1], "sidebar")
		selectSection(t, f.model, "Model and responses")
		selectRow(t, f.model, "effortLevel")
		assertFits(t, f.model, size[0], size[1], "rows")
		press(f.model, "enter")
		assertFits(t, f.model, size[0], size[1], "picker")
		press(f.model, "esc", "e")
		assertFits(t, f.model, size[0], size[1], "json editor")
		press(f.model, "esc", "?")
		assertFits(t, f.model, size[0], size[1], "help")
		press(f.model, "esc", "b")
		assertFits(t, f.model, size[0], size[1], "builder")
		press(f.model, "a")
		assertFits(t, f.model, size[0], size[1], "builder picker")
		press(f.model, "/")
		typeText(f.model, "cache")
		assertFits(t, f.model, size[0], size[1], "builder picker while searching")
		press(f.model, "esc", "esc", "right", "right", "right", "enter")
		assertFits(t, f.model, size[0], size[1], "builder style picker")
		press(f.model, "esc")
		selectSection(t, f.model, "Permission settings")
		selectRow(t, f.model, "permissions.allow")
		press(f.model, "enter", "/")
		typeText(f.model, "bash")
		assertFits(t, f.model, size[0], size[1], "list editor while searching")
		press(f.model, "esc", "esc", "e", "ctrl+f")
		typeText(f.model, "read")
		assertFits(t, f.model, size[0], size[1], "json editor while finding")
	}
}

func writeCapturedPayload(t *testing.T, f fixture) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "statusline", "testdata", "payload.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := statusline.Capture(f.capturePath, raw); err != nil {
		t.Fatal(err)
	}
}

const installedStatusLine = `{"statusLine": {"type": "command", "command": "/opt/tools/cc-settings statusline"}}`

func TestBuilderPreviewsWithThePayloadClaudeCodeLastSent(t *testing.T) {
	f := newFixture(t, installedStatusLine)
	writeCapturedPayload(t, f)
	f = f.start(t)
	press(f.model, "b")
	view := screen(f.model)
	if !strings.Contains(view, "Opus 5.5") || !strings.Contains(view, "52%") {
		t.Fatalf("preview does not show the captured values:\n%s", view)
	}
	if !strings.Contains(view, "live data") {
		t.Fatalf("preview should say it uses captured data:\n%s", view)
	}
}

func TestBuilderFallsBackToTranscriptThenToLabelledExampleValues(t *testing.T) {
	withTranscript := newFixture(t, "")
	transcript, _ := os.ReadFile(filepath.Join("..", "statusline", "testdata", "transcript.jsonl"))
	transcriptPath := filepath.Join(withTranscript.home, ".claude", "projects", "app", "session.jsonl")
	os.MkdirAll(filepath.Dir(transcriptPath), 0o755)
	os.WriteFile(transcriptPath, transcript, 0o644)
	withTranscript = withTranscript.start(t)
	press(withTranscript.model, "b")
	view := screen(withTranscript.model)
	if !strings.Contains(view, "claude-opus-5-5") || !strings.Contains(view, "partial data") {
		t.Fatalf("expected transcript data with a partial-data label:\n%s", view)
	}
	bare := startFixture(t, "")
	press(bare.model, "b")
	if view := screen(bare.model); !strings.Contains(view, "example values") {
		t.Fatalf("without any real data the preview must be labelled as an example:\n%s", view)
	}
}

func TestBuilderEditsTheLayout(t *testing.T) {
	f := newFixture(t, "")
	writeCapturedPayload(t, f)
	f = f.start(t)
	press(f.model, "b")
	before := len(f.model.builder.config.Lines[0])
	press(f.model, "a")
	choosePickerOption(t, f.model, "Claude Code version")
	line := f.model.builder.config.Lines[0]
	if len(line) != before+1 || line[1].Kind != "version" {
		t.Fatalf("segment not inserted after the selection: %+v", line)
	}
	if !strings.Contains(screen(f.model), "v2.1.340") {
		t.Fatal("preview does not show the new segment")
	}
	press(f.model, "shift+right")
	if f.model.builder.config.Lines[0][2].Kind != "version" {
		t.Fatalf("shift+right should move the segment: %+v", f.model.builder.config.Lines[0])
	}
	press(f.model, "c", "B")
	moved := f.model.builder.config.Lines[0][2]
	if moved.Color == "" || !moved.Bold {
		t.Fatalf("colour and bold not applied: %+v", moved)
	}
	press(f.model, "left", "s")
	if got := f.model.builder.config.Lines[0][1]; got.Kind != "directory" || got.Style != "path" {
		t.Fatalf("s should cycle the style of the selected segment: %+v", got)
	}
	press(f.model, "right", "d")
	if len(f.model.builder.config.Lines[0]) != before {
		t.Fatal("d should delete the selected segment")
	}
	press(f.model, "n", "a")
	choosePickerOption(t, f.model, "Custom text")
	typeText(f.model, "hello")
	press(f.model, "enter")
	if lines := f.model.builder.config.Lines; len(lines) != 2 || lines[1][0].Text != "hello" {
		t.Fatalf("second line not built: %+v", lines)
	}
}

func TestBuilderInstallWritesTheSettingAndTheLayout(t *testing.T) {
	f := startFixture(t, "")
	press(f.model, "b", "+", "+", "i")
	value, found := userValue(f.model, "statusLine")
	if !found {
		t.Fatal("install should stage the statusLine setting")
	}
	want := `{"type":"command","command":"/opt/tools/cc-settings statusline --padding 2","padding":2}`
	if got := jsondoc.Compact(value); got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
	press(f.model, "ctrl+s")
	saved, _ := os.ReadFile(f.userPath)
	if !strings.Contains(string(saved), `"command": "/opt/tools/cc-settings statusline --padding 2"`) {
		t.Fatalf("settings file:\n%s", saved)
	}
	layout, existed, err := statusline.LoadConfig(f.configPath)
	if err != nil || !existed || len(layout.Lines) == 0 {
		t.Fatalf("layout file not written: existed=%v err=%v", existed, err)
	}
}

func TestBuilderLayoutChangesCountAsUnsaved(t *testing.T) {
	f := startFixture(t, "")
	press(f.model, "b", "c")
	if isQuit(press(f.model, "q")) {
		t.Fatal("an unsaved layout must trigger the quit confirmation")
	}
	press(f.model, "n", "ctrl+s")
	if _, existed, _ := statusline.LoadConfig(f.configPath); !existed {
		t.Fatal("ctrl+s should save the layout")
	}
	if !isQuit(press(f.model, "q")) {
		t.Fatal("nothing is unsaved after ctrl+s")
	}
}

func TestJSONEditorKeepsLongDocumentsIntact(t *testing.T) {
	var rules []string
	for index := 0; index < 400; index++ {
		rules = append(rules, `"Bash(command-`+strings.Repeat("x", 40)+`-`+string(rune('a'+index%26))+`)"`)
	}
	f := startFixture(t, `{"hooks": {"Stop": [`+strings.Join(rules, ",")+`]}}`)
	selectSection(t, f.model, "Permission settings")
	selectRow(t, f.model, "hooks")
	press(f.model, "enter")
	editor := f.model.editor.(*jsonEditor)
	if lines := strings.Count(editor.area.Value(), "\n"); lines < 400 {
		t.Fatalf("the editor holds only %d lines of a 400-item document", lines)
	}
	press(f.model, "ctrl+s")
	if f.model.store.PendingCount() != 0 {
		t.Fatal("applying an unchanged document must not create a pending change")
	}
}

func newFixtureWithNamedFile(t *testing.T, userContent, fileContent string) (fixture, string) {
	t.Helper()
	f := newFixture(t, userContent)
	path := filepath.Join(filepath.Dir(f.home), "loco", "claude-code", "settings.json")
	if fileContent != "" {
		os.MkdirAll(filepath.Dir(path), 0o755)
		os.WriteFile(path, []byte(fileContent), 0o644)
	}
	f.namedFiles = []string{path}
	return f, path
}

func startFixtureWithNamedFile(t *testing.T, userContent, fileContent string) (fixture, string) {
	t.Helper()
	f, path := newFixtureWithNamedFile(t, userContent, fileContent)
	return f.start(t), path
}

func headerLine(m *Model) string {
	return strings.SplitN(screen(m), "\n", 2)[0]
}

func TestNamedFileGetsItsOwnTabAndSavesOnlyThatFile(t *testing.T) {
	f, path := startFixtureWithNamedFile(t, `{"model": "opus"}`, "{\n  \"model\": \"qwen\"\n}\n")
	if header := headerLine(f.model); !strings.Contains(header, "4 Managed") || !strings.Contains(header, "5 claude-code/settings.json") {
		t.Fatalf("the named file should be tab 5:\n%s", header)
	}
	press(f.model, "5")
	if f.model.message != "Editing "+path || !strings.Contains(headerLine(f.model), "loco/claude-code/settings.json") {
		t.Fatalf("message %q header %q", f.model.message, headerLine(f.model))
	}
	selectSection(t, f.model, "Model and responses")
	selectRow(t, f.model, "model")
	if view := screen(f.model); !strings.Contains(view, "qwen") {
		t.Fatalf("the named file's value should be listed:\n%s", view)
	}
	press(f.model, "enter")
	typeText(f.model, "-large")
	press(f.model, "enter")
	if f.model.message != "Set model in claude-code/settings.json (not saved yet)." {
		t.Fatalf("message %q", f.model.message)
	}
	press(f.model, "ctrl+s")
	if saved, _ := os.ReadFile(path); string(saved) != "{\n  \"model\": \"qwen-large\"\n}\n" {
		t.Fatalf("named file: %q", saved)
	}
	if saved, _ := os.ReadFile(f.userPath); string(saved) != `{"model": "opus"}` {
		t.Fatalf("user file changed: %q", saved)
	}
	if f.model.message != "Saved "+path {
		t.Fatalf("message %q", f.model.message)
	}
}

func TestNamedFileShowsOnlyItsOwnValues(t *testing.T) {
	f, _ := startFixtureWithNamedFile(t, `{"model": "opus", "effortLevel": "high"}`, `{"model": "qwen"}`)
	press(f.model, "5")
	selectSection(t, f.model, "Model and responses")
	selectRow(t, f.model, "model")
	view := screen(f.model)
	if strings.Contains(view, "← User") || strings.Contains(view, "opus") {
		t.Fatalf("values from Claude Code's own files must not show in a named file:\n%s", view)
	}
	if !strings.Contains(view, "Set in this file: qwen") {
		t.Fatalf("the detail should say where the value is set:\n%s", view)
	}
	selectRow(t, f.model, "effortLevel")
	if view := screen(f.model); !strings.Contains(view, "Not set in this file.") {
		t.Fatalf("an unset key should say so:\n%s", view)
	}
	press(f.model, "1")
	if view := screen(f.model); !strings.Contains(view, "Set in User: high") || strings.Contains(view, "qwen") {
		t.Fatalf("the user scope must not show the named file's values:\n%s", view)
	}
}

func TestEveryKeyIsEditableInANamedFile(t *testing.T) {
	f, _ := startFixtureWithNamedFile(t, "", `{}`)
	press(f.model, "5")
	for section, label := range map[string]string{
		"Model and responses":             "askUserQuestionTimeout",
		"Enterprise and managed settings": "claudeMd",
		"Global config settings":          "autoConnectIde",
	} {
		selectSection(t, f.model, section)
		selectRow(t, f.model, label)
		press(f.model, "enter")
		if f.model.editor == nil {
			t.Fatalf("%s should open an editor in a named file, message %q", label, f.model.message)
		}
		press(f.model, "esc")
	}
	selectSection(t, f.model, "Global config settings")
	selectRow(t, f.model, "autoConnectIde")
	press(f.model, "enter")
	choosePickerOption(t, f.model, "true")
	if value, _ := f.model.store.Value(f.model.scope, []string{"autoConnectIde"}); value != true {
		t.Fatalf("value %v", value)
	}
	if view := screen(f.model); strings.Contains(view, "~/.claude.json") {
		t.Fatalf("a named file shows its own value, not the global config:\n%s", view)
	}
}

func TestEditorCanStartOnANamedFile(t *testing.T) {
	f, path := newFixtureWithNamedFile(t, `{"model": "opus"}`, `{"model": "qwen"}`)
	f.startScope = settings.FileScope(path)
	f = f.start(t)
	if f.model.scope != settings.FileScope(path) || !strings.Contains(headerLine(f.model), "loco/claude-code/settings.json") {
		t.Fatalf("scope %q header %q", f.model.scope, headerLine(f.model))
	}
	selectSection(t, f.model, "Model and responses")
	if view := screen(f.model); !strings.Contains(view, "qwen") {
		t.Fatalf("the named file should be showing:\n%s", view)
	}
}

func TestNumberKeysWithoutAFileBehindThemDoNothing(t *testing.T) {
	f, path := startFixtureWithNamedFile(t, "", `{}`)
	press(f.model, "5", "6", "9")
	if f.model.scope != settings.FileScope(path) {
		t.Fatalf("scope %q", f.model.scope)
	}
	plain := startFixture(t, "")
	press(plain.model, "5")
	if plain.model.scope != settings.ScopeUser {
		t.Fatalf("scope %q", plain.model.scope)
	}
}

func TestBuilderInstallsIntoANamedFile(t *testing.T) {
	f, path := startFixtureWithNamedFile(t, `{"statusLine": {"type": "command", "command": "other-tool"}}`, `{}`)
	press(f.model, "5", "b")
	if view := screen(f.model); strings.Contains(view, "other-tool") || !strings.Contains(view, "not installed") {
		t.Fatalf("the builder should report on the named file alone:\n%s", view)
	}
	press(f.model, "i", "ctrl+s")
	saved, _ := os.ReadFile(path)
	if !strings.Contains(string(saved), `"command": "/opt/tools/cc-settings statusline"`) {
		t.Fatalf("named file: %q", saved)
	}
	if view := screen(f.model); !strings.Contains(view, "installed in claude-code/settings.json") {
		t.Fatalf("the builder should say where it is installed:\n%s", view)
	}
	if user, _ := os.ReadFile(f.userPath); !strings.Contains(string(user), "other-tool") {
		t.Fatalf("user file changed: %q", user)
	}
}

func TestHeaderKeepsTheActiveTabAndUnsavedCountInNarrowTerminals(t *testing.T) {
	for _, width := range []int{58, 80, 100, 160} {
		f, _ := startFixtureWithNamedFile(t, `{"model": "opus"}`, `{"model": "qwen"}`)
		f.model.Update(tea.WindowSizeMsg{Width: width, Height: 24})
		for _, key := range []string{"1", "5"} {
			press(f.model, key)
			selectSection(t, f.model, "Model and responses")
			selectRow(t, f.model, "alwaysThinkingEnabled")
			press(f.model, "enter")
			choosePickerOption(t, f.model, "true")
			assertFits(t, f.model, width, 24, "named file tab "+key)
			header := headerLine(f.model)
			active := map[string]string{"1": "1 User", "5": "5 claude-code/settings.json"}[key]
			if width < 80 && key == "5" {
				active = "settings.json"
			}
			if !strings.Contains(header, active) || !strings.Contains(header, "unsaved change") {
				t.Errorf("width %d tab %s: header %q", width, key, header)
			}
			for _, number := range []string{" 1 ", " 2 ", " 3 ", " 4 ", " 5 "} {
				if !strings.Contains(header, number) {
					t.Errorf("width %d tab %s: header lacks tab number %q: %q", width, key, number, header)
				}
			}
		}
	}
}

func TestHelpAndHintsNameTheKeysForNamedFiles(t *testing.T) {
	f, _ := startFixtureWithNamedFile(t, "", `{}`)
	if view := screen(f.model); !strings.Contains(view, "1-5 scope") {
		t.Fatalf("the hint should cover the named file:\n%s", view)
	}
	press(f.model, "?")
	if view := screen(f.model); !strings.Contains(view, "claude-code/settings.json") || !strings.Contains(view, "--file") {
		t.Fatalf("help should explain tab 5:\n%s", view)
	}
	plain := startFixture(t, "")
	if view := screen(plain.model); !strings.Contains(view, "1-4 scope") {
		t.Fatalf("without named files the hint stays as it was:\n%s", view)
	}
}

func builderText(m *Model) string {
	return strings.Join(strings.Fields(statusline.StripControlSequences(m.builder.view(m, 400, 80))), " ")
}

func captureFixtureFile(t *testing.T, f fixture, name string, age time.Duration) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "statusline", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	if err := statusline.Capture(f.capturePath, raw); err != nil {
		t.Fatal(err)
	}
	capturedAt := time.Unix(1800000000, 0).Add(-age)
	if err := os.Chtimes(f.capturePath, capturedAt, capturedAt); err != nil {
		t.Fatal(err)
	}
}

func writeTranscript(t *testing.T, f fixture) {
	t.Helper()
	transcript, err := os.ReadFile(filepath.Join("..", "statusline", "testdata", "transcript.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	transcriptPath := filepath.Join(f.home, ".claude", "projects", "app", "session.jsonl")
	os.MkdirAll(filepath.Dir(transcriptPath), 0o755)
	if err := os.WriteFile(transcriptPath, transcript, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestBuilderShowsContextBeforeTheSessionsFirstResponse(t *testing.T) {
	f := newFixture(t, installedStatusLine)
	captureFixtureFile(t, f, "early-session.json", 10*time.Second)
	f = f.start(t)
	press(f.model, "b")
	text := builderText(f.model)
	if !strings.Contains(text, "░░░░░░░░░░ 0%") {
		t.Fatalf("the context segment should read 0%% before the first response:\n%s", text)
	}
	if !strings.Contains(text, "no response yet") {
		t.Fatalf("the builder should say the session has had no response yet:\n%s", text)
	}
}

func TestBuilderSaysWhetherCapturedDataStillUpdates(t *testing.T) {
	notInstalled := newFixture(t, "")
	captureFixtureFile(t, notInstalled, "payload.json", time.Hour)
	notInstalled = notInstalled.start(t)
	press(notInstalled.model, "b")
	text := builderText(notInstalled.model)
	if strings.Contains(text, "live data") || !strings.Contains(text, "no longer updates") {
		t.Fatalf("captured data must not be called live while the status line is not installed:\n%s", text)
	}
	if !strings.Contains(text, "1 hour ago") {
		t.Fatalf("the age should read naturally:\n%s", text)
	}
	press(notInstalled.model, "i")
	notInstalled.model.builder.loadPayload()
	if text := builderText(notInstalled.model); strings.Contains(text, "live data") || !strings.Contains(text, "once you save") {
		t.Fatalf("a staged install is not live until it is saved:\n%s", text)
	}
	press(notInstalled.model, "ctrl+s")
	notInstalled.model.builder.loadPayload()
	if text := builderText(notInstalled.model); !strings.Contains(text, "live data") {
		t.Fatalf("a saved install makes the captured data live:\n%s", text)
	}
	installed := newFixture(t, installedStatusLine)
	captureFixtureFile(t, installed, "payload.json", time.Hour)
	installed = installed.start(t)
	press(installed.model, "b")
	if text := builderText(installed.model); !strings.Contains(text, "live data") || strings.Contains(text, "no longer updates") {
		t.Fatalf("with the status line installed the captured data is live:\n%s", text)
	}
}

func TestDescribeAgeUsesSingularUnits(t *testing.T) {
	cases := map[time.Duration]string{
		2 * time.Second:  "just now",
		30 * time.Second: "30 seconds ago",
		time.Minute:      "1 minute ago",
		5 * time.Minute:  "5 minutes ago",
		90 * time.Minute: "1 hour ago",
		3 * time.Hour:    "3 hours ago",
		49 * time.Hour:   "2 days ago",
	}
	for age, want := range cases {
		if got := describeAge(age); got != want {
			t.Errorf("%v: got %q want %q", age, got, want)
		}
	}
}

func TestBuilderExplainsAHiddenSegmentAndShowsASample(t *testing.T) {
	f := newFixture(t, "")
	writeTranscript(t, f)
	f = f.start(t)
	press(f.model, "b", "right", "right", "right")
	if selected := f.model.builder.selected(); selected == nil || selected.Kind != "context" {
		t.Fatalf("expected the context segment to be selected, got %+v", selected)
	}
	text := builderText(f.model)
	if !strings.Contains(text, "hidden") || !strings.Contains(text, "context_window_size") {
		t.Fatalf("a hidden segment should say which data it is missing:\n%s", text)
	}
	if !strings.Contains(text, "with example data: ████████░░ 76%") {
		t.Fatalf("a hidden segment should show what it looks like with example data:\n%s", text)
	}
}

func TestBuilderEnterOpensAStylePicker(t *testing.T) {
	f := newFixture(t, "")
	writeCapturedPayload(t, f)
	f = f.start(t)
	press(f.model, "b", "right", "right", "right", "enter")
	if view := screen(f.model); !strings.Contains(view, "percent left") || !strings.Contains(view, "48% left") {
		t.Fatalf("the style picker should list each style with its current value:\n%s", view)
	}
	choosePickerOption(t, f.model, "full window")
	if got := f.model.builder.config.Lines[0][3]; got.Kind != "context" || got.Style != "window" {
		t.Fatalf("the chosen style was not applied: %+v", got)
	}
	if f.model.editor != nil || !f.model.builder.dirty {
		t.Fatal("choosing a style should close the picker and mark the layout unsaved")
	}
}

func TestSlashInTheBuilderSearchesSegmentsToAdd(t *testing.T) {
	f := newFixture(t, "")
	writeCapturedPayload(t, f)
	f = f.start(t)
	press(f.model, "b", "/")
	typeText(f.model, "transcript")
	view := screen(f.model)
	if !strings.Contains(view, "Transcript file") || strings.Contains(view, "Vim mode") {
		t.Fatalf("the segment list should be narrowed to the search:\n%s", view)
	}
	press(f.model, "enter")
	if got := f.model.builder.config.Lines[0][1]; got.Kind != "transcript" {
		t.Fatalf("enter should add the matching segment, got %+v", got)
	}
}

func TestPickerSearchMatchesDataFieldsAndEscClearsBeforeClosing(t *testing.T) {
	f := newFixture(t, "")
	writeCapturedPayload(t, f)
	f = f.start(t)
	press(f.model, "b", "a", "/")
	typeText(f.model, "added_dirs")
	if view := screen(f.model); !strings.Contains(view, "Added directories") || strings.Contains(view, "Session cost") {
		t.Fatalf("searching by field name should find the segment that shows it:\n%s", view)
	}
	press(f.model, "esc")
	if _, stillOpen := f.model.editor.(*pickerEditor); !stillOpen {
		t.Fatal("the first esc should clear the search, not close the picker")
	}
	if view := screen(f.model); !strings.Contains(view, "Model") || strings.Contains(view, "added_dirs▏") {
		t.Fatalf("clearing the search should show every option again:\n%s", view)
	}
	press(f.model, "/")
	typeText(f.model, "zzz")
	if view := screen(f.model); !strings.Contains(view, "No match") {
		t.Fatalf("an empty result should say so:\n%s", view)
	}
	before := len(f.model.builder.config.Lines[0])
	press(f.model, "enter")
	if len(f.model.builder.config.Lines[0]) != before {
		t.Fatal("enter with no match must not add anything")
	}
	press(f.model, "esc", "esc")
	if f.model.editor != nil {
		t.Fatal("a second esc should close the picker")
	}
}

func TestEnumPickerSearchChoosesTheMatch(t *testing.T) {
	f := startFixture(t, "")
	selectSection(t, f.model, "Model and responses")
	selectRow(t, f.model, "effortLevel")
	press(f.model, "enter", "/")
	typeText(f.model, "hi")
	press(f.model, "enter")
	if value, _ := userValue(f.model, "effortLevel"); value != "high" {
		t.Fatalf("got %v", value)
	}
}

func TestListEditorSearchFiltersEntriesAndActsOnTheShownOne(t *testing.T) {
	f := startFixture(t, `{"permissions": {"allow": ["Read", "Bash(npm run test:*)", "Edit"]}}`)
	selectSection(t, f.model, "Permission settings")
	selectRow(t, f.model, "permissions.allow")
	press(f.model, "enter", "/")
	typeText(f.model, "bash")
	if view := screen(f.model); !strings.Contains(view, "Bash(npm run test:*)") || strings.Contains(view, "  Edit") {
		t.Fatalf("the list should be narrowed to the search:\n%s", view)
	}
	press(f.model, "enter", "d")
	value, _ := userValue(f.model, "permissions.allow")
	if got := jsondoc.Compact(value); got != `["Read","Edit"]` {
		t.Fatalf("d should delete the entry the search shows, got %s", got)
	}
	press(f.model, "esc")
	if _, stillOpen := f.model.editor.(*listEditor); !stillOpen {
		t.Fatal("the first esc should clear the search, not close the list")
	}
}

func TestJSONEditorFindJumpsToTheNextMatchWithoutEditing(t *testing.T) {
	f := startFixture(t, `{"hooks": {"Start": [1], "Stop": [2], "Notification": [3]}}`)
	selectSection(t, f.model, "Permission settings")
	selectRow(t, f.model, "hooks")
	press(f.model, "enter")
	editor := f.model.editor.(*jsonEditor)
	document := editor.area.Value()
	wantLine := -1
	for number, line := range strings.Split(document, "\n") {
		if strings.Contains(line, `"Stop"`) {
			wantLine = number
		}
	}
	press(f.model, "ctrl+f")
	typeText(f.model, "stop")
	press(f.model, "enter")
	if editor.area.Line() != wantLine || wantLine < 1 {
		t.Fatalf("cursor on line %d, the match is on line %d", editor.area.Line(), wantLine)
	}
	if editor.area.Value() != document {
		t.Fatal("typing a search term must not change the document")
	}
	press(f.model, "ctrl+f")
	typeText(f.model, "zzz")
	press(f.model, "enter")
	if !strings.Contains(screen(f.model), "No match") {
		t.Fatalf("a failed find should say so:\n%s", screen(f.model))
	}
	if editor.area.Value() != document {
		t.Fatal("a failed find must not change the document")
	}
}

func TestSearchMatchesDescriptionsAndTopicsWithNameMatchesFirst(t *testing.T) {
	f := startFixture(t, "")
	press(f.model, "/")
	typeText(f.model, "sonnet")
	press(f.model, "enter")
	if len(f.model.rows) != 1 || f.model.rows[0].label != "model" {
		t.Fatalf("a word from the full description should find the setting: %+v", f.model.rows)
	}
	press(f.model, "esc", "/")
	typeText(f.model, "permission")
	press(f.model, "enter")
	labels := map[string]bool{}
	for _, found := range f.model.rows {
		labels[found.label] = true
	}
	if !labels["hooks"] || !labels["statusLine"] {
		t.Fatalf("a topic name should find the settings under it: %v", labels)
	}
	if f.model.rows[0].label != "permissions.allow" {
		t.Fatalf("settings whose name matches come first, got %q", f.model.rows[0].label)
	}
}

func TestSearchIsExplainedInHelpAndHints(t *testing.T) {
	f := newFixture(t, "")
	writeCapturedPayload(t, f)
	f = f.start(t)
	press(f.model, "?")
	if view := screen(f.model); !strings.Contains(view, "ctrl+f") || !strings.Contains(view, "segments") {
		t.Fatalf("help should describe search in every place it works:\n%s", view)
	}
	press(f.model, "esc", "b")
	if view := screen(f.model); !strings.Contains(view, "/ search") {
		t.Fatalf("the builder hints should mention search:\n%s", view)
	}
	press(f.model, "a")
	if view := screen(f.model); !strings.Contains(view, "/ search") {
		t.Fatalf("the picker hints should mention search:\n%s", view)
	}
}

func TestSlashStartsAFreshSearch(t *testing.T) {
	f := startFixture(t, `{"permissions": {"allow": ["Read", "Bash(npm run test:*)", "Edit"]}}`)
	press(f.model, "/")
	typeText(f.model, "allow")
	press(f.model, "enter", "/")
	typeText(f.model, "effort")
	press(f.model, "enter")
	if f.model.filter != "effort" || len(f.model.rows) != 1 || f.model.rows[0].label != "effortLevel" {
		t.Fatalf("a second search should replace the first: filter %q rows %+v", f.model.filter, f.model.rows)
	}
	press(f.model, "esc")
	selectSection(t, f.model, "Permission settings")
	selectRow(t, f.model, "permissions.allow")
	press(f.model, "enter", "/")
	typeText(f.model, "bash")
	press(f.model, "enter", "/")
	typeText(f.model, "edit")
	list := f.model.editor.(*listEditor)
	if shown := list.shownItems(); list.search.term != "edit" || len(shown) != 1 || list.items[shown[0]] != "Edit" {
		t.Fatalf("a second list search should replace the first: term %q shown %v", list.search.term, shown)
	}
}

func TestSearchRanksExactNamesThenPrefixesThenOtherNameMatches(t *testing.T) {
	f := startFixture(t, "")
	press(f.model, "/")
	typeText(f.model, "Hooks")
	press(f.model, "enter")
	var labels []string
	for _, found := range f.model.rows {
		labels = append(labels, found.label)
	}
	if got := strings.Join(labels, " "); got != "hooks hooksTimeout disableAllHooks" {
		t.Fatalf("got %q", got)
	}
}
