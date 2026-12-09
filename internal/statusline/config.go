package statusline

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
)

type Segment struct {
	Kind   string `json:"kind"`
	Style  string `json:"style,omitempty"`
	Color  string `json:"color,omitempty"`
	Bold   bool   `json:"bold,omitempty"`
	Prefix string `json:"prefix,omitempty"`
	Text   string `json:"text,omitempty"`
}

type Config struct {
	Separator string      `json:"separator,omitempty"`
	Lines     [][]Segment `json:"lines"`
}

const DefaultSeparator = " │ "

var SeparatorChoices = []string{" │ ", " | ", " · ", " › ", "  ", " "}

func DefaultConfig() Config {
	return Config{
		Separator: DefaultSeparator,
		Lines: [][]Segment{{
			{Kind: "model", Color: "cyan", Bold: true},
			{Kind: "directory", Color: "blue"},
			{Kind: "git", Style: "status", Color: "magenta"},
			{Kind: "context", Color: "auto"},
			{Kind: "cost", Color: "gray"},
			{Kind: "rate5h", Style: "reset", Color: "auto"},
		}},
	}
}

func applicationDirectory(environmentVariable, unixFallback string) string {
	if configured := os.Getenv(environmentVariable); configured != "" {
		return filepath.Join(configured, "cc-settings")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(os.TempDir(), "cc-settings")
	}
	if runtime.GOOS == "windows" {
		if base, err := os.UserConfigDir(); err == nil {
			return filepath.Join(base, "cc-settings")
		}
	}
	return filepath.Join(home, unixFallback, "cc-settings")
}

func DefaultConfigPath() string {
	return filepath.Join(applicationDirectory("XDG_CONFIG_HOME", ".config"), "statusline.json")
}

func DefaultCapturePath() string {
	return filepath.Join(applicationDirectory("XDG_CACHE_HOME", ".cache"), "last-payload.json")
}

func LoadConfig(path string) (Config, bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return DefaultConfig(), false, nil
	}
	if err != nil {
		return DefaultConfig(), false, err
	}
	var config Config
	if err := json.Unmarshal(data, &config); err != nil {
		return DefaultConfig(), true, err
	}
	return config, true, nil
}

func SaveConfig(path string, config Config) error {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(config); err != nil {
		return err
	}
	return writeFileAtomically(path, buffer.Bytes())
}

func writeFileAtomically(path string, content []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(filepath.Dir(path), ".cc-settings-*.tmp")
	if err != nil {
		return err
	}
	if _, err := temporary.Write(content); err != nil {
		temporary.Close()
		os.Remove(temporary.Name())
		return err
	}
	if err := temporary.Close(); err != nil {
		os.Remove(temporary.Name())
		return err
	}
	if err := os.Rename(temporary.Name(), path); err != nil {
		os.Remove(temporary.Name())
		return err
	}
	return nil
}
