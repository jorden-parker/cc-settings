package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

type sandbox struct {
	home    string
	project string
	store   *Store
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func newSandbox(t *testing.T, userContent string) sandbox {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(root, "home")
	project := filepath.Join(root, "work", "project")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatal(err)
	}
	if userContent != "" {
		writeFile(t, filepath.Join(home, ".claude", "settings.json"), userContent)
	}
	locations := Locate(Environment{Home: home, ProjectDirectory: project, OperatingSystem: "linux"})
	return sandbox{home: home, project: project, store: Open(locations)}
}

func TestLocateUsesTheDocumentedPaths(t *testing.T) {
	locations := Locate(Environment{Home: "/home/me", ProjectDirectory: "/work/app", OperatingSystem: "linux"})
	want := Locations{
		User:         "/home/me/.claude/settings.json",
		Project:      "/work/app/.claude/settings.json",
		Local:        "/work/app/.claude/settings.local.json",
		Managed:      "/etc/claude-code/managed-settings.json",
		GlobalConfig: "/home/me/.claude.json",
	}
	if !reflect.DeepEqual(locations, want) {
		t.Fatalf("got %+v", locations)
	}
}

func TestLocateHonoursConfigDirectoryAndRepositoryRoot(t *testing.T) {
	locations := Locate(Environment{
		Home:             "/Users/me",
		ConfigDirectory:  "/Users/me/alt",
		ProjectDirectory: "/work/app/packages/web",
		RepositoryRoot:   "/work/app",
		OperatingSystem:  "darwin",
	})
	if locations.User != "/Users/me/alt/settings.json" || locations.GlobalConfig != "/Users/me/alt/.claude.json" {
		t.Fatalf("config directory ignored: %+v", locations)
	}
	if locations.Project != "/work/app/packages/web/.claude/settings.json" {
		t.Fatalf("project file should stay in the starting directory: %q", locations.Project)
	}
	if locations.Local != "/work/app/.claude/settings.local.json" {
		t.Fatalf("local file should sit at the repository root: %q", locations.Local)
	}
	if locations.Managed != "/Library/Application Support/ClaudeCode/managed-settings.json" {
		t.Fatalf("managed path %q", locations.Managed)
	}
}

func TestLocateKeepsLocalFileBesideProjectFileWhenRepositoryRootIsHome(t *testing.T) {
	locations := Locate(Environment{Home: "/home/me", ProjectDirectory: "/home/me/code/app", RepositoryRoot: "/home/me", OperatingSystem: "linux"})
	if locations.Local != "/home/me/code/app/.claude/settings.local.json" {
		t.Fatalf("got %q", locations.Local)
	}
}

func TestProjectScopeIsUnavailableWhenItWouldBeTheUserFile(t *testing.T) {
	store := Open(Locate(Environment{Home: "/home/me", ProjectDirectory: "/home/me", OperatingSystem: "linux"}))
	if store.File(ScopeProject).Unavailable == "" {
		t.Fatal("starting in the home directory makes the project file the same as the user file")
	}
	if err := store.Set(ScopeProject, []string{"model"}, "opus"); err == nil {
		t.Fatal("setting a value in an unavailable scope must fail")
	}
}

func TestValuesReflectPendingChangesUntilReverted(t *testing.T) {
	box := newSandbox(t, `{"model": "opus", "permissions": {"allow": ["Read"]}}`)
	store := box.store
	if value, found := store.Value(ScopeUser, []string{"model"}); !found || value != "opus" {
		t.Fatalf("got %v %v", value, found)
	}
	if err := store.Set(ScopeUser, []string{"model"}, "sonnet"); err != nil {
		t.Fatal(err)
	}
	store.Unset(ScopeUser, []string{"permissions", "allow"})
	if value, _ := store.Value(ScopeUser, []string{"model"}); value != "sonnet" {
		t.Fatalf("pending value not visible: %v", value)
	}
	if _, found := store.Value(ScopeUser, []string{"permissions"}); found {
		t.Fatal("emptied parent should disappear")
	}
	if !store.IsModified(ScopeUser, []string{"model"}) || store.PendingCount() != 2 {
		t.Fatalf("modified=%v pending=%d", store.IsModified(ScopeUser, []string{"model"}), store.PendingCount())
	}
	store.Revert(ScopeUser, []string{"model"})
	if value, _ := store.Value(ScopeUser, []string{"model"}); value != "opus" {
		t.Fatalf("revert failed: %v", value)
	}
	if store.PendingCount() != 1 {
		t.Fatalf("pending=%d", store.PendingCount())
	}
}

