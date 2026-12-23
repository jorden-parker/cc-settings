package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/jorden-parker/cc-settings/internal/catalog"
	"github.com/jorden-parker/cc-settings/internal/statusline"
)

type isolatedHome struct {
	home       string
	binFolder  string
	claudeDir  string
	configHome string
	cacheHome  string
	dataHome   string
	projectDir string
}

func isolateHome(t *testing.T, loginShell string) isolatedHome {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	isolated := isolatedHome{
		home:       filepath.Join(root, "home"),
		binFolder:  filepath.Join(root, "home", "bin"),
		claudeDir:  filepath.Join(root, "home", ".claude"),
		configHome: filepath.Join(root, "home", ".config"),
		cacheHome:  filepath.Join(root, "home", ".cache"),
		dataHome:   filepath.Join(root, "home", ".local", "share"),
		projectDir: filepath.Join(root, "project"),
	}
	for _, directory := range []string{isolated.binFolder, isolated.claudeDir, isolated.projectDir} {
		if err := os.MkdirAll(directory, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", isolated.home)
	t.Setenv("SHELL", loginShell)
	t.Setenv("ZDOTDIR", "")
	t.Setenv("GOBIN", "")
	t.Setenv("GOPATH", filepath.Join(isolated.home, "go"))
	t.Setenv("XDG_CONFIG_HOME", isolated.configHome)
	t.Setenv("XDG_CACHE_HOME", isolated.cacheHome)
	t.Setenv("XDG_DATA_HOME", isolated.dataHome)
	t.Setenv("CLAUDE_CONFIG_DIR", isolated.claudeDir)
	t.Setenv("PATH", isolated.binFolder)
	t.Chdir(isolated.projectDir)
	return isolated
}

func runCommand(t *testing.T, input string, arguments ...string) (status int, output, errorOutput string) {
	t.Helper()
	var standard, failure bytes.Buffer
	status = run(arguments, strings.NewReader(input), &standard, &failure)
	return status, standard.String(), failure.String()
}

func mustExist(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); err != nil {
		t.Fatalf("%s should exist: %v", path, err)
	}
}

func mustBeGone(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("%s should be gone (err %v)", path, err)
	}
}

func TestHelpListsEveryCommand(t *testing.T) {
	status, output, _ := runCommand(t, "", "help")
	if status != 0 {
		t.Fatalf("exit %d", status)
	}
	for _, name := range []string{"--project", "--file", "install", "update", "uninstall", "completion", "statusline", "version"} {
		if !strings.Contains(output, "cc-settings "+name) && !strings.Contains(output, "["+name) {
			t.Errorf("help lacks %q:\n%s", name, output)
		}
	}
}

func TestCompletionCommandPrintsAScriptForTheNamedShell(t *testing.T) {
	status, output, _ := runCommand(t, "", "completion", "fish")
	if status != 0 {
		t.Fatalf("exit %d", status)
	}
	for _, expected := range []string{"complete -c cc-settings", "uninstall", "update", "completion", "statusline", "-l project", "-l file -r -F", "-l dir", "-l no-completions", "-l yes", "-l purge", "-l app", "-l catalog", "-l padding", "-l config"} {
		if !strings.Contains(output, expected) {
			t.Errorf("fish script lacks %q", expected)
		}
	}
	if strings.Contains(output, "embedded-output") {
		t.Error("the maintainer-only flag should not be offered")
	}
}

func TestCompletionCommandDefaultsToTheLoginShell(t *testing.T) {
	t.Setenv("SHELL", "/bin/zsh")
	status, output, _ := runCommand(t, "", "completion")
	if status != 0 || !strings.Contains(output, "#compdef cc-settings") {
		t.Fatalf("exit %d output %q", status, output)
	}
}

func TestCompletionCommandRejectsAnUnsupportedShell(t *testing.T) {
	status, output, errorOutput := runCommand(t, "", "completion", "powershell")
	if status != 2 || output != "" || !strings.Contains(errorOutput, "bash, zsh, fish") {
		t.Fatalf("exit %d output %q error %q", status, output, errorOutput)
	}
}

