package catalog

import "testing"

func TestEmbeddedCatalogCoversTheDocumentedSettings(t *testing.T) {
	embedded := Embedded()
	if len(embedded.Settings) < 240 {
		t.Fatalf("embedded catalog holds only %d settings", len(embedded.Settings))
	}
	if len(embedded.EnvVars) < 300 {
		t.Fatalf("embedded catalog holds only %d environment variables", len(embedded.EnvVars))
	}
	if len(embedded.Topics) < 15 {
		t.Fatalf("embedded catalog holds only %d topics", len(embedded.Topics))
	}
	expectedKinds := map[string]Kind{
		"model":                   KindString,
		"alwaysThinkingEnabled":   KindBoolean,
		"effortLevel":             KindEnum,
		"permissions.defaultMode": KindEnum,
		"permissions.allow":       KindStringList,
		"cleanupPeriodDays":       KindNumber,
		"statusLine":              KindJSON,
		"hooks":                   KindJSON,
		"env":                     KindJSON,
	}
	for key, want := range expectedKinds {
		setting, found := embedded.Setting(key)
		if !found {
			t.Errorf("%s missing", key)
			continue
		}
		if setting.Kind != want {
			t.Errorf("%s: kind %q want %q", key, setting.Kind, want)
		}
	}
	for _, setting := range embedded.Settings {
		if setting.Topic == "" || setting.Scope == "" || setting.Kind == "" {
			t.Errorf("%s is incomplete: %+v", setting.Key, setting)
		}
		if setting.Description != "" || setting.Example != "" {
			t.Errorf("%s: the embedded catalog must be the slim form", setting.Key)
		}
	}
}
