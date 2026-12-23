package statusline

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/jorden-parker/cc-settings/internal/appdir"
)

type Segment struct {
	Kind          string `json:"kind"`
	Style         string `json:"style,omitempty"`
	Color         string `json:"color,omitempty"`
	Bold          bool   `json:"bold,omitempty"`
	Prefix        string `json:"prefix,omitempty"`
	Italic        bool   `json:"italic,omitempty"`
	Underline     bool   `json:"underline,omitempty"`
	Dim           bool   `json:"dim,omitempty"`
	Strikethrough bool   `json:"strikethrough,omitempty"`
	Inverted      bool   `json:"inverted,omitempty"`
	Letters       string `json:"letters,omitempty"`
	Text          string `json:"text,omitempty"`
}

type Config struct {
	Theme           string      `json:"theme,omitempty"`
	VerticalPadding int         `json:"verticalPadding,omitempty"`
	Separator       string      `json:"separator,omitempty"`
	SeparatorColor  string      `json:"separatorColor,omitempty"`
	Lines           [][]Segment `json:"lines"`
}

const (
	DefaultSeparator   = " │ "
	MaxVerticalPadding = 3
	blankRow           = "\u2800"
)

func (c Config) BlankRows() []string {
	return slices.Repeat([]string{blankRow}, max(0, min(c.VerticalPadding, MaxVerticalPadding)))
}

type SeparatorInfo struct {
	Text  string
	Title string
}

var Separators = []SeparatorInfo{
	{DefaultSeparator, "line"}, {" | ", "pipe"}, {" · ", "dot"}, {" • ", "bullet"}, {" › ", "chevron"}, {" » ", "double chevron"},
	{" → ", "arrow"}, {" / ", "slash"}, {" ~ ", "tilde"}, {" \ue0b1 ", "Powerline chevron, needs a Nerd Font"},
	{"  ", "two spaces"}, {" ", "one space"},
}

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
			{Kind: "ponytail", Color: "auto"},
		}},
	}
}

func DefaultConfigPath() string {
	return filepath.Join(appdir.Config(), "statusline.json")
}

func DefaultCapturePath() string {
	return filepath.Join(appdir.Cache(), "last-payload.json")
}

var unsafeFileNameCharacters = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func NamedConfigPath(defaultConfigPath, settingsFile string) string {
	settingsFile = filepath.Clean(settingsFile)
	readable := filepath.Base(filepath.Dir(settingsFile)) + "-" + strings.TrimSuffix(filepath.Base(settingsFile), filepath.Ext(settingsFile))
	readable = strings.Trim(unsafeFileNameCharacters.ReplaceAllString(readable, "-"), "-.")
	fingerprint := sha256.Sum256([]byte(settingsFile))
	return filepath.Join(filepath.Dir(defaultConfigPath), "statuslines", fmt.Sprintf("%s-%x.json", readable, fingerprint[:4]))
}

func CapturePathFor(defaultConfigPath, defaultCapturePath, configPath string) string {
	if filepath.Clean(configPath) == filepath.Clean(defaultConfigPath) {
		return defaultCapturePath
	}
	configPath = filepath.Clean(configPath)
	readable := strings.TrimSuffix(filepath.Base(configPath), filepath.Ext(configPath))
	readable = strings.Trim(unsafeFileNameCharacters.ReplaceAllString(readable, "-"), "-.")
	fingerprint := sha256.Sum256([]byte(configPath))
	return filepath.Join(filepath.Dir(defaultCapturePath), fmt.Sprintf("last-payload-%s-%x.json", readable, fingerprint[:4]))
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