func TestInstallSetsUpCompletionsForTheShellInUse(t *testing.T) {
	isolated := isolateHome(t, "/bin/zsh")
	status, output, errorOutput := runCommand(t, "", "install", "--dir", isolated.binFolder)
	if status != 0 {
		t.Fatalf("exit %d: %s", status, errorOutput)
	}
	scriptFile := filepath.Join(isolated.dataHome, "cc-settings", "completion.zsh")
	script, err := os.ReadFile(scriptFile)
	if err != nil {
		t.Fatal(err)
	}
	_, printed, _ := runCommand(t, "", "completion", "zsh")
	if string(script) != printed {
		t.Fatal("the installed script should be what `completion zsh` prints")
	}
	zshrc, _ := os.ReadFile(filepath.Join(isolated.home, ".zshrc"))
	if !strings.Contains(string(zshrc), scriptFile) {
		t.Fatalf("zshrc does not load the script:\n%s", zshrc)
	}
	if !strings.Contains(output, scriptFile) || !strings.Contains(output, ".zshrc") {
		t.Fatalf("the output should name every file it wrote:\n%s", output)
	}
}

func TestInstallCanSkipCompletions(t *testing.T) {
	isolated := isolateHome(t, "/bin/zsh")
	status, _, errorOutput := runCommand(t, "", "install", "--dir", isolated.binFolder, "--no-completions")
	if status != 0 {
		t.Fatalf("exit %d: %s", status, errorOutput)
	}
	mustExist(t, filepath.Join(isolated.binFolder, installedName()))
	mustBeGone(t, filepath.Join(isolated.dataHome, "cc-settings"))
	if zshrc, _ := os.ReadFile(filepath.Join(isolated.home, ".zshrc")); strings.Contains(string(zshrc), "completion.zsh") {
		t.Fatalf("zshrc must not load completions:\n%s", zshrc)
	}
}

func installWithPonytail(t *testing.T, isPonytailInstalled bool, bandFlag string, savedLayout *statusline.Config) (isolated isolatedHome, output, layoutPath string) {
	t.Helper()
	isolated = isolateHome(t, "/bin/zsh")
	if isPonytailInstalled {
		os.MkdirAll(filepath.Join(isolated.claudeDir, "plugins"), 0o755)
		os.WriteFile(filepath.Join(isolated.claudeDir, "plugins", "installed_plugins.json"), []byte(`{"plugins": {"ponytail@ponytail": [{}]}}`), 0o644)
	}
	if bandFlag != "" {
		os.WriteFile(filepath.Join(isolated.claudeDir, ".ponytail-band"), []byte(bandFlag), 0o644)
	}
	layoutPath = filepath.Join(isolated.configHome, "cc-settings", "statusline.json")
	if savedLayout != nil {
		if err := statusline.SaveConfig(layoutPath, *savedLayout); err != nil {
			t.Fatal(err)
		}
	}
	status, output, errorOutput := runCommand(t, "", "install", "--dir", isolated.binFolder, "--no-completions")
	if status != 0 {
		t.Fatalf("exit %d: %s", status, errorOutput)
	}
	return isolated, output, layoutPath
}

func kindsOfTheFirstLine(t *testing.T, layoutPath string) string {
	t.Helper()
	layout, _, err := statusline.LoadConfig(layoutPath)
	if err != nil {
		t.Fatal(err)
	}
	var kinds []string
	for _, segment := range layout.Lines[0] {
		kinds = append(kinds, segment.Kind)
	}
	return strings.Join(kinds, " ")
}

func TestInstallMovesPonytailFromItsBandToASavedStatusLineLayout(t *testing.T) {
	modelAndCost := statusline.Config{Lines: [][]statusline.Segment{{{Kind: "model"}, {Kind: "cost"}}}}
	isolated, output, layoutPath := installWithPonytail(t, true, "", &modelAndCost)
	if flag, _ := os.ReadFile(filepath.Join(isolated.claudeDir, ".ponytail-band")); string(flag) != "off" {
		t.Fatalf("Ponytail's band should be hidden, its flag holds %q", flag)
	}
	if kinds := kindsOfTheFirstLine(t, layoutPath); kinds != "model cost ponytail" {
		t.Fatalf("the saved layout should end with the Ponytail segment, got %q", kinds)
	}
	if !strings.Contains(output, "/ponytail band on") {
		t.Fatalf("the output should say what happened and how to undo it:\n%s", output)
	}
}

func TestInstallHidesThePonytailBandAndKeepsTheDefaultLayoutUnsaved(t *testing.T) {
	isolated, _, layoutPath := installWithPonytail(t, true, "", nil)
	if flag, _ := os.ReadFile(filepath.Join(isolated.claudeDir, ".ponytail-band")); string(flag) != "off" {
		t.Fatalf("Ponytail's band should be hidden, its flag holds %q", flag)
	}
	mustBeGone(t, layoutPath)
}

