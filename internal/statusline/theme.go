package statusline

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

type Theme struct {
	Name    string
	Title   string
	IsPlain bool
	text    string
	colors  map[string]string
}

func palette(red, green, yellow, blue, magenta, cyan, white, gray string) map[string]string {
	return map[string]string{"red": red, "green": green, "yellow": yellow, "blue": blue, "magenta": magenta, "cyan": cyan, "white": white, "gray": gray}
}

var themes = []Theme{
	{Title: "Terminal colours"},
	{Name: "catppuccin-mocha", Title: "Catppuccin Mocha", text: "#cdd6f4",
		colors: palette("#f38ba8", "#a6e3a1", "#f9e2af", "#89b4fa", "#f5c2e7", "#94e2d5", "#bac2de", "#6c7086")},
	{Name: "tokyo-night", Title: "Tokyo Night", text: "#c0caf5",
		colors: palette("#f7768e", "#9ece6a", "#e0af68", "#7aa2f7", "#bb9af7", "#7dcfff", "#a9b1d6", "#565f89")},
	{Name: "dracula", Title: "Dracula", text: "#f8f8f2",
		colors: palette("#ff5555", "#50fa7b", "#f1fa8c", "#bd93f9", "#ff79c6", "#8be9fd", "#f8f8f2", "#6272a4")},
	{Name: "nord", Title: "Nord", text: "#d8dee9",
		colors: palette("#bf616a", "#a3be8c", "#ebcb8b", "#81a1c1", "#b48ead", "#88c0d0", "#e5e9f0", "#616e88")},
	{Name: "gruvbox", Title: "Gruvbox", text: "#ebdbb2",
		colors: palette("#fb4934", "#b8bb26", "#fabd2f", "#83a598", "#d3869b", "#8ec07c", "#ebdbb2", "#928374")},
	{Name: "catppuccin-latte", Title: "Catppuccin Latte, for light terminals", text: "#4c4f69",
		colors: palette("#d20f39", "#40a02b", "#df8e1d", "#1e66f5", "#ea76cb", "#179299", "#5c5f77", "#8c8fa1")},
	{Name: "plain", Title: "Plain, colour only for warnings", IsPlain: true},
}

func Themes() []Theme {
	return themes
}

func ThemeNamed(name string) Theme {
	for _, theme := range themes {
		if theme.Name == name {
			return theme
		}
	}
	return themes[0]
}

func (t Theme) colorCode(color string) string {
	if t.IsPlain && color != "red" && color != "yellow" && color != "gray" {
		return ""
	}
	if color == "" {
		return hexCode(t.text)
	}
	if hex, known := t.colors[color]; known {
		return hexCode(hex)
	}
	return colorCodes[color]
}

func channels(hex string) (red, green, blue int64) {
	value, _ := strconv.ParseInt(strings.TrimPrefix(hex, "#"), 16, 32)
	return value >> 16, value >> 8 & 0xff, value & 0xff
}

func hexCode(hex string) string {
	if hex == "" {
		return ""
	}
	red, green, blue := channels(hex)
	return fmt.Sprintf("38;2;%d;%d;%d", red, green, blue)
}

func (t Theme) gradientCode(percentage float64) string {
	if t.colors == nil {
		return hexCode(gradientColor(percentage, "#22c55e", "#eab308", "#ef4444"))
	}
	return hexCode(gradientColor(percentage, t.colors["green"], t.colors["yellow"], t.colors["red"]))
}

func gradientColor(percentage float64, green, yellow, red string) string {
	if percentage <= warningPercentage {
		return blend(green, yellow, percentage/warningPercentage)
	}
	return blend(yellow, red, (percentage-warningPercentage)/(criticalPercentage-warningPercentage))
}

func blend(from, to string, share float64) string {
	share = max(0, min(1, share))
	mix := func(start, end int64) int64 {
		return start + int64(math.Round(float64(end-start)*share))
	}
	fromRed, fromGreen, fromBlue := channels(from)
	toRed, toGreen, toBlue := channels(to)
	return fmt.Sprintf("#%02x%02x%02x", mix(fromRed, toRed), mix(fromGreen, toGreen), mix(fromBlue, toBlue))
}

type TextStyle struct {
	Title string
	Of    func(*Segment) *bool
	code  string
}

var TextStyles = []TextStyle{
	{"Bold", func(s *Segment) *bool { return &s.Bold }, "1"},
	{"Italic", func(s *Segment) *bool { return &s.Italic }, "3"},
	{"Underline", func(s *Segment) *bool { return &s.Underline }, "4"},
	{"Dim", func(s *Segment) *bool { return &s.Dim }, "2"},
	{"Strikethrough", func(s *Segment) *bool { return &s.Strikethrough }, "9"},
	{"Inverted", func(s *Segment) *bool { return &s.Inverted }, "7"},
}

type LettersInfo struct {
	Name  string
	Title string
	upper rune
	lower rune
	digit rune
}

var LetterChoices = []LettersInfo{
	{Name: "", Title: "normal"},
	{"bold", "bold sans", 0x1D5D4, 0x1D5EE, 0x1D7EC},
	{"italic", "italic sans", 0x1D608, 0x1D622, 0},
	{"monospace", "monospace", 0x1D670, 0x1D68A, 0x1D7F6},
	{"script", "script", 0x1D4D0, 0x1D4EA, 0},
	{"gothic", "gothic", 0x1D56C, 0x1D586, 0},
}

func inLetters(name, text string) string {
	for _, letters := range LetterChoices {
		if letters.Name == name && name != "" {
			return strings.Map(letters.replace, text)
		}
	}
	return text
}

func (l LettersInfo) replace(character rune) rune {
	switch {
	case character >= 'A' && character <= 'Z':
		return l.upper + character - 'A'
	case character >= 'a' && character <= 'z':
		return l.lower + character - 'a'
	case character >= '0' && character <= '9' && l.digit != 0:
		return l.digit + character - '0'
	}
	return character
}
