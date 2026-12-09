package install

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func scriptNamedAfterItsShell(shell string) (string, error) {
	return "completion script for " + shell + "\n", nil
}

func environmentWithShells(t *testing.T, loginShell string) Environment {
	t.Helper()
	home := t.TempDir()
	environment := environmentWithPath(home)
	environment.Shell = loginShell
	environment.DataDirectory = filepath.Join(home, ".local", "share")
	return environment
}

func mustRead(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func missing(path string) bool {
	_, err := os.Lstat(path)
	return os.IsNotExist(err)
}

func TestAddToPathMarksTheLinesItWrites(t *testing.T) {
	environment := environmentWithShells(t, "/bin/zsh")
	directory := filepath.Join(environment.Home, "tools")
	if _, err := AddToPath(environment, directory); err != nil {
		t.Fatal(err)
	}
	zshrc := mustRead(t, filepath.Join(environment.Home, ".zshrc"))
	if zshrc != `export PATH="`+directory+`:$PATH" # added by cc-settings`+"\n" {
		t.Fatalf("zshrc:\n%s", zshrc)
	}
}

func TestInstallCompletionsCoversEachShellInUse(t *testing.T) {
	environment := environmentWithShells(t, "/bin/zsh")
	os.MkdirAll(environment.FishConfigDirectory, 0o755)
	zshrc := filepath.Join(environment.Home, ".zshrc")
	os.WriteFile(zshrc, []byte("alias ll='ls -l'\n"), 0o644)
	fishFile := filepath.Join(environment.FishConfigDirectory, "completions", "cc-settings.fish")
	zshFile := filepath.Join(environment.DataDirectory, "cc-settings", "completion.zsh")

	setups, err := InstallCompletions(environment, scriptNamedAfterItsShell)
	if err != nil {
		t.Fatal(err)
	}
	if len(setups) != 2 || setups[0].Shell != "fish" || setups[0].File != fishFile || setups[0].Profile != "" ||
		setups[1].Shell != "zsh" || setups[1].File != zshFile || setups[1].Profile != zshrc {
		t.Fatalf("setups %+v", setups)
	}
	if got := mustRead(t, fishFile); got != "completion script for fish\n" {
		t.Fatalf("fish file %q", got)
	}
	if got := mustRead(t, zshFile); got != "completion script for zsh\n" {
		t.Fatalf("zsh file %q", got)
	}
	wantedLine := `[ -r ` + zshFile + ` ] && source ` + zshFile + ` # added by cc-settings`
	if got := mustRead(t, zshrc); got != "alias ll='ls -l'\n"+wantedLine+"\n" {
		t.Fatalf("zshrc:\n%s", got)
	}
	if !missing(filepath.Join(environment.DataDirectory, "bash-completion")) {
		t.Fatal("bash is not in use, so nothing may be written for it")
	}

	again, err := InstallCompletions(environment, func(shell string) (string, error) { return "newer " + shell + "\n", nil })
	if err != nil {
		t.Fatal(err)
	}
	if len(again) != 2 || again[1].Profile != "" {
		t.Fatalf("a second run rewrites the scripts but must not touch the profile again: %+v", again)
	}
	if got := mustRead(t, zshFile); got != "newer zsh\n" {
		t.Fatalf("the script was not refreshed: %q", got)
	}
	if strings.Count(mustRead(t, zshrc), "completion.zsh") != 2 {
		t.Fatalf("zshrc:\n%s", mustRead(t, zshrc))
	}
}

func TestInstallCompletionsUsesTheBashCompletionFolder(t *testing.T) {
	environment := environmentWithShells(t, "/bin/bash")
	setups, err := InstallCompletions(environment, scriptNamedAfterItsShell)
	bashFile := filepath.Join(environment.DataDirectory, "bash-completion", "completions", "cc-settings")
	if err != nil || len(setups) != 1 || setups[0].Shell != "bash" || setups[0].File != bashFile || setups[0].Profile != "" {
		t.Fatalf("setups %+v err %v", setups, err)
	}
	if got := mustRead(t, bashFile); got != "completion script for bash\n" {
		t.Fatalf("bash file %q", got)
	}
	if !missing(filepath.Join(environment.Home, ".bash_profile")) || !missing(filepath.Join(environment.Home, ".bashrc")) {
		t.Fatal("bash completions must not edit a bash profile")
	}
}

func TestCompletionsInstalledReflectsTheFilesOnDisk(t *testing.T) {
	environment := environmentWithShells(t, "/bin/bash")
	if CompletionsInstalled(environment) {
		t.Fatal("nothing is installed yet")
	}
	if _, err := InstallCompletions(environment, scriptNamedAfterItsShell); err != nil {
		t.Fatal(err)
	}
	if !CompletionsInstalled(environment) {
		t.Fatal("the bash script is installed")
	}
}

func TestRemoveShellSetupTakesBackOnlyWhatTheInstallerAdded(t *testing.T) {
	environment := environmentWithShells(t, "/bin/zsh")
	os.MkdirAll(environment.FishConfigDirectory, 0o755)
	zshrc := filepath.Join(environment.Home, ".zshrc")
	ownContent := "alias ll='ls -l'\nexport PATH=\"" + filepath.Join(environment.Home, ".local", "bin") + ":$PATH\"\n"
	os.WriteFile(zshrc, []byte(ownContent), 0o600)
	strangersCompletion := filepath.Join(environment.FishConfigDirectory, "completions", "git.fish")
	os.MkdirAll(filepath.Dir(strangersCompletion), 0o755)
	os.WriteFile(strangersCompletion, []byte("x"), 0o644)

	if _, err := AddToPath(environment, filepath.Join(environment.Home, "tools")); err != nil {
		t.Fatal(err)
	}
	if _, err := InstallCompletions(environment, scriptNamedAfterItsShell); err != nil {
		t.Fatal(err)
	}
	if strings.Count(mustRead(t, zshrc), "added by cc-settings") != 2 {
		t.Fatalf("expected a PATH line and a completion line:\n%s", mustRead(t, zshrc))
	}

	removals, err := RemoveShellSetup(environment)
	if err != nil {
		t.Fatal(err)
	}
	if got := mustRead(t, zshrc); got != ownContent {
		t.Fatalf("zshrc should be back to the owner's content, got:\n%s", got)
	}
	if info, _ := os.Stat(zshrc); info.Mode().Perm() != 0o600 {
		t.Fatalf("zshrc mode changed to %v", info.Mode().Perm())
	}
	for _, gone := range []string{
		filepath.Join(environment.FishConfigDirectory, "conf.d", "cc-settings.fish"),
		filepath.Join(environment.FishConfigDirectory, "completions", "cc-settings.fish"),
		filepath.Join(environment.DataDirectory, "cc-settings"),
	} {
		if !missing(gone) {
			t.Errorf("%s should be removed", gone)
		}
	}
	if missing(strangersCompletion) {
		t.Fatal("another program's completion file was removed")
	}
	if len(removals) != 4 {
		t.Fatalf("expected three files and one edited profile, got %+v", removals)
	}
	var edited []Removal
	for _, removal := range removals {
		if removal.Lines > 0 {
			edited = append(edited, removal)
		}
	}
	if len(edited) != 1 || edited[0].File != zshrc || edited[0].Lines != 2 {
		t.Fatalf("edited profiles %+v", edited)
	}

	again, err := RemoveShellSetup(environment)
	if err != nil || len(again) != 0 {
		t.Fatalf("a second removal has nothing to do: %+v err %v", again, err)
	}
}

func TestRemoveShellSetupDeletesAProfileThatHeldOnlyInstallerLines(t *testing.T) {
	environment := environmentWithShells(t, "/bin/bash")
	if _, err := AddToPath(environment, filepath.Join(environment.Home, "tools")); err != nil {
		t.Fatal(err)
	}
	profile := filepath.Join(environment.Home, ".bash_profile")
	if missing(profile) {
		t.Fatal("the installer should have created a bash profile")
	}
	if _, err := RemoveShellSetup(environment); err != nil {
		t.Fatal(err)
	}
	if !missing(profile) {
		t.Fatalf("an empty profile left behind would hide ~/.profile from bash: %q", mustRead(t, profile))
	}
}

func TestAllOnPathListsEveryCopyOnce(t *testing.T) {
	root := t.TempDir()
	early, late, empty := filepath.Join(root, "early"), filepath.Join(root, "late"), filepath.Join(root, "empty")
	for _, directory := range []string{early, late} {
		os.MkdirAll(directory, 0o755)
		os.WriteFile(filepath.Join(directory, "cc-settings"), []byte("x"), 0o755)
	}
	os.MkdirAll(empty, 0o755)
	environment := Environment{PathEntries: []string{early, empty, late, early, ""}}
	got := AllOnPath(environment, "cc-settings")
	if len(got) != 2 || got[0] != filepath.Join(early, "cc-settings") || got[1] != filepath.Join(late, "cc-settings") {
		t.Fatalf("got %v", got)
	}
}