func TestInstallDoesNotAddThePonytailSegmentTwice(t *testing.T) {
	withPonytail := statusline.Config{Lines: [][]statusline.Segment{{{Kind: "model"}}, {{Kind: "ponytail", Style: "level"}}}}
	_, _, layoutPath := installWithPonytail(t, true, "", &withPonytail)
	layout, _, _ := statusline.LoadConfig(layoutPath)
	if !reflect.DeepEqual(layout, withPonytail) {
		t.Fatalf("a layout that already shows Ponytail should be left as it is, got %+v", layout)
	}
}

func TestInstallLeavesPonytailAloneOnceItsBandIsHidden(t *testing.T) {
	modelOnly := statusline.Config{Lines: [][]statusline.Segment{{{Kind: "model"}}}}
	_, output, layoutPath := installWithPonytail(t, true, "off\n", &modelOnly)
	if kinds := kindsOfTheFirstLine(t, layoutPath); kinds != "model" {
		t.Fatalf("a segment removed after the band was hidden should stay removed, got %q", kinds)
	}
	if strings.Contains(output, "/ponytail band on") {
		t.Fatalf("nothing changed, so nothing should be reported:\n%s", output)
	}
}

func TestInstallDoesNothingForPonytailWhenThePluginIsNotInstalled(t *testing.T) {
	modelOnly := statusline.Config{Lines: [][]statusline.Segment{{{Kind: "model"}}}}
	isolated, output, layoutPath := installWithPonytail(t, false, "", &modelOnly)
	mustBeGone(t, filepath.Join(isolated.claudeDir, ".ponytail-band"))
	if kinds := kindsOfTheFirstLine(t, layoutPath); kinds != "model" || strings.Contains(output, "/ponytail band on") {
		t.Fatalf("got layout %q and output:\n%s", kinds, output)
	}
}

