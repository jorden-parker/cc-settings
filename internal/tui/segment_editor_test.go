package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/jorden-parker/cc-settings/internal/statusline"
)

func markerRow(m *Model) string {
	for _, row := range strings.Split(screen(m), "\n") {
		if strings.Contains(row, "▔") {
			return row
		}
	}
	return ""
}

func TestPreviewMarksTheSelectedSegment(t *testing.T) {
	f := startWithSegments(t, "", statusline.Segment{Kind: "text", Text: "one"}, statusline.Segment{Kind: "text", Text: "three"})
	if got := markerRow(f.model); got != "  ▔▔▔" {
		t.Fatalf("the first segment should be marked, got %q", got)
	}
	press(f.model, "right", "+")
	if got := markerRow(f.model); got != "         ▔▔▔▔▔" {
		t.Fatalf("the marker should follow the selection and the padding, got %q", got)
	}
	press(f.model, "esc")
	if got := markerRow(f.model); got != "" {
		t.Fatalf("no marker while the section list has the focus, got %q", got)
	}
}

func TestPreviewMarksTheSelectedLine(t *testing.T) {
	f := startWithSegments(t, "", statusline.Segment{Kind: "text", Text: "one"})
	press(f.model, "n", "a")
	choosePickerOption(t, f.model, "Custom text")
	typeText(f.model, "second")
	press(f.model, "enter")
	rows := strings.Split(screen(f.model), "\n")
	for index, row := range rows {
		if row == "  second" {
			if rows[index-1] != "  one" || rows[index+1] != "  ▔▔▔▔▔▔" {
				t.Fatalf("the marker belongs under the second line:\n%s", screen(f.model))
			}
			return
		}
	}
	t.Fatalf("second line missing:\n%s", screen(f.model))
}

func TestStylePickerPreviewsLiveAndEscRestores(t *testing.T) {
	f := startWithSegments(t, "", statusline.Segment{Kind: "context"})
	press(f.model, "enter", "enter", "down")
	if row := previewRow(t, f.model); !strings.Contains(row, "76%") || strings.Contains(row, "█") {
		t.Fatalf("moving through the styles should update the preview, got %q", row)
	}
	press(f.model, "esc")
	if row := previewRow(t, f.model); !strings.Contains(row, "█") {
		t.Fatalf("esc should put the style back, got %q", row)
	}
	if f.model.unsavedCount() != 0 {
		t.Fatal("trying styles without choosing one changes nothing")
	}
	press(f.model, "enter", "/")
	typeText(f.model, "left")
	if row := previewRow(t, f.model); !strings.Contains(row, "24% left") {
		t.Fatalf("searching the styles should preview the match, got %q", row)
	}
	press(f.model, "enter", "esc")
	if row := previewRow(t, f.model); !strings.Contains(row, "24% left") || f.model.unsavedCount() != 1 {
		t.Fatalf("enter should keep the style, got %q", row)
	}
}

func TestEditPanelChangesEveryOptionOfASegment(t *testing.T) {
	f := startWithSegments(t, "", statusline.Segment{Kind: "directory"})
	press(f.model, "enter", "right", "down", "right", "down", "enter")
	typeText(f.model, "in ")
	press(f.model, "enter", "down", "right")
	want := statusline.Segment{Kind: "directory", Style: "path", Color: "red", Bold: true, Prefix: "in "}
	if got := *f.model.builder.selected(); got != want {
		t.Fatalf("got %+v want %+v", got, want)
	}
	press(f.model, "left", "up", "up", "left", "up", "left")
	want = statusline.Segment{Kind: "directory", Prefix: "in "}
	if got := *f.model.builder.selected(); got != want {
		t.Fatalf("left should step back, got %+v want %+v", got, want)
	}
	press(f.model, "down", "enter")
	choosePickerOption(t, f.model, "blue")
	if got := f.model.builder.selected().Color; got != "blue" {
		t.Fatalf("the colour list should set the colour, got %q", got)
	}
	press(f.model, "esc")
	if f.model.editor != nil {
		t.Fatal("esc should close the panel")
	}
}

