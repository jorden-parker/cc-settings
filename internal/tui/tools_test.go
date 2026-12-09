package tui

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/jorden-parker/cc-settings/internal/catalog"
	"github.com/jorden-parker/cc-settings/internal/settings"
)

func denyRulesIn(t *testing.T, m *Model, scope settings.Scope) []string {
	t.Helper()
	value, isSet := m.store.Value(scope, []string{"permissions", "deny"})
	if !isSet {
		return nil
	}
	rules, isStringList := stringItems(value)
	if !isStringList {
		t.Fatalf("permissions.deny is not a list of strings: %#v", value)
	}
	return rules
}

func assertDenyRules(t *testing.T, m *Model, scope settings.Scope, want ...string) {
	t.Helper()
	if got := denyRulesIn(t, m, scope); !reflect.DeepEqual(got, want) {
		t.Fatalf("permissions.deny in %s is %v, want %v", scope.Name(), got, want)
	}
}

func selectedLine(m *Model) string {
	for _, line := range strings.Split(screen(m), "\n") {
		if strings.Contains(line, "▸ ") {
			return line
		}
	}
	return ""
}

func openTool(t *testing.T, m *Model, name string) {
	t.Helper()
	selectSection(t, m, toolsTitle)
	selectRow(t, m, name)
}

func TestToolsSectionListsEveryDocumentedTool(t *testing.T) {
	f := startFixture(t, `{}`)
	selectSection(t, f.model, toolsTitle)
	view := screen(f.model)
	for _, expected := range []string{"Bash", "EndConversation", "Read", "TaskOutput", "WebFetch", "enabled", "removed"} {
		if !strings.Contains(view, expected) {
			t.Errorf("the tools section lacks %q:\n%s", expected, view)
		}
	}
	selectRow(t, f.model, "WebFetch")
	detail := screen(f.model)
	for _, expected := range []string{"such as a changelog page", "Permission required: Yes", "permissions.deny", "docs/en/tools-reference"} {
		if !strings.Contains(detail, expected) {
			t.Errorf("the detail pane lacks %q:\n%s", expected, detail)
		}
	}
}

func TestDisablingAToolAddsItsBareNameToPermissionsDeny(t *testing.T) {
	f := startFixture(t, `{"permissions": {"deny": ["Read(./.env)"]}}`)
	openTool(t, f.model, "Bash")
	press(f.model, "enter")
	assertDenyRules(t, f.model, settings.ScopeUser, "Read(./.env)", "Bash")
	if line := selectedLine(f.model); !strings.Contains(line, "disabled") || !strings.Contains(line, "●") {
		t.Fatalf("the row should read disabled and unsaved: %q", line)
	}
	press(f.model, "ctrl+s")
	if saved := fileBytes(t, f.userPath); !strings.Contains(saved, `"Bash"`) || !strings.Contains(saved, `"Read(./.env)"`) {
		t.Fatalf("saved file: %s", saved)
	}
	if strings.Contains(selectedLine(f.model), "●") {
		t.Fatal("a saved tool is no longer marked unsaved")
	}
}

func TestTogglingAToolBackLeavesNothingToSave(t *testing.T) {
	f := startFixture(t, `{"permissions": {"deny": ["WebFetch", "Read(./.env)", "Bash"]}}`)
	openTool(t, f.model, "WebFetch")
	press(f.model, "enter")
	assertDenyRules(t, f.model, settings.ScopeUser, "Read(./.env)", "Bash")
	if !strings.Contains(selectedLine(f.model), "enabled") {
		t.Fatalf("row %q", selectedLine(f.model))
	}
	press(f.model, "enter")
	assertDenyRules(t, f.model, settings.ScopeUser, "WebFetch", "Read(./.env)", "Bash")
	if f.model.store.PendingCount() != 0 {
		t.Fatalf("disabling and enabling again must restore the saved list: %d pending", f.model.store.PendingCount())
	}
}

func TestEnablingTheOnlyDeniedToolRemovesTheEmptyList(t *testing.T) {
	f := startFixture(t, `{"model": "opus", "permissions": {"deny": ["Bash"]}}`)
	openTool(t, f.model, "Bash")
	press(f.model, "x")
	if _, isSet := f.model.store.Value(settings.ScopeUser, []string{"permissions", "deny"}); isSet {
		t.Fatal("an empty deny list should be removed, not left behind")
	}
	press(f.model, "ctrl+s")
	if saved := fileBytes(t, f.userPath); strings.Contains(saved, "permissions") || !strings.Contains(saved, "opus") {
		t.Fatalf("saved file: %s", saved)
	}
}

