package statusline

import (
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
)

type GitStatus struct {
	Branch    string
	Staged    int
	Modified  int
	Untracked int
}

type Environment struct {
	Now      time.Time
	Home     string
	Git      func(directory string) (GitStatus, bool)
	Ponytail func(claudeConfigDirectory, projectDirectory string) (level string, isInstalled bool)
	MaxWidth int
	Theme    string
}

type StyleInfo struct {
	Name  string
	Title string
}

type KindInfo struct {
	Name      string
	Title     string
	Source    string
	Absent    string
	Styles    []StyleInfo
	AutoColor bool
	Gradient  bool
}

var ColorNames = []string{"", "auto", "gradient", "red", "green", "yellow", "blue", "magenta", "cyan", "white", "gray"}

var colorCodes = map[string]string{
	"red": "31", "green": "32", "yellow": "33", "blue": "34",
	"magenta": "35", "cyan": "36", "white": "37", "gray": "90",
}

const (
	barWidth           = 10
	filledCell         = '█'
	emptyCell          = '░'
	BuiltInSpacing     = 2
	warningPercentage  = 70
	criticalPercentage = 90
)

type rendering struct {
	text       string
	autoColor  string
	percentage *float64
	link       string
}

func usage(text string, percentage float64) rendering {
	return rendering{text: text, autoColor: thresholdColor(percentage), percentage: &percentage}
}

type renderer struct {
	isBlock     bool
	payload     Payload
	environment Environment
	git         GitStatus
	gitFound    bool
	gitQueried  bool
}

type kindDefinition struct {
	info   KindInfo
	render func(*renderer, string) rendering
}

func Kinds() []KindInfo {
	infos := make([]KindInfo, len(kindDefinitions))
	for index, definition := range kindDefinitions {
		infos[index] = definition.info
	}
	return infos
}

func KindNamed(name string) (KindInfo, bool) {
	for _, definition := range kindDefinitions {
		if definition.info.Name == name {
			return definition.info, true
		}
	}
	return KindInfo{}, false
}

func single(title string) []StyleInfo {
	return []StyleInfo{{Name: "", Title: title}}
}

func thresholdColor(percentage float64) string {
	switch {
	case percentage >= criticalPercentage:
		return "red"
	case percentage >= warningPercentage:
		return "yellow"
	}
	return "green"
}

func bar(percentage float64) string {
	filled := int(math.Round(percentage / 100 * barWidth))
	filled = max(0, min(barWidth, filled))
	return strings.Repeat(string(filledCell), filled) + strings.Repeat(string(emptyCell), barWidth-filled)
}

func percentText(percentage float64) string {
	return strconv.Itoa(int(math.Round(percentage))) + "%"
}

func formatTokens(tokens int64) string {
	switch {
	case tokens >= 1_000_000:
		return trimTrailingZero(fmt.Sprintf("%.1f", float64(tokens)/1_000_000)) + "M"
	case tokens >= 1_000:
		return trimTrailingZero(fmt.Sprintf("%.1f", float64(tokens)/1_000)) + "k"
	}
	return strconv.FormatInt(tokens, 10)
}

func trimTrailingZero(number string) string {
	return strings.TrimSuffix(number, ".0")
}

func formatDuration(duration time.Duration) string {
	seconds := int64(duration / time.Second)
	switch {
	case seconds < 60:
		return fmt.Sprintf("%ds", seconds)
	case seconds < 3600:
		return fmt.Sprintf("%dm%02ds", seconds/60, seconds%60)
	case seconds < 86400:
		return fmt.Sprintf("%dh%02dm", seconds/3600, seconds%3600/60)
	}
	return fmt.Sprintf("%dd%02dh", seconds/86400, seconds%86400/3600)
}

func (r *renderer) gitStatus() (GitStatus, bool) {
	if !r.gitQueried {
		r.gitQueried = true
		if r.environment.Git != nil {
			r.git, r.gitFound = r.environment.Git(r.payload.currentDirectory())
		}
	}
	return r.git, r.gitFound
}

func plural(count int64, singular, pluralForm string) string {
	if count == 1 {
		return "1 " + singular
	}
	return strconv.FormatInt(count, 10) + " " + pluralForm
}

func spacedName(identifier string) string {
	return strings.ReplaceAll(identifier, "_", " ")
}

