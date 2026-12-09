package completion

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func sampleSpec() Spec {
	return Spec{
		Program: "cc-settings",
		Flags:   []Flag{{Name: "project", Summary: "project directory to edit", Argument: ArgumentDirectory}},
		Commands: []Command{
			{Name: "install", Summary: "copy this binary onto your PATH", Flags: []Flag{
				{Name: "dir", Summary: "install into this folder", Argument: ArgumentDirectory},
				{Name: "no-completions", Summary: "skip shell completions"},
			}},
			{Name: "statusline", Summary: "render the status line", Flags: []Flag{
				{Name: "config", Summary: "layout file", Argument: ArgumentFile},
				{Name: "padding", Summary: "padding value", Argument: ArgumentValue},
			}},
			{Name: "completion", Summary: "print a completion script", Choices: []string{"bash", "zsh", "fish"}},
			{Name: "version", Summary: "print the version"},
		},
	}
}

func writeScript(t *testing.T, shell string) string {
	t.Helper()
	script, err := Script(shell, sampleSpec())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "completion."+shell)
	if err := os.WriteFile(path, []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func shellBinary(t *testing.T, name string) string {
	t.Helper()
	path, err := exec.LookPath(name)
	if err != nil {
		t.Skipf("%s is not installed", name)
	}
	return path
}

func TestEveryScriptMentionsEveryCommandAndFlag(t *testing.T) {
	for _, shell := range Shells {
		script, err := Script(shell, sampleSpec())
		if err != nil {
			t.Fatal(err)
		}
		for _, expected := range []string{"install", "statusline", "completion", "version", "project", "dir", "no-completions", "config", "padding", "bash", "zsh", "fish"} {
			if !strings.Contains(script, expected) {
				t.Errorf("%s script lacks %q", shell, expected)
			}
		}
	}
}

func TestUnknownShellIsRejectedWithTheSupportedList(t *testing.T) {
	_, err := Script("powershell", sampleSpec())
	if err == nil || !strings.Contains(err.Error(), "bash, zsh, fish") {
		t.Fatalf("got %v", err)
	}
}

func TestScriptsParseInTheirShells(t *testing.T) {
	checks := map[string][]string{"bash": {"-n"}, "zsh": {"-n"}, "fish": {"--no-execute"}}
	for shell, arguments := range checks {
		t.Run(shell, func(t *testing.T) {
			binary := shellBinary(t, shell)
			output, err := exec.Command(binary, append(arguments, writeScript(t, shell))...).CombinedOutput()
			if err != nil {
				t.Fatalf("%s rejected its script: %v\n%s", shell, err, output)
			}
		})
	}
}

func bashCompletions(t *testing.T, words ...string) string {
	t.Helper()
	binary := shellBinary(t, "bash")
	quoted := make([]string, len(words))
	for index, word := range words {
		quoted[index] = "'" + word + "'"
	}
	program := `source "$1"; COMP_WORDS=(` + strings.Join(quoted, " ") + `); COMP_CWORD=$((${#COMP_WORDS[@]}-1)); _cc_settings; printf '%s\n' "${COMPREPLY[@]}"`
	output, err := exec.Command(binary, "-c", program, "bash", writeScript(t, "bash")).CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, output)
	}
	return strings.Join(strings.Fields(string(output)), " ")
}

func TestBashCompletesCommandsFlagsAndChoices(t *testing.T) {
	if got := bashCompletions(t, "cc-settings", "comp"); got != "completion" {
		t.Errorf("command: got %q", got)
	}
	if got := bashCompletions(t, "cc-settings", "--pr"); got != "--project" {
		t.Errorf("top-level flag: got %q", got)
	}
	if got := bashCompletions(t, "cc-settings", "install", "--"); got != "--dir --no-completions" {
		t.Errorf("command flags: got %q", got)
	}
	if got := bashCompletions(t, "cc-settings", "completion", ""); got != "bash zsh fish" {
		t.Errorf("choices: got %q", got)
	}
	if got := bashCompletions(t, "cc-settings", "version", ""); got != "" {
		t.Errorf("a command without flags should offer nothing, got %q", got)
	}
}

func fishCompletions(t *testing.T, commandLine string) string {
	t.Helper()
	binary := shellBinary(t, "fish")
	command := exec.Command(binary, "--no-config", "-c", `source $argv[1]; complete -C $argv[2]`, writeScript(t, "fish"), commandLine)
	command.Env = append(os.Environ(), "HOME="+t.TempDir())
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, output)
	}
	var names []string
	for _, line := range strings.Split(strings.TrimSpace(string(output)), "\n") {
		if name, _, _ := strings.Cut(line, "\t"); name != "" {
			names = append(names, name)
		}
	}
	return strings.Join(names, " ")
}

func TestFishCompletesCommandsFlagsAndChoices(t *testing.T) {
	if got := fishCompletions(t, "cc-settings comp"); got != "completion" {
		t.Errorf("command: got %q", got)
	}
	if got := fishCompletions(t, "cc-settings install --"); got != "--dir --no-completions" {
		t.Errorf("command flags: got %q", got)
	}
	if got := fishCompletions(t, "cc-settings completion "); got != "bash fish zsh" && got != "bash zsh fish" {
		t.Errorf("choices: got %q", got)
	}
	if got := fishCompletions(t, "cc-settings install --proj"); got != "" {
		t.Errorf("a top-level flag must not be offered after a command, got %q", got)
	}
}

func TestZshScriptRegistersItsFunction(t *testing.T) {
	binary := shellBinary(t, "zsh")
	program := `source "$1"; print -r -- "$_comps[cc-settings]"`
	command := exec.Command(binary, "-f", "-c", program, "zsh", writeScript(t, "zsh"))
	command.Env = append(os.Environ(), "HOME="+t.TempDir(), "ZDOTDIR="+t.TempDir())
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, output)
	}
	if got := strings.TrimSpace(string(output)); got != "_cc_settings" {
		t.Fatalf("zsh did not register the completion function, got %q", got)
	}
}
