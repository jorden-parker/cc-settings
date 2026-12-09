package statusline

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/jorden-parker/cc-settings/internal/appdir"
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

func DefaultConfigPath() string {
	return filepath.Join(appdir.Config(), "statusline.json")
}

func DefaultCapturePath() string {
	return filepath.Join(appdir.Cache(), "last-payload.json")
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
