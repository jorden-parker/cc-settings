package tui

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/jorden-parker/cc-settings/internal/catalog"
	"github.com/jorden-parker/cc-settings/internal/settings"
)

func rulesIn(t *testing.T, m *Model, scope settings.Scope, list string) []string {
	t.Helper()
	value, isSet := m.store.Value(scope, []string{"permissions", list})
	if !isSet {
		return nil
	}
	rules, isStringList := stringItems(value)
	if !isStringList {
		t.Fatalf("permissions.%s is not a list of strings: %#v", list, value)
	}
	return rules
}

func assertRules(t *testing.T, m *Model, scope settings.Scope, list string, want ...string) {
	t.Helper()
	if got := rulesIn(t, m, scope, list); !reflect.DeepEqual(got, want) {
		t.Fatalf("permissions.%s in %s is %v, want %v", list, scope.Name(), got, want)
	}
}

func selectedLine(m *Model) string {
	for _, line := range strings.Split(screen(m), "\n") {
		if _, afterMarker, found := strings.Cut(line, "▸ "); found {
			return afterMarker
		}
	}
	return ""
}

func openTool(t *testing.T, m *Model, name string) {
	t.Helper()
	selectSection(t, m, "Tools")
	selectRow(t, m, name)
}

func setTool(t *testing.T, m *Model, name, permission string) {
	t.Helper()
	selectRow(t, m, name)
	press(m, "enter")
	choosePickerOption(t, m, permission)
}

func TestToolsSectionListsItsSettingsThenEveryDocumentedTool(t *testing.T) {
	f := startFixture(t, `{}`)
	selectSection(t, f.model, "Tools")
	var labels []string
	for _, listed := range f.model.rows {
		labels = append(labels, listed.label)
	}
	want := []string{"disableMobileSimulatorTools", "Bash", "EndConversation", "Read", "TaskOutput", "WebFetch"}
	if !reflect.DeepEqual(labels, want) {
		t.Fatalf("rows %v, want %v", labels, want)
	}
	selectRow(t, f.model, "TaskOutput")
	if line := selectedLine(f.model); !strings.Contains(line, "·") || !strings.Contains(line, "removed") {
		t.Fatalf("an unset tool shows the same dot as an unset setting, and a removed tool is tagged: %q", line)
	}
	selectRow(t, f.model, "WebFetch")
	detail := screen(f.model)
	for _, expected := range []string{"such as a changelog page", "Permission required: Yes", "Not set in any settings file", "deny: ", "permissions.deny", "docs/en/tools-reference"} {
		if !strings.Contains(detail, expected) {
			t.Errorf("the detail pane lacks %q:\n%s", expected, detail)
		}
	}
}

func TestACatalogWithoutAToolsTopicStillGetsAToolsSection(t *testing.T) {
	f := newFixture(t, `{}`)
	f.refresh = func() (catalog.Catalog, error) {
		refreshed := testCatalog()
		refreshed.Topics = []string{"Model and responses", "Permission settings"}
		return refreshed, nil
	}
	f.refreshAtStart = true
	f = f.start(t)
	f.model.Update(f.model.refreshAtStartCommand()())
	openTool(t, f.model, "Bash")
	sectionsNamedTools := 0
	for _, listed := range f.model.sections {
		if listed.title == "Tools" {
			sectionsNamedTools++
		}
	}
	if sectionsNamedTools != 1 {
		t.Fatalf("expected one Tools section, found %d", sectionsNamedTools)
	}
}

func TestDenyingAToolAddsItsBareNameToPermissionsDeny(t *testing.T) {
	f := startFixture(t, `{"permissions": {"deny": ["Read(./.env)"]}}`)
	openTool(t, f.model, "Bash")
	press(f.model, "enter")
	picker := screen(f.model)
	for _, expected := range []string{"deny", "ask", "allow", "Unset", "never sees it"} {
		if !strings.Contains(picker, expected) {
			t.Fatalf("the picker lacks %q:\n%s", expected, picker)
		}
	}
	choosePickerOption(t, f.model, "deny")
	assertRules(t, f.model, settings.ScopeUser, "deny", "Read(./.env)", "Bash")
	if line := selectedLine(f.model); !strings.Contains(line, "deny") || !strings.Contains(line, "●") {
		t.Fatalf("the row should read deny and unsaved: %q", line)
	}
	if !strings.Contains(f.model.message, "Set Bash to deny in User settings") {
		t.Fatalf("message %q", f.model.message)
	}
	press(f.model, "ctrl+s")
	if saved := fileBytes(t, f.userPath); !strings.Contains(saved, `"Bash"`) || !strings.Contains(saved, `"Read(./.env)"`) {
		t.Fatalf("saved file: %s", saved)
	}
	if strings.Contains(selectedLine(f.model), "●") {
		t.Fatal("a saved tool is no longer marked unsaved")
	}
}

