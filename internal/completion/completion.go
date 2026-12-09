package completion

import (
	"fmt"
	"strings"
)

type ArgumentKind int

const (
	ArgumentNone ArgumentKind = iota
	ArgumentValue
	ArgumentFile
	ArgumentDirectory
)

type Flag struct {
	Name       string
	Summary    string
	Argument   ArgumentKind
	Repeatable bool
}

type Command struct {
	Name    string
	Summary string
	Flags   []Flag
	Choices []string
}

type Spec struct {
	Program  string
	Flags    []Flag
	Commands []Command
}

var Shells = []string{"bash", "zsh", "fish"}

func Script(shell string, spec Spec) (string, error) {
	switch shell {
	case "bash":
		return bashScript(spec), nil
	case "zsh":
		return zshScript(spec), nil
	case "fish":
		return fishScript(spec), nil
	}
	return "", fmt.Errorf("unsupported shell %q: choose one of %s", shell, strings.Join(Shells, ", "))
}

func functionName(spec Spec) string {
	return "_" + strings.ReplaceAll(spec.Program, "-", "_")
}

func commandNames(spec Spec) []string {
	names := make([]string, len(spec.Commands))
	for index, command := range spec.Commands {
		names[index] = command.Name
	}
	return names
}

func dashed(flags []Flag, wanted func(Flag) bool) []string {
	var names []string
	for _, flag := range flags {
		if wanted(flag) {
			names = append(names, "--"+flag.Name)
		}
	}
	return names
}

func anyFlag(Flag) bool { return true }

func takes(kind ArgumentKind) func(Flag) bool {
	return func(flag Flag) bool { return flag.Argument == kind }
}

func takesArgument(flag Flag) bool { return flag.Argument != ArgumentNone }

func repeats(flag Flag) bool { return flag.Repeatable }

func singleQuoted(text string) string {
	return "'" + strings.ReplaceAll(text, "'", `'\''`) + "'"
}

func bashAssignments(flags []Flag, choices []string) string {
	assignments := []string{
		"flags=" + singleQuoted(strings.Join(dashed(flags, anyFlag), " ")),
		"choices=" + singleQuoted(strings.Join(choices, " ")),
		"directory_flags=" + singleQuoted(strings.Join(dashed(flags, takes(ArgumentDirectory)), " ")),
		"file_flags=" + singleQuoted(strings.Join(dashed(flags, takes(ArgumentFile)), " ")),
		"value_flags=" + singleQuoted(strings.Join(dashed(flags, takes(ArgumentValue)), " ")),
		"repeatable_flags=" + singleQuoted(strings.Join(dashed(flags, repeats), " ")),
	}
	return strings.Join(assignments, "; ")
}

func bashScript(spec Spec) string {
	function := functionName(spec)
	var script strings.Builder
	script.WriteString(function + "() {\n")
	script.WriteString(`    local current="${COMP_WORDS[COMP_CWORD]}"
    local previous="${COMP_WORDS[COMP_CWORD-1]}"
    local command=""
    local index=1
    while [ "$index" -lt "$COMP_CWORD" ]; do
        case "${COMP_WORDS[index]}" in
`)
	if withArgument := dashed(spec.Flags, takesArgument); len(withArgument) > 0 {
		script.WriteString("            " + strings.Join(withArgument, "|") + ") index=$((index + 1)) ;;\n")
	}
	script.WriteString(`            -*) ;;
            *) command="${COMP_WORDS[index]}"; break ;;
        esac
        index=$((index + 1))
    done
    COMPREPLY=()
    local flags choices directory_flags file_flags value_flags repeatable_flags
    case "$command" in
`)
	script.WriteString(`        "") ` + bashAssignments(spec.Flags, commandNames(spec)) + " ;;\n")
	for _, command := range spec.Commands {
		script.WriteString("        " + command.Name + ") " + bashAssignments(command.Flags, command.Choices) + " ;;\n")
	}
	script.WriteString(`        *) return 0 ;;
    esac
    local path_kind=""
    case " $value_flags " in *" $previous "*) return 0 ;; esac
    case " $directory_flags " in *" $previous "*) path_kind="-d" ;; esac
    case " $file_flags " in *" $previous "*) path_kind="-f" ;; esac
    if [ -n "$path_kind" ]; then
        local IFS=$'\n'
        COMPREPLY=( $(compgen "$path_kind" -- "$current") )
        type compopt >/dev/null 2>&1 && compopt -o filenames 2>/dev/null
        return 0
    fi
    case "$current" in
        -*) COMPREPLY=( $(compgen -W "$flags" -- "$current") ) ;;
        *)
            local flag offered="$choices"
            for flag in $flags; do
                case " $repeatable_flags " in *" $flag "*) offered="$offered $flag"; continue ;; esac
                case " ${COMP_WORDS[*]} " in *" $flag "*) ;; *) offered="$offered $flag" ;; esac
            done
            COMPREPLY=( $(compgen -W "$offered" -- "$current") ) ;;
    esac
}
`)
	script.WriteString("complete -F " + function + " " + spec.Program + "\n")
	return script.String()
}

