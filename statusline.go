package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/jorden-parker/cc-settings/internal/statusline"
)

func runStatusline(arguments []string, input io.Reader, output, errorOutput io.Writer) int {
	flags := flag.NewFlagSet("statusline", flag.ContinueOnError)
	flags.SetOutput(errorOutput)
	configPath := flags.String("config", statusline.DefaultConfigPath(), "status line layout file")
	padding := flags.Int("padding", 0, "the statusLine.padding value, used to fit the line to the terminal")
	if err := flags.Parse(arguments); err != nil {
		return 2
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
	config, _, err := statusline.LoadConfig(*configPath)
	if err != nil {
		fmt.Fprintf(errorOutput, "cc-settings statusline: %s is unreadable (%v); using the default layout\n", *configPath, err)
	}
	home, _ := os.UserHomeDir()
	rendered := statusline.Render(config, payload, statusline.Environment{
		Now:      time.Now(),
		Home:     home,
		Git:      statusline.QueryGit,
		MaxWidth: statusline.MaxWidthFromColumns(os.Getenv("COLUMNS"), *padding),
	})
	fmt.Fprintln(output, rendered)
	statusline.Capture(statusline.DefaultCapturePath(), raw)
	return 0
}