func TestSettingAValueBackToItsSavedStateIsNotPending(t *testing.T) {
	box := newSandbox(t, `{"model": "opus"}`)
	box.store.Set(ScopeUser, []string{"model"}, "sonnet")
	box.store.Set(ScopeUser, []string{"model"}, "opus")
	if box.store.PendingCount() != 0 {
		t.Fatalf("pending=%d", box.store.PendingCount())
	}
}

func TestSaveWritesOnlyTheChangedKeysAndKeepsOrder(t *testing.T) {
	original := "{\n  \"zeta\": true,\n  \"model\": \"opus\",\n  \"unknownFutureKey\": {\n    \"nested\": [\n      1\n    ]\n  }\n}\n"
	box := newSandbox(t, original)
	box.store.Set(ScopeUser, []string{"model"}, "sonnet")
	box.store.Set(ScopeUser, []string{"statusLine", "padding"}, json.Number("2"))
	saved, err := box.store.Save()
	if err != nil {
		t.Fatal(err)
	}
	userPath := filepath.Join(box.home, ".claude", "settings.json")
	if !reflect.DeepEqual(saved, []string{userPath}) {
		t.Fatalf("saved %v", saved)
	}
	want := "{\n  \"zeta\": true,\n  \"model\": \"sonnet\",\n  \"unknownFutureKey\": {\n    \"nested\": [\n      1\n    ]\n  },\n  \"statusLine\": {\n    \"padding\": 2\n  }\n}\n"
	if got := readFile(t, userPath); got != want {
		t.Fatalf("got:\n%s", got)
	}
	if box.store.PendingCount() != 0 {
		t.Fatal("pending changes should be cleared after saving")
	}
	if runtime.GOOS != "windows" {
		info, _ := os.Stat(userPath)
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("file mode changed to %v", info.Mode().Perm())
		}
	}
}

func TestSaveMergesWithChangesMadeOnDiskSinceLoading(t *testing.T) {
	box := newSandbox(t, `{"model": "opus", "theme": "dark"}`)
	userPath := filepath.Join(box.home, ".claude", "settings.json")
	box.store.Set(ScopeUser, []string{"model"}, "sonnet")
	writeFile(t, userPath, "{\"model\": \"opus\", \"theme\": \"light\", \"addedElsewhere\": true}\n")
	if _, err := box.store.Save(); err != nil {
		t.Fatal(err)
	}
	want := "{\n  \"model\": \"sonnet\",\n  \"theme\": \"light\",\n  \"addedElsewhere\": true\n}\n"
	if got := readFile(t, userPath); got != want {
		t.Fatalf("got:\n%s", got)
	}
	if value, _ := box.store.Value(ScopeUser, []string{"theme"}); value != "light" {
		t.Fatalf("store should show what is on disk after saving, got %v", value)
	}
}

func TestSaveRefusesToOverwriteAFileThatBecameInvalid(t *testing.T) {
	box := newSandbox(t, `{"model": "opus"}`)
	userPath := filepath.Join(box.home, ".claude", "settings.json")
	box.store.Set(ScopeUser, []string{"model"}, "sonnet")
	writeFile(t, userPath, `{"model": `)
	if _, err := box.store.Save(); err == nil {
		t.Fatal("expected an error")
	}
	if got := readFile(t, userPath); got != `{"model": ` {
		t.Fatalf("file was overwritten: %q", got)
	}
	if box.store.PendingCount() != 1 {
		t.Fatal("the pending change must survive a failed save")
	}
}

