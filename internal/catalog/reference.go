package catalog

import (
	"encoding/json"
	"errors"
	"regexp"
	"strings"
)

var (
	indexRowPattern      = regexp.MustCompile("^\\| \\[`([^`]+)`\\]\\([^)]*\\) \\| (.*) \\| ([^|]+) \\| ([^|]+?) \\|\\s*$")
	entryHeadingPattern  = regexp.MustCompile("^### `([^`]+)`\\s*$")
	labelledBullet       = regexp.MustCompile(`^\* \*\*(Scope|Type|Default)\*\*:\s*(.*)$`)
	anyTopLevelBullet    = regexp.MustCompile(`^\* `)
	optionBullet         = regexp.MustCompile("^\\s+\\* `\"?([^`\"]+)\"?`:?\\s*(.*)$")
	inlineQuotedLiteral  = regexp.MustCompile("`\"([^`\"]+)\"`")
	markdownLink         = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	stringArrayTypeText  = regexp.MustCompile(`^array of [^,;.]*strings`)
	scopeNamePattern     = regexp.MustCompile("^\\[?`?([^`\\]]+)`?\\]?")
	sentenceEndPattern   = regexp.MustCompile(`[.!?](\s|$)`)
	codeFenceLinePattern = regexp.MustCompile("^\\s*```")
)

func stripMarkdown(text string) string {
	text = markdownLink.ReplaceAllString(text, "$1")
	text = strings.ReplaceAll(text, "**", "")
	text = strings.ReplaceAll(text, "`", "")
	text = strings.ReplaceAll(text, `\$`, "$")
	return strings.TrimSpace(text)
}

func firstSentence(text string) string {
	location := sentenceEndPattern.FindStringIndex(text)
	if location == nil {
		return strings.TrimSpace(text)
	}
	return strings.TrimSpace(text[:location[0]+1])
}

type indexRow struct {
	summary string
	topic   string
	scope   string
}

func parseIndex(lines []string) (map[string]indexRow, []string) {
	rows := map[string]indexRow{}
	var topics []string
	seenTopics := map[string]bool{}
	for _, line := range lines {
		match := indexRowPattern.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		topic := strings.TrimSpace(match[3])
		rows[match[1]] = indexRow{summary: stripMarkdown(match[2]), topic: topic, scope: strings.TrimSpace(match[4])}
		if !seenTopics[topic] {
			seenTopics[topic] = true
		}
	}
	for _, line := range lines {
		if !strings.HasPrefix(line, "## ") {
			continue
		}
		heading := strings.TrimSpace(strings.TrimPrefix(line, "## "))
		if seenTopics[heading] {
			topics = append(topics, heading)
			delete(seenTopics, heading)
		}
	}
	return rows, topics
}

type entryParser struct {
	setting          Setting
	paragraphs       []string
	currentParagraph []string
	reachedBullets   bool
	activeLabel      string
	typeLine         string
	bulletOptions    []Option
	exampleLines     []string
	exampleCaptured  bool
}

func (p *entryParser) closeParagraph() {
	if len(p.currentParagraph) > 0 {
		p.paragraphs = append(p.paragraphs, stripMarkdown(strings.Join(p.currentParagraph, " ")))
		p.currentParagraph = nil
	}
}

func (p *entryParser) consumeProse(line string) {
	if match := labelledBullet.FindStringSubmatch(line); match != nil {
		p.closeParagraph()
		p.reachedBullets = true
		p.activeLabel = match[1]
		switch match[1] {
		case "Scope":
			if scope := scopeNamePattern.FindStringSubmatch(match[2]); scope != nil {
				p.setting.Scope = strings.TrimSpace(scope[1])
			}
		case "Type":
			p.typeLine = match[2]
			p.setting.TypeText = stripMarkdown(match[2])
		case "Default":
			p.setting.Default = stripMarkdown(match[2])
		}
		return
	}
	if anyTopLevelBullet.MatchString(line) {
		p.closeParagraph()
		p.reachedBullets = true
		p.activeLabel = ""
		return
	}
	if p.reachedBullets {
		if p.activeLabel == "Type" {
			if match := optionBullet.FindStringSubmatch(line); match != nil {
				p.bulletOptions = append(p.bulletOptions, Option{Value: match[1], Description: stripMarkdown(match[2])})
			}
		}
		if strings.TrimSpace(line) != "" && !strings.HasPrefix(line, " ") {
			p.activeLabel = ""
		}
		return
	}
	trimmed := strings.TrimSpace(line)
	switch {
	case trimmed == "":
		p.closeParagraph()
	case strings.HasPrefix(trimmed, ">"), strings.HasPrefix(trimmed, "#"), strings.HasPrefix(trimmed, "|"):
		p.closeParagraph()
	default:
		p.currentParagraph = append(p.currentParagraph, trimmed)
	}
}

func (p *entryParser) finish() Setting {
	p.closeParagraph()
	setting := p.setting
	setting.Description = strings.Join(p.paragraphs, "\n\n")
	if len(p.exampleLines) > 0 {
		setting.Example = strings.Join(p.exampleLines, "\n")
	}
	exampleValue, hasExample := exampleValueFor(setting)
	setting.Kind, setting.Options = classify(p.typeLine, p.bulletOptions, exampleValue, hasExample)
	setting.Removed = strings.HasPrefix(setting.Summary, "Removed in")
	return setting
}

