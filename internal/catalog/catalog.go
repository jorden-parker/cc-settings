package catalog

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jorden-parker/cc-settings/internal/appdir"
)

type Kind string

const (
	KindBoolean    Kind = "boolean"
	KindString     Kind = "string"
	KindEnum       Kind = "enum"
	KindNumber     Kind = "number"
	KindStringList Kind = "stringList"
	KindJSON       Kind = "json"
)

const (
	SchemaOnlyTopic   = "Other (schema only)"
	GlobalConfigScope = "Global config"
	docsReferenceURL  = "https://code.claude.com/docs/en/settings-reference"
)

type Option struct {
	Value       string `json:"value"`
	Description string `json:"description,omitempty"`
}

type Setting struct {
	Key         string   `json:"key"`
	Topic       string   `json:"topic"`
	Scope       string   `json:"scope"`
	Kind        Kind     `json:"kind"`
	Summary     string   `json:"summary,omitempty"`
	Description string   `json:"description,omitempty"`
	TypeText    string   `json:"typeText,omitempty"`
	Options     []Option `json:"options,omitempty"`
	Default     string   `json:"default,omitempty"`
	Example     string   `json:"example,omitempty"`
	Removed     bool     `json:"removed,omitempty"`
}

type EnvVar struct {
	Name        string `json:"name"`
	Summary     string `json:"summary,omitempty"`
	Description string `json:"description,omitempty"`
}

type Tool struct {
	Name        string `json:"name"`
	Summary     string `json:"summary,omitempty"`
	Description string `json:"description,omitempty"`
	Permission  string `json:"permission,omitempty"`
	Removed     bool   `json:"removed,omitempty"`
}

type Catalog struct {
	GeneratedAt string    `json:"generatedAt"`
	IsSlim      bool      `json:"isSlim,omitempty"`
	Topics      []string  `json:"topics"`
	Settings    []Setting `json:"settings"`
	EnvVars     []EnvVar  `json:"envVars,omitempty"`
	Tools       []Tool    `json:"tools,omitempty"`
}

type Sources struct {
	Reference []byte
	EnvVars   []byte
	Schema    []byte
	Tools     []byte
}

func (s Setting) Path() []string {
	return strings.Split(s.Key, ".")
}

func (s Setting) DocsURL() string {
	return docsReferenceURL + "#" + strings.ToLower(strings.ReplaceAll(s.Key, ".", "-"))
}

func (s Setting) EditableScopes() []string {
	scope := strings.ToLower(s.Scope)
	if strings.Contains(scope, "any file") {
		return []string{"user", "project", "local"}
	}
	var editable []string
	for _, name := range []string{"user", "project", "local"} {
		if strings.Contains(scope, name) {
			editable = append(editable, name)
		}
	}
	return editable
}

func (s Setting) IsGlobalConfig() bool {
	return s.Scope == GlobalConfigScope
}

func (c Catalog) Setting(key string) (Setting, bool) {
	for _, setting := range c.Settings {
		if setting.Key == key {
			return setting, true
		}
	}
	return Setting{}, false
}

func (c Catalog) SettingsInTopic(topic string) []Setting {
	var matching []Setting
	for _, setting := range c.Settings {
		if setting.Topic == topic {
			matching = append(matching, setting)
		}
	}
	return matching
}

func (c Catalog) EnvVar(name string) (EnvVar, bool) {
	for _, variable := range c.EnvVars {
		if variable.Name == name {
			return variable, true
		}
	}
	return EnvVar{}, false
}

func (c Catalog) Tool(name string) (Tool, bool) {
	for _, tool := range c.Tools {
		if tool.Name == name {
			return tool, true
		}
	}
	return Tool{}, false
}

func (c Catalog) GeneratedTime() time.Time {
	parsed, err := time.Parse(time.RFC3339, c.GeneratedAt)
	if err != nil {
		return time.Time{}
	}
	return parsed
}

