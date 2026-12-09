package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jorden-parker/cc-settings/internal/statusline"
)

func isolateApplicationDirectories(t *testing.T) (configHome, cacheHome string) {
	t.Helper()
	configHome = filepath.Join(t.TempDir(), "config")
	cacheHome = filepath.Join(t.TempDir(), "cache")
	t.Setenv("XDG_CONFIG_HOME", configHome)
	t.Setenv("XDG_CACHE_HOME", cacheHome)
	t.Setenv("COLUMNS", "")
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(t.TempDir(), "claude"))
	return configHome, cacheHome
}

func samplePayload(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("internal", "statusline", "testdata", "payload.json"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestStatuslineCommandRendersTheConfiguredLineAndCapturesThePayload(t *testing.T) {
	configHome, cacheHome := isolateApplicationDirectories(t)
	config := statusline.Config{Separator: " | ", Lines: [][]statusline.Segment{{{Kind: "model"}, {Kind: "cost"}, {Kind: "context", Style: "percent"}}}}
	if err := statusline.SaveConfig(filepath.Join(configHome, "cc-settings", "statusline.json"), config); err != nil {
		t.Fatal(err)
	}
	var output, errorOutput bytes.Buffer
	status := run([]string{"statusline"}, bytes.NewReader(samplePayload(t)), &output, &errorOutput)
	if status != 0 {
		t.Fatalf("exit %d: %s", status, errorOutput.String())
	}
	if got := statusline.StripControlSequences(output.String()); got != "Opus 5.5 | $1.23 | 52%\n" {
		t.Fatalf("got %q", got)
	}
	captured, _, err := statusline.LoadCaptured(filepath.Join(cacheHome, "cc-settings", "last-payload.json"))
	if err != nil {
		t.Fatalf("payload was not captured: %v", err)
	}
	if captured.SessionID != "0f8c2a5e-1111-2222-3333-444455556666" {
		t.Fatalf("captured the wrong payload: %q", captured.SessionID)
	}
}

func TestStatuslineCommandUsesTheDefaultLayoutWithoutAConfigFile(t *testing.T) {
	isolateApplicationDirectories(t)
	var output, errorOutput bytes.Buffer
	if status := run([]string{"statusline"}, bytes.NewReader(samplePayload(t)), &output, &errorOutput); status != 0 {
		t.Fatalf("exit %d: %s", status, errorOutput.String())
	}
	plain := statusline.StripControlSequences(output.String())
	if !strings.HasPrefix(plain, "Opus 5.5 │ api") || !strings.Contains(plain, "52%") {
		t.Fatalf("got %q", plain)
	}
}

const levelFileOfTheSamplePayloadsProject = "ponytail-modes/5e46ed710cfa95e556afdc53a9e2ffe2b0301868bfbf3bc95aad2141a0e7088c"

func samplePayloadOfASessionIn(t *testing.T, claudeConfigDirectory string) []byte {
	t.Helper()
	var payload map[string]any
	if err := json.Unmarshal(samplePayload(t), &payload); err != nil {
		t.Fatal(err)
	}
	if claudeConfigDirectory == "" {
		delete(payload, "transcript_path")
	} else {
		payload["transcript_path"] = filepath.Join(claudeConfigDirectory, "projects", "widget", "0f8c2a5e.jsonl")
	}
	rewritten, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	return rewritten
}

func installPonytailIn(t *testing.T, claudeConfigDirectory, levelOfTheSampleProject string) {
	t.Helper()
	for _, folder := range []string{"plugins", "ponytail-modes"} {
		if err := os.MkdirAll(filepath.Join(claudeConfigDirectory, folder), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	os.WriteFile(filepath.Join(claudeConfigDirectory, "plugins", "installed_plugins.json"), []byte(`{"plugins": {"ponytail@ponytail": [{}]}}`), 0o644)
	os.WriteFile(filepath.Join(claudeConfigDirectory, levelFileOfTheSamplePayloadsProject), []byte(levelOfTheSampleProject), 0o644)
}

func plainStatusline(t *testing.T, payload []byte, arguments ...string) string {
	t.Helper()
	var output, errorOutput bytes.Buffer
	if status := run(append([]string{"statusline"}, arguments...), bytes.NewReader(payload), &output, &errorOutput); status != 0 {
		t.Fatalf("exit %d: %s", status, errorOutput.String())
	}
	return statusline.StripControlSequences(output.String())
}

func TestStatuslineCommandShowsThePonytailLevelOnceThePluginIsInstalled(t *testing.T) {
	isolateApplicationDirectories(t)
	claudeDirectory := os.Getenv("CLAUDE_CONFIG_DIR")
	sessionWithoutATranscript := samplePayloadOfASessionIn(t, "")
	if plain := plainStatusline(t, sessionWithoutATranscript); strings.Contains(plain, "PONYTAIL") {
		t.Fatalf("Ponytail is not installed, got %q", plain)
	}
	mustBeGone(t, filepath.Join(claudeDirectory, ".ponytail-band"))
	installPonytailIn(t, claudeDirectory, "lite")
	if plain := plainStatusline(t, sessionWithoutATranscript); !strings.HasSuffix(plain, " │ [PONYTAIL:LITE]\n") {
		t.Fatalf("got %q", plain)
	}
	if flag, _ := os.ReadFile(filepath.Join(claudeDirectory, ".ponytail-band")); string(flag) != "off" {
		t.Fatalf("showing the level in the status line should hide Ponytail's band, its flag holds %q", flag)
	}
}

func TestStatuslineCommandMovesPonytailForAConfigWithItsOwnHomeAndLayout(t *testing.T) {
	isolateApplicationDirectories(t)
	defaultClaudeDirectory := os.Getenv("CLAUDE_CONFIG_DIR")
	installPonytailIn(t, defaultClaudeDirectory, "ultra")
	os.WriteFile(filepath.Join(defaultClaudeDirectory, ".ponytail-band"), []byte("off"), 0o644)
	locoClaudeHome := filepath.Join(t.TempDir(), "loco", "claude-code")
	installPonytailIn(t, locoClaudeHome, "lite")
	locoLayout := filepath.Join(t.TempDir(), "statuslines", "loco.json")
	if err := statusline.SaveConfig(locoLayout, statusline.Config{Separator: " | ", Lines: [][]statusline.Segment{{{Kind: "model"}}}}); err != nil {
		t.Fatal(err)
	}
	locoSession := samplePayloadOfASessionIn(t, locoClaudeHome)
	if plain := plainStatusline(t, locoSession, "--config", locoLayout); plain != "Opus 5.5 | [PONYTAIL:LITE]\n" {
		t.Fatalf("the level of the session's own Claude home should join its own layout, got %q", plain)
	}
	if flag, _ := os.ReadFile(filepath.Join(locoClaudeHome, ".ponytail-band")); string(flag) != "off" {
		t.Fatalf("the band should be hidden in the session's own Claude home, its flag holds %q", flag)
	}
	layout, _, _ := statusline.LoadConfig(locoLayout)
	if len(layout.Lines[0]) != 2 || layout.Lines[0][1].Kind != "ponytail" {
		t.Fatalf("the config's own layout should gain the segment, got %+v", layout)
	}
	layout.Lines[0] = layout.Lines[0][:1]
	statusline.SaveConfig(locoLayout, layout)
	if plain := plainStatusline(t, locoSession, "--config", locoLayout); plain != "Opus 5.5\n" {
		t.Fatalf("a segment removed after the band was hidden should stay removed, got %q", plain)
	}
}

func TestStatuslineCommandFitsTheWidthClaudeCodeReports(t *testing.T) {
	configHome, _ := isolateApplicationDirectories(t)
	t.Setenv("COLUMNS", "30")
	config := statusline.Config{Separator: " | ", Lines: [][]statusline.Segment{{{Kind: "model"}, {Kind: "directory", Style: "project"}, {Kind: "cost"}, {Kind: "version"}}}}
	statusline.SaveConfig(filepath.Join(configHome, "cc-settings", "statusline.json"), config)
	var output, errorOutput bytes.Buffer
	run([]string{"statusline", "--padding", "2"}, bytes.NewReader(samplePayload(t)), &output, &errorOutput)
	if got := statusline.StripControlSequences(output.String()); got != "Opus 5.5 | widget\n" {
		t.Fatalf("width 30 with padding 2 leaves 22 columns, got %q", got)
	}
}

func TestStatuslineCommandAcceptsAnExplicitConfigPath(t *testing.T) {
	isolateApplicationDirectories(t)
	path := filepath.Join(t.TempDir(), "custom.json")
	statusline.SaveConfig(path, statusline.Config{Lines: [][]statusline.Segment{{{Kind: "version"}}}})
	var output, errorOutput bytes.Buffer
	run([]string{"statusline", "--config", path}, bytes.NewReader(samplePayload(t)), &output, &errorOutput)
	if got := output.String(); got != "v2.1.340\n" {
		t.Fatalf("got %q", got)
	}
}

func TestStatuslineCommandFailsQuietlyOnBadInput(t *testing.T) {
	_, cacheHome := isolateApplicationDirectories(t)
	var output, errorOutput bytes.Buffer
	status := run([]string{"statusline"}, strings.NewReader("not json"), &output, &errorOutput)
	if status == 0 || output.Len() != 0 || errorOutput.Len() == 0 {
		t.Fatalf("status %d stdout %q stderr %q", status, output.String(), errorOutput.String())
	}
	if _, err := os.Stat(filepath.Join(cacheHome, "cc-settings", "last-payload.json")); err == nil {
		t.Fatal("unparseable input must not be captured")
	}
}

func TestVersionAndUnknownCommand(t *testing.T) {
	var output, errorOutput bytes.Buffer
	if status := run([]string{"version"}, strings.NewReader(""), &output, &errorOutput); status != 0 || !strings.Contains(output.String(), version) {
		t.Fatalf("status %d output %q", status, output.String())
	}
	output.Reset()
	if status := run([]string{"no-such-command"}, strings.NewReader(""), &output, &errorOutput); status != 2 {
		t.Fatalf("unknown command should exit 2, got %d", status)
	}
}

func TestInstallCommandCopiesTheBinaryIntoAFolderOnPath(t *testing.T) {
	directory := isolateHome(t, "/bin/zsh").binFolder
	var output, errorOutput bytes.Buffer
	if status := run([]string{"install", "--dir", directory}, strings.NewReader(""), &output, &errorOutput); status != 0 {
		t.Fatalf("exit %d: %s", status, errorOutput.String())
	}
	installed, err := os.Stat(filepath.Join(directory, installedName()))
	if err != nil || installed.Size() == 0 {
		t.Fatalf("binary not installed: %v", err)
	}
	if !strings.Contains(output.String(), "already on your PATH") {
		t.Fatalf("output %q", output.String())
	}
}

func TestInstallCommandAddsTheFolderToPathWhenItIsNotThere(t *testing.T) {
	home := isolateHome(t, "/bin/zsh").home
	t.Setenv("PATH", "/usr/bin")
	directory := filepath.Join(home, "tools")
	var output, errorOutput bytes.Buffer
	if status := run([]string{"install", "--dir", directory}, strings.NewReader(""), &output, &errorOutput); status != 0 {
		t.Fatalf("exit %d: %s", status, errorOutput.String())
	}
	zshrc, err := os.ReadFile(filepath.Join(home, ".zshrc"))
	if err != nil || !strings.Contains(string(zshrc), directory) {
		t.Fatalf("zshrc %q err %v", zshrc, err)
	}
	if !strings.Contains(output.String(), ".zshrc") || !strings.Contains(output.String(), "new terminal") {
		t.Fatalf("output %q", output.String())
	}
}

func TestInstallCommandAddsTheFolderToEveryShellEvenWhenTheCurrentPathHasIt(t *testing.T) {
	isolated := isolateHome(t, "/bin/zsh")
	os.MkdirAll(filepath.Join(isolated.configHome, "fish"), 0o755)
	var output, errorOutput bytes.Buffer
	if status := run([]string{"install", "--dir", isolated.binFolder}, strings.NewReader(""), &output, &errorOutput); status != 0 {
		t.Fatalf("exit %d: %s", status, errorOutput.String())
	}
	zshrc, err := os.ReadFile(filepath.Join(isolated.home, ".zshrc"))
	if err != nil || !strings.Contains(string(zshrc), `export PATH="`+isolated.binFolder+`:$PATH"`) {
		t.Fatalf("zshrc %q err %v", zshrc, err)
	}
	fishFile, err := os.ReadFile(filepath.Join(isolated.configHome, "fish", "conf.d", "cc-settings.fish"))
	if err != nil || !strings.Contains(string(fishFile), isolated.binFolder) {
		t.Fatalf("fish file %q err %v", fishFile, err)
	}
}

func TestStatuslineCommandKeepsEachLayoutsCapturedPayloadApart(t *testing.T) {
	configHome, cacheHome := isolateApplicationDirectories(t)
	defaultConfig := filepath.Join(configHome, "cc-settings", "statusline.json")
	defaultCapture := filepath.Join(cacheHome, "cc-settings", "last-payload.json")
	layout := statusline.NamedConfigPath(defaultConfig, "/home/me/src/loco/claude-code/settings.json")
	statusline.SaveConfig(layout, statusline.Config{Lines: [][]statusline.Segment{{{Kind: "version"}}}})
	var output, errorOutput bytes.Buffer
	if status := run([]string{"statusline", "--config", layout}, bytes.NewReader(samplePayload(t)), &output, &errorOutput); status != 0 || output.String() != "v2.1.340\n" {
		t.Fatalf("exit %d output %q error %q", status, output.String(), errorOutput.String())
	}
	if _, err := os.Stat(defaultCapture); err == nil {
		t.Fatal("a named layout must not overwrite the payload captured for Claude Code's own status line")
	}
	if _, _, err := statusline.LoadCaptured(statusline.CapturePathFor(defaultConfig, defaultCapture, layout)); err != nil {
		t.Fatalf("the named layout's payload was not captured: %v", err)
	}
}
