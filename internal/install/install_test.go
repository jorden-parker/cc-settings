package install

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func everythingWritable(string) bool { return true }

func environmentWithPath(home string, entries ...string) Environment {
	return Environment{
		Home:                home,
		PathEntries:         entries,
		GoBinDirectories:    []string{filepath.Join(home, "go", "bin")},
		FishConfigDirectory: filepath.Join(home, ".config", "fish"),
		ZshDirectory:        home,
		OperatingSystem:     "darwin",
		Writable:            everythingWritable,
	}
}

func TestChoosePrefersAPersonalBinFolderThatIsAlreadyOnPath(t *testing.T) {
	home := filepath.Join(string(filepath.Separator), "home", "me")
	environment := environmentWithPath(home,
		"/opt/homebrew/bin",
		filepath.Join(home, ".local", "state", "fnm_multishells", "1", "bin"),
		filepath.Join(home, ".local", "bin")+string(filepath.Separator),
		"/usr/local/bin",
	)
	directory, onPath := ChooseDirectory(environment)
	if directory != filepath.Join(home, ".local", "bin") || !onPath {
		t.Fatalf("got %q onPath=%v", directory, onPath)
	}
}

func TestChooseNeverPicksFoldersOwnedByOtherTools(t *testing.T) {
	home := filepath.Join(string(filepath.Separator), "home", "me")
	environment := environmentWithPath(home, filepath.Join(home, "Library", "pnpm"), "/opt/homebrew/bin", filepath.Join(home, ".docker", "bin"))
	directory, onPath := ChooseDirectory(environment)
	if directory != filepath.Join(home, ".local", "bin") || onPath {
		t.Fatalf("expected the fallback folder off PATH, got %q onPath=%v", directory, onPath)
	}
}

func TestChooseSkipsFoldersThatAreNotWritable(t *testing.T) {
	home := filepath.Join(string(filepath.Separator), "home", "me")
	environment := environmentWithPath(home, "/usr/local/bin", filepath.Join(home, "bin"))
	environment.Writable = func(directory string) bool { return directory != "/usr/local/bin" }
	if directory, onPath := ChooseDirectory(environment); directory != filepath.Join(home, "bin") || !onPath {
		t.Fatalf("got %q onPath=%v", directory, onPath)
	}
	environment.Writable = func(string) bool { return false }
	if directory, onPath := ChooseDirectory(environment); directory != filepath.Join(home, ".local", "bin") || onPath {
		t.Fatalf("got %q onPath=%v", directory, onPath)
	}
}

func TestChooseAcceptsTheGoBinFolderAndUsrLocalBin(t *testing.T) {
	home := filepath.Join(string(filepath.Separator), "home", "me")
	if directory, onPath := ChooseDirectory(environmentWithPath(home, "/usr/bin", filepath.Join(home, "go", "bin"))); directory != filepath.Join(home, "go", "bin") || !onPath {
		t.Fatalf("got %q onPath=%v", directory, onPath)
	}
	if directory, onPath := ChooseDirectory(environmentWithPath(home, "/usr/bin", "/usr/local/bin")); directory != "/usr/local/bin" || !onPath {
		t.Fatalf("got %q onPath=%v", directory, onPath)
	}
}

func TestCopyExecutableReplacesAnExistingFileAndMakesItExecutable(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "build", "program")
	os.MkdirAll(filepath.Dir(source), 0o755)
	os.WriteFile(source, []byte("new binary"), 0o600)
	directory := filepath.Join(root, "missing", "bin")
	os.MkdirAll(directory, 0o755)
	os.WriteFile(filepath.Join(directory, "cc-settings"), []byte("old"), 0o644)
	target, copied, err := CopyExecutable(source, directory, "cc-settings")
	if err != nil || !copied {
		t.Fatalf("copied=%v err=%v", copied, err)
	}
	content, _ := os.ReadFile(target)
	if target != filepath.Join(directory, "cc-settings") || string(content) != "new binary" {
		t.Fatalf("target %q content %q", target, content)
	}
	if runtime.GOOS != "windows" {
		info, _ := os.Stat(target)
		if info.Mode().Perm() != 0o755 {
			t.Fatalf("mode %v", info.Mode().Perm())
		}
	}
	leftovers, _ := filepath.Glob(filepath.Join(directory, ".cc-settings-*"))
	if len(leftovers) != 0 {
		t.Fatalf("temporary files left behind: %v", leftovers)
	}
}

func TestCopyExecutableCreatesTheFolderAndLeavesItselfAlone(t *testing.T) {
	root := t.TempDir()
	directory := filepath.Join(root, "fresh", "bin")
	source := filepath.Join(root, "program")
	os.WriteFile(source, []byte("binary"), 0o755)
	target, copied, err := CopyExecutable(source, directory, "cc-settings")
	if err != nil || !copied {
		t.Fatalf("copied=%v err=%v", copied, err)
	}
	_, copiedAgain, err := CopyExecutable(target, directory, "cc-settings")
	if err != nil || copiedAgain {
		t.Fatalf("installing a binary onto itself must be a no-op: copied=%v err=%v", copiedAgain, err)
	}
	if content, _ := os.ReadFile(target); string(content) != "binary" {
		t.Fatalf("content %q", content)
	}
}

