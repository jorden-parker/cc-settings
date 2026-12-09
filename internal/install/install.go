package install

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

type Environment struct {
	Home                string
	PathEntries         []string
	Shell               string
	OperatingSystem     string
	GoBinDirectories    []string
	FishConfigDirectory string
	ZshDirectory        string
	DataDirectory       string
	Writable            func(directory string) bool
}

type ProfileChange struct {
	File string
	Line string
}

func Detect() Environment {
	home, _ := os.UserHomeDir()
	environment := Environment{
		Home:            home,
		PathEntries:     filepath.SplitList(os.Getenv("PATH")),
		Shell:           os.Getenv("SHELL"),
		OperatingSystem: runtime.GOOS,
		ZshDirectory:    os.Getenv("ZDOTDIR"),
		Writable:        canCreateFilesIn,
	}
	if environment.ZshDirectory == "" {
		environment.ZshDirectory = home
	}
	configHome := os.Getenv("XDG_CONFIG_HOME")
	if configHome == "" {
		configHome = filepath.Join(home, ".config")
	}
	environment.FishConfigDirectory = filepath.Join(configHome, "fish")
	environment.DataDirectory = os.Getenv("XDG_DATA_HOME")
	if environment.DataDirectory == "" {
		environment.DataDirectory = filepath.Join(home, ".local", "share")
	}
	if goBin := os.Getenv("GOBIN"); goBin != "" {
		environment.GoBinDirectories = append(environment.GoBinDirectories, goBin)
	}
	if goPath := filepath.SplitList(os.Getenv("GOPATH")); len(goPath) > 0 && goPath[0] != "" {
		environment.GoBinDirectories = append(environment.GoBinDirectories, filepath.Join(goPath[0], "bin"))
	}
	environment.GoBinDirectories = append(environment.GoBinDirectories, filepath.Join(home, "go", "bin"))
	return environment
}

func canCreateFilesIn(directory string) bool {
	probe, err := os.CreateTemp(directory, ".cc-settings-probe-*")
	if err != nil {
		return false
	}
	probe.Close()
	os.Remove(probe.Name())
	return true
}

func OnPath(environment Environment, directory string) bool {
	wanted := filepath.Clean(directory)
	for _, entry := range environment.PathEntries {
		if entry != "" && filepath.Clean(entry) == wanted {
			return true
		}
	}
	return false
}

func ChooseDirectory(environment Environment) (string, bool) {
	fallback := filepath.Join(environment.Home, ".local", "bin")
	candidates := []string{fallback, filepath.Join(environment.Home, "bin"), filepath.Join(environment.Home, ".bin")}
	candidates = append(candidates, environment.GoBinDirectories...)
	candidates = append(candidates, "/usr/local/bin")
	for _, candidate := range candidates {
		if OnPath(environment, candidate) && environment.Writable(candidate) {
			return filepath.Clean(candidate), true
		}
	}
	return fallback, false
}

func FirstOnPath(environment Environment, name string) string {
	for _, entry := range environment.PathEntries {
		if entry == "" {
			continue
		}
		candidate := filepath.Join(entry, name)
		if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() {
			return candidate
		}
	}
	return ""
}

func CopyExecutable(source, directory, name string) (string, bool, error) {
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return "", false, err
	}
	target := filepath.Join(directory, name)
	sourceInfo, err := os.Stat(source)
	if err != nil {
		return "", false, err
	}
	if targetInfo, err := os.Stat(target); err == nil && os.SameFile(sourceInfo, targetInfo) {
		return target, false, nil
	}
	input, err := os.Open(source)
	if err != nil {
		return "", false, err
	}
	defer input.Close()
	temporary, err := os.CreateTemp(directory, ".cc-settings-*")
	if err != nil {
		return "", false, err
	}
	abandon := func(cause error) (string, bool, error) {
		temporary.Close()
		os.Remove(temporary.Name())
		return "", false, cause
	}
	if _, err := io.Copy(temporary, input); err != nil {
		return abandon(err)
	}
	if err := temporary.Chmod(0o755); err != nil {
		return abandon(err)
	}
	if err := temporary.Close(); err != nil {
		return abandon(err)
	}
	if err := os.Rename(temporary.Name(), target); err != nil {
		return abandon(err)
	}
	return target, true, nil
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func directoryExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func shellQuoted(path string) string {
	if strings.ContainsAny(path, " \t'\"$") {
		return "'" + strings.ReplaceAll(path, "'", `'\''`) + "'"
	}
	return path
}

