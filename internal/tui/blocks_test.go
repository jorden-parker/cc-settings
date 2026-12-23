package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/jorden-parker/cc-settings/internal/statusline"
)

func startWithBlocks(t *testing.T, option string) fixture {
	t.Helper()
	f := startWithSegments(t, "", statusline.Segment{Kind: "text", Text: "one", Color: "cyan"}, statusline.Segment{Kind: "text", Text: "two", Color: "red"})
	press(f.model, "S")
	choosePickerOption(t, f.model, option)
	return f
}

func TestSeparatorListOffersBlocks(t *testing.T) {
	f := startWithBlocks(t, "Powerline")
	if got := f.model.builder.config.Blocks; got != "arrows" {
		t.Fatalf("got %q", got)
	}
	if row := previewRow(t, f.model); row != "   one \ue0b0 two \ue0b0" {
		t.Fatalf("got %q", row)
	}
	if view := screen(f.model); !strings.Contains(view, "Powerline") {
		t.Fatalf("the builder should name the blocks in use:\n%s", view)
	}
	press(f.model, "S", "up")
	if row := previewRow(t, f.model); row != "   one   two " {
		t.Fatalf("flat blocks should preview, got %q", row)
	}
	press(f.model, "esc")
	if got := f.model.builder.config.Blocks; got != "arrows" {
		t.Fatalf("esc should put the arrows back, got %q", got)
	}
	press(f.model, "S")
	choosePickerOption(t, f.model, "pipe")
	if config := f.model.builder.config; config.Blocks != "" || config.Separator != " | " {
		t.Fatalf("a separator replaces the blocks, got %+v", config)
	}
	press(f.model, "u")
	if got := f.model.builder.config.Blocks; got != "arrows" {
		t.Fatalf("undo should bring the blocks back, got %q", got)
	}
}

func TestTypingASeparatorReplacesBlocks(t *testing.T) {
	f := startWithBlocks(t, "Flat blocks")
	press(f.model, "S")
	choosePickerOption(t, f.model, "your own")
	typeText(f.model, "+")
	press(f.model, "enter")
	if row := previewRow(t, f.model); row != "  one+two" {
		t.Fatalf("got %q", row)
	}
}

func TestSpacingPanelSetsBlockEdgesInEighths(t *testing.T) {
	plain := startWithSegments(t, "", statusline.Segment{Kind: "text", Text: "one"})
	press(plain.model, "v")
	if panel := plain.model.editor.view(80, 20); strings.Contains(panel, "Top edge") {
		t.Fatalf("edges need blocks:\n%s", panel)
	}
	press(plain.model, "down", "down", "down", "down", "down", "right")
	if config := plain.model.builder.config; config.PaddingBelow != 1 || config.EdgeAbove != 0 {
		t.Fatalf("got %+v", config)
	}

	f := startWithBlocks(t, "Flat blocks")
	press(f.model, "v", "down", "down", "down", "down", "right", "right", "shift+right", "down", "right")
	if config := f.model.builder.config; config.EdgeAbove != 3 || config.EdgeBelow != 2 {
		t.Fatalf("got top %d bottom %d", config.EdgeAbove, config.EdgeBelow)
	}
	if panel := f.model.editor.view(80, 20); !strings.Contains(panel, "3/8 row") || !strings.Contains(panel, "2/8 row") {
		t.Fatalf("the panel should show eighths:\n%s", panel)
	}
	press(f.model, "esc", "ctrl+s")
	if saved, _, _ := statusline.LoadConfig(f.configPath); saved.Blocks != "flat" || saved.EdgeAbove != 3 || saved.EdgeBelow != 2 {
		t.Fatalf("got %+v", saved)
	}
}

func TestPreviewKeepsEdgesAgainstTheBlocks(t *testing.T) {
	f := startWithBlocks(t, "Flat blocks")
	f.model.builder.config.EdgeAbove, f.model.builder.config.EdgeBelow = 4, 4
	rows := strings.Split(screen(f.model), "\n")
	for index, row := range rows {
		if row != "   one   two " {
			continue
		}
		if rows[index-1] != "  ▄▄▄▄▄ ▄▄▄▄▄" || rows[index+1] != "  ▀▀▀▀▀ ▀▀▀▀▀" || rows[index+2] != "  ▔▔▔▔▔" {
			t.Fatalf("the marker belongs under the bottom edge:\n%s", screen(f.model))
		}
		return
	}
	t.Fatalf("the line is missing:\n%s", screen(f.model))
}

func TestSpacingPanelFitsAShortTerminal(t *testing.T) {
	f := startWithBlocks(t, "Flat blocks")
	f.model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	press(f.model, "v")
	if view := screen(f.model); !strings.Contains(view, "Bottom edge") || strings.Count(view, "\n") != 23 {
		t.Fatalf("got:\n%s", view)
	}
}