func TestWholeToolRulesCountAsDisabledAndScopedRulesDoNot(t *testing.T) {
	f := startFixture(t, `{"permissions": {"deny": ["Bash(rm *)", "WebFetch(*)", "Read(./.env)"]}}`)
	openTool(t, f.model, "Bash")
	if line := selectedLine(f.model); strings.Contains(line, "disabled") {
		t.Fatalf("a rule scoped to some commands leaves the tool on: %q", line)
	}
	selectRow(t, f.model, "WebFetch")
	if line := selectedLine(f.model); !strings.Contains(line, "disabled") {
		t.Fatalf("WebFetch(*) denies the whole tool: %q", line)
	}
	press(f.model, "enter")
	assertDenyRules(t, f.model, settings.ScopeUser, "Bash(rm *)", "Read(./.env)")
}

func TestAToolDeniedInAnotherFileShowsWhere(t *testing.T) {
	f := startFixture(t, `{"permissions": {"deny": ["WebFetch"]}}`)
	press(f.model, "2")
	openTool(t, f.model, "WebFetch")
	if line := selectedLine(f.model); !strings.Contains(line, "disabled") || !strings.Contains(line, "User") {
		t.Fatalf("the row should say which file disables the tool: %q", line)
	}
	if detail := screen(f.model); !strings.Contains(detail, "Disabled in User") {
		t.Fatalf("detail pane:\n%s", detail)
	}
	press(f.model, "enter")
	assertDenyRules(t, f.model, settings.ScopeProject, "WebFetch")
	press(f.model, "enter")
	assertDenyRules(t, f.model, settings.ScopeProject)
	if !strings.Contains(f.model.message, "User") {
		t.Fatalf("enabling here should say the tool stays disabled by user settings: %q", f.model.message)
	}
	assertDenyRules(t, f.model, settings.ScopeUser, "WebFetch")
}

func TestAPatternRuleDisablesEveryToolItMatches(t *testing.T) {
	f := startFixture(t, `{"permissions": {"deny": ["*"]}}`)
	openTool(t, f.model, "Bash")
	if line := selectedLine(f.model); !strings.Contains(line, "disabled") || !strings.Contains(line, "*") {
		t.Fatalf("the row should name the pattern that disables it: %q", line)
	}
	press(f.model, "enter")
	assertDenyRules(t, f.model, settings.ScopeUser, "*")
	if !f.model.messageIsError || !strings.Contains(f.model.message, "*") {
		t.Fatalf("a tool cannot be enabled while a pattern covers it: %q", f.model.message)
	}
	selectRow(t, f.model, "*")
	press(f.model, "enter")
	assertDenyRules(t, f.model, settings.ScopeUser)
	selectRow(t, f.model, "Bash")
	if strings.Contains(selectedLine(f.model), "disabled") {
		t.Fatalf("removing the pattern enables the tools it covered: %q", selectedLine(f.model))
	}
}

func TestToolsOutsideTheReferenceAreListedAndCanBeAdded(t *testing.T) {
	f := startFixture(t, `{"permissions": {"deny": ["mcp__github__create_issue"]}}`)
	openTool(t, f.model, "mcp__github__create_issue")
	if line := selectedLine(f.model); !strings.Contains(line, "disabled") {
		t.Fatalf("row %q", line)
	}
	press(f.model, "a")
	typeText(f.model, "Bash(rm *)")
	press(f.model, "enter")
	if f.model.editor == nil {
		t.Fatal("a scoped rule is not a tool name; the input should stay open")
	}
	press(f.model, "esc", "a")
	typeText(f.model, "mcp__slack")
	press(f.model, "enter")
	assertDenyRules(t, f.model, settings.ScopeUser, "mcp__github__create_issue", "mcp__slack")
	selectRow(t, f.model, "mcp__slack")
	press(f.model, "enter")
	assertDenyRules(t, f.model, settings.ScopeUser, "mcp__github__create_issue")
	selectRow(t, f.model, "mcp__github__create_issue")
	press(f.model, "enter")
	selectRow(t, f.model, "mcp__github__create_issue")
	if line := selectedLine(f.model); !strings.Contains(line, "enabled") || !strings.Contains(line, "●") {
		t.Fatalf("a removed rule stays listed until it is saved, so it can be reverted: %q", line)
	}
	press(f.model, "u")
	assertDenyRules(t, f.model, settings.ScopeUser, "mcp__github__create_issue")
}