func TestAddToPathConfiguresTheShellsInUseExactlyOnce(t *testing.T) {
	home := t.TempDir()
	environment := environmentWithPath(home)
	environment.Shell = "/bin/zsh"
	os.MkdirAll(environment.FishConfigDirectory, 0o755)
	os.WriteFile(filepath.Join(home, ".zshrc"), []byte("alias ll='ls -l'"), 0o644)
	directory := filepath.Join(home, ".local", "bin")
	for attempt := 0; attempt < 2; attempt++ {
		changes, err := AddToPath(environment, directory)
		if err != nil {
			t.Fatal(err)
		}
		if attempt == 0 && len(changes) != 2 {
			t.Fatalf("expected fish and zsh to be configured, got %+v", changes)
		}
		if attempt == 1 && len(changes) != 0 {
			t.Fatalf("a second run must change nothing, got %+v", changes)
		}
	}
	zshrc, _ := os.ReadFile(filepath.Join(home, ".zshrc"))
	if !strings.HasPrefix(string(zshrc), "alias ll='ls -l'\n") || strings.Count(string(zshrc), directory) != 1 {
		t.Fatalf("zshrc:\n%s", zshrc)
	}
	if !strings.Contains(string(zshrc), `export PATH="`+directory+`:$PATH"`) {
		t.Fatalf("zshrc lacks the export line:\n%s", zshrc)
	}
	fishFile, err := os.ReadFile(filepath.Join(environment.FishConfigDirectory, "conf.d", "cc-settings.fish"))
	if err != nil || !strings.Contains(string(fishFile), "fish_add_path -g "+directory) {
		t.Fatalf("fish file %q err %v", fishFile, err)
	}
	if _, err := os.Stat(filepath.Join(home, ".bashrc")); err == nil {
		t.Fatal("bash is not in use, so no bash file may be created")
	}
	if _, err := os.Stat(filepath.Join(home, ".bash_profile")); err == nil {
		t.Fatal("bash is not in use, so no bash file may be created")
	}
}

func TestAddToPathCreatesAProfileForBashLoginShells(t *testing.T) {
	home := t.TempDir()
	environment := environmentWithPath(home)
	environment.Shell = "/bin/bash"
	changes, err := AddToPath(environment, filepath.Join(home, ".local", "bin"))
	if err != nil || len(changes) != 1 || changes[0].File != filepath.Join(home, ".bash_profile") {
		t.Fatalf("changes %+v err %v", changes, err)
	}
	existing := t.TempDir()
	environment = environmentWithPath(existing)
	os.WriteFile(filepath.Join(existing, ".bashrc"), []byte("# mine\n"), 0o644)
	changes, err = AddToPath(environment, filepath.Join(existing, ".local", "bin"))
	if err != nil || len(changes) != 1 || changes[0].File != filepath.Join(existing, ".bashrc") {
		t.Fatalf("an existing bashrc should be used even when bash is not the login shell: %+v err %v", changes, err)
	}
}

func TestAddToPathReportsWhenNoShellCanBeConfigured(t *testing.T) {
	home := t.TempDir()
	environment := environmentWithPath(home)
	environment.Shell = "/usr/bin/nu"
	changes, err := AddToPath(environment, filepath.Join(home, ".local", "bin"))
	if err != nil || len(changes) != 0 {
		t.Fatalf("changes %+v err %v", changes, err)
	}
}

func TestShadowingBinaryIsFound(t *testing.T) {
	root := t.TempDir()
	early := filepath.Join(root, "early")
	late := filepath.Join(root, "late")
	for _, directory := range []string{early, late} {
		os.MkdirAll(directory, 0o755)
		os.WriteFile(filepath.Join(directory, "cc-settings"), []byte("x"), 0o755)
	}
	environment := Environment{PathEntries: []string{early, late}}
	if got := FirstOnPath(environment, "cc-settings"); got != filepath.Join(early, "cc-settings") {
		t.Fatalf("got %q", got)
	}
	if got := FirstOnPath(Environment{PathEntries: []string{root}}, "cc-settings"); got != "" {
		t.Fatalf("got %q", got)
	}
}

func TestAddToPathLeavesSystemFoldersAlone(t *testing.T) {
	home := t.TempDir()
	environment := environmentWithPath(home)
	environment.Shell = "/bin/zsh"
	changes, err := AddToPath(environment, "/usr/local/bin")
	if err != nil || len(changes) != 0 {
		t.Fatalf("changes %+v err %v", changes, err)
	}
}

func TestAddToPathRecognisesAFolderWrittenRelativeToHome(t *testing.T) {
	home := t.TempDir()
	environment := environmentWithPath(home)
	environment.Shell = "/bin/zsh"
	for _, existing := range []string{`export PATH="$HOME/.local/bin:$PATH"`, `path+=(~/.local/bin)`, `export PATH="${HOME}/.local/bin:$PATH"`} {
		os.WriteFile(filepath.Join(home, ".zshrc"), []byte(existing+"\n"), 0o644)
		changes, err := AddToPath(environment, filepath.Join(home, ".local", "bin"))
		if err != nil || len(changes) != 0 {
			t.Fatalf("%s: changes %+v err %v", existing, changes, err)
		}
	}
}

func TestAddToPathIsNotFooledByLongerPathsOrComments(t *testing.T) {
	home := t.TempDir()
	environment := environmentWithPath(home)
	environment.Shell = "/bin/zsh"
	directory := filepath.Join(home, ".local", "bin")
	for _, existing := range []string{`. "$HOME/.local/bin/env"`, `# export PATH="$HOME/.local/bin:$PATH"`, `export PATH="` + directory + `-old:$PATH"`} {
		os.WriteFile(filepath.Join(home, ".zshrc"), []byte(existing+"\n"), 0o644)
		changes, err := AddToPath(environment, directory)
		if err != nil || len(changes) != 1 {
			t.Fatalf("%s: changes %+v err %v", existing, changes, err)
		}
	}
}
