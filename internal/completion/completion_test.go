package completion

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func sampleSpec() Spec {
	return Spec{
		Program: "cc-settings",
		Flags: []Flag{
			{Name: "file", Summary: "settings file to edit", Argument: ArgumentFile, Repeatable: true},
			{Name: "project", Summary: "project directory to edit", Argument: ArgumentDirectory},
		},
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

const zshTabPress = `zmodload zsh/zpty
script=$1 line=$2 home=$3
zpty session env HOME=$home ZDOTDIR=$home TERM=xterm zsh -f -i
zpty -w session "autoload -Uz compinit && compinit -i -d $home/.zcompdump; source $script; report-completion() { zle complete-word; print -r -- \"<BUFFER>\$BUFFER</BUFFER>\" }; zle -N report-completion; bindkey '^I' report-completion; echo REA''DY"
zpty -r -m session ready '*READY*' || exit 1
zpty -w -n session "$line"$'\t'
zpty -r -m session result '*</BUFFER>*' || exit 1
result=${result##*<BUFFER>}
print -r -- "${result%%</BUFFER>*}"
zpty -d session
`

func zshLineAfterTab(t *testing.T, commandLine string) string {
	t.Helper()
	binary := shellBinary(t, "zsh")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, binary, "-f", "-c", zshTabPress, "zsh", writeScript(t, "zsh"), commandLine, t.TempDir()).CombinedOutput()
	if err != nil {
		t.Fatalf("pressing tab in zsh after %q: %v\n%s", commandLine, err, output)
	}
	return strings.TrimSpace(strings.ReplaceAll(string(output), "\r", ""))
}

func TestZshCompletesCommandsFlagsAndChoices(t *testing.T) {
	for typed, want := range map[string]string{
		"cc-settings comp":           "cc-settings completion",
		"cc-settings --pro":          "cc-settings --project=",
		"cc-settings install --no":   "cc-settings install --no-completions",
		"cc-settings completion fi":  "cc-settings completion fish",
		"cc-settings statusline --c": "cc-settings statusline --config=",
	} {
		if got := zshLineAfterTab(t, typed); got != want {
			t.Errorf("%q: got %q, want %q", typed, got, want)
		}
	}
}

func TestRepeatableFlagsCanBeCompletedMoreThanOnce(t *testing.T) {
	script, err := Script("zsh", sampleSpec())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(script, `'*--file=[settings file to edit]:file:_files'`) {
		t.Errorf("zsh must mark --file as repeatable:\n%s", script)
	}
	if strings.Contains(script, `'*--project=`) {
		t.Error("zsh must offer --project only once")
	}
	folder := t.TempDir()
	for _, name := range []string{"first.json", "second.json"} {
		if err := os.WriteFile(filepath.Join(folder, name), []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	first := filepath.Join(folder, "first.json")
	if got := bashCompletions(t, "cc-settings", "--file", first, "--file", filepath.Join(folder, "sec")); got != filepath.Join(folder, "second.json") {
		t.Errorf("bash second --file: got %q", got)
	}
	if got := fishCompletions(t, "cc-settings --file "+first+" --file "+filepath.Join(folder, "sec")); got != filepath.Join(folder, "second.json") {
		t.Errorf("fish second --file: got %q", got)
	}
	if got := fishCompletions(t, "cc-settings --file "+first+" comp"); got != "completion" {
		t.Errorf("fish command after --file: got %q", got)
	}
	second := filepath.Join(folder, "second.json")
	for typed, want := range map[string]string{
		"cc-settings --file " + filepath.Join(folder, "fir"):                       "cc-settings --file " + first,
		"cc-settings --file " + first + " --file " + filepath.Join(folder, "s"):    "cc-settings --file " + first + " --file " + second,
		"cc-settings --file=" + filepath.Join(folder, "sec"):                       "cc-settings --file=" + second,
		"cc-settings --file " + first + " comp":                                    "cc-settings --file " + first + " completion",
		"cc-settings --project " + folder + " --project " + folder[:len(folder)-2]: "cc-settings --project " + folder + " --project " + folder[:len(folder)-2],
	} {
		if got := zshLineAfterTab(t, typed); got != want {
			t.Errorf("zsh %q: got %q, want %q", typed, got, want)
		}
	}
}