func TestEditPanelOffersOnlyWhatApplies(t *testing.T) {
	f := startWithSegments(t, "", statusline.Segment{Kind: "text", Text: "hello"}, statusline.Segment{Kind: "from-a-newer-version"})
	press(f.model, "enter")
	panel := f.model.editor.view(80, 20)
	if !strings.Contains(panel, "Text") || strings.Contains(panel, "Style") {
		t.Fatalf("custom text has text and no styles:\n%s", panel)
	}
	press(f.model, "enter")
	typeText(f.model, "!")
	press(f.model, "enter", "esc", "right", "enter")
	if got := f.model.builder.config.Lines[0][0].Text; got != "hello!" {
		t.Fatalf("got %q", got)
	}
	if panel := f.model.editor.view(80, 20); !strings.Contains(panel, "from-a-newer-version") || strings.Contains(panel, "Style") {
		t.Fatalf("an unknown segment keeps its name and has no styles:\n%s", panel)
	}
	press(f.model, "esc", "d", "d")
	press(f.model, "enter")
	if f.model.editor != nil {
		t.Fatal("an empty line has nothing to edit")
	}
}

func TestUndoStepsBackThroughLayoutChanges(t *testing.T) {
	f := startWithSegments(t, "", statusline.Segment{Kind: "model"}, statusline.Segment{Kind: "directory"}, statusline.Segment{Kind: "cost"})
	b := f.model.builder
	press(f.model, "right", "d")
	press(f.model, "enter", "down", "right", "right", "esc")
	press(f.model, "S", "down", "enter")
	press(f.model, "u")
	if b.config.Separator != "" {
		t.Fatalf("the separator should be back, got %q", b.config.Separator)
	}
	press(f.model, "u")
	if got := b.config.Lines[0][1]; got.Color != "" {
		t.Fatalf("one undo takes back everything done in the edit panel, got %+v", got)
	}
	press(f.model, "u")
	if line := b.config.Lines[0]; len(line) != 3 || line[1].Kind != "directory" || b.segment != 1 {
		t.Fatalf("the deleted segment should be back and selected: %+v at %d", line, b.segment)
	}
	if f.model.unsavedCount() != 0 {
		t.Fatal("back at the saved layout nothing is unsaved")
	}
	press(f.model, "u")
	if !strings.Contains(f.model.message, "Nothing to undo") {
		t.Fatalf("got %q", f.model.message)
	}
	press(f.model, "d", "ctrl+s", "u")
	if f.model.unsavedCount() != 1 || len(b.config.Lines[0]) != 3 {
		t.Fatal("undoing a saved change is itself unsaved")
	}
}

func TestUndoTakesBackAnAddedLine(t *testing.T) {
	f := startWithSegments(t, "", statusline.Segment{Kind: "model"})
	press(f.model, "n", "u")
	if lines := f.model.builder.config.Lines; len(lines) != 1 || f.model.builder.line != 0 {
		t.Fatalf("got %+v", lines)
	}
}

func TestHelpInTheBuilderListsItsKeys(t *testing.T) {
	f := startWithSegments(t, "", statusline.Segment{Kind: "model"})
	f.model.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	press(f.model, "?")
	view := screen(f.model)
	for _, expected := range []string{"undo", "separator", "theme", "padding", "refresh", "add a line", "data source", "install", "ctrl+s"} {
		if !strings.Contains(view, expected) {
			t.Errorf("builder help lacks %q:\n%s", expected, view)
		}
	}
}

func TestBuilderKeyHintsAreNotCutOff(t *testing.T) {
	f := startWithSegments(t, "", statusline.Segment{Kind: "model"})
	for _, width := range []int{100, 110, 120} {
		f.model.Update(tea.WindowSizeMsg{Width: width, Height: 50})
		if view := screen(f.model); !strings.Contains(view, "i install") || strings.Contains(view, "move …") || strings.Contains(view, "S sep…") {
			t.Fatalf("hints cut off at %d columns:\n%s", width, view)
		}
		for _, row := range f.model.mainLines(width-39, 40) {
			if strings.HasSuffix(statusline.StripControlSequences(row), "…") {
				t.Fatalf("cut off at %d columns: %q", width, row)
			}
		}
	}
}

