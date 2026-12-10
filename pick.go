package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/jorden-parker/cc-settings/internal/appdir"
	"github.com/jorden-parker/cc-settings/internal/settings"
)

var claudeHomeMarkers = []string{"settings.json", "CLAUDE.md", "projects", "plugins"}

var configDirectoryAssignment = regexp.MustCompile(`(?:^|\s)CLAUDE_CONFIG_DIR=(\S+)`)

var claudeProcessEnvironments = func() []string {
	switch runtime.GOOS {
	case "darwin":
		return claudeLines(psEnvironments())
	case "linux":
		return claudeLines(procEnvironments())
	}
	return nil
}

func psEnvironments() []string {
	output, err := exec.Command("ps", "-axeww", "-o", "command=").Output()
	if err != nil {
		return nil
	}
	return strings.Split(string(output), "\n")
}

func procEnvironments() []string {
	processes, _ := filepath.Glob("/proc/[0-9]*")
	var lines []string
	for _, process := range processes {
		commandLine, commandErr := os.ReadFile(filepath.Join(process, "cmdline"))
		environment, environmentErr := os.ReadFile(filepath.Join(process, "environ"))
		if commandErr == nil && environmentErr == nil {
			lines = append(lines, strings.ReplaceAll(string(commandLine)+"\x00"+string(environment), "\x00", " "))
		}
	}
	return lines
}

func claudeLines(lines []string) []string {
	var matching []string
	for _, line := range lines {
		fields := strings.Fields(line)
		if len(fields) > 0 && (filepath.Base(fields[0]) == "claude" || strings.Contains(line, "@anthropic-ai/claude-code")) {
			matching = append(matching, line)
		}
	}
	return matching
}

func seenConfigFoldersPath() string {
	return filepath.Join(appdir.Cache(), "config-folders")
}

func seenConfigFolders() []string {
	content, err := os.ReadFile(seenConfigFoldersPath())
	if err != nil {
		return nil
	}
	return strings.Fields(string(content))
}

func recordConfigFolder(folder string) {
	if folder == "" || slices.Contains(seenConfigFolders(), folder) {
		return
	}
	if err := os.MkdirAll(appdir.Cache(), 0o755); err != nil {
		return
	}
	file, err := os.OpenFile(seenConfigFoldersPath(), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer file.Close()
	fmt.Fprintln(file, folder)
}

func isDirectory(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func looksLikeClaudeHome(folder string) bool {
	if !isDirectory(folder) || !strings.Contains(strings.ToLower(filepath.Base(folder)), "claude") {
		return false
	}
	return slices.ContainsFunc(claudeHomeMarkers, func(marker string) bool { return exists(filepath.Join(folder, marker)) })
}

func claudeHomes(home string) []string {
	var scanned []string
	for _, pattern := range []string{
		filepath.Join(home, ".claude*"),
		filepath.Join(filepath.Dir(appdir.Config()), "*"),
		filepath.Join(filepath.Dir(appdir.Config()), "*", "*"),
	} {
		matches, _ := filepath.Glob(pattern)
		for _, folder := range matches {
			if looksLikeClaudeHome(folder) {
				scanned = append(scanned, folder)
			}
		}
	}
	for _, environment := range claudeProcessEnvironments() {
		for _, assignment := range configDirectoryAssignment.FindAllStringSubmatch(environment, -1) {
			scanned = append(scanned, assignment[1])
		}
	}
	scanned = append(scanned, seenConfigFolders()...)
	var homes []string
	for _, folder := range scanned {
		folder = filepath.Clean(folder)
		if isDirectory(folder) && !slices.Contains(homes, folder) {
			homes = append(homes, folder)
		}
	}
	slices.Sort(homes)
	return homes
}

func discoverSettingsFiles(project string) []string {
	environment := settings.DetectEnvironment(project)
	userHome := filepath.Clean(claudeConfigDirectory())
	homes := append([]string{userHome}, slices.DeleteFunc(claudeHomes(environment.Home), func(folder string) bool { return folder == userHome })...)
	var files []string
	add := func(path string) {
		if path = filepath.Clean(path); !slices.Contains(files, path) {
			files = append(files, path)
		}
	}
	for _, home := range homes {
		add(filepath.Join(home, "settings.json"))
		if pluginSettings := filepath.Join(home, ".claude", "settings.local.json"); exists(pluginSettings) {
			add(pluginSettings)
		}
	}
	locations := settings.Locate(environment)
	for _, projectFile := range []string{locations.Project, locations.Local} {
		if exists(projectFile) {
			add(projectFile)
		}
	}
	return files
}

func shortenedPath(path, home string) string {
	if home != "" && strings.HasPrefix(path, home+string(filepath.Separator)) {
		return "~" + strings.TrimPrefix(path, home)
	}
	return path
}

func pickSettingsFiles(project string, input io.Reader, output io.Writer) ([]string, error) {
	files := discoverSettingsFiles(project)
	home, _ := os.UserHomeDir()
	fmt.Fprintln(output, "Claude Code settings files:")
	for number, file := range files {
		note := ""
		if !exists(file) {
			note = " (new)"
		}
		fmt.Fprintf(output, "  %d  %s%s\n", number+1, shortenedPath(file, home), note)
	}
	fmt.Fprint(output, "Open which? Numbers separated by spaces, or enter for all: ")
	answer, _ := bufio.NewReader(input).ReadString('\n')
	choices := strings.Fields(answer)
	if len(choices) == 0 || (len(choices) == 1 && choices[0] == "all") {
		return files, nil
	}
	var picked []string
	for _, choice := range choices {
		number, err := strconv.Atoi(choice)
		if err != nil || number < 1 || number > len(files) {
			return nil, fmt.Errorf("%q is not one of the numbers listed", choice)
		}
		picked = append(picked, files[number-1])
	}
	return picked, nil
}