func TestRevertingAToolLeavesOtherToolChangesAlone(t *testing.T) {
	f := startFixture(t, `{"permissions": {"deny": ["WebFetch"]}}`)
	openTool(t, f.model, "Bash")
	press(f.model, "enter")
	selectRow(t, f.model, "Read")
	press(f.model, "enter")
	selectRow(t, f.model, "WebFetch")
	press(f.model, "enter")
	assertDenyRules(t, f.model, settings.ScopeUser, "Bash", "Read")
	selectRow(t, f.model, "Bash")
	press(f.model, "u")
	assertDenyRules(t, f.model, settings.ScopeUser, "Read")
	selectRow(t, f.model, "WebFetch")
	press(f.model, "u")
	assertDenyRules(t, f.model, settings.ScopeUser, "Read", "WebFetch")
	selectRow(t, f.model, "Read")
	press(f.model, "u")
	assertDenyRules(t, f.model, settings.ScopeUser, "WebFetch")
	if f.model.store.PendingCount() != 0 {
		t.Fatalf("every change was reverted, yet %d pending", f.model.store.PendingCount())
	}
}

func TestManagedToolsCannotBeSwitched(t *testing.T) {
	f := startFixture(t, `{}`)
	press(f.model, "4")
	openTool(t, f.model, "Bash")
	press(f.model, "enter")
	if !f.model.messageIsError || f.model.store.PendingCount() != 0 {
		t.Fatalf("managed settings are read-only: %q", f.model.message)
	}
}

func TestADenyListThatIsNotAListIsLeftAlone(t *testing.T) {
	f := startFixture(t, `{"permissions": {"deny": "Bash"}}`)
	openTool(t, f.model, "Read")
	press(f.model, "enter")
	if !f.model.messageIsError || f.model.store.PendingCount() != 0 {
		t.Fatalf("a malformed permissions.deny must not be overwritten: %q", f.model.message)
	}
}

func TestSearchFindsToolsAndSwitchesThemInPlace(t *testing.T) {
	f := startFixture(t, `{}`)
	press(f.model, "/")
	typeText(f.model, "changelog")
	press(f.model, "enter")
	if current, ok := f.model.currentRow(); !ok || current.label != "WebFetch" {
		t.Fatalf("searching a word from a tool description should find the tool, got %+v", current)
	}
	press(f.model, "enter")
	assertDenyRules(t, f.model, settings.ScopeUser, "WebFetch")
}

func TestSidebarCountsTheToolsDisabledInTheActiveFile(t *testing.T) {
	f := startFixture(t, `{"permissions": {"deny": ["Bash", "Read", "Read(./.env)"]}}`)
	found := false
	for _, line := range strings.Split(screen(f.model), "\n") {
		if strings.Contains(line, "Disable tools 2") {
			found = true
		}
	}
	if !found {
		t.Fatalf("the sidebar should count two disabled tools:\n%s", screen(f.model))
	}
}

func TestEndConversationSaysItCannotBeRemovedAlone(t *testing.T) {
	f := startFixture(t, `{}`)
	openTool(t, f.model, "EndConversation")
	if detail := screen(f.model); !strings.Contains(detail, "while any other tool remains") {
		t.Fatalf("detail pane:\n%s", detail)
	}
}

func TestApplyingAToolToAllConfigsAsksFirst(t *testing.T) {
	f, namedPath := startFixtureWithNamedFile(t, `{"permissions": {"deny": ["Read(./.env)"]}}`, `{"permissions": {"deny": ["WebFetch"]}}`)
	named := settings.FileScope(namedPath)
	openTool(t, f.model, "WebFetch")
	press(f.model, "A")
	question := screen(f.model)
	for _, expected := range []string{"Disable WebFetch", ".claude/settings.json", "loco/claude-code/settings.json", "Press y to apply"} {
		if !strings.Contains(question, expected) {
			t.Fatalf("the question lacks %q:\n%s", expected, question)
		}
	}
	if f.model.store.PendingCount() != 0 {
		t.Fatal("asking must change nothing")
	}
	press(f.model, "y")
	assertDenyRules(t, f.model, settings.ScopeUser, "Read(./.env)", "WebFetch")
	assertDenyRules(t, f.model, named, "WebFetch")
	selectRow(t, f.model, "Bash")
	press(f.model, "A")
	if !strings.Contains(screen(f.model), "Enable Bash") {
		t.Fatalf("a tool that is on here is offered as enabled everywhere:\n%s", screen(f.model))
	}
	press(f.model, "n")
	selectRow(t, f.model, "WebFetch")
	press(f.model, "enter", "A", "y")
	assertDenyRules(t, f.model, settings.ScopeUser, "Read(./.env)")
	assertDenyRules(t, f.model, named)
}

