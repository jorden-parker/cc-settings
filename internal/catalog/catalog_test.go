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

func TestDiffListsAddedAndRemovedKeys(t *testing.T) {
	previous := Catalog{Settings: []Setting{{Key: "kept"}, {Key: "dropped"}}}
	current := Catalog{Settings: []Setting{{Key: "kept"}, {Key: "brandNew"}, {Key: "alsoNew"}}}
	added, removed := Diff(previous, current)
	if !reflect.DeepEqual(added, []string{"alsoNew", "brandNew"}) || !reflect.DeepEqual(removed, []string{"dropped"}) {
		t.Fatalf("added %v removed %v", added, removed)
	}
}