func zshDescription(text string) string {
	return strings.NewReplacer(`\`, `\\`, `:`, `\:`, `[`, `\[`, `]`, `\]`).Replace(text)
}

func zshFlagSpec(flag Flag) string {
	summary := "[" + zshDescription(flag.Summary) + "]"
	option := "--" + flag.Name
	if flag.Repeatable {
		option = "*" + option
	}
	switch flag.Argument {
	case ArgumentValue:
		return singleQuoted(option + "=" + summary + ":value:")
	case ArgumentFile:
		return singleQuoted(option + "=" + summary + ":file:_files")
	case ArgumentDirectory:
		return singleQuoted(option + "=" + summary + ":directory:_files -/")
	}
	return singleQuoted(option + summary)
}

func zshFlagWords(flags []Flag) string {
	var words []string
	for _, flag := range flags {
		word := "--" + flag.Name + ":" + zshDescription(flag.Summary)
		if flag.Repeatable {
			word = "*" + word
		}
		words = append(words, singleQuoted(word))
	}
	return strings.Join(words, " ")
}

func zshCommandArguments(command Command) []string {
	var specs []string
	for _, flag := range command.Flags {
		specs = append(specs, zshFlagSpec(flag))
	}
	if len(command.Choices) > 0 {
		specs = append(specs, singleQuoted("1:choice:("+strings.Join(command.Choices, " ")+")"))
	}
	return specs
}

func zshScript(spec Spec) string {
	function := functionName(spec)
	flagWords := function + "_flag_words"
	var script strings.Builder
	script.WriteString("#compdef " + spec.Program + "\n\n")
	script.WriteString(flagWords + "() {\n")
	script.WriteString("    [[ $PREFIX == -* ]] && return 1\n")
	script.WriteString("    local -a unused\n")
	script.WriteString("    local word name\n")
	script.WriteString("    for word in \"$@\"; do\n")
	script.WriteString("        name=${${word#\\*}%%:*}\n")
	script.WriteString("        if [[ $word == \\** ]] || (( ! ${words[(I)$name]} && ! ${words[(I)$name=*]} )); then\n")
	script.WriteString("            unused+=(\"${word#\\*}\")\n")
	script.WriteString("        fi\n")
	script.WriteString("    done\n")
	script.WriteString("    (( $#unused )) && _describe -t flags 'flag' unused\n")
	script.WriteString("}\n\n")
	script.WriteString(function + "() {\n")
	script.WriteString("    local context state state_descr line\n")
	script.WriteString("    local found=1\n")
	script.WriteString("    typeset -A opt_args\n")
	script.WriteString("    local -a commands\n")
	script.WriteString("    commands=(\n")
	for _, command := range spec.Commands {
		script.WriteString("        " + singleQuoted(zshDescription(command.Name)+":"+command.Summary) + "\n")
	}
	script.WriteString("    )\n")
	script.WriteString("    _arguments -C \\\n")
	for _, flag := range spec.Flags {
		script.WriteString("        " + zshFlagSpec(flag) + " \\\n")
	}
	script.WriteString("        '1: :->command' \\\n")
	script.WriteString("        '*:: :->arguments' && found=0\n")
	script.WriteString("    case $state in\n")
	script.WriteString("        command)\n")
	script.WriteString("            _describe -t commands 'command' commands && found=0\n")
	if len(spec.Flags) > 0 {
		script.WriteString("            " + flagWords + " " + zshFlagWords(spec.Flags) + " && found=0\n")
	}
	script.WriteString("            ;;\n")
	script.WriteString("        arguments)\n")
	script.WriteString("            case $line[1] in\n")
	for _, command := range spec.Commands {
		arguments := zshCommandArguments(command)
		if len(arguments) == 0 {
			continue
		}
		script.WriteString("                " + command.Name + ")\n")
		script.WriteString("                    _arguments " + strings.Join(arguments, " ") + " && found=0\n")
		if len(command.Flags) > 0 {
			script.WriteString("                    " + flagWords + " " + zshFlagWords(command.Flags) + " && found=0\n")
		}
		script.WriteString("                    ;;\n")
	}
	script.WriteString("            esac ;;\n")
	script.WriteString("    esac\n")
	script.WriteString("    return found\n")
	script.WriteString("}\n\n")
	register := function + "_register"
	script.WriteString(register + "() {\n")
	script.WriteString("    (( $+functions[compdef] )) || return 0\n")
	script.WriteString("    [[ -n ${_comps[" + spec.Program + "]} ]] || compdef " + function + " " + spec.Program + "\n")
	script.WriteString("}\n\n")
	script.WriteString("if ! (( $+functions[compdef] )); then\n")
	script.WriteString("    autoload -Uz compinit && compinit -i\n")
	script.WriteString("fi\n")
	script.WriteString(register + "\n")
	script.WriteString("autoload -Uz add-zsh-hook && add-zsh-hook precmd " + register + "\n")
	return script.String()
}

func fishQuoted(text string) string {
	return "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(text) + "'"
}

func fishFlag(flag Flag) string {
	line := " -l " + flag.Name
	switch flag.Argument {
	case ArgumentValue:
		line += " -x"
	case ArgumentFile:
		line += " -r -F"
	case ArgumentDirectory:
		line += " -x -a '(__fish_complete_directories)'"
	}
	return line + " -d " + fishQuoted(flag.Summary)
}

func fishFlagWord(typingWord, unused string, flag Flag) string {
	condition := "; and " + typingWord
	if !flag.Repeatable {
		condition += "; and " + unused + " " + flag.Name
	}
	return condition
}

func fishScript(spec Spec) string {
	prefix := "_" + functionName(spec)
	currentCommand, needsCommand, usingCommand := prefix+"_command", prefix+"_needs_command", prefix+"_using"
	typingWord, unused := prefix+"_typing_word", prefix+"_unused"
	var script strings.Builder
	script.WriteString("function " + currentCommand + "\n")
	script.WriteString("    set -l tokens (commandline -opc)\n")
	script.WriteString("    set -e tokens[1]\n")
	script.WriteString("    set -l skip_next 0\n")
	script.WriteString("    for token in $tokens\n")
	script.WriteString("        if test $skip_next -eq 1\n")
	script.WriteString("            set skip_next 0\n")
	script.WriteString("            continue\n")
	script.WriteString("        end\n")
	script.WriteString("        switch $token\n")
	if withArgument := dashed(spec.Flags, takesArgument); len(withArgument) > 0 {
		script.WriteString("            case " + strings.Join(withArgument, " ") + "\n")
		script.WriteString("                set skip_next 1\n")
	}
	script.WriteString("            case '-*'\n")
	script.WriteString("                continue\n")
	script.WriteString("            case '*'\n")
	script.WriteString("                echo $token\n")
	script.WriteString("                return 0\n")
	script.WriteString("        end\n")
	script.WriteString("    end\n")
	script.WriteString("    return 1\n")
	script.WriteString("end\n\n")
	script.WriteString("function " + needsCommand + "\n")
	script.WriteString("    not " + currentCommand + " >/dev/null\n")
	script.WriteString("end\n\n")
	script.WriteString("function " + usingCommand + "\n")
	script.WriteString("    set -l command (" + currentCommand + ")\n")
	script.WriteString("    and test \"$command\" = $argv[1]\n")
	script.WriteString("end\n\n")
	script.WriteString("function " + typingWord + "\n")
	script.WriteString("    set -l token (commandline -ct)\n")
	script.WriteString("    not string match -q -- '-*' \"$token\"\n")
	script.WriteString("end\n\n")
	script.WriteString("function " + unused + "\n")
	script.WriteString("    set -l tokens (commandline -opc)\n")
	script.WriteString("    not contains -- --$argv[1] $tokens\n")
	script.WriteString("    and not string match -q -- \"--$argv[1]=*\" $tokens\n")
	script.WriteString("end\n\n")
	base := "complete -c " + spec.Program
	script.WriteString(base + " -f\n")
	for _, flag := range spec.Flags {
		script.WriteString(base + " -n " + needsCommand + fishFlag(flag) + "\n")
		script.WriteString(base + " -n " + fishQuoted(needsCommand+fishFlagWord(typingWord, unused, flag)) + " -a --" + flag.Name + " -d " + fishQuoted(flag.Summary) + "\n")
	}
	for _, command := range spec.Commands {
		script.WriteString(base + " -n " + needsCommand + " -a " + command.Name + " -d " + fishQuoted(command.Summary) + "\n")
	}
	for _, command := range spec.Commands {
		condition := " -n " + fishQuoted(usingCommand+" "+command.Name)
		for _, flag := range command.Flags {
			script.WriteString(base + condition + fishFlag(flag) + "\n")
			script.WriteString(base + " -n " + fishQuoted(usingCommand+" "+command.Name+fishFlagWord(typingWord, unused, flag)) + " -a --" + flag.Name + " -d " + fishQuoted(flag.Summary) + "\n")
		}
		if len(command.Choices) > 0 {
			script.WriteString(base + condition + " -a " + fishQuoted(strings.Join(command.Choices, " ")) + "\n")
		}
	}
	return script.String()
}