func firstCharacters(text string, count int) string {
	if len(text) > count {
		return text[:count]
	}
	return text
}

func (r *renderer) homeRelative(path string) string {
	home := r.environment.Home
	if home != "" && (path == home || strings.HasPrefix(path, home+string(filepath.Separator))) {
		return "~" + path[len(home):]
	}
	return path
}

func (r *renderer) untilText(epochSeconds int64) string {
	return "↻" + formatDuration(time.Unix(epochSeconds, 0).Sub(r.environment.Now))
}

func (r *renderer) contextUsedPercentage() (float64, bool) {
	window := r.payload.ContextWindow
	if window.UsedPercentage != nil {
		return *window.UsedPercentage, true
	}
	if window.ContextWindowSize == nil || *window.ContextWindowSize <= 0 {
		return 0, false
	}
	var tokensInContext int64
	if window.TotalInputTokens != nil {
		tokensInContext = *window.TotalInputTokens
	}
	return float64(tokensInContext) * 100 / float64(*window.ContextWindowSize), true
}

func (r *renderer) rateWindow(label string, window *RateWindow, style string) rendering {
	if window == nil || window.ResetsAt < r.environment.Now.Unix() {
		return rendering{}
	}
	text := label + " " + percentText(window.UsedPercentage)
	switch style {
	case "reset":
		text += " " + r.untilText(window.ResetsAt)
	case "bar":
		text = label + " " + bar(window.UsedPercentage) + " " + percentText(window.UsedPercentage)
	}
	return usage(text, window.UsedPercentage)
}

func painted(text string, codes []string) string {
	if len(codes) == 0 {
		return text
	}
	return "\x1b[" + strings.Join(codes, ";") + "m" + text + "\x1b[0m"
}

func withCode(codes []string, code string) []string {
	if code == "" {
		return codes
	}
	return append(slices.Clone(codes), code)
}

func (t Theme) paintGradient(text string, percentage float64, styleCodes []string, emptyCellCode string) string {
	var result strings.Builder
	run, runCode, cell := "", "", 0
	for _, character := range text {
		code := t.gradientCode(percentage)
		switch character {
		case filledCell:
			code = t.gradientCode((float64(cell) + 0.5) * 100 / barWidth)
			cell++
		case emptyCell:
			code = emptyCellCode
		}
		if code != runCode && run != "" {
			result.WriteString(painted(run, withCode(styleCodes, runCode)))
			run = ""
		}
		run, runCode = run+string(character), code
	}
	result.WriteString(painted(run, withCode(styleCodes, runCode)))
	return result.String()
}

func (r *renderer) paint(segment Segment, rendered rendering) piece {
	text := inLetters(segment.Letters, segment.Prefix+rendered.text)
	theme := ThemeNamed(r.environment.Theme)
	color := segment.Color
	if color == "gradient" && (rendered.percentage == nil || theme.IsPlain) {
		color = "auto"
	}
	if color == "auto" {
		color = rendered.autoColor
	}
	var ink, fill string
	emptyCellCode := theme.colorCode("gray")
	if r.isBlock {
		ink, fill = theme.blockCodes(color)
		if segment.Inverted {
			ink, fill = fill, ink
			segment.Inverted = false
		}
		text = " " + text + " "
		emptyCellCode = ink
	}
	var codes []string
	for _, style := range TextStyles {
		if *style.Of(&segment) {
			codes = append(codes, style.code)
		}
	}
	width := ansi.StringWidth(text)
	switch {
	case color == "gradient":
		if r.isBlock {
			codes = append(codes, behindText(fill))
		}
		text = theme.paintGradient(text, *rendered.percentage, codes, emptyCellCode)
	case r.isBlock:
		text = painted(text, append(codes, ink, behindText(fill)))
	default:
		text = painted(text, withCode(codes, theme.colorCode(color)))
	}
	if rendered.link != "" {
		text = "\x1b]8;;" + rendered.link + "\x07" + text + "\x1b]8;;\x07"
	}
	return piece{text: text, ink: ink, fill: fill, width: width}
}

func (r *renderer) segment(segment Segment) piece {
	if segment.Kind == "text" {
		if segment.Text == "" {
			return piece{}
		}
		return r.paint(segment, rendering{text: segment.Text})
	}
	for _, definition := range kindDefinitions {
		if definition.info.Name != segment.Kind {
			continue
		}
		rendered := definition.render(r, segment.Style)
		if rendered.text == "" {
			return piece{}
		}
		return r.paint(segment, rendered)
	}
	return piece{}
}

