package statusline

import (
	"regexp"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func renderThemed(t *testing.T, theme string, segments ...Segment) string {
	t.Helper()
	return Render(Config{Theme: theme, Lines: [][]Segment{segments}}, loadPayload(t, "payload.json"), plainEnvironment())
}

func TestThemeRecoloursNamedColoursTextAndSeparators(t *testing.T) {
	got := renderThemed(t, "dracula", Segment{Kind: "text", Text: "a", Color: "cyan"}, Segment{Kind: "text", Text: "b"})
	want := "\x1b[38;2;139;233;253ma\x1b[0m\x1b[38;2;98;114;164m │ \x1b[0m\x1b[38;2;248;248;242mb\x1b[0m"
	if got != want {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
	if got := renderThemed(t, "", Segment{Kind: "text", Text: "a", Color: "cyan"}); got != "\x1b[36ma\x1b[0m" {
		t.Fatalf("without a theme the terminal's own colours are used, got %q", got)
	}
	if got := renderThemed(t, "from-a-newer-version", Segment{Kind: "text", Text: "a", Color: "cyan"}); got != "\x1b[36ma\x1b[0m" {
		t.Fatalf("an unknown theme changes nothing, got %q", got)
	}
}

func TestEveryThemeDefinesEveryColour(t *testing.T) {
	hex := regexp.MustCompile(`^#[0-9a-f]{6}$`)
	for _, theme := range Themes() {
		if theme.IsPlain || theme.Name == "" {
			continue
		}
		for name := range colorCodes {
			if !hex.MatchString(theme.colors[name]) {
				t.Errorf("%s: %s is %q", theme.Name, name, theme.colors[name])
			}
		}
		if !hex.MatchString(theme.text) {
			t.Errorf("%s: text is %q", theme.Name, theme.text)
		}
	}
}

func TestPlainThemeKeepsOnlyWarningColours(t *testing.T) {
	got := renderThemed(t, "plain", Segment{Kind: "text", Text: "a", Color: "cyan"}, Segment{Kind: "text", Text: "b", Color: "red"})
	if got != "a\x1b[90m │ \x1b[0m\x1b[31mb\x1b[0m" {
		t.Fatalf("got %q", got)
	}
	if got := renderThemed(t, "plain", Segment{Kind: "rate7d", Color: "gradient"}); got != "\x1b[31m7d 91%\x1b[0m" {
		t.Fatalf("a gradient falls back to the warning colour, got %q", got)
	}
}

func TestTextStylesCombine(t *testing.T) {
	segment := Segment{Kind: "text", Text: "a", Color: "red", Bold: true, Italic: true, Underline: true, Dim: true, Strikethrough: true, Inverted: true}
	if got := renderThemed(t, "", segment); got != "\x1b[1;3;4;2;9;7;31ma\x1b[0m" {
		t.Fatalf("got %q", got)
	}
}

func TestLettersReplaceOnlyLettersAndDigits(t *testing.T) {
	for name, want := range map[string]string{"": "Az 09-é", "bold": "𝗔𝘇 𝟬𝟵-é", "italic": "𝘈𝘻 09-é", "monospace": "𝙰𝚣 𝟶𝟿-é", "script": "𝓐𝔃 09-é", "gothic": "𝕬𝖟 09-é"} {
		got := renderThemed(t, "", Segment{Kind: "text", Prefix: "A", Text: "z 09-é", Letters: name})
		if got != want {
			t.Errorf("%q: got %q want %q", name, got, want)
		}
		if ansi.StringWidth(got) != 7 {
			t.Errorf("%q: width %d, want 7", name, ansi.StringWidth(got))
		}
	}
}

func TestGradientColoursEachBarCell(t *testing.T) {
	got := renderThemed(t, "", Segment{Kind: "context", Color: "gradient", Bold: true})
	if text := StripControlSequences(got); text != "█████░░░░░ 52%" {
		t.Fatalf("got %q", text)
	}
	colors := map[string]bool{}
	for _, match := range regexp.MustCompile(`\x1b\[1;(38;2;[0-9;]+)m█`).FindAllStringSubmatch(got, -1) {
		colors[match[1]] = true
	}
	if len(colors) != 5 {
		t.Fatalf("each filled cell has its own shade, got %d in %q", len(colors), got)
	}
	if !strings.Contains(got, "\x1b[1;90m░░░░░\x1b[0m") {
		t.Fatalf("empty cells are gray, got %q", got)
	}
}

func TestGradientMatchesTheWarningLevels(t *testing.T) {
	for percentage, want := range map[float64]string{-5: "#000000", 0: "#000000", 35: "#320000", 70: "#640000", 80: "#643200", 90: "#646400", 120: "#646400"} {
		if got := gradientColor(percentage, "#000000", "#640000", "#646400"); got != want {
			t.Errorf("%v: got %s want %s", percentage, got, want)
		}
	}
}

func TestGradientWithoutAPercentageUsesTheAutomaticColour(t *testing.T) {
	if got := renderThemed(t, "", Segment{Kind: "text", Text: "a", Color: "gradient"}); got != "a" {
		t.Fatalf("got %q", got)
	}
}