func TestSaveCreatesMissingFilesAndDirectories(t *testing.T) {
	box := newSandbox(t, "")
	box.store.Set(ScopeLocal, []string{"permissions", "defaultMode"}, "plan")
	if _, err := box.store.Save(); err != nil {
		t.Fatal(err)
	}
	localPath := filepath.Join(box.project, ".claude", "settings.local.json")
	want := "{\n  \"permissions\": {\n    \"defaultMode\": \"plan\"\n  }\n}\n"
	if got := readFile(t, localPath); got != want {
		t.Fatalf("got %q", got)
	}
	if _, err := os.Stat(filepath.Join(box.home, ".claude", "settings.json")); err == nil {
		t.Fatal("a scope without changes must not get a file")
	}
}

func TestSaveWritesThroughSymlinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	box := newSandbox(t, "")
	target := filepath.Join(box.home, "dotfiles", "claude-settings.json")
	writeFile(t, target, "{\"model\": \"opus\"}\n")
	userPath := filepath.Join(box.home, ".claude", "settings.json")
	os.MkdirAll(filepath.Dir(userPath), 0o755)
	if err := os.Symlink(target, userPath); err != nil {
		t.Fatal(err)
	}
	store := Open(Locate(Environment{Home: box.home, ProjectDirectory: box.project, OperatingSystem: "linux"}))
	store.Set(ScopeUser, []string{"model"}, "sonnet")
	if _, err := store.Save(); err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(userPath)
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatal("the symlink was replaced by a regular file")
	}
	if got := readFile(t, target); got != "{\n  \"model\": \"sonnet\"\n}\n" {
		t.Fatalf("target content %q", got)
	}
}

func TestInvalidFileIsReportedAndNotEditable(t *testing.T) {
	box := newSandbox(t, `{"model": `)
	if box.store.File(ScopeUser).Err == nil {
		t.Fatal("expected a load error")
	}
	if err := box.store.Set(ScopeUser, []string{"model"}, "opus"); err == nil {
		t.Fatal("editing a file that failed to parse must be refused")
	}
}

func TestEffectiveFollowsPrecedence(t *testing.T) {
	box := newSandbox(t, `{"model": "user-model", "theme": "dark"}`)
	writeFile(t, filepath.Join(box.project, ".claude", "settings.json"), `{"model": "project-model"}`)
	writeFile(t, filepath.Join(box.project, ".claude", "settings.local.json"), `{"model": "local-model"}`)
	store := Open(Locate(Environment{Home: box.home, ProjectDirectory: box.project, OperatingSystem: "linux"}))
	value, scope, found := store.Effective([]string{"model"})
	if !found || value != "local-model" || scope != ScopeLocal {
		t.Fatalf("got %v %v %v", value, scope, found)
	}
	value, scope, _ = store.Effective([]string{"theme"})
	if value != "dark" || scope != ScopeUser {
		t.Fatalf("got %v %v", value, scope)
	}
	if got := store.ScopesSetting([]string{"model"}); !reflect.DeepEqual(got, []Scope{ScopeUser, ScopeProject, ScopeLocal}) {
		t.Fatalf("got %v", got)
	}
}

func TestGlobalConfigValuesAreReadOnlyLookups(t *testing.T) {
	box := newSandbox(t, "")
	writeFile(t, filepath.Join(box.home, ".claude.json"), `{"autoConnectIde": true, "oauthAccount": {"secret": "x"}}`)
	store := Open(Locate(Environment{Home: box.home, ProjectDirectory: box.project, OperatingSystem: "linux"}))
	if value, found := store.GlobalConfigValue("autoConnectIde"); !found || value != true {
		t.Fatalf("got %v %v", value, found)
	}
	if _, found := store.GlobalConfigValue("missing"); found {
		t.Fatal("missing key reported as found")
	}
}