func TestToolsSectionFitsTheTerminal(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {58, 16}, {200, 60}} {
		f := startFixture(t, `{"permissions": {"deny": ["Bash", "mcp__github__*"]}}`)
		f.model.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		openTool(t, f.model, "WebFetch")
		assertFits(t, f.model, size[0], size[1], "tools")
		press(f.model, "a")
		assertFits(t, f.model, size[0], size[1], "adding a tool")
	}
}

func catalogWithOneMoreTool() catalog.Catalog {
	refreshed := testCatalog()
	refreshed.GeneratedAt = "2026-12-10T10:00:00Z"
	refreshed.Tools = append(refreshed.Tools, catalog.Tool{Name: "Workflow", Summary: "Runs a dynamic workflow.", Permission: "Yes"})
	return refreshed
}

func TestAStaleCatalogIsRefreshedFromTheDocsAtStart(t *testing.T) {
	f := newFixture(t, `{}`)
	f.refresh = func() (catalog.Catalog, error) { return catalogWithOneMoreTool(), nil }
	f.refreshAtStart = true
	f = f.start(t)
	refreshing := f.model.refreshAtStartCommand()
	if refreshing == nil {
		t.Fatal("a stale catalog should be refreshed at start")
	}
	f.model.Update(refreshing())
	if !strings.Contains(f.model.message, "new tools: Workflow") {
		t.Fatalf("the refresh should say what is new: %q", f.model.message)
	}
	openTool(t, f.model, "Workflow")
}

func TestARefreshThatAddsATopicKeepsTheOpenSection(t *testing.T) {
	f := newFixture(t, `{}`)
	f.refresh = func() (catalog.Catalog, error) {
		refreshed := catalogWithOneMoreTool()
		refreshed.Topics = append([]string{"Brand new topic"}, refreshed.Topics...)
		return refreshed, nil
	}
	f.refreshAtStart = true
	f = f.start(t)
	selectSection(t, f.model, "Permission settings")
	selectRow(t, f.model, "hooks")
	f.model.Update(f.model.refreshAtStartCommand()())
	if title := f.model.currentSection().title; title != "Permission settings" {
		t.Fatalf("the refresh moved the open section to %q", title)
	}
	if current, _ := f.model.currentRow(); current.label != "hooks" {
		t.Fatalf("the refresh moved the selected row to %q", current.label)
	}
}

func TestAFreshCatalogIsNotFetchedAgainAtStart(t *testing.T) {
	f := newFixture(t, `{}`)
	f.refresh = func() (catalog.Catalog, error) {
		t.Fatal("a fresh catalog must not be fetched")
		return catalog.Catalog{}, nil
	}
	f = f.start(t)
	if f.model.refreshAtStartCommand() != nil {
		t.Fatal("no refresh expected")
	}
}

func TestARefreshAtStartThatFindsNothingNewStaysQuiet(t *testing.T) {
	f := newFixture(t, `{}`)
	f.refresh = func() (catalog.Catalog, error) { return testCatalog(), nil }
	f.refreshAtStart = true
	f = f.start(t)
	f.model.Update(f.model.refreshAtStartCommand()())
	if f.model.message != "" {
		t.Fatalf("nothing changed, so nothing should be announced: %q", f.model.message)
	}
}

func TestAFailedRefreshAtStartKeepsTheCatalogAndSaysHowToRetry(t *testing.T) {
	f := newFixture(t, `{}`)
	f.refresh = func() (catalog.Catalog, error) { return catalog.Catalog{}, errors.New("no route to host") }
	f.refreshAtStart = true
	f = f.start(t)
	f.model.Update(f.model.refreshAtStartCommand()())
	if f.model.messageIsError || !strings.Contains(f.model.message, "U") || !strings.Contains(f.model.message, "no route to host") {
		t.Fatalf("message %q (error style %v)", f.model.message, f.model.messageIsError)
	}
	openTool(t, f.model, "Bash")
}

func TestHelpExplainsTools(t *testing.T) {
	f := startFixture(t, `{}`)
	press(f.model, "?")
	help := screen(f.model)
	for _, expected := range []string{"permissions.deny", "5 tools"} {
		if !strings.Contains(help, expected) {
			t.Errorf("help lacks %q:\n%s", expected, help)
		}
	}
	press(f.model, "esc")
	selectSection(t, f.model, toolsTitle)
	if hints := screen(f.model); !strings.Contains(hints, "enter disable or enable") {
		t.Fatalf("the hint line should explain the Tools keys:\n%s", hints)
	}
}