func startWithTwoWords(t *testing.T) fixture {
	return startWithSegments(t, "", statusline.Segment{Kind: "text", Text: "one"}, statusline.Segment{Kind: "text", Text: "two"})
}

func TestSeparatorListPreviewsLiveAndEscRestores(t *testing.T) {
	f := startWithTwoWords(t)
	press(f.model, "S", "down")
	if row := previewRow(t, f.model); row != "  one | two" {
		t.Fatalf("moving through the separators should update the preview, got %q", row)
	}
	press(f.model, "esc")
	if row := previewRow(t, f.model); row != "  one │ two" || f.model.unsavedCount() != 0 {
		t.Fatalf("esc should put the separator back, got %q", row)
	}
	press(f.model, "S")
	choosePickerOption(t, f.model, "arrow")
	if row := previewRow(t, f.model); row != "  one → two" || f.model.unsavedCount() != 1 {
		t.Fatalf("enter should keep the separator, got %q", row)
	}
}

func TestSeparatorCanBeTyped(t *testing.T) {
	f := startWithTwoWords(t)
	press(f.model, "S")
	choosePickerOption(t, f.model, "your own")
	typeText(f.model, " <> ")
	press(f.model, "enter", "ctrl+s")
	if row := previewRow(t, f.model); row != "  one <> two" {
		t.Fatalf("got %q", row)
	}
	saved, _, err := statusline.LoadConfig(f.configPath)
	if err != nil || saved.Separator != " <> " {
		t.Fatalf("got %q, %v", saved.Separator, err)
	}
	press(f.model, "S", "enter")
	input, isInput := f.model.editor.(*inputEditor)
	if !isInput || input.input.Value() != " <> " {
		t.Fatalf("a typed separator should be selected and ready to change, editor is %T", f.model.editor)
	}
	press(f.model, "esc", "esc")
	if row := previewRow(t, f.model); row != "  one <> two" {
		t.Fatalf("got %q", row)
	}
}

func TestSeparatorColourCanBeChosen(t *testing.T) {
	f := startWithTwoWords(t)
	press(f.model, "S")
	choosePickerOption(t, f.model, "Colour")
	choosePickerOption(t, f.model, "cyan")
	if got := f.model.builder.config.SeparatorColor; got != "cyan" {
		t.Fatalf("got %q", got)
	}
	if !strings.Contains(f.model.View().Content, "\x1b[36m │ \x1b[0m") {
		t.Fatal("the preview should colour the separator")
	}
}

func TestVerticalPaddingShowsInThePreviewAndIsSaved(t *testing.T) {
	f := startWithSegments(t, "", statusline.Segment{Kind: "text", Text: "one"})
	press(f.model, "v")
	rows := strings.Split(screen(f.model), "\n")
	for index, row := range rows {
		if row != "  one" {
			continue
		}
		above, marker, below := rows[index-1], rows[index+1], rows[index+2]
		if strings.Trim(above, " \u2800") != "" || marker != "  ▔▔▔" || strings.Trim(below, " \u2800") != "" {
			t.Fatalf("expected a blank row on each side:\n%s", screen(f.model))
		}
		press(f.model, "ctrl+s")
		if saved, _, _ := statusline.LoadConfig(f.configPath); saved.VerticalPadding != 1 {
			t.Fatalf("got %d", saved.VerticalPadding)
		}
		press(f.model, "v", "v", "v")
		if got := f.model.builder.config.VerticalPadding; got != 0 {
			t.Fatalf("v should go back to 0 after the maximum, got %d", got)
		}
		press(f.model, "u")
		if got := f.model.builder.config.VerticalPadding; got != 3 {
			t.Fatalf("undo should cover vertical padding, got %d", got)
		}
		return
	}
	t.Fatalf("the line is missing:\n%s", screen(f.model))
}
