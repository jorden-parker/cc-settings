package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/jorden-parker/cc-settings/internal/completion"
)

func completionScript(shell string) (string, error) {
	return completion.Script(shell, completionSpec())
}

func runCompletion(arguments []string, _ io.Reader, output, errorOutput io.Writer) int {
	shell := filepath.Base(os.Getenv("SHELL"))
	if len(arguments) > 1 {
		fmt.Fprintln(errorOutput, "usage: cc-settings completion <shell>")
		return 2
	}
	if len(arguments) == 1 {
		shell = arguments[0]
	}
	script, err := completionScript(shell)
	if err != nil {
		fmt.Fprintln(errorOutput, "cc-settings completion:", err)
		return 2
	}
	fmt.Fprint(output, script)
	return 0
}