func TestAskAndAllowLiveInTheirOwnListsAndAToolHasOneRule(t *testing.T) {
	f := startFixture(t, `{"permissions": {"allow": ["Read", "Bash(npm test)"]}}`)
	openTool(t, f.model, "Read")
	if line := selectedLine(f.model); !strings.Contains(line, "allow") {
		t.Fatalf("a bare name in permissions.allow shows as allow: %q", line)
	}
	setTool(t, f.model, "Read", "ask")
	assertRules(t, f.model, settings.ScopeUser, "allow", "Bash(npm test)")
	assertRules(t, f.model, settings.ScopeUser, "ask", "Read")
	setTool(t, f.model, "Read", "deny")
	assertRules(t, f.model, settings.ScopeUser, "ask")
	assertRules(t, f.model, settings.ScopeUser, "deny", "Read")
	setTool(t, f.model, "Read", "Unset")
	assertRules(t, f.model, settings.ScopeUser, "deny")
	assertRules(t, f.model, settings.ScopeUser, "allow", "Bash(npm test)")
	if line := selectedLine(f.model); !strings.Contains(line, "·") {
		t.Fatalf("row %q", line)
	}
}

func TestSettingAToolBackLeavesNothingToSave(t *testing.T) {
	f := startFixture(t, `{"permissions": {"deny": ["WebFetch", "Read(./.env)", "Bash"]}}`)
	openTool(t, f.model, "WebFetch")
	press(f.model, "x")
	assertRules(t, f.model, settings.ScopeUser, "deny", "Read(./.env)", "Bash")
	setTool(t, f.model, "WebFetch", "deny")
	assertRules(t, f.model, settings.ScopeUser, "deny", "WebFetch", "Read(./.env)", "Bash")
	if f.model.store.PendingCount() != 0 {
		t.Fatalf("unsetting and setting again must restore the saved list: %d pending", f.model.store.PendingCount())
	}
}

func TestUnsettingTheOnlyRuleRemovesTheEmptyList(t *testing.T) {
	f := startFixture(t, `{"model": "opus", "permissions": {"deny": ["Bash"]}}`)
	openTool(t, f.model, "Bash")
	press(f.model, "x")
	if _, isSet := f.model.store.Value(settings.ScopeUser, []string{"permissions", "deny"}); isSet {
		t.Fatal("an empty deny list should be removed, not left behind")
	}
	if !strings.Contains(f.model.message, "Unset Bash in User settings") {
		t.Fatalf("message %q", f.model.message)
	}
	press(f.model, "x")
	if !strings.Contains(f.model.message, "Bash is not set in User settings") {
		t.Fatalf("message %q", f.model.message)
	}
	press(f.model, "ctrl+s")
	if saved := fileBytes(t, f.userPath); strings.Contains(saved, "permissions") || !strings.Contains(saved, "opus") {
		t.Fatalf("saved file: %s", saved)
	}
}

func TestWholeToolRulesCountAndRulesForPartOfAToolDoNot(t *testing.T) {
	f := startFixture(t, `{"permissions": {"deny": ["Bash(rm *)", "WebFetch(*)", "Read(./.env)"]}}`)
	openTool(t, f.model, "Bash")
	if line := selectedLine(f.model); strings.Contains(line, "deny") {
		t.Fatalf("a rule for some commands is not a rule for the tool: %q", line)
	}
	selectRow(t, f.model, "WebFetch")
	if line := selectedLine(f.model); !strings.Contains(line, "deny") {
		t.Fatalf("WebFetch(*) denies the whole tool: %q", line)
	}
	press(f.model, "x")
	assertRules(t, f.model, settings.ScopeUser, "deny", "Bash(rm *)", "Read(./.env)")
}