const FreshFor = 24 * time.Hour

func (c Catalog) IsOlderThan(age time.Duration, now time.Time) bool {
	return now.Sub(c.GeneratedTime()) > age
}

func Build(sources Sources, now time.Time) (Catalog, error) {
	settings, topics, err := parseReference(string(sources.Reference))
	if err != nil {
		return Catalog{}, err
	}
	if len(sources.Schema) > 0 {
		merged, schemaOnlyAdded, err := mergeSchema(settings, sources.Schema)
		if err != nil {
			return Catalog{}, err
		}
		settings = merged
		if schemaOnlyAdded {
			topics = append(topics, SchemaOnlyTopic)
		}
	}
	var tools []Tool
	var toolsErr, envVarsErr error
	if len(sources.Tools) > 0 {
		tools, toolsErr = parseTools(string(sources.Tools))
	}
	envVars := parseEnvVars(string(sources.EnvVars))
	if len(sources.EnvVars) > 0 && len(envVars) == 0 {
		envVarsErr = errNoVariablesTable
	}
	return Catalog{
		GeneratedAt: now.UTC().Format(time.RFC3339),
		Topics:      topics,
		Settings:    settings,
		EnvVars:     envVars,
		Tools:       tools,
	}, errors.Join(toolsErr, envVarsErr)
}

func (c *Catalog) KeepMissingFrom(known Catalog) {
	if len(c.Tools) == 0 {
		c.Tools = known.Tools
	}
	if len(c.EnvVars) == 0 {
		c.EnvVars = known.EnvVars
	}
}

func (c Catalog) Slim() Catalog {
	slim := Catalog{GeneratedAt: c.GeneratedAt, IsSlim: true, Topics: c.Topics}
	for _, setting := range c.Settings {
		setting.Description = ""
		setting.Example = ""
		if len(setting.Options) > 0 {
			bare := make([]Option, len(setting.Options))
			for index, option := range setting.Options {
				bare[index] = Option{Value: option.Value}
			}
			setting.Options = bare
		}
		slim.Settings = append(slim.Settings, setting)
	}
	for _, variable := range c.EnvVars {
		variable.Description = ""
		slim.EnvVars = append(slim.EnvVars, variable)
	}
	for _, tool := range c.Tools {
		tool.Description = ""
		slim.Tools = append(slim.Tools, tool)
	}
	return slim
}

func (c Catalog) Encode() []byte {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", " ")
	encoder.Encode(c)
	return buffer.Bytes()
}

func Decode(data []byte) (Catalog, error) {
	var decoded Catalog
	if err := json.Unmarshal(data, &decoded); err != nil {
		return Catalog{}, err
	}
	if len(decoded.Settings) == 0 {
		return Catalog{}, errors.New("catalog holds no settings")
	}
	return decoded, nil
}

//go:embed embedded.json
var embeddedCatalog []byte

func Embedded() Catalog {
	decoded, err := Decode(embeddedCatalog)
	if err != nil {
		return Catalog{}
	}
	return decoded
}

func CachePath() string {
	return filepath.Join(appdir.Cache(), "catalog.json")
}

func Load() Catalog {
	return chooseNewer(Embedded(), readCached(CachePath()))
}

func readCached(path string) *Catalog {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	decoded, err := Decode(data)
	if err != nil {
		return nil
	}
	return &decoded
}

func chooseNewer(embedded Catalog, cached *Catalog) Catalog {
	if cached == nil || cached.GeneratedAt < embedded.GeneratedAt {
		return embedded
	}
	writtenBeforeToolsWereListed := len(cached.Tools) == 0 && len(embedded.Tools) > 0
	if writtenBeforeToolsWereListed {
		return embedded
	}
	return *cached
}

func WriteFile(path string, built Catalog) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	temporary := path + ".tmp"
	if err := os.WriteFile(temporary, built.Encode(), 0o644); err != nil {
		return err
	}
	return os.Rename(temporary, path)
}