func containsText(text string) func(string) bool {
	return func(content string) bool { return strings.Contains(content, text) }
}

func isPathCharacter(character byte) bool {
	return character == '/' || character == '.' || character == '-' || character == '_' ||
		('a' <= character && character <= 'z') || ('A' <= character && character <= 'Z') || ('0' <= character && character <= '9')
}

func namesDirectory(spellings []string) func(string) bool {
	return func(content string) bool {
		for _, line := range strings.Split(content, "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "#") {
				continue
			}
			for _, spelling := range spellings {
				for offset := 0; ; {
					found := strings.Index(line[offset:], spelling)
					if found < 0 {
						break
					}
					end := offset + found + len(spelling)
					if end == len(line) || !isPathCharacter(line[end]) {
						return true
					}
					offset = end
				}
			}
		}
		return false
	}
}

func appendLineOnce(file, line string, alreadyPresent func(content string) bool) (bool, error) {
	existing, err := os.ReadFile(file)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	if alreadyPresent(string(existing)) {
		return false, nil
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return false, err
	}
	content := string(existing)
	if content != "" && !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	content += line + "\n"
	mode := os.FileMode(0o644)
	if info, err := os.Stat(file); err == nil {
		mode = info.Mode().Perm()
	}
	return true, os.WriteFile(file, []byte(content), mode)
}

const profileMarker = "# added by cc-settings"

func usesFish(environment Environment) bool {
	return filepath.Base(environment.Shell) == "fish" || directoryExists(environment.FishConfigDirectory)
}

func zshProfile(environment Environment) string {
	file := filepath.Join(environment.ZshDirectory, ".zshrc")
	if filepath.Base(environment.Shell) == "zsh" || fileExists(file) {
		return file
	}
	return ""
}

func bashProfileCandidates(environment Environment) []string {
	var candidates []string
	for _, name := range []string{".bashrc", ".bash_profile", ".profile"} {
		candidates = append(candidates, filepath.Join(environment.Home, name))
	}
	return candidates
}

func bashProfile(environment Environment) string {
	for _, candidate := range bashProfileCandidates(environment) {
		if fileExists(candidate) {
			return candidate
		}
	}
	if filepath.Base(environment.Shell) != "bash" {
		return ""
	}
	if environment.OperatingSystem == "darwin" {
		return filepath.Join(environment.Home, ".bash_profile")
	}
	return filepath.Join(environment.Home, ".bashrc")
}

func fishPathFile(environment Environment) string {
	return filepath.Join(environment.FishConfigDirectory, "conf.d", "cc-settings.fish")
}

var systemDirectories = map[string]bool{"/usr/local/bin": true, "/usr/bin": true, "/bin": true, "/usr/sbin": true, "/sbin": true}

func spellingsOf(environment Environment, directory string) []string {
	spellings := []string{directory}
	home := filepath.Clean(environment.Home)
	if relative, err := filepath.Rel(home, directory); err == nil && environment.Home != "" && !strings.HasPrefix(relative, "..") {
		for _, homeSpelling := range []string{"$HOME", "${HOME}", "~"} {
			spellings = append(spellings, homeSpelling+"/"+filepath.ToSlash(relative))
		}
	}
	return spellings
}

func AddToPath(environment Environment, directory string) ([]ProfileChange, error) {
	var changes []ProfileChange
	directory = filepath.Clean(directory)
	if systemDirectories[directory] {
		return changes, nil
	}
	alreadyNamed := namesDirectory(spellingsOf(environment, directory))
	add := func(file, line string) error {
		changed, err := appendLineOnce(file, line, alreadyNamed)
		if err != nil {
			return err
		}
		if changed {
			changes = append(changes, ProfileChange{File: file, Line: line})
		}
		return nil
	}
	if usesFish(environment) {
		if err := add(fishPathFile(environment), "fish_add_path -g "+shellQuoted(directory)); err != nil {
			return changes, err
		}
	}
	exportLine := `export PATH="` + directory + `:$PATH" ` + profileMarker
	for _, profile := range []string{zshProfile(environment), bashProfile(environment)} {
		if profile == "" {
			continue
		}
		if err := add(profile, exportLine); err != nil {
			return changes, err
		}
	}
	return changes, nil
}