func TestAToolSetInAnotherFileShowsWhereAndWhichRuleWins(t *testing.T) {
	f := startFixture(t, `{"permissions": {"deny": ["WebFetch"]}}`)
	press(f.model, "2")
	openTool(t, f.model, "WebFetch")
	if line := selectedLine(f.model); !strings.Contains(line, "deny") || !strings.Contains(line, "← User") {
		t.Fatalf("the row should show the value another file sets, like any setting: %q", line)
	}
	setTool(t, f.model, "WebFetch", "allow")
	assertRules(t, f.model, settings.ScopeProject, "allow", "WebFetch")
	assertRules(t, f.model, settings.ScopeUser, "deny", "WebFetch")
	if !strings.Contains(f.model.message, "User") || !strings.Contains(f.model.message, "deny") {
		t.Fatalf("the message should say user settings still deny the tool: %q", f.model.message)
	}
	if detail := screen(f.model); !strings.Contains(detail, "User: deny") || !strings.Contains(detail, "Project: allow") || !strings.Contains(detail, "deny wins") {
		t.Fatalf("detail pane:\n%s", detail)
	}
}

func TestAPatternRuleCoversEveryToolItMatches(t *testing.T) {
	f := startFixture(t, `{"permissions": {"deny": ["*"]}}`)
	openTool(t, f.model, "Bash")
	if line := selectedLine(f.model); !strings.Contains(line, "deny") || !strings.Contains(line, "← rule *") {
		t.Fatalf("the row should name the pattern that covers it: %q", line)
	}
	selectRow(t, f.model, "*")
	press(f.model, "x")
	assertRules(t, f.model, settings.ScopeUser, "deny")
	selectRow(t, f.model, "Bash")
	if strings.Contains(selectedLine(f.model), "deny") {
		t.Fatalf("removing the pattern frees the tools it covered: %q", selectedLine(f.model))
	}
}

func TestRulesForToolsOutsideTheReferenceAreListedAndCanBeAdded(t *testing.T) {
	f := startFixture(t, `{"permissions": {"deny": ["mcp__github__create_issue"]}}`)
	openTool(t, f.model, "mcp__github__create_issue")
	if line := selectedLine(f.model); !strings.Contains(line, "deny") {
		t.Fatalf("row %q", line)
	}
	for _, refused := range []string{"Bash(rm *)=deny", "mcp__slack", "mcp__slack=never", "mcp__*=allow"} {
		press(f.model, "a")
		typeText(f.model, refused)
		press(f.model, "enter")
		if f.model.editor == nil {
			t.Fatalf("%q should be refused and the input stay open", refused)
		}
		press(f.model, "esc")
	}
	press(f.model, "a")
	typeText(f.model, "mcp__slack=ask")
	press(f.model, "enter")
	assertRules(t, f.model, settings.ScopeUser, "ask", "mcp__slack")
	if current, _ := f.model.currentRow(); current.label != "mcp__slack" {
		t.Fatalf("the new rule should be selected, got %q", current.label)
	}
	press(f.model, "x")
	assertRules(t, f.model, settings.ScopeUser, "ask")
	selectRow(t, f.model, "mcp__github__create_issue")
	press(f.model, "x")
	selectRow(t, f.model, "mcp__github__create_issue")
	if line := selectedLine(f.model); !strings.Contains(line, "·") || !strings.Contains(line, "●") {
		t.Fatalf("an unset rule stays listed until it is saved, so it can be reverted: %q", line)
	}
	press(f.model, "u")
	assertRules(t, f.model, settings.ScopeUser, "deny", "mcp__github__create_issue")
}

