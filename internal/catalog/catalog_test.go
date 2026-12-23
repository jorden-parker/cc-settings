package catalog

import (
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func buildFixtureCatalog(t *testing.T) Catalog {
	t.Helper()
	built, err := Build(Sources{
		Reference: readFixture(t, "reference.md"),
		EnvVars:   readFixture(t, "envvars.md"),
		Schema:    readFixture(t, "schema.json"),
		Tools:     readFixture(t, "tools.md"),
	}, time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	return built
}

func settingNamed(t *testing.T, built Catalog, key string) Setting {
	t.Helper()
	setting, found := built.Setting(key)
	if !found {
		t.Fatalf("setting %q missing from catalog", key)
	}
	return setting
}

func TestBuildListsTopicsInDocumentOrder(t *testing.T) {
	built := buildFixtureCatalog(t)
	want := []string{"Model and responses", "Memory and context", "Enterprise and managed settings", "Global config settings", SchemaOnlyTopic}
	if !reflect.DeepEqual(built.Topics, want) {
		t.Fatalf("got %v", built.Topics)
	}
	if built.GeneratedAt != "2026-12-09T10:00:00Z" {
		t.Fatalf("got %q", built.GeneratedAt)
	}
}

func TestBooleanEntry(t *testing.T) {
	setting := settingNamed(t, buildFixtureCatalog(t), "alphaEnabled")
	if setting.Kind != KindBoolean {
		t.Fatalf("kind %q", setting.Kind)
	}
	if setting.Topic != "Model and responses" || setting.Scope != "Any file" {
		t.Fatalf("topic %q scope %q", setting.Topic, setting.Scope)
	}
	if setting.Summary != "Turn alpha off or on" {
		t.Fatalf("summary %q", setting.Summary)
	}
	wantDescription := "Turn alpha off for every session by setting this to false. Alpha is on by default.\n\nA second paragraph with bold text."
	if setting.Description != wantDescription {
		t.Fatalf("description %q", setting.Description)
	}
	wantOptions := []Option{{Value: "true", Description: "alpha stays on"}, {Value: "false", Description: "alpha is turned off"}}
	if !reflect.DeepEqual(setting.Options, wantOptions) {
		t.Fatalf("options %v", setting.Options)
	}
	if setting.Default != "unset, so alpha is on" {
		t.Fatalf("default %q", setting.Default)
	}
	if !strings.Contains(setting.Example, `"alphaEnabled": false`) {
		t.Fatalf("example %q", setting.Example)
	}
}

func TestEnumWithBulletedValues(t *testing.T) {
	setting := settingNamed(t, buildFixtureCatalog(t), "betaLevel")
	if setting.Kind != KindEnum {
		t.Fatalf("kind %q", setting.Kind)
	}
	want := []Option{{Value: "low", Description: "the least beta"}, {Value: "high", Description: "the most beta, see details"}}
	if !reflect.DeepEqual(setting.Options, want) {
		t.Fatalf("options %v", setting.Options)
	}
}

func TestEnumWithInlineValues(t *testing.T) {
	setting := settingNamed(t, buildFixtureCatalog(t), "delta.mode")
	if setting.Kind != KindEnum {
		t.Fatalf("kind %q", setting.Kind)
	}
	want := []Option{{Value: "eager"}, {Value: "lazy"}, {Value: "off"}}
	if !reflect.DeepEqual(setting.Options, want) {
		t.Fatalf("options %v", setting.Options)
	}
	if !reflect.DeepEqual(setting.Path(), []string{"delta", "mode"}) {
		t.Fatalf("path %v", setting.Path())
	}
}

func TestSchemaEnumUpgradesAStringAndPlainStringsStay(t *testing.T) {
	setting := settingNamed(t, buildFixtureCatalog(t), "etaCommand")
	if setting.Kind != KindEnum {
		t.Fatalf("schema enum should upgrade the kind, got %q", setting.Kind)
	}
	want := []Option{{Value: "one"}, {Value: "two"}}
	if !reflect.DeepEqual(setting.Options, want) {
		t.Fatalf("options %v", setting.Options)
	}
	theme := settingNamed(t, buildFixtureCatalog(t), "zetaTheme")
	if theme.Kind != KindString {
		t.Fatalf("kind %q", theme.Kind)
	}
}

func TestOtherKinds(t *testing.T) {
	built := buildFixtureCatalog(t)
	cases := map[string]Kind{
		"gammaPaths":   KindStringList,
		"delta":        KindJSON,
		"delta.limit":  KindNumber,
		"epsilonRules": KindJSON,
	}
	for key, want := range cases {
		if got := settingNamed(t, built, key).Kind; got != want {
			t.Errorf("%s: kind %q want %q", key, got, want)
		}
	}
}

func TestSchemaOnlyKeysAreAppended(t *testing.T) {
	built := buildFixtureCatalog(t)
	theta := settingNamed(t, built, "thetaCount")
	if theta.Topic != SchemaOnlyTopic || theta.Kind != KindNumber || theta.Scope != "Any file" {
		t.Fatalf("got %+v", theta)
	}
	if theta.Summary != "Count thetas." {
		t.Fatalf("summary %q", theta.Summary)
	}
	if got := settingNamed(t, built, "iotaList").Kind; got != KindStringList {
		t.Fatalf("iotaList kind %q", got)
	}
	if got := settingNamed(t, built, "kappaShape").Kind; got != KindJSON {
		t.Fatalf("kappaShape kind %q", got)
	}
	if _, found := built.Setting("$schema"); found {
		t.Fatal("$schema must not be listed as a setting")
	}
}

func TestEditableScopes(t *testing.T) {
	built := buildFixtureCatalog(t)
	cases := map[string][]string{
		"alphaEnabled": {"user", "project", "local"},
		"gammaPaths":   {"user", "local"},
		"delta.limit":  {"user"},
		"epsilonRules": nil,
		"zetaTheme":    nil,
	}
	for key, want := range cases {
		if got := settingNamed(t, built, key).EditableScopes(); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %v want %v", key, got, want)
		}
	}
}

func TestEnvVarsComeFromTheVariablesTableOnly(t *testing.T) {
	built := buildFixtureCatalog(t)
	if len(built.EnvVars) != 2 {
		t.Fatalf("got %d env vars: %+v", len(built.EnvVars), built.EnvVars)
	}
	first := built.EnvVars[0]
	if first.Name != "ALPHA_TIMEOUT_MS" || first.Summary != "Set the alpha timeout in milliseconds." {
		t.Fatalf("got %+v", first)
	}
	if first.Description != "Set the alpha timeout in milliseconds. Defaults to 1000. Requires v2.1.200 or later" {
		t.Fatalf("description %q", first.Description)
	}
}

func TestSlimDropsLongTextButKeepsFacts(t *testing.T) {
	slim := buildFixtureCatalog(t).Slim()
	alpha, _ := slim.Setting("alphaEnabled")
	if alpha.Description != "" || alpha.Example != "" {
		t.Fatalf("slim kept long text: %+v", alpha)
	}
	if alpha.Summary == "" || alpha.Kind != KindBoolean || alpha.Default == "" || len(alpha.Options) != 2 {
		t.Fatalf("slim lost facts: %+v", alpha)
	}
	if alpha.Options[0].Description != "" {
		t.Fatalf("slim kept option prose: %+v", alpha.Options)
	}
	if slim.EnvVars[0].Description != "" || slim.EnvVars[0].Summary == "" {
		t.Fatalf("env var slimming wrong: %+v", slim.EnvVars[0])
	}
	if !slim.IsSlim {
		t.Fatal("slim catalog should be marked")
	}
}

func TestBuildFailsWhenTheReferenceHasNoIndex(t *testing.T) {
	_, err := Build(Sources{Reference: []byte("# Something else\n\nNo table here.\n")}, time.Now())
	if err == nil {
		t.Fatal("expected an error for a page without a settings index")
	}
}

func TestDocsURL(t *testing.T) {
	setting := Setting{Key: "delta.mode"}
	if got := setting.DocsURL(); got != "https://code.claude.com/docs/en/settings-reference#delta-mode" {
		t.Fatalf("got %q", got)
	}
}

func TestEncodeDecodeRoundTrip(t *testing.T) {
	built := buildFixtureCatalog(t)
	decoded, err := Decode(built.Encode())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(built, decoded) {
		t.Fatal("catalog changed across encode and decode")
	}
}

func TestChooseNewerPrefersLaterGeneration(t *testing.T) {
	older := Catalog{GeneratedAt: "2026-01-01T00:00:00Z"}
	newer := Catalog{GeneratedAt: "2026-06-01T00:00:00Z"}
	if got := chooseNewer(older, &newer); got.GeneratedAt != newer.GeneratedAt {
		t.Fatalf("got %q", got.GeneratedAt)
	}
	if got := chooseNewer(newer, &older); got.GeneratedAt != newer.GeneratedAt {
		t.Fatalf("got %q", got.GeneratedAt)
	}
	if got := chooseNewer(older, nil); got.GeneratedAt != older.GeneratedAt {
		t.Fatalf("got %q", got.GeneratedAt)
	}
}

func TestKeysRemovedOnADateAreMarked(t *testing.T) {
	page := strings.Replace(string(readFixture(t, "reference.md")), "Removed in v", "Removed on December 7, 2026, after v", 1)
	built, err := Build(Sources{Reference: []byte(page)}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if legacy := settingNamed(t, built, "muLegacy"); !legacy.Removed {
		t.Fatalf("expected removed marker: %+v", legacy)
	}
}

func TestArrayMemberPseudoKeysAreLeftOut(t *testing.T) {
	built := buildFixtureCatalog(t)
	if _, found := built.Setting("lambdaLocks.one"); found {
		t.Fatal("an entry that documents an array member is not a settable key path")
	}
	parent := settingNamed(t, built, "lambdaLocks")
	if parent.Kind != KindStringList {
		t.Fatalf("parent kind %q", parent.Kind)
	}
}

func TestRemovedKeysAreMarked(t *testing.T) {
	built := buildFixtureCatalog(t)
	legacy := settingNamed(t, built, "muLegacy")
	if !legacy.Removed {
		t.Fatalf("expected removed marker: %+v", legacy)
	}
	if settingNamed(t, built, "alphaEnabled").Removed {
		t.Fatal("current keys must not be marked removed")
	}
	if slim, _ := built.Slim().Setting("muLegacy"); !slim.Removed {
		t.Fatal("slim catalog lost the removed marker")
	}
}

func TestInlineEnumValuesAreNotDuplicated(t *testing.T) {
	setting := settingNamed(t, buildFixtureCatalog(t), "nuCap")
	want := []Option{{Value: "low"}, {Value: "high"}, {Value: "max"}}
	if !reflect.DeepEqual(setting.Options, want) {
		t.Fatalf("options %v", setting.Options)
	}
}

func toolNamed(t *testing.T, built Catalog, name string) Tool {
	t.Helper()
	tool, found := built.Tool(name)
	if !found {
		t.Fatalf("tool %q missing from catalog", name)
	}
	return tool
}

func TestToolsComeFromTheToolTableOnly(t *testing.T) {
	built := buildFixtureCatalog(t)
	var names []string
	for _, tool := range built.Tools {
		names = append(names, tool.Name)
	}
	want := []string{"Agent", "Bash", "EnterWorktree", "propose_skills", "TaskOutput", "WebSearch"}
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("tools %v want %v", names, want)
	}
	agent := toolNamed(t, built, "Agent")
	if agent.Summary != "Spawns a subagent with its own context window to handle a task." {
		t.Fatalf("summary %q", agent.Summary)
	}
	if !strings.Contains(agent.Description, "See Agent tool behavior") || agent.Permission != "No" {
		t.Fatalf("agent %+v", agent)
	}
	if worktree := toolNamed(t, built, "EnterWorktree"); worktree.Permission != "Some worktrees" {
		t.Fatalf("permission %q", worktree.Permission)
	}
}

func TestRemovedToolsAreMarked(t *testing.T) {
	built := buildFixtureCatalog(t)
	if !toolNamed(t, built, "TaskOutput").Removed {
		t.Fatal("a tool the docs call removed must be marked")
	}
	if toolNamed(t, built, "Bash").Removed {
		t.Fatal("current tools must not be marked removed")
	}
}

func TestToolsAreReadFromATableWithoutAPermissionColumn(t *testing.T) {
	page := "| Tool | Description |\n| :- | :- |\n" +
		"| `Bash` | Executes shell commands. Accepts `a | b` pipes |\n" +
		"| `SendFeedback` | Removed on December 7, 2026. Previously drafted feedback reports |\n" +
		"\n| Rule format | Applies to | Details |\n| :- | :- | :- |\n| `NotATool` | WebSearch | No specifier |\n"
	built, err := Build(Sources{Reference: readFixture(t, "reference.md"), Tools: []byte(page)}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	want := []Tool{
		{Name: "Bash", Summary: "Executes shell commands.", Description: "Executes shell commands. Accepts a | b pipes"},
		{Name: "SendFeedback", Summary: "Removed on December 7, 2026.", Description: "Removed on December 7, 2026. Previously drafted feedback reports", Removed: true},
	}
	if !reflect.DeepEqual(built.Tools, want) {
		t.Fatalf("tools %+v\nwant  %+v", built.Tools, want)
	}
}

func TestSlimKeepsToolFactsWithoutLongText(t *testing.T) {
	slim := toolNamed(t, buildFixtureCatalog(t).Slim(), "TaskOutput")
	if slim.Description != "" {
		t.Fatalf("slim kept long text: %+v", slim)
	}
	if slim.Summary == "" || slim.Permission != "No" || !slim.Removed {
		t.Fatalf("slim lost facts: %+v", slim)
	}
}

func TestBuildFailsWhenTheToolsPageHasNoToolTable(t *testing.T) {
	_, err := Build(Sources{Reference: readFixture(t, "reference.md"), Tools: []byte("# Tools reference\n\nNo table here.\n")}, time.Now())
	if err == nil || !strings.Contains(err.Error(), "tool table") {
		t.Fatalf("expected a clear error, got %v", err)
	}
}

func TestChooseNewerKeepsTheBuiltInCatalogWhenTheCachedOneHasNoTools(t *testing.T) {
	builtIn := Catalog{GeneratedAt: "2026-01-01T00:00:00Z", Tools: []Tool{{Name: "Bash"}}}
	cachedByAnOlderRelease := Catalog{GeneratedAt: "2026-06-01T00:00:00Z"}
	if got := chooseNewer(builtIn, &cachedByAnOlderRelease); len(got.Tools) != 1 {
		t.Fatalf("a cached catalog without tools replaced the built-in one: %+v", got)
	}
	cachedWithTools := Catalog{GeneratedAt: "2026-06-01T00:00:00Z", Tools: []Tool{{Name: "Bash"}, {Name: "Read"}}}
	if got := chooseNewer(builtIn, &cachedWithTools); len(got.Tools) != 2 {
		t.Fatalf("a newer cached catalog with tools must win: %+v", got)
	}
}

func TestCompareListsWhatWasAddedRemovedAndChanged(t *testing.T) {
	previous := Catalog{
		Settings: []Setting{{Key: "kept", Kind: KindString, Scope: "Any file"}, {Key: "dropped"}, {Key: "retyped", Kind: KindString}, {Key: "reworded", Summary: "Old words."},
			{Key: "regrown", Kind: KindEnum, Options: []Option{{Value: "low"}}}},
		EnvVars: []EnvVar{{Name: "KEPT_VARIABLE"}, {Name: "DROPPED_VARIABLE"}},
		Tools:   []Tool{{Name: "Bash"}, {Name: "TaskOutput"}, {Name: "Dropped"}},
	}
	current := Catalog{
		Settings: []Setting{{Key: "kept", Kind: KindString, Scope: "Any file"}, {Key: "brandNew"}, {Key: "alsoNew"}, {Key: "retyped", Kind: KindBoolean}, {Key: "reworded", Summary: "New words."},
			{Key: "regrown", Kind: KindEnum, Options: []Option{{Value: "low"}, {Value: "high"}}}},
		EnvVars: []EnvVar{{Name: "KEPT_VARIABLE"}, {Name: "NEW_VARIABLE"}},
		Tools:   []Tool{{Name: "Bash"}, {Name: "TaskOutput", Removed: true}, {Name: "Workflow"}},
	}
	drift := Compare(previous, current)
	want := Drift{
		SettingsAdded:   []string{"alsoNew", "brandNew"},
		SettingsRemoved: []string{"dropped"},
		SettingsChanged: []string{"regrown", "retyped"},
		EnvVarsAdded:    []string{"NEW_VARIABLE"},
		EnvVarsRemoved:  []string{"DROPPED_VARIABLE"},
		ToolsAdded:      []string{"Workflow"},
		ToolsRemoved:    []string{"Dropped"},
		ToolsChanged:    []string{"TaskOutput"},
	}
	if !reflect.DeepEqual(drift, want) {
		t.Fatalf("drift %+v\nwant  %+v", drift, want)
	}
	if drift.IsEmpty() {
		t.Fatal("drift with entries must not be empty")
	}
	if !Compare(current, current).IsEmpty() {
		t.Fatal("a catalog does not drift from itself")
	}
	report := strings.Join(drift.Lines(), "\n")
	for _, expected := range []string{"new settings: alsoNew, brandNew", "settings no longer documented: dropped", "settings whose type, values or scope changed: regrown, retyped",
		"new environment variables: NEW_VARIABLE", "environment variables no longer documented: DROPPED_VARIABLE", "new tools: Workflow", "tools no longer documented: Dropped", "tools now marked removed or restored: TaskOutput"} {
		if !strings.Contains(report, expected) {
			t.Errorf("report misses %q:\n%s", expected, report)
		}
	}
}

func TestCatalogAgeDecidesWhenToReadTheDocsAgain(t *testing.T) {
	generated := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	built := Catalog{GeneratedAt: generated.Format(time.RFC3339)}
	if built.IsOlderThan(FreshFor, generated.Add(23*time.Hour)) {
		t.Fatal("a catalog read from the docs less than a day ago is still fresh")
	}
	if !built.IsOlderThan(FreshFor, generated.Add(25*time.Hour)) {
		t.Fatal("a catalog read from the docs more than a day ago is stale")
	}
	if !(Catalog{}).IsOlderThan(FreshFor, generated) {
		t.Fatal("a catalog without a date counts as stale")
	}
}
