package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jorden-parker/cc-settings/internal/statusline"
)

func TestThemeListPreviewsLiveAndEscRestores(t *testing.T) {
	const draculaCyan = "\x1b[38;2;139;233;253mone"
	f := startWithSegments(t, "", statusline.Segment{Kind: "text", Text: "one", Color: "cyan"})
	press(f.model, "t")
	picker := f.model.editor.(*pickerEditor)
	for index := range picker.options {
		if strings.Contains(picker.options[index].label, "Dracula") {
			for picker.cursor < index {
				press(f.model, "down")
			}
		}
	}
	if !strings.Contains(f.model.View().Content, draculaCyan) {
		t.Fatal("moving through the themes should recolour the preview")
	}
	press(f.model, "esc")
	if strings.Contains(f.model.View().Content, draculaCyan) || f.model.unsavedCount() != 0 {
		t.Fatal("esc should put the old colours back")
	}
	press(f.model, "t")
	choosePickerOption(t, f.model, "Dracula")
	press(f.model, "ctrl+s")
	if saved, _, _ := statusline.LoadConfig(f.configPath); saved.Theme != "dracula" || saved.Lines[0][0].Color != "cyan" {
		t.Fatalf("the theme is saved and the segment keeps its own colour: %+v", saved)
	}
	if view := screen(f.model); !strings.Contains(view, "theme Dracula") {
		t.Fatalf("the builder should name the theme:\n%s", view)
	}
	press(f.model, "u")
	if f.model.builder.config.Theme != "" {
		t.Fatal("undo should cover the theme")
	}
}

func TestEditPanelSetsTextStylesAndLetters(t *testing.T) {
	f := startWithSegments(t, "", statusline.Segment{Kind: "text", Text: "one"})
	press(f.model, "enter")
	for range f.model.editor.(*segmentEditor).fields() {
		press(f.model, "right", "down")
	}
	got := *f.model.builder.selected()
	want := statusline.Segment{Kind: "text", Text: "one", Color: "red", Bold: true, Italic: true, Underline: true, Dim: true, Strikethrough: true, Inverted: true, Letters: "bold"}
	if got != want {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
	if row := previewRow(t, f.model); row != "  𝗼𝗻𝗲" {
		t.Fatalf("got %q", row)
	}
	press(f.model, "esc")
	if view := screen(f.model); !strings.Contains(strings.Join(strings.Fields(view), " "), "bold, italic") {
		t.Fatalf("the builder should list the text styles in use:\n%s", view)
	}
}

func TestGradientIsOfferedOnlyForPercentages(t *testing.T) {
	for kind, want := range map[string]bool{"context": true, "rate5h": true, "rate7d": true, "spend": true, "cost": false, "cache": false} {
		offered := strings.Contains(strings.Join(colorChoices(statusline.Segment{Kind: kind}), " "), "gradient")
		if offered != want {
			t.Errorf("%s: offered %v, want %v", kind, offered, want)
		}
	}
}

func TestPreviewShowsUncolouredTextInClaudeCodesGray(t *testing.T) {
	for theme, want := range map[string]string{"": "38;5;248", "dark": "38;5;248", "light": "38;5;240", "light-daltonized": "38;5;240", "dark-ansi": "2;37", "light-ansi": "90"} {
		content := `{}`
		if theme != "" {
			content = `{"theme": "` + theme + `"}`
		}
		f := startWithSegments(t, content, statusline.Segment{Kind: "text", Text: "one"})
		if !strings.Contains(f.model.View().Content, "\x1b["+want+"mone") {
			t.Errorf("theme %q should preview uncoloured text as %s", theme, want)
		}
	}
}

func TestPreviewReadsTheThemeFromTheGlobalConfig(t *testing.T) {
	f := newFixture(t, "")
	if err := os.WriteFile(filepath.Join(f.home, ".claude.json"), []byte(`{"theme": "light"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	f = f.start(t)
	if got := f.model.builder.defaultTextCode(); got != "38;5;240" {
		t.Fatalf("got %q", got)
	}
}
