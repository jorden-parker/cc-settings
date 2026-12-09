package catalog

import (
	"sort"
	"strings"
)

type Drift struct {
	SettingsAdded   []string
	SettingsRemoved []string
	SettingsChanged []string
	EnvVarsAdded    []string
	EnvVarsRemoved  []string
	ToolsAdded      []string
	ToolsRemoved    []string
	ToolsChanged    []string
}

func compareEntries[Entry any](previous, current []Entry, name, facts func(Entry) string) (added, removed, changed []string) {
	previousFacts := map[string]string{}
	for _, entry := range previous {
		previousFacts[name(entry)] = facts(entry)
	}
	stillListed := map[string]bool{}
	for _, entry := range current {
		stillListed[name(entry)] = true
		before, existed := previousFacts[name(entry)]
		switch {
		case !existed:
			added = append(added, name(entry))
		case before != facts(entry):
			changed = append(changed, name(entry))
		}
	}
	for _, entry := range previous {
		if !stillListed[name(entry)] {
			removed = append(removed, name(entry))
		}
	}
	sort.Strings(added)
	sort.Strings(removed)
	sort.Strings(changed)
	return added, removed, changed
}

func settingFacts(setting Setting) string {
	values := make([]string, len(setting.Options))
	for index, option := range setting.Options {
		values[index] = option.Value
	}
	removed := ""
	if setting.Removed {
		removed = "removed"
	}
	return strings.Join([]string{string(setting.Kind), setting.Scope, strings.Join(values, "|"), removed}, "\x00")
}

func Compare(previous, current Catalog) Drift {
	var drift Drift
	drift.SettingsAdded, drift.SettingsRemoved, drift.SettingsChanged = compareEntries(previous.Settings, current.Settings,
		func(setting Setting) string { return setting.Key }, settingFacts)
	drift.EnvVarsAdded, drift.EnvVarsRemoved, _ = compareEntries(previous.EnvVars, current.EnvVars,
		func(variable EnvVar) string { return variable.Name }, func(EnvVar) string { return "" })
	drift.ToolsAdded, drift.ToolsRemoved, drift.ToolsChanged = compareEntries(previous.Tools, current.Tools,
		func(tool Tool) string { return tool.Name },
		func(tool Tool) string {
			if tool.Removed {
				return "removed"
			}
			return ""
		})
	return drift
}

func (d Drift) groups() []struct {
	label string
	names []string
} {
	return []struct {
		label string
		names []string
	}{
		{"new settings", d.SettingsAdded},
		{"settings no longer documented", d.SettingsRemoved},
		{"settings whose type, values or scope changed", d.SettingsChanged},
		{"new environment variables", d.EnvVarsAdded},
		{"environment variables no longer documented", d.EnvVarsRemoved},
		{"new tools", d.ToolsAdded},
		{"tools no longer documented", d.ToolsRemoved},
		{"tools now marked removed or restored", d.ToolsChanged},
	}
}

func (d Drift) IsEmpty() bool {
	for _, group := range d.groups() {
		if len(group.names) > 0 {
			return false
		}
	}
	return true
}

func (d Drift) Lines() []string {
	var lines []string
	for _, group := range d.groups() {
		if len(group.names) > 0 {
			lines = append(lines, group.label+": "+strings.Join(group.names, ", "))
		}
	}
	return lines
}