func TestUnknownTopLevelKeys(t *testing.T) {
	box := newSandbox(t, `{"model": "opus", "mystery": 1, "env": {"A": "b"}}`)
	known := map[string]bool{"model": true, "env": true}
	if got := box.store.UnknownTopLevelKeys(ScopeUser, known); !reflect.DeepEqual(got, []string{"mystery"}) {
		t.Fatalf("got %v", got)
	}
}

func TestSaveKeepsTheFileEndingItFound(t *testing.T) {
	box := newSandbox(t, `{"model": "opus"}`)
	box.store.Set(ScopeUser, []string{"model"}, "sonnet")
	if _, err := box.store.Save(); err != nil {
		t.Fatal(err)
	}
	userPath := filepath.Join(box.home, ".claude", "settings.json")
	if got := readFile(t, userPath); got != "{\n  \"model\": \"sonnet\"\n}" {
		t.Fatalf("a file without a trailing newline should stay that way, got %q", got)
	}
}

func newSandboxWithFiles(t *testing.T, userContent string, files map[string]string) (sandbox, []string) {
	t.Helper()
	box := newSandbox(t, userContent)
	var paths []string
	for _, relative := range []string{"loco/claude-code/settings.json", "loco/pi/models.json"} {
		content, wanted := files[relative]
		if !wanted {
			continue
		}
		path := filepath.Join(filepath.Dir(box.home), relative)
		if content != "" {
			writeFile(t, path, content)
		}
		paths = append(paths, path)
	}
	locations := box.store.Locations()
	locations.Files = paths
	box.store = Open(locations)
	return box, paths
}

func TestNamedFilesOpenAsScopesAfterTheStandardOnes(t *testing.T) {
	box, paths := newSandboxWithFiles(t, `{"model": "opus"}`, map[string]string{
		"loco/claude-code/settings.json": `{"model": "qwen"}`,
		"loco/pi/models.json":            `{"providers": {}}`,
	})
	claudeFile, piFile := FileScope(paths[0]), FileScope(paths[1])
	want := []Scope{ScopeUser, ScopeProject, ScopeLocal, ScopeManaged, claudeFile, piFile}
	if got := box.store.Scopes(); !reflect.DeepEqual(got, want) {
		t.Fatalf("scopes %v", got)
	}
	if !claudeFile.IsFile() || ScopeUser.IsFile() {
		t.Fatal("only scopes made from a path are file scopes")
	}
	if claudeFile.Title() != "claude-code/settings.json" || piFile.Title() != "pi/models.json" {
		t.Fatalf("titles %q %q", claudeFile.Title(), piFile.Title())
	}
	if claudeFile.Name() != "claude-code/settings.json" || ScopeUser.Name() != "User settings" {
		t.Fatalf("names %q %q", claudeFile.Name(), ScopeUser.Name())
	}
	if value, _ := box.store.Value(claudeFile, []string{"model"}); value != "qwen" {
		t.Fatalf("named file value %v", value)
	}
	if file := box.store.File(claudeFile); file.Path != paths[0] || !file.Exists || file.ReadOnly {
		t.Fatalf("named file %+v", file)
	}
}

func TestSavingANamedFileLeavesTheOtherFilesAlone(t *testing.T) {
	box, paths := newSandboxWithFiles(t, `{"model": "opus"}`, map[string]string{
		"loco/claude-code/settings.json": "{\n  \"model\": \"qwen\",\n  \"env\": {\n    \"API_TIMEOUT_MS\": \"3000000\"\n  }\n}\n",
	})
	scope := FileScope(paths[0])
	if err := box.store.Set(scope, []string{"env", "API_TIMEOUT_MS"}, "60000"); err != nil {
		t.Fatal(err)
	}
	if pending := box.store.Pending(); len(pending) != 1 || pending[0].Scope != scope {
		t.Fatalf("pending %+v", pending)
	}
	written, err := box.store.Save()
	if err != nil || !reflect.DeepEqual(written, []string{paths[0]}) {
		t.Fatalf("written %v err %v", written, err)
	}
	want := "{\n  \"model\": \"qwen\",\n  \"env\": {\n    \"API_TIMEOUT_MS\": \"60000\"\n  }\n}\n"
	if got := readFile(t, paths[0]); got != want {
		t.Fatalf("named file:\n%s", got)
	}
	if got := readFile(t, filepath.Join(box.home, ".claude", "settings.json")); got != `{"model": "opus"}` {
		t.Fatalf("user file changed: %q", got)
	}
	if box.store.PendingCount() != 0 {
		t.Fatal("nothing should be pending after a save")
	}
}

