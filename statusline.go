package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/jorden-parker/cc-settings/internal/statusline"
)

type statuslineOptions struct {
	configPath string
	padding    int
}

func statuslineFlagSet(options *statuslineOptions) *flag.FlagSet {
	flags := flag.NewFlagSet("statusline", flag.ContinueOnError)
	flags.StringVar(&options.configPath, "config", statusline.DefaultConfigPath(), "status line layout file")
	flags.IntVar(&options.padding, "padding", 0, "the statusLine.padding value, used to fit the line to the terminal")
	return flags
}

func claudeConfigDirectory() string {
	if configured := os.Getenv("CLAUDE_CONFIG_DIR"); configured != "" {
		return configured
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".claude")
}

func runStatusline(arguments []string, input io.Reader, output, errorOutput io.Writer) int {
	options := statuslineOptions{}
	if status, parsed := parseFlags(statuslineFlagSet(&options), arguments, errorOutput); !parsed {
		return status
	}
	raw, err := io.ReadAll(input)
	if err != nil {
		fmt.Fprintln(errorOutput, "cc-settings statusline:", err)
		return 1
	}
	payload, err := statusline.ParsePayload(raw)
	if err != nil {
		fmt.Fprintln(errorOutput, "cc-settings statusline:", err)
		return 1
	}
	sessionConfigDirectory := payload.ClaudeConfigDirectory()
	recordConfigFolder(sessionConfigDirectory)
	if sessionConfigDirectory == "" {
		sessionConfigDirectory = claudeConfigDirectory()
	}
	movePonytailFromItsBandToTheStatusLine(sessionConfigDirectory, options.configPath)
	config, _, err := statusline.LoadConfig(options.configPath)
	if err != nil {
		fmt.Fprintf(errorOutput, "cc-settings statusline: %s is unreadable (%v); using the default layout\n", options.configPath, err)
	}
	home, _ := os.UserHomeDir()
	rendered := statusline.Render(config, payload, statusline.Environment{
		Now:      time.Now(),
		Home:     home,
		Git:      statusline.QueryGit,
		Ponytail: statusline.PonytailIn(claudeConfigDirectory()),
		MaxWidth: statusline.MaxWidthFromColumns(os.Getenv("COLUMNS"), options.padding),
	})
	fmt.Fprintln(output, rendered)
	statusline.Capture(statusline.CapturePathFor(statusline.DefaultConfigPath(), statusline.DefaultCapturePath(), options.configPath), raw)
	return 0
}
