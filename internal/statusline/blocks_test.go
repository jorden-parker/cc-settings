package statusline

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func word(text, color string) Segment {
	return Segment{Kind: "text", Text: text, Color: color}
}

func renderBlocks(t *testing.T, config Config, maxWidth int) []string {
	t.Helper()
	environment := plainEnvironment()
	environment.MaxWidth = maxWidth
	return strings.Split(Render(config, loadPayload(t, "payload.json"), environment), "\n")
}

func TestFlatBlocksPutTheColourBehindTheText(t *testing.T) {
	config := Config{Blocks: "flat", Lines: [][]Segment{{word("a", "cyan"), word("b", ""), {Kind: "text", Text: "c", Color: "red", Bold: true}}}}
	want := "\x1b[30;46m a \x1b[0m \x1b[97;100m b \x1b[0m \x1b[1;30;41m c \x1b[0m"
	if got := renderBlocks(t, config, 0); len(got) != 1 || got[0] != want {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
}

func TestArrowBlocksJoinTheirColours(t *testing.T) {
	config := Config{Blocks: "arrows", Lines: [][]Segment{{word("a", "cyan"), word("b", "red"), word("c", "red")}}}
	want := "\x1b[30;46m a \x1b[0m\x1b[36;41m\ue0b0\x1b[0m\x1b[30;41m b \x1b[0m\x1b[30;41m\ue0b1\x1b[0m\x1b[30;41m c \x1b[0m\x1b[31m\ue0b0\x1b[0m"
	if got := renderBlocks(t, config, 0); len(got) != 1 || got[0] != want {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
}

func TestBlocksUseReadableTextOnThemeColours(t *testing.T) {
	config := Config{Theme: "tokyo-night", Blocks: "flat", Lines: [][]Segment{{word("a", "yellow"), word("b", "")}}}
	want := "\x1b[38;2;17;17;27;48;2;224;175;104m a \x1b[0m \x1b[38;2;255;255;255;48;2;86;95;137m b \x1b[0m"
	if got := renderBlocks(t, config, 0)[0]; got != want {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
}

func TestGradientBarStaysVisibleOnABlock(t *testing.T) {
	config := Config{Blocks: "flat", Lines: [][]Segment{{{Kind: "context", Color: "gradient"}}}}
	got := renderBlocks(t, config, 0)[0]
	if text := StripControlSequences(got); text != " █████░░░░░ 52% " {
		t.Fatalf("got %q", text)
	}
	if !strings.Contains(got, "\x1b[100;97m░░░░░\x1b[0m") {
		t.Fatalf("empty cells need a colour that differs from the block: %q", got)
	}
}

func TestBlockEdgesFollowTheBlocks(t *testing.T) {
	line := []Segment{word("a", "cyan"), word("bb", "red")}
	flat := renderBlocks(t, Config{Blocks: "flat", EdgeAbove: 4, EdgeBelow: 4, Lines: [][]Segment{line}}, 0)
	want := []string{"\x1b[36m▄▄▄\x1b[0m \x1b[31m▄▄▄▄\x1b[0m", "", "\x1b[36m▀▀▀\x1b[0m \x1b[31m▀▀▀▀\x1b[0m"}
	if len(flat) != 3 || flat[0] != want[0] || flat[2] != want[2] {
		t.Fatalf("got  %q\nwant %q", flat, want)
	}
	arrows := renderBlocks(t, Config{Blocks: "arrows", EdgeAbove: 2, EdgeBelow: 3, Lines: [][]Segment{line}}, 0)
	if arrows[0] != "\x1b[36m▂▂▂\x1b[0m\x1b[31m▂▂▂▂▂\x1b[0m" {
		t.Fatalf("the cell under an arrow belongs to the next block, got %q", arrows[0])
	}
	if arrows[2] != "\x1b[7;36m▅▅▅\x1b[0m\x1b[7;31m▅▅▅▅▅\x1b[0m" {
		t.Fatalf("3/8 at the top of a cell is 5/8 cut out of the bottom, got %q", arrows[2])
	}
	full := renderBlocks(t, Config{Blocks: "flat", EdgeBelow: 8, Lines: [][]Segment{{word("a", "cyan")}}}, 0)
	if len(full) != 2 || full[1] != "\x1b[36m███\x1b[0m" {
		t.Fatalf("got %q", full)
	}
}

func TestEdgesSitOutsideAllLinesAndInsideThePadding(t *testing.T) {
	config := Config{Blocks: "flat", EdgeAbove: 4, EdgeBelow: 4, PaddingLeft: 2, PaddingAbove: 1, PaddingBelow: 1,
		Lines: [][]Segment{{word("a", "cyan")}, {word("bb", "red")}}}
	rows := renderBlocks(t, config, 0)
	var plain []string
	for _, row := range rows {
		plain = append(plain, StripControlSequences(row))
	}
	if got := strings.Join(plain, "|"); got != "\u2800|  ▄▄▄|   a |   bb |  ▀▀▀▀|\u2800" {
		t.Fatalf("got %q", got)
	}
}

func TestBlocksAreFittedWithTheirOwnWidth(t *testing.T) {
	line := []Segment{word("12345", "cyan"), word("678", "red")}
	for _, testCase := range []struct {
		blocks         string
		width, dropped int
	}{{"flat", 13, 0}, {"flat", 12, 1}, {"arrows", 14, 0}, {"arrows", 13, 1}} {
		environment := plainEnvironment()
		environment.MaxWidth = testCase.width
		fitted := Fit(Config{Blocks: testCase.blocks, Lines: [][]Segment{line}}, loadPayload(t, "payload.json"), environment)
		if len(fitted.Dropped) != testCase.dropped {
			t.Errorf("%+v: dropped %d", testCase, len(fitted.Dropped))
		}
		if got := ansi.StringWidth(fitted.Lines[0].Text); got > testCase.width {
			t.Errorf("%+v: the line is %d wide", testCase, got)
		}
	}
}

func TestEdgesAndBlocksFromAFileAreSafe(t *testing.T) {
	path := filepath.Join(t.TempDir(), "statusline.json")
	os.WriteFile(path, []byte(`{"blocks": "from-a-newer-version", "edgeAbove": 40, "edgeBelow": -2, "lines": [[{"kind": "text", "text": "a"}]]}`), 0o644)
	config, _, err := LoadConfig(path)
	if err != nil || config.EdgeAbove != MaxEdge || config.EdgeBelow != 0 {
		t.Fatalf("got %+v, %v", config, err)
	}
	if got := renderBlocks(t, config, 0); len(got) != 1 || got[0] != "a" {
		t.Fatalf("an unknown block style shows plain text without edges, got %q", got)
	}
}

func TestInvertedBlocksSwapTextAndFill(t *testing.T) {
	line := []Segment{{Kind: "text", Text: "a", Color: "cyan", Inverted: true}, word("b", "red")}
	got := renderBlocks(t, Config{Blocks: "arrows", EdgeAbove: 8, Lines: [][]Segment{line}}, 0)
	if want := "\x1b[36;40m a \x1b[0m\x1b[30;41m\ue0b0\x1b[0m"; len(got) != 2 || !strings.HasPrefix(got[1], want) {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
	if !strings.HasPrefix(got[0], "\x1b[30m███\x1b[0m") {
		t.Fatalf("the edge should match the inverted fill, got %q", got[0])
	}
}