func TestAMissingNamedFileIsCreatedOnSave(t *testing.T) {
	box, paths := newSandboxWithFiles(t, "", map[string]string{"loco/claude-code/settings.json": ""})
	scope := FileScope(paths[0])
	if box.store.File(scope).Exists {
		t.Fatal("the file should not exist yet")
	}
	if err := box.store.Set(scope, []string{"model"}, "qwen"); err != nil {
		t.Fatal(err)
	}
	if _, err := box.store.Save(); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, paths[0]); got != "{\n  \"model\": \"qwen\"\n}\n" {
		t.Fatalf("created file: %q", got)
	}
}

func TestNamedFilesStayOutOfTheEffectiveValue(t *testing.T) {
	box, paths := newSandboxWithFiles(t, `{"model": "opus"}`, map[string]string{
		"loco/claude-code/settings.json": `{"model": "qwen", "effortLevel": "high"}`,
	})
	if value, scope, _ := box.store.Effective([]string{"model"}); value != "opus" || scope != ScopeUser {
		t.Fatalf("effective model %v from %v", value, scope)
	}
	if _, _, found := box.store.Effective([]string{"effortLevel"}); found {
		t.Fatal("a key set only in a named file is not in effect for Claude Code's own files")
	}
	box.store.Set(FileScope(paths[0]), []string{"model"}, "other")
	box.store.Reload()
	if value, _ := box.store.Value(FileScope(paths[0]), []string{"model"}); value != "qwen" {
		t.Fatalf("reload should read the named file again, got %v", value)
	}
}

func TestANamedFileThatIsAStandardFileUsesThatScope(t *testing.T) {
	box := newSandbox(t, `{"model": "opus"}`)
	userPath := filepath.Join(box.home, ".claude", "settings.json")
	elsewhere := filepath.Join(box.home, "elsewhere.json")
	locations := box.store.Locations()
	locations.Files = []string{userPath, elsewhere, elsewhere}
	store := Open(locations)
	want := []Scope{ScopeUser, ScopeProject, ScopeLocal, ScopeManaged, FileScope(elsewhere)}
	if got := store.Scopes(); !reflect.DeepEqual(got, want) {
		t.Fatalf("scopes %v", got)
	}
	if got := store.NamedScopes(); !reflect.DeepEqual(got, []Scope{ScopeUser, FileScope(elsewhere)}) {
		t.Fatalf("named scopes %v", got)
	}
	if got := Open(box.store.Locations()).NamedScopes(); len(got) != 0 {
		t.Fatalf("no file was named, got %v", got)
	}
	if store.ScopeForFile(userPath) != ScopeUser || store.ScopeForFile(elsewhere) != FileScope(elsewhere) {
		t.Fatalf("scope for file: %v %v", store.ScopeForFile(userPath), store.ScopeForFile(elsewhere))
	}
}

func TestANamedFileThatCannotBeReadIsReported(t *testing.T) {
	box := newSandbox(t, "")
	locations := box.store.Locations()
	locations.Files = []string{box.project}
	store := Open(locations)
	scope := FileScope(box.project)
	if store.File(scope).Err == nil || store.CanEdit(scope) == nil {
		t.Fatal("a folder is not a settings file")
	}
}