func TestRevertingAToolLeavesOtherToolChangesAlone(t *testing.T) {
	f := startFixture(t, `{"permissions": {"deny": ["WebFetch"]}}`)
	selectSection(t, f.model, "Tools")
	setTool(t, f.model, "Bash", "deny")
	setTool(t, f.model, "Read", "ask")
	selectRow(t, f.model, "WebFetch")
	press(f.model, "x")
	assertRules(t, f.model, settings.ScopeUser, "deny", "Bash")
	selectRow(t, f.model, "Bash")
	press(f.model, "u")
	assertRules(t, f.model, settings.ScopeUser, "deny")
	assertRules(t, f.model, settings.ScopeUser, "ask", "Read")
	selectRow(t, f.model, "WebFetch")
	press(f.model, "u")
	assertRules(t, f.model, settings.ScopeUser, "deny", "WebFetch")
	selectRow(t, f.model, "Read")
	press(f.model, "u")
	assertRules(t, f.model, settings.ScopeUser, "ask")
	if f.model.store.PendingCount() != 0 {
		t.Fatalf("every change was reverted, yet %d pending", f.model.store.PendingCount())
	}
}

func TestManagedToolRulesCannotBeEdited(t *testing.T) {
	f := startFixture(t, `{}`)
	press(f.model, "4")
	openTool(t, f.model, "Bash")
	press(f.model, "enter")
	if !f.model.messageIsError || f.model.editor != nil || f.model.store.PendingCount() != 0 {
		t.Fatalf("managed settings are read-only: %q", f.model.message)
	}
}

func TestARuleListThatIsNotAListIsLeftAlone(t *testing.T) {
	f := startFixture(t, `{"permissions": {"ask": "Bash"}}`)
	selectSection(t, f.model, "Tools")
	setTool(t, f.model, "Read", "deny")
	if !f.model.messageIsError || !strings.Contains(f.model.message, "permissions.ask") || f.model.store.PendingCount() != 0 {
		t.Fatalf("a malformed list must not be overwritten: %q", f.model.message)
	}
}

func TestSearchFindsToolsAndEditsThemInPlace(t *testing.T) {
	f := startFixture(t, `{}`)
	press(f.model, "/")
	typeText(f.model, "changelog")
	press(f.model, "enter")
	if current, ok := f.model.currentRow(); !ok || current.label != "WebFetch" {
		t.Fatalf("searching a word from a tool description should find the tool, got %+v", current)
	}
	press(f.model, "enter")
	choosePickerOption(t, f.model, "deny")
	assertRules(t, f.model, settings.ScopeUser, "deny", "WebFetch")
}

