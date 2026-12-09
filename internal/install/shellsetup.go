package install

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

type CompletionSetup struct {
	Shell   string
	File    string
	Profile string
}

type Removal struct {
	File  string
	Lines int
}

func fishCompletionFile(environment Environment) string {
	return filepath.Join(environment.FishConfigDirectory, "completions", "cc-settings.fish")
}

func zshCompletionFile(environment Environment) string {
	return filepath.Join(environment.DataDirectory, "cc-settings", "completion.zsh")
}

func bashCompletionFile(environment Environment) string {
	return filepath.Join(environment.DataDirectory, "bash-completion", "completions", "cc-settings")
}

func completionFiles(environment Environment) []string {
	return []string{fishCompletionFile(environment), zshCompletionFile(environment), bashCompletionFile(environment)}
}

func writeScript(file, content string) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	return os.WriteFile(file, []byte(content), 0o644)
}

func InstallCompletions(environment Environment, script func(shell string) (string, error)) ([]CompletionSetup, error) {
	var setups []CompletionSetup
	write := func(shell, file string) error {
		content, err := script(shell)
		if err != nil {
			return err
		}
		return writeScript(file, content)
	}
	if usesFish(environment) {
		file := fishCompletionFile(environment)
		if err := write("fish", file); err != nil {
			return setups, err
		}
		setups = append(setups, CompletionSetup{Shell: "fish", File: file})
	}
	if profile := zshProfile(environment); profile != "" {
		file := zshCompletionFile(environment)
		if err := write("zsh", file); err != nil {
			return setups, err
		}
		quoted := shellQuoted(file)
		changed, err := appendLineOnce(profile, "[ -r "+quoted+" ] && source "+quoted+" "+profileMarker, containsText(file))
		if err != nil {
			return setups, err
		}
		setup := CompletionSetup{Shell: "zsh", File: file}
		if changed {
			setup.Profile = profile
		}
		setups = append(setups, setup)
	}
	if bashProfile(environment) != "" {
		file := bashCompletionFile(environment)
		if err := write("bash", file); err != nil {
			return setups, err
		}
		setups = append(setups, CompletionSetup{Shell: "bash", File: file})
	}
	return setups, nil
}

func CompletionsInstalled(environment Environment) bool {
	for _, file := range completionFiles(environment) {
		if fileExists(file) {
			return true
		}
	}
	return false
}

func removeFile(file string) (bool, error) {
	err := os.Remove(file)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

func removeMarkedLines(file string) (int, error) {
	existing, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	var kept []string
	removed := 0
	for _, line := range strings.SplitAfter(string(existing), "\n") {
		if strings.HasSuffix(strings.TrimSpace(line), profileMarker) {
			removed++
			continue
		}
		kept = append(kept, line)
	}
	if removed == 0 {
		return 0, nil
	}
	remaining := strings.Join(kept, "")
	if strings.TrimSpace(remaining) == "" {
		return removed, os.Remove(file)
	}
	info, err := os.Stat(file)
	if err != nil {
		return 0, err
	}
	return removed, os.WriteFile(file, []byte(remaining), info.Mode().Perm())
}

func RemoveShellSetup(environment Environment) ([]Removal, error) {
	var removals []Removal
	var failures []error
	ownFiles := append([]string{fishPathFile(environment)}, completionFiles(environment)...)
	for _, file := range ownFiles {
		removed, err := removeFile(file)
		if err != nil {
			failures = append(failures, err)
		}
		if removed {
			removals = append(removals, Removal{File: file})
		}
	}
	os.Remove(filepath.Dir(zshCompletionFile(environment)))
	profiles := append([]string{filepath.Join(environment.ZshDirectory, ".zshrc")}, bashProfileCandidates(environment)...)
	for _, profile := range profiles {
		lines, err := removeMarkedLines(profile)
		if err != nil {
			failures = append(failures, err)
			continue
		}
		if lines > 0 {
			removals = append(removals, Removal{File: profile, Lines: lines})
		}
	}
	return removals, errors.Join(failures...)
}

func AllOnPath(environment Environment, name string) []string {
	var found []string
	seen := map[string]bool{}
	for _, entry := range environment.PathEntries {
		if entry == "" {
			continue
		}
		candidate := filepath.Join(entry, name)
		if seen[candidate] {
			continue
		}
		seen[candidate] = true
		if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() {
			found = append(found, candidate)
		}
	}
	return found
}