func installEverything(t *testing.T) (isolated isolatedHome, binary, userSettings, layout string) {
	t.Helper()
	isolated = isolateHome(t, "/bin/zsh")
	if status, _, errorOutput := runCommand(t, "", "install", "--dir", isolated.binFolder); status != 0 {
		t.Fatalf("install exit %d: %s", status, errorOutput)
	}
	binary = filepath.Join(isolated.binFolder, installedName())
	userSettings = filepath.Join(isolated.claudeDir, "settings.json")
	content := "{\n  \"model\": \"opus\",\n  \"statusLine\": {\n    \"type\": \"command\",\n    \"command\": \"" + binary + " statusline --padding 1\",\n    \"padding\": 1\n  }\n}\n"
	if err := os.WriteFile(userSettings, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	layout = filepath.Join(isolated.configHome, "cc-settings", "statusline.json")
	if err := statusline.SaveConfig(layout, statusline.DefaultConfig()); err != nil {
		t.Fatal(err)
	}
	statusline.Capture(statusline.DefaultCapturePath(), []byte(`{"model":{"display_name":"Opus"}}`))
	mustExist(t, filepath.Join(isolated.cacheHome, "cc-settings"))
	return isolated, binary, userSettings, layout
}

func TestUninstallRemovesEverythingTheInstallerAndBuilderSetUp(t *testing.T) {
	isolated, binary, userSettings, layout := installEverything(t)
	status, output, errorOutput := runCommand(t, "", "uninstall", "--yes")
	if status != 0 {
		t.Fatalf("exit %d: %s", status, errorOutput)
	}
	mustBeGone(t, binary)
	mustBeGone(t, filepath.Join(isolated.dataHome, "cc-settings"))
	mustBeGone(t, filepath.Join(isolated.cacheHome, "cc-settings"))
	mustBeGone(t, filepath.Join(isolated.home, ".zshrc"))
	settingsAfter, err := os.ReadFile(userSettings)
	if err != nil {
		t.Fatal(err)
	}
	if string(settingsAfter) != "{\n  \"model\": \"opus\"\n}\n" {
		t.Fatalf("only statusLine should be removed from the settings, got:\n%s", settingsAfter)
	}
	mustExist(t, layout)
	for _, mentioned := range []string{binary, userSettings, filepath.Join(isolated.cacheHome, "cc-settings"), "--purge"} {
		if !strings.Contains(output, mentioned) {
			t.Errorf("output should mention %s:\n%s", mentioned, output)
		}
	}
}

func TestUninstallPurgeAlsoRemovesTheSavedLayout(t *testing.T) {
	isolated, _, _, _ := installEverything(t)
	if status, _, errorOutput := runCommand(t, "", "uninstall", "--yes", "--purge"); status != 0 {
		t.Fatalf("exit %d: %s", status, errorOutput)
	}
	mustBeGone(t, filepath.Join(isolated.configHome, "cc-settings"))
}

func TestUninstallAsksFirstAndStopsWhenDeclined(t *testing.T) {
	isolated, binary, userSettings, _ := installEverything(t)
	before, _ := os.ReadFile(userSettings)
	status, output, _ := runCommand(t, "n\n", "uninstall")
	if status != 1 || !strings.Contains(output, "[y/N]") {
		t.Fatalf("exit %d output %q", status, output)
	}
	mustExist(t, binary)
	mustExist(t, filepath.Join(isolated.dataHome, "cc-settings", "completion.zsh"))
	if after, _ := os.ReadFile(userSettings); string(after) != string(before) {
		t.Fatal("settings were changed although the answer was no")
	}
	if status, _, errorOutput := runCommand(t, "y\n", "uninstall"); status != 0 {
		t.Fatalf("answering y should uninstall, exit %d: %s", status, errorOutput)
	}
	mustBeGone(t, binary)
}

func TestUninstallLeavesAStatusLineThatRunsAnotherProgram(t *testing.T) {
	_, _, userSettings, _ := installEverything(t)
	foreign := "{\n  \"statusLine\": {\n    \"type\": \"command\",\n    \"command\": \"~/.claude/statusline.sh\"\n  }\n}\n"
	os.WriteFile(userSettings, []byte(foreign), 0o644)
	if status, _, errorOutput := runCommand(t, "", "uninstall", "--yes"); status != 0 {
		t.Fatalf("exit %d: %s", status, errorOutput)
	}
	if after, _ := os.ReadFile(userSettings); string(after) != foreign {
		t.Fatalf("settings changed:\n%s", after)
	}
}

func TestUninstallAlsoClearsTheStatusLineOfTheCurrentProject(t *testing.T) {
	isolated, binary, _, _ := installEverything(t)
	projectSettings := filepath.Join(isolated.projectDir, ".claude", "settings.json")
	os.MkdirAll(filepath.Dir(projectSettings), 0o755)
	os.WriteFile(projectSettings, []byte("{\"statusLine\":{\"type\":\"command\",\"command\":\""+binary+" statusline\"},\"env\":{\"A\":\"1\"}}\n"), 0o644)
	if status, _, errorOutput := runCommand(t, "", "uninstall", "--yes"); status != 0 {
		t.Fatalf("exit %d: %s", status, errorOutput)
	}
	after, _ := os.ReadFile(projectSettings)
	if strings.Contains(string(after), "statusLine") || !strings.Contains(string(after), `"A"`) {
		t.Fatalf("project settings:\n%s", after)
	}
}

func TestUpdateRejectsUnknownFlags(t *testing.T) {
	if status, _, _ := runCommand(t, "", "update", "--everything"); status != 2 {
		t.Fatalf("exit %d", status)
	}
}

func TestVersionReportsTheCommitWhenItIsKnown(t *testing.T) {
	if got := versionLine("0123456789abcdef"); got != "cc-settings "+version+" (0123456)" {
		t.Fatalf("got %q", got)
	}
	if got := versionLine(""); got != "cc-settings "+version {
		t.Fatalf("got %q", got)
	}
}

func TestHelpShowsThatTheFileFlagRepeats(t *testing.T) {
	_, output, _ := runCommand(t, "", "help")
	if !strings.Contains(output, "cc-settings [--file <file>]... [--offline] [--pick] [--project <folder>]") {
		t.Fatalf("help:\n%s", output)
	}
}

func writeNamedSettingsFile(t *testing.T, isolated isolatedHome, content string) string {
	t.Helper()
	path := filepath.Join(isolated.home, "src", "loco", "claude-code", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func editorScreen(t *testing.T, arguments ...string) string {
	t.Helper()
	var failure bytes.Buffer
	model, status := buildEditor(arguments, strings.NewReader(""), &bytes.Buffer{}, &failure)
	if model == nil {
		t.Fatalf("the editor did not start: exit %d, %s", status, failure.String())
	}
	model.Update(tea.WindowSizeMsg{Width: 160, Height: 40})
	return statusline.StripControlSequences(model.View().Content)
}

func TestFileFlagOpensTheEditorOnThatFile(t *testing.T) {
	isolated := isolateHome(t, "/bin/zsh")
	path := writeNamedSettingsFile(t, isolated, `{"env": {"CLAUDE_CODE_MAX_CONTEXT_TOKENS": "131072"}}`)
	for _, arguments := range [][]string{
		{"--file", path},
		{"--file=~/src/loco/claude-code/settings.json"},
		{"--file", "../home/src/loco/claude-code/settings.json"},
	} {
		view := editorScreen(t, arguments...)
		header := strings.SplitN(view, "\n", 2)[0]
		if !strings.Contains(header, "1 claude-code/settings.json") || strings.Contains(header, "User") || strings.Contains(header, "Managed") {
			t.Errorf("%v: the named file should be the only tab: %q", arguments, header)
		}
		if !strings.Contains(view, "Environment variables 1") {
			t.Errorf("%v: the editor should start on the named file:\n%s", arguments, view)
		}
	}
}

func TestFileFlagRepeatsAndReusesAStandardFile(t *testing.T) {
	isolated := isolateHome(t, "/bin/zsh")
	path := writeNamedSettingsFile(t, isolated, `{}`)
	userSettings := filepath.Join(isolated.claudeDir, "settings.json")
	if err := os.WriteFile(userSettings, []byte(`{"env": {"API_TIMEOUT_MS": "1", "DISABLE_TELEMETRY": "1"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	piModels := filepath.Join(isolated.home, "src", "loco", "pi", "models.json")
	view := editorScreen(t, "--file", userSettings, "--file", path, "--file", piModels, "--file", path)
	header := strings.SplitN(view, "\n", 2)[0]
	if !strings.Contains(header, "1 User") || !strings.Contains(header, "2 claude-code/settings.json") || !strings.Contains(header, "3 pi/models.json") || strings.Contains(header, " 4 ") {
		t.Fatalf("header %q", header)
	}
	if !strings.Contains(view, "Environment variables 2") {
		t.Fatalf("naming the user file first should start on the User tab:\n%s", view)
	}
}

func TestFileFlagRejectsWhatItCannotOpen(t *testing.T) {
	isolated := isolateHome(t, "/bin/zsh")
	broken := writeNamedSettingsFile(t, isolated, `{"model": `)
	if status, _, errorOutput := runCommand(t, "", "--file", broken); status != 1 || !strings.Contains(errorOutput, broken) || !strings.Contains(errorOutput, "not valid JSON") {
		t.Fatalf("invalid JSON: exit %d error %q", status, errorOutput)
	}
	if status, _, errorOutput := runCommand(t, "", "--file", isolated.projectDir); status != 1 || !strings.Contains(errorOutput, isolated.projectDir) {
		t.Fatalf("a folder: exit %d error %q", status, errorOutput)
	}
	tooMany := []string{}
	for _, name := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j"} {
		tooMany = append(tooMany, "--file", filepath.Join(isolated.home, name+".json"))
	}
	if status, _, errorOutput := runCommand(t, "", tooMany...); status != 2 || !strings.Contains(errorOutput, "at most 9") {
		t.Fatalf("ten files: exit %d error %q", status, errorOutput)
	}
	if status, _, errorOutput := runCommand(t, "", "--file", ""); status != 2 || !strings.Contains(errorOutput, "--file") {
		t.Fatalf("an empty path: exit %d error %q", status, errorOutput)
	}
}

func filesUnder(t *testing.T, folder string) map[string]string {
	t.Helper()
	contents := map[string]string{}
	err := filepath.WalkDir(folder, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := os.ReadFile(path)
		contents[path] = string(content)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return contents
}

func keyPress(name string) tea.KeyPressMsg {
	switch name {
	case "ctrl+s":
		return tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl}
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	}
	return tea.KeyPressMsg{Code: []rune(name)[0], Text: name}
}

func TestFileSessionChangesNothingThatBelongsToClaudeCode(t *testing.T) {
	isolated := isolateHome(t, "/bin/zsh")
	path := writeNamedSettingsFile(t, isolated, `{"model": "qwen"}`)
	userSettings := filepath.Join(isolated.claudeDir, "settings.json")
	if err := os.WriteFile(userSettings, []byte(`{"model": "opus", "statusLine": {"type": "command", "command": "cc-settings statusline"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := statusline.SaveConfig(statusline.DefaultConfigPath(), statusline.Config{Lines: [][]statusline.Segment{{{Kind: "model"}}}}); err != nil {
		t.Fatal(err)
	}
	before := filesUnder(t, isolated.home)
	var failure bytes.Buffer
	model, _ := buildEditor([]string{"--file", path}, strings.NewReader(""), &bytes.Buffer{}, &failure)
	if model == nil {
		t.Fatalf("the editor did not start: %s", failure.String())
	}
	for _, key := range []string{"/", "m", "o", "d", "e", "l", "enter", "enter", "x", "enter", "b", "S", "down", "enter", "n", "i", "ctrl+s"} {
		model.Update(keyPress(key))
	}
	after := filesUnder(t, isolated.home)
	layout := statusline.NamedConfigPath(statusline.DefaultConfigPath(), path)
	for file, content := range after {
		switch {
		case file == path:
			if !strings.Contains(content, "statusline --config "+layout) || !strings.Contains(content, `"model": "qwenx"`) {
				t.Errorf("the named file should hold both changes:\n%s", content)
			}
		case file == layout:
		case before[file] != content:
			t.Errorf("%s was created or changed by a --file session:\n%s", file, content)
		}
	}
	if _, saved := after[layout]; !saved {
		t.Errorf("the named file's own layout was not saved; files: %v", after)
	}
	for file := range before {
		if _, kept := after[file]; !kept {
			t.Errorf("%s was removed", file)
		}
	}
}

func TestZshCompletionOffersTheFileFlagMoreThanOnce(t *testing.T) {
	status, output, _ := runCommand(t, "", "completion", "zsh")
	if status != 0 || !strings.Contains(output, `'*--file=[`) || !strings.Contains(output, ":file:_files'") {
		t.Fatalf("exit %d:\n%s", status, output)
	}
}

type servedDocs struct {
	pages map[string]string
}

func serveDocsFixtures(t *testing.T) *servedDocs {
	t.Helper()
	served := &servedDocs{pages: map[string]string{}}
	for address, fixture := range map[string]string{"/reference": "reference.md", "/env": "envvars.md", "/schema": "schema.json", "/tools": "tools.md"} {
		content, err := os.ReadFile(filepath.Join("internal", "catalog", "testdata", fixture))
		if err != nil {
			t.Fatal(err)
		}
		served.pages[address] = string(content)
	}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		page, found := served.pages[request.URL.Path]
		if !found {
			http.NotFound(writer, request)
			return
		}
		writer.Write([]byte(page))
	}))
	t.Cleanup(server.Close)
	original := catalogEndpoints
	t.Cleanup(func() { catalogEndpoints = original })
	catalogEndpoints = catalog.Endpoints{
		Reference: server.URL + "/reference",
		EnvVars:   server.URL + "/env",
		Schema:    server.URL + "/schema",
		Tools:     server.URL + "/tools",
	}
	return served
}

func TestUpdateCatalogReportsToolsAlongsideSettings(t *testing.T) {
	serveDocsFixtures(t)
	isolated := isolateHome(t, "/bin/zsh")
	status, output, errorOutput := runCommand(t, "", "update", "--catalog")
	if status != 0 {
		t.Fatalf("status %d: %s", status, errorOutput)
	}
	if !strings.Contains(output, "6 tools") {
		t.Fatalf("the report should count the tools:\n%s", output)
	}
	mustExist(t, filepath.Join(isolated.cacheHome, "cc-settings", "catalog.json"))
}

func TestAPageThatCannotBeReadDoesNotStopTheOthersFromRefreshing(t *testing.T) {
	for address, expectedWarning := range map[string]string{"/tools": "tool table", "/env": "variables table"} {
		t.Run(address, func(t *testing.T) {
			served := serveDocsFixtures(t)
			isolateHome(t, "/bin/zsh")
			if status, _, errorOutput := runCommand(t, "", "update", "--catalog"); status != 0 {
				t.Fatalf("status %d: %s", status, errorOutput)
			}
			before := catalog.Load()
			served.pages[address] = "# A new layout\n"
			served.pages["/reference"] = strings.ReplaceAll(served.pages["/reference"], "nuCap", "xiCap")

			if status, _, errorOutput := runCommand(t, "", "update", "--check"); status != 1 || !strings.Contains(errorOutput, expectedWarning) {
				t.Fatalf("a check must fail on a page it cannot read: status %d: %s", status, errorOutput)
			}
			embedded := filepath.Join(t.TempDir(), "embedded.json")
			if status, _, errorOutput := runCommand(t, "", "update", "--embedded-output", embedded); status != 1 || !strings.Contains(errorOutput, expectedWarning) {
				t.Fatalf("the built-in catalog must not be rebuilt from a page that cannot be read: status %d: %s", status, errorOutput)
			}
			if _, err := os.Stat(embedded); !os.IsNotExist(err) {
				t.Fatalf("the built-in catalog was written: %v", err)
			}

			status, _, errorOutput := runCommand(t, "", "update", "--catalog")
			if status != 0 || !strings.Contains(errorOutput, "warning: ") || !strings.Contains(errorOutput, expectedWarning) {
				t.Fatalf("status %d: %s", status, errorOutput)
			}
			after := catalog.Load()
			if _, found := after.Setting("xiCap"); !found {
				t.Fatal("the settings were not refreshed")
			}
			if len(before.Tools) == 0 || len(before.EnvVars) == 0 || !reflect.DeepEqual(after.Tools, before.Tools) || !reflect.DeepEqual(after.EnvVars, before.EnvVars) {
				t.Fatalf("known entries were lost: %d tools and %d variables, had %d and %d", len(after.Tools), len(after.EnvVars), len(before.Tools), len(before.EnvVars))
			}
		})
	}
}

func TestUpdateCheckPassesWhenTheCatalogMatchesTheDocs(t *testing.T) {
	serveDocsFixtures(t)
	isolateHome(t, "/bin/zsh")
	if status, _, errorOutput := runCommand(t, "", "update", "--catalog"); status != 0 {
		t.Fatalf("status %d: %s", status, errorOutput)
	}
	status, output, errorOutput := runCommand(t, "", "update", "--check")
	if status != 0 {
		t.Fatalf("status %d: %s%s", status, output, errorOutput)
	}
	if !strings.Contains(output, "matches the official docs") {
		t.Fatalf("output %q", output)
	}
}

func TestUpdateCheckFailsAndListsWhatTheDocsChanged(t *testing.T) {
	served := serveDocsFixtures(t)
	isolated := isolateHome(t, "/bin/zsh")
	if status, _, errorOutput := runCommand(t, "", "update", "--catalog"); status != 0 {
		t.Fatalf("status %d: %s", status, errorOutput)
	}
	cachePath := filepath.Join(isolated.cacheHome, "cc-settings", "catalog.json")
	cachedBefore, err := os.ReadFile(cachePath)
	if err != nil {
		t.Fatal(err)
	}
	served.pages["/tools"] = strings.Replace(served.pages["/tools"], "| `WebSearch` |", "| `Workflow` | Runs a dynamic workflow | Yes |\n| `WebSearch` |", 1)
	status, output, _ := runCommand(t, "", "update", "--check")
	if status != 1 {
		t.Fatalf("status %d, want 1:\n%s", status, output)
	}
	for _, expected := range []string{"new tools: Workflow", "out of date", "cc-settings update --catalog"} {
		if !strings.Contains(output, expected) {
			t.Errorf("output misses %q:\n%s", expected, output)
		}
	}
	cachedAfter, err := os.ReadFile(cachePath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(cachedBefore, cachedAfter) {
		t.Fatal("--check must not rewrite the catalog")
	}
}

func TestUpdateCheckFailsWhenTheDocsCannotBeRead(t *testing.T) {
	served := serveDocsFixtures(t)
	isolateHome(t, "/bin/zsh")
	delete(served.pages, "/tools")
	status, _, errorOutput := runCommand(t, "", "update", "--check")
	if status != 1 || !strings.Contains(errorOutput, "tools reference") {
		t.Fatalf("status %d, error output %q", status, errorOutput)
	}
}

func TestHelpAndCompletionOfferTheFreshnessFlags(t *testing.T) {
	_, help, _ := runCommand(t, "", "help")
	for _, expected := range []string{"--offline", "--check"} {
		if !strings.Contains(help, expected) {
			t.Errorf("help misses %s", expected)
		}
	}
	_, script, _ := runCommand(t, "", "completion", "fish")
	for _, expected := range []string{"-l offline", "-l check"} {
		if !strings.Contains(script, expected) {
			t.Errorf("fish completion misses %q", expected)
		}
	}
}
