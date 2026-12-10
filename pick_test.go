package main

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/jorden-parker/cc-settings/internal/statusline"
)

type laidOutFiles struct {
	user, ollama, loco, locoPlugins, project string
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func withoutRunningProcesses(t *testing.T, environments ...string) {
	t.Helper()
	original := claudeProcessEnvironments
	claudeProcessEnvironments = func() []string { return environments }
	t.Cleanup(func() { claudeProcessEnvironments = original })
}

func layOutSettingsFiles(t *testing.T, isolated isolatedHome) laidOutFiles {
	t.Helper()
	withoutRunningProcesses(t)
	files := laidOutFiles{
		user:        filepath.Join(isolated.claudeDir, "settings.json"),
		ollama:      filepath.Join(isolated.home, ".claude-ollama", "settings.json"),
		loco:        filepath.Join(isolated.configHome, "loco", "claude-code", "settings.json"),
		locoPlugins: filepath.Join(isolated.configHome, "loco", "claude-code", ".claude", "settings.local.json"),
		project:     filepath.Join(isolated.projectDir, ".claude", "settings.json"),
	}
	writeFile(t, files.user, `{}`)
	writeFile(t, filepath.Join(isolated.home, ".claude-ollama", "CLAUDE.md"), "")
	writeFile(t, files.loco, `{"model": "qwen"}`)
	writeFile(t, files.locoPlugins, `{}`)
	writeFile(t, files.project, `{}`)
	writeFile(t, filepath.Join(isolated.home, ".claude-defaults", "state.json"), `{}`)
	writeFile(t, filepath.Join(isolated.configHome, "zed", "settings.json"), `{}`)
	writeFile(t, filepath.Join(isolated.configHome, "amp", "plugins", "x.json"), `{}`)
	writeFile(t, filepath.Join(isolated.home, "src", "loco", "claude-code", "settings.json"), `{}`)
	return files
}

func pick(t *testing.T, input string) (picked []string, listing string) {
	t.Helper()
	var output bytes.Buffer
	picked, err := pickSettingsFiles(".", strings.NewReader(input), &output)
	if err != nil {
		t.Fatalf("%q: %v\n%s", input, err, output.String())
	}
	return picked, output.String()
}

func TestPickListsEveryClaudeCodeHomeAndReturnsTheChosenFiles(t *testing.T) {
	isolated := isolateHome(t, "/bin/zsh")
	files := layOutSettingsFiles(t, isolated)
	everything := []string{files.user, files.ollama, files.loco, files.locoPlugins, files.project}
	for _, choice := range []struct {
		input string
		want  []string
	}{
		{"3\n", []string{files.loco}},
		{"5 1\n", []string{files.project, files.user}},
		{"\n", everything},
		{"all\n", everything},
	} {
		picked, listing := pick(t, choice.input)
		if !reflect.DeepEqual(picked, choice.want) {
			t.Errorf("%q: picked %v, want %v", choice.input, picked, choice.want)
		}
		for _, line := range []string{
			"1  ~/.claude/settings.json",
			"2  ~/.claude-ollama/settings.json (new)",
			"3  ~/.config/loco/claude-code/settings.json",
			"4  ~/.config/loco/claude-code/.claude/settings.local.json",
			"5  " + files.project,
		} {
			if !strings.Contains(listing, line) {
				t.Errorf("listing lacks %q:\n%s", line, listing)
			}
		}
		for _, unrelated := range []string{"claude-defaults", "zed", "amp", "src/loco"} {
			if strings.Contains(listing, unrelated) {
				t.Errorf("listing shows %s, which is not a Claude Code config:\n%s", unrelated, listing)
			}
		}
	}
}

func TestPickFindsTheConfigFolderOfARunningSession(t *testing.T) {
	isolated := isolateHome(t, "/bin/zsh")
	layOutSettingsFiles(t, isolated)
	running := filepath.Join(isolated.home, "orca", "claude-home")
	if err := os.MkdirAll(running, 0o755); err != nil {
		t.Fatal(err)
	}
	withoutRunningProcesses(t, "claude --resume HOME="+isolated.home+" CLAUDE_CONFIG_DIR="+running+" TERM=xterm", "claude CLAUDE_CONFIG_DIR=/gone/away")
	_, listing := pick(t, "\n")
	if !strings.Contains(listing, "~/orca/claude-home/settings.json (new)") {
		t.Fatalf("the running session's folder is missing:\n%s", listing)
	}
	if strings.Contains(listing, "/gone/away") {
		t.Fatalf("a folder that does not exist is listed:\n%s", listing)
	}
}

func TestPickFindsConfigFoldersTheStatusLineHasSeen(t *testing.T) {
	isolated := isolateHome(t, "/bin/zsh")
	layOutSettingsFiles(t, isolated)
	seen := filepath.Join(isolated.home, "tools", "agent-home")
	transcript := filepath.Join(seen, "projects", "-project", "session.jsonl")
	writeFile(t, transcript, "")
	payload := `{"transcript_path": "` + transcript + `", "model": {"display_name": "Opus"}}`
	if status, _, errorOutput := runCommand(t, payload, "statusline"); status != 0 {
		t.Fatalf("statusline: exit %d %s", status, errorOutput)
	}
	_, listing := pick(t, "\n")
	if !strings.Contains(listing, "~/tools/agent-home/settings.json (new)") {
		t.Fatalf("the folder the status line saw is missing:\n%s", listing)
	}
}

func TestPickRejectsAChoiceThatIsNotListed(t *testing.T) {
	isolated := isolateHome(t, "/bin/zsh")
	layOutSettingsFiles(t, isolated)
	for _, input := range []string{"6\n", "x\n", "0\n"} {
		if _, err := pickSettingsFiles(".", strings.NewReader(input), &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), strings.TrimSpace(input)) {
			t.Errorf("%q: err %v", input, err)
		}
	}
}

func TestPickFlagOpensTheChosenFilesAsTabs(t *testing.T) {
	isolated := isolateHome(t, "/bin/zsh")
	layOutSettingsFiles(t, isolated)
	var failure bytes.Buffer
	model, status := buildEditor([]string{"--pick"}, strings.NewReader("1 3\n"), &bytes.Buffer{}, &failure)
	if model == nil {
		t.Fatalf("the editor did not start: exit %d, %s", status, failure.String())
	}
	model.Update(tea.WindowSizeMsg{Width: 160, Height: 40})
	header := strings.SplitN(statusline.StripControlSequences(model.View().Content), "\n", 2)[0]
	if !strings.Contains(header, "1 User") || !strings.Contains(header, "2 claude-code/settings.json") || strings.Contains(header, " 3 ") {
		t.Fatalf("header %q", header)
	}
}
