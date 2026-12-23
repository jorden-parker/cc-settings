package tui

import (
	"strings"
	"testing"

	"github.com/jorden-parker/cc-settings/internal/jsondoc"
	"github.com/jorden-parker/cc-settings/internal/statusline"
)

func paddingOf(b *builder) [4]int {
	return [4]int{b.config.PaddingLeft, b.config.PaddingRight, b.config.PaddingAbove, b.config.PaddingBelow}
}

func TestSpacingPanelChangesOneSideOrBoth(t *testing.T) {
	f := startWithSegments(t, "", statusline.Segment{Kind: "text", Text: "one"})
	b := f.model.builder
	press(f.model, "v", "right", "right")
	if got := paddingOf(b); got != [4]int{2, 0, 0, 0} {
		t.Fatalf("→ should change only the left side, got %v", got)
	}
	press(f.model, "down", "shift+right")
	if got := paddingOf(b); got != [4]int{3, 1, 0, 0} {
		t.Fatalf("shift+→ should change both sides, got %v", got)
	}
	press(f.model, "down", "right", "down", "L", "left")
	if got := paddingOf(b); got != [4]int{3, 1, 2, 0} {
		t.Fatalf("above and below should change on their own and together, got %v", got)
	}
	press(f.model, "left", "left")
	if got := paddingOf(b); got[3] != 0 {
		t.Fatalf("padding stops at 0, got %v", got)
	}
	press(f.model, "up", "right", "right", "right")
	if got := paddingOf(b); got[2] != statusline.MaxVerticalPadding {
		t.Fatalf("rows above stop at the maximum, got %v", got)
	}
	press(f.model, "esc")
	if f.model.editor != nil {
		t.Fatal("esc should close the panel")
	}
	press(f.model, "u")
	if got := paddingOf(b); got != [4]int{} {
		t.Fatalf("undo takes back everything done in the panel, got %v", got)
	}
}

func TestPreviewShowsOneSidedSpacing(t *testing.T) {
	f := startWithSegments(t, "", statusline.Segment{Kind: "text", Text: "one"})
	f.model.builder.config.PaddingLeft = 3
	f.model.builder.config.PaddingAbove = 1
	rows := strings.Split(screen(f.model), "\n")
	for index, row := range rows {
		if row == "     one" {
			if strings.Trim(rows[index-1], " \u2800") != "" || rows[index+1] != "     ▔▔▔" || !strings.Contains(rows[index+2], "a add") {
				t.Fatalf("expected one blank row above and none below:\n%s", screen(f.model))
			}
			if view := strings.Join(strings.Fields(screen(f.model)), " "); !strings.Contains(view, "left 3, right 0, above 1, below 0") {
				t.Fatalf("the builder should list each side:\n%s", screen(f.model))
			}
			return
		}
	}
	t.Fatalf("the line is missing:\n%s", screen(f.model))
}

func TestPaddingIsSavedWithTheLayout(t *testing.T) {
	f := startFixture(t, installedStatusLine)
	press(f.model, "b", "-")
	if f.model.unsavedCount() != 0 {
		t.Fatal("- at zero padding changes nothing")
	}
	press(f.model, "+", "+", "-")
	if isQuit(press(f.model, "q")) {
		t.Fatal("quitting with unsaved padding must ask first")
	}
	press(f.model, "n", "ctrl+s")
	saved, _, _ := statusline.LoadConfig(f.configPath)
	if saved.PaddingLeft != 1 || saved.PaddingRight != 1 || f.model.unsavedCount() != 0 {
		t.Fatalf("got %+v, %d unsaved", saved, f.model.unsavedCount())
	}
	if content := fileBytes(t, f.userPath); content != installedStatusLine {
		t.Fatalf("the settings file should not change: %s", content)
	}
}

func TestPaddingFromTheSettingMovesIntoTheLayout(t *testing.T) {
	f := startFixture(t, `{"statusLine": {"type": "command", "command": "/opt/tools/cc-settings statusline --padding 2", "padding": 2}}`)
	b := f.model.builder
	press(f.model, "b")
	if row := previewRow(t, f.model); !strings.HasPrefix(row, "    Opus") {
		t.Fatalf("the setting's own padding shows in the preview, got %q", row)
	}
	press(f.model, "S", "down", "enter")
	press(f.model, "v", "down", "left", "left", "esc")
	if got := paddingOf(b); got != [4]int{2, 0, 0, 0} || b.padding != 0 {
		t.Fatalf("got %v and %d in the setting", got, b.padding)
	}
	value, _ := userValue(f.model, "statusLine")
	if got := jsondoc.Compact(value); got != `{"type":"command","command":"/opt/tools/cc-settings statusline"}` {
		t.Fatalf("got %s", got)
	}
	press(f.model, "u")
	if got := paddingOf(b); got != [4]int{2, 2, 0, 0} {
		t.Fatalf("undo should bring back the padding on both sides, got %v", got)
	}
	press(f.model, "u")
	if got := paddingOf(b); got != [4]int{2, 2, 0, 0} || b.config.Separator != statusline.DefaultSeparator && b.config.Separator != "" {
		t.Fatalf("older undo steps keep the padding too, got %v %q", got, b.config.Separator)
	}
	press(f.model, "ctrl+s")
	saved, _, _ := statusline.LoadConfig(f.configPath)
	if saved.PaddingLeft != 2 || saved.PaddingRight != 2 {
		t.Fatalf("got %+v", saved)
	}
}