func documentsAnArrayMember(setting Setting) bool {
	path := setting.Path()
	if len(path) < 2 || setting.Example == "" {
		return false
	}
	var document any
	if err := json.Unmarshal([]byte(setting.Example), &document); err != nil {
		return false
	}
	current := document
	for _, key := range path[:len(path)-1] {
		object, isObject := current.(map[string]any)
		if !isObject {
			return false
		}
		current = object[key]
	}
	_, parentIsList := current.([]any)
	return parentIsList
}

func exampleValueFor(setting Setting) (any, bool) {
	if setting.Example == "" {
		return nil, false
	}
	var document any
	if err := json.Unmarshal([]byte(setting.Example), &document); err != nil {
		return nil, false
	}
	current := document
	for _, key := range setting.Path() {
		object, isObject := current.(map[string]any)
		if !isObject {
			return nil, false
		}
		next, found := object[key]
		if !found {
			return nil, false
		}
		current = next
	}
	return current, true
}

func isListOfStrings(value any) bool {
	list, isList := value.([]any)
	if !isList || len(list) == 0 {
		return false
	}
	for _, item := range list {
		if _, isString := item.(string); !isString {
			return false
		}
	}
	return true
}

func classify(typeLine string, bulletOptions []Option, exampleValue any, hasExample bool) (Kind, []Option) {
	lowered := strings.ToLower(stripMarkdown(typeLine))
	switch {
	case strings.HasPrefix(lowered, "boolean"):
		return KindBoolean, bulletOptions
	case strings.HasPrefix(lowered, "string, one of"), strings.HasPrefix(lowered, "the string"), strings.HasPrefix(lowered, `string, "`):
		options := bulletOptions
		if len(options) == 0 {
			alreadyListed := map[string]bool{}
			for _, match := range inlineQuotedLiteral.FindAllStringSubmatch(typeLine, -1) {
				if !alreadyListed[match[1]] {
					alreadyListed[match[1]] = true
					options = append(options, Option{Value: match[1]})
				}
			}
		}
		if hasExample {
			if _, exampleIsString := exampleValue.(string); !exampleIsString {
				return kindOfExample(exampleValue), nil
			}
		}
		if len(options) == 0 {
			return KindString, nil
		}
		return KindEnum, options
	case strings.HasPrefix(lowered, "string"):
		return KindString, nil
	case strings.HasPrefix(lowered, "number"), strings.HasPrefix(lowered, "integer"), strings.HasPrefix(lowered, "positive"):
		return KindNumber, nil
	case strings.HasPrefix(lowered, "array"):
		if stringArrayTypeText.MatchString(lowered) || isListOfStrings(exampleValue) {
			return KindStringList, nil
		}
		return KindJSON, nil
	case strings.HasPrefix(lowered, "object"):
		return KindJSON, nil
	}
	if hasExample {
		return kindOfExample(exampleValue), nil
	}
	return KindJSON, nil
}

func kindOfExample(value any) Kind {
	switch value.(type) {
	case bool:
		return KindBoolean
	case string:
		return KindString
	case float64:
		return KindNumber
	}
	if isListOfStrings(value) {
		return KindStringList
	}
	return KindJSON
}

func parseReference(markdown string) ([]Setting, []string, error) {
	lines := strings.Split(markdown, "\n")
	index, topics := parseIndex(lines)
	if len(index) == 0 {
		return nil, nil, errors.New("the settings reference has no key index; its layout may have changed")
	}
	var settings []Setting
	var current *entryParser
	insideCodeFence := false
	fenceIsJSON := false
	closeEntry := func() {
		if current != nil {
			if finished := current.finish(); !documentsAnArrayMember(finished) {
				settings = append(settings, finished)
			}
			current = nil
		}
	}
	for _, line := range lines {
		if codeFenceLinePattern.MatchString(line) {
			if !insideCodeFence {
				insideCodeFence = true
				fenceIsJSON = strings.Contains(line, "```json")
			} else {
				insideCodeFence = false
				if current != nil && fenceIsJSON && len(current.exampleLines) > 0 {
					current.exampleCaptured = true
				}
			}
			continue
		}
		if insideCodeFence {
			if current != nil && fenceIsJSON && !current.exampleCaptured {
				current.exampleLines = append(current.exampleLines, line)
			}
			continue
		}
		if match := entryHeadingPattern.FindStringSubmatch(line); match != nil {
			closeEntry()
			row := index[match[1]]
			current = &entryParser{setting: Setting{Key: match[1], Topic: row.topic, Scope: row.scope, Summary: row.summary}}
			continue
		}
		if strings.HasPrefix(line, "## ") || strings.HasPrefix(line, "# ") {
			closeEntry()
			continue
		}
		if current != nil {
			if strings.HasPrefix(line, "#### ") || strings.HasPrefix(line, "##### ") {
				current.closeParagraph()
				current.reachedBullets = true
				current.activeLabel = ""
				continue
			}
			current.consumeProse(line)
		}
	}
	closeEntry()
	for position := range settings {
		row, indexed := index[settings[position].Key]
		if indexed {
			settings[position].Topic = row.topic
			settings[position].Scope = row.scope
		}
	}
	return settings, topics, nil
}
