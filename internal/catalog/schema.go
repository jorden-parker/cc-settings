package catalog

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var envTableRow = regexp.MustCompile("^\\| `([A-Z][A-Z0-9_]+)` \\| (.*) \\|\\s*$")

var errNoVariablesTable = errors.New("environment variables page has no variables table; the page layout may have changed")

func parseEnvVars(markdown string) []EnvVar {
	var variables []EnvVar
	insideVariablesSection := false
	for _, line := range strings.Split(markdown, "\n") {
		if strings.HasPrefix(line, "## ") {
			insideVariablesSection = strings.TrimSpace(line) == "## Variables"
			continue
		}
		if !insideVariablesSection {
			continue
		}
		match := envTableRow.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		description := stripMarkdown(match[2])
		variables = append(variables, EnvVar{Name: match[1], Summary: firstSentence(description), Description: description})
	}
	return variables
}

type schemaNode struct {
	Type        json.RawMessage        `json:"type"`
	Description string                 `json:"description"`
	Enum        []any                  `json:"enum"`
	Items       *schemaNode            `json:"items"`
	Properties  map[string]*schemaNode `json:"properties"`
}

func (n *schemaNode) typeName() string {
	if n == nil || len(n.Type) == 0 {
		return ""
	}
	var single string
	if json.Unmarshal(n.Type, &single) == nil {
		return single
	}
	var several []string
	if json.Unmarshal(n.Type, &several) == nil {
		for _, name := range several {
			if name != "null" {
				return name
			}
		}
	}
	return ""
}

func (n *schemaNode) stringEnum() []Option {
	var options []Option
	for _, value := range n.Enum {
		text, isString := value.(string)
		if !isString {
			return nil
		}
		options = append(options, Option{Value: text})
	}
	return options
}

func (n *schemaNode) kind() (Kind, []Option) {
	switch n.typeName() {
	case "boolean":
		return KindBoolean, nil
	case "string":
		if options := n.stringEnum(); len(options) > 0 {
			return KindEnum, options
		}
		return KindString, nil
	case "integer", "number":
		return KindNumber, nil
	case "array":
		if n.Items != nil && n.Items.typeName() == "string" {
			return KindStringList, nil
		}
	}
	return KindJSON, nil
}

func (n *schemaNode) descend(path []string) *schemaNode {
	current := n
	for _, key := range path {
		if current == nil {
			return nil
		}
		current = current.Properties[key]
	}
	return current
}

func topLevelPropertyOrder(schema []byte) ([]string, error) {
	var root struct {
		Properties json.RawMessage `json:"properties"`
	}
	if err := json.Unmarshal(schema, &root); err != nil {
		return nil, fmt.Errorf("settings schema: %w", err)
	}
	if len(root.Properties) == 0 {
		return nil, nil
	}
	decoder := json.NewDecoder(bytes.NewReader(root.Properties))
	if _, err := decoder.Token(); err != nil {
		return nil, fmt.Errorf("settings schema: %w", err)
	}
	var order []string
	for decoder.More() {
		keyToken, err := decoder.Token()
		if err != nil {
			return nil, fmt.Errorf("settings schema: %w", err)
		}
		var skipped json.RawMessage
		if err := decoder.Decode(&skipped); err != nil {
			return nil, fmt.Errorf("settings schema: %w", err)
		}
		order = append(order, keyToken.(string))
	}
	return order, nil
}

func mergeSchema(settings []Setting, schema []byte) ([]Setting, bool, error) {
	var root schemaNode
	if err := json.Unmarshal(schema, &root); err != nil {
		return nil, false, fmt.Errorf("settings schema: %w", err)
	}
	known := map[string]bool{}
	for position := range settings {
		setting := &settings[position]
		known[setting.Key] = true
		node := root.descend(setting.Path())
		if node == nil {
			continue
		}
		if setting.Kind == KindString {
			if options := node.stringEnum(); len(options) > 0 && node.typeName() == "string" {
				setting.Kind = KindEnum
				setting.Options = options
			}
		}
	}
	order, err := topLevelPropertyOrder(schema)
	if err != nil {
		return nil, false, err
	}
	schemaOnlyAdded := false
	for _, key := range order {
		node := root.Properties[key]
		if node == nil || known[key] || strings.HasPrefix(key, "$") {
			continue
		}
		kind, options := node.kind()
		settings = append(settings, Setting{
			Key:         key,
			Topic:       SchemaOnlyTopic,
			Scope:       "Any file",
			Kind:        kind,
			Options:     options,
			Summary:     firstSentence(node.Description),
			Description: node.Description,
		})
		schemaOnlyAdded = true
	}
	return settings, schemaOnlyAdded, nil
}