func RenderSegment(segment Segment, payload Payload, environment Environment) string {
	return (&renderer{payload: payload, environment: environment}).segment(segment).text
}

type ShownSegment struct {
	Index int
	Start int
	Width int
}

type FittedLine struct {
	Index int
	Text  string
	Shown []ShownSegment
}

type Fitted struct {
	Lines     []FittedLine
	Dropped   []Segment
	EdgeAbove string
	EdgeBelow string
}

func Render(config Config, payload Payload, environment Environment) string {
	fitted := Fit(config, payload, environment)
	if len(fitted.Lines) == 0 {
		return ""
	}
	indent := ""
	if config.PaddingLeft > 0 {
		indent = "\x1b[0m" + strings.Repeat(" ", config.PaddingLeft)
	}
	lines := BlankRows(config.PaddingAbove)
	if fitted.EdgeAbove != "" {
		lines = append(lines, indent+fitted.EdgeAbove)
	}
	for _, line := range fitted.Lines {
		lines = append(lines, indent+line.Text)
	}
	if fitted.EdgeBelow != "" {
		lines = append(lines, indent+fitted.EdgeBelow)
	}
	return strings.Join(append(lines, BlankRows(config.PaddingBelow)...), "\n")
}

func Fit(config Config, payload Payload, environment Environment) Fitted {
	environment.Theme = config.Theme
	environment.MaxWidth = config.WidthInside(environment.MaxWidth)
	blocks, hasBlocks := config.BlockStyle()
	active := &renderer{payload: payload, environment: environment, isBlock: hasBlocks}
	separator := config.Separator
	if separator == "" {
		separator = DefaultSeparator
	}
	separatorColor := config.SeparatorColor
	if separatorColor == "" {
		separatorColor = "gray"
	}
	separatorWidth := ansi.StringWidth(separator)
	styledSeparator := (&renderer{environment: environment}).paint(Segment{Color: separatorColor}, rendering{text: separator}).text
	if hasBlocks {
		separatorWidth = ansi.StringWidth(blocks.joint)
	}
	endWidth := ansi.StringWidth(blocks.end)
	var shownPieces [][]piece
	var fitted Fitted
	for lineIndex, line := range config.Lines {
		var parts []string
		var pieces []piece
		var shown []ShownSegment
		width := 0
		isFull := false
		for segmentIndex, segment := range line {
			rendered := active.segment(segment)
			if rendered.text == "" {
				continue
			}
			start := width
			if len(parts) > 0 {
				start += separatorWidth
			}
			end := start + rendered.width
			isFull = isFull || len(parts) > 0 && environment.MaxWidth > 0 && end+endWidth > environment.MaxWidth
			if isFull {
				fitted.Dropped = append(fitted.Dropped, segment)
				continue
			}
			parts = append(parts, rendered.text)
			pieces = append(pieces, rendered)
			shown = append(shown, ShownSegment{Index: segmentIndex, Start: start, Width: end - start})
			width = end
		}
		if len(parts) > 0 {
			text := strings.Join(parts, styledSeparator)
			if hasBlocks {
				text = blocks.join(pieces)
			}
			fitted.Lines = append(fitted.Lines, FittedLine{Index: lineIndex, Text: text, Shown: shown})
			shownPieces = append(shownPieces, pieces)
		}
	}
	if hasBlocks && len(shownPieces) > 0 {
		if config.EdgeAbove > 0 {
			fitted.EdgeAbove = blocks.edgeAbove(shownPieces[0], config.EdgeAbove)
		}
		if config.EdgeBelow > 0 {
			fitted.EdgeBelow = blocks.edgeBelow(shownPieces[len(shownPieces)-1], config.EdgeBelow)
		}
	}
	return fitted
}

func MaxWidthFromColumns(columns string, padding int) int {
	width, err := strconv.Atoi(strings.TrimSpace(columns))
	if err != nil {
		return 0
	}
	return max(0, width-2*(BuiltInSpacing+padding))
}

func StripControlSequences(text string) string {
	return ansi.Strip(text)
}

func DisplayWidth(text string) int {
	return ansi.StringWidth(text)
}