func TestSidebarCountsTheToolsSetInTheActiveFile(t *testing.T) {
	f := startFixture(t, `{"permissions": {"deny": ["Bash", "Read(./.env)"], "allow": ["Read", "Bash(npm test)"]}}`)
	if view := screen(f.model); !strings.Contains(view, "Tools 2") {
		t.Fatalf("the sidebar should count two tools with a rule:\n%s", view)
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
	f, namedPath := startFixtureWithNamedFile(t, `{"permissions": {"deny": ["Read(./.env)"], "allow": ["WebFetch"]}}`, `{"permissions": {"deny": ["WebFetch"]}}`)
	named := settings.FileScope(namedPath)
	openTool(t, f.model, "WebFetch")
	press(f.model, "A")
	question := screen(f.model)
	for _, expected := range []string{"Set WebFetch to deny in all 2 configs?", ".claude/settings.json", "loco/claude-code/settings.json", "Press y to apply"} {
		if !strings.Contains(question, expected) {
			t.Fatalf("the question lacks %q:\n%s", expected, question)
		}
	}
	if f.model.store.PendingCount() != 0 {
		t.Fatal("asking must change nothing")
	}
	press(f.model, "y")
	assertRules(t, f.model, settings.ScopeUser, "deny", "Read(./.env)", "WebFetch")
	assertRules(t, f.model, settings.ScopeUser, "allow")
	assertRules(t, f.model, named, "deny", "WebFetch")
	selectRow(t, f.model, "Bash")
	press(f.model, "A")
	if f.model.editor != nil || !strings.Contains(f.model.message, "Bash is not set") {
		t.Fatalf("an unset tool has no value to apply, as with any setting: %q", f.model.message)
	}
}

func TestToolsSectionFitsTheTerminal(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {58, 16}, {200, 60}} {
		f := startFixture(t, `{"permissions": {"deny": ["Bash", "mcp__github__*"]}}`)
		f.model.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		openTool(t, f.model, "WebFetch")
		assertFits(t, f.model, size[0], size[1], "tools")
		press(f.model, "enter")
		assertFits(t, f.model, size[0], size[1], "tool picker")
		press(f.model, "esc", "a")
		assertFits(t, f.model, size[0], size[1], "adding a tool rule")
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
	selectSection(t, f.model, "Tools")
	if hints := screen(f.model); !strings.Contains(hints, "enter edit") || !strings.Contains(hints, "x unset") {
		t.Fatalf("tools use the same keys as every other setting:\n%s", hints)
	}
}

func TestDenyingAnAllowedToolTakesItOutOfPermissionsAllow(t *testing.T) {
	f := startFixture(t, `{"permissions": {"allow": ["Bash", "WebFetch(*)", "mcp__github__create_issue", "Read(./notes/**)"]}}`)
	openTool(t, f.model, "Bash")
	setTool(t, f.model, "Bash", "deny")
	setTool(t, f.model, "WebFetch", "deny")
	press(f.model, "a")
	typeText(f.model, "mcp__github__create_issue=deny")
	press(f.model, "enter")
	assertRules(t, f.model, settings.ScopeUser, "allow", "Read(./notes/**)")
	assertRules(t, f.model, settings.ScopeUser, "deny", "Bash", "WebFetch", "mcp__github__create_issue")
	press(f.model, "ctrl+s")
	saved := fileBytes(t, f.userPath)
	_, allowAndAfter, _ := strings.Cut(saved, `"allow"`)
	allowList, _, _ := strings.Cut(allowAndAfter, "]")
	for _, denied := range []string{"Bash", "WebFetch", "mcp__github__create_issue"} {
		if strings.Contains(allowList, denied) {
			t.Fatalf("%s is denied, so the saved allow list must not keep it: %s", denied, saved)
		}
	}
}

func TestDenyingTheLastAllowedToolRemovesTheAllowList(t *testing.T) {
	f := startFixture(t, `{"permissions": {"allow": ["Bash"]}}`)
	openTool(t, f.model, "Bash")
	setTool(t, f.model, "Bash", "deny")
	press(f.model, "ctrl+s")
	if saved := fileBytes(t, f.userPath); strings.Contains(saved, "allow") || !strings.Contains(saved, `"Bash"`) {
		t.Fatalf("saved file: %s", saved)
	}
}

func TestAToolSavedAsBothDeniedAndAllowedLosesItsAllowRuleWhenDeniedAgain(t *testing.T) {
	f := startFixture(t, `{"permissions": {"deny": ["Bash"], "allow": ["Bash", "Read"]}}`)
	openTool(t, f.model, "Bash")
	setTool(t, f.model, "Bash", "deny")
	assertRules(t, f.model, settings.ScopeUser, "deny", "Bash")
	assertRules(t, f.model, settings.ScopeUser, "allow", "Read")
}

func TestDenyingAToolAlsoRemovesAllowRulesForPartOfIt(t *testing.T) {
	f := startFixture(t, `{"permissions": {"allow": ["Bash(npm test)", "Read(./notes/**)", "Bash(git status)", "Bash"], "ask": ["Bash(git push *)"], "deny": ["Bash(rm *)"]}}`)
	openTool(t, f.model, "Bash")
	setTool(t, f.model, "Bash", "ask")
	assertRules(t, f.model, settings.ScopeUser, "allow", "Bash(npm test)", "Read(./notes/**)", "Bash(git status)")
	setTool(t, f.model, "Bash", "deny")
	assertRules(t, f.model, settings.ScopeUser, "allow", "Read(./notes/**)")
	assertRules(t, f.model, settings.ScopeUser, "ask", "Bash(git push *)")
	assertRules(t, f.model, settings.ScopeUser, "deny", "Bash(rm *)", "Bash")
	if !strings.Contains(f.model.message, "Removed 2 rules for Bash from permissions.allow") {
		t.Fatalf("the message should say which allow rules went: %q", f.model.message)
	}
	press(f.model, "u")
	assertRules(t, f.model, settings.ScopeUser, "allow", "Bash(npm test)", "Read(./notes/**)", "Bash(git status)", "Bash")
	if f.model.store.PendingCount() != 0 {
		t.Fatalf("reverting the tool must bring its allow rules back: %d pending", f.model.store.PendingCount())
	}
}

func TestADeniedToolSavedWithAllowRulesForPartOfItIsTidiedWhenDeniedAgain(t *testing.T) {
	f := startFixture(t, `{"permissions": {"deny": ["Bash"], "allow": ["Bash(npm test)", "Read"]}}`)
	openTool(t, f.model, "Bash")
	setTool(t, f.model, "Bash", "deny")
	assertRules(t, f.model, settings.ScopeUser, "allow", "Read")
	if line := selectedLine(f.model); !strings.Contains(line, "●") {
		t.Fatalf("the row has a change that u can revert, so it is marked unsaved: %q", line)
	}
	press(f.model, "u")
	assertRules(t, f.model, settings.ScopeUser, "allow", "Bash(npm test)", "Read")
	if f.model.store.PendingCount() != 0 {
		t.Fatalf("%d pending after the revert", f.model.store.PendingCount())
	}
}

func TestDenyingAToolOffersToRemoveItFromAllowInTheOtherSettingsFiles(t *testing.T) {
	built := newFixture(t, `{"permissions": {"allow": ["Read"]}}`)
	localPath := filepath.Join(built.project, ".claude", "settings.local.json")
	if err := os.MkdirAll(filepath.Dir(localPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(localPath, []byte(`{"permissions": {"allow": ["WebFetch", "WebFetch(domain:example.com)", "Read"]}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	f := built.start(t)
	openTool(t, f.model, "WebFetch")
	setTool(t, f.model, "WebFetch", "ask")
	if f.model.editor != nil {
		t.Fatal("only deny offers to tidy the other files")
	}
	setTool(t, f.model, "WebFetch", "deny")
	question := screen(f.model)
	for _, expected := range []string{"Also remove WebFetch from permissions.allow in Local?", ".claude/settings.local.json", "Press y to apply"} {
		if !strings.Contains(question, expected) {
			t.Fatalf("the question lacks %q:\n%s", expected, question)
		}
	}
	press(f.model, "n")
	assertRules(t, f.model, settings.ScopeLocal, "allow", "WebFetch", "WebFetch(domain:example.com)", "Read")
	assertRules(t, f.model, settings.ScopeUser, "deny", "WebFetch")
	if !strings.Contains(f.model.message, "Kept WebFetch in permissions.allow in Local") || !strings.Contains(f.model.message, "deny in User settings") {
		t.Fatalf("declining keeps the deny and says so: %q", f.model.message)
	}
	setTool(t, f.model, "WebFetch", "deny")
	press(f.model, "y")
	assertRules(t, f.model, settings.ScopeLocal, "allow", "Read")
	assertRules(t, f.model, settings.ScopeUser, "allow", "Read")
	if !strings.Contains(f.model.message, "Removed WebFetch from permissions.allow in Local") {
		t.Fatalf("message %q", f.model.message)
	}
	press(f.model, "ctrl+s")
	if saved := fileBytes(t, localPath); strings.Contains(saved, "WebFetch") || !strings.Contains(saved, `"Read"`) {
		t.Fatalf("saved local file: %s", saved)
	}
	if saved := fileBytes(t, f.userPath); !strings.Contains(saved, `"WebFetch"`) {
		t.Fatalf("saved user file: %s", saved)
	}
}

func TestAddingADenyRuleTidiesAllowTheSameWay(t *testing.T) {
	f := startFixture(t, `{"permissions": {"allow": ["mcp__github__create_issue(*)", "Agent(Explore)"]}}`)
	selectSection(t, f.model, "Tools")
	press(f.model, "a")
	typeText(f.model, "Agent=deny")
	press(f.model, "enter")
	assertRules(t, f.model, settings.ScopeUser, "allow", "mcp__github__create_issue(*)")
	assertRules(t, f.model, settings.ScopeUser, "deny", "Agent")
	if !strings.Contains(f.model.message, "Removed 1 rule for Agent from permissions.allow") {
		t.Fatalf("message %q", f.model.message)
	}
}
