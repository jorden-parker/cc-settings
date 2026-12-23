package tui

import (
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/jorden-parker/cc-settings/internal/jsondoc"
	"github.com/jorden-parker/cc-settings/internal/statusline"
)

func previewRow(t *testing.T, m *Model) string {
	t.Helper()
	rows := strings.Split(screen(m), "\n")
	for index, row := range rows {
		if strings.Contains(row, "─ Preview") {
			return rows[index+1]
		}
	}
	t.Fatalf("no preview on screen:\n%s", screen(m))
	return ""
}

func startWithSegments(t *testing.T, userContent string, segments ...statusline.Segment) fixture {
	t.Helper()
	f := newFixture(t, userContent)
	if err := statusline.SaveConfig(f.configPath, statusline.Config{Lines: [][]statusline.Segment{segments}}); err != nil {
		t.Fatal(err)
	}
	f = f.start(t)
	press(f.model, "b")
	return f
}

func TestPreviewIndentsWithThePadding(t *testing.T) {
	f := startWithSegments(t, "", statusline.Segment{Kind: "text", Text: "hello"})
	if row := previewRow(t, f.model); row != "  hello" {
		t.Fatalf("without padding only Claude Code's own spacing shows, got %q", row)
	}
	press(f.model, "+", "+", "+")
	if row := previewRow(t, f.model); row != "     hello" {
		t.Fatalf("three columns of padding should indent the preview by three, got %q", row)
	}
	press(f.model, "-")
	if row := previewRow(t, f.model); row != "    hello" {
		t.Fatalf("- should take one column away, got %q", row)
	}
}

func TestPreviewUsesTheWholeTerminalWidth(t *testing.T) {
	wide := statusline.Segment{Kind: "text", Text: strings.Repeat("w", 100)}
	f := startWithSegments(t, "", wide, statusline.Segment{Kind: "text", Text: "0123456789"})
	f.model.Update(tea.WindowSizeMsg{Width: 117, Height: 40})
	if row := previewRow(t, f.model); !strings.HasSuffix(row, "0123456789") {
		t.Fatalf("113 columns fit a 117 column terminal, got %q", row)
	}
	if strings.Contains(screen(f.model), "Doesn't fit") {
		t.Fatalf("nothing was dropped:\n%s", screen(f.model))
	}
	press(f.model, "+")
	if row := previewRow(t, f.model); strings.Contains(row, "0123456789") {
		t.Fatalf("padding leaves 111 columns, so the last segment is dropped, got %q", row)
	}
	if !strings.Contains(screen(f.model), `Doesn't fit: "0123456789"`) {
		t.Fatalf("the dropped segment should be named:\n%s", screen(f.model))
	}
}

func TestPreviewNamesDroppedSegmentsByTitle(t *testing.T) {
	f := startWithSegments(t, "", statusline.Segment{Kind: "text", Text: strings.Repeat("w", 114)},
		statusline.Segment{Kind: "model"}, statusline.Segment{Kind: "cost"})
	if view := screen(f.model); !strings.Contains(view, "Doesn't fit: Model, Session cost") {
		t.Fatalf("dropped segments should be named by their titles:\n%s", view)
	}
}

func TestPreviewStaysVisibleInAShortTerminalAndWhileEditing(t *testing.T) {
	f := startWithSegments(t, "", statusline.Segment{Kind: "text", Text: "hello"})
	press(f.model, "p")
	if row := previewRow(t, f.model); row != "  hello" {
		t.Fatalf("the preview should stay while a prefix is typed, got %q", row)
	}
	press(f.model, "esc")
	f.model.Update(tea.WindowSizeMsg{Width: 60, Height: 8})
	if row := previewRow(t, f.model); row != "  hello" {
		t.Fatalf("got %q", row)
	}
	if rows := strings.Count(screen(f.model), "\n") + 1; rows != 8 {
		t.Fatalf("the screen must fit 8 rows, got %d", rows)
	}
}

func TestPaddingAndRefreshAreStagedWhereTheStatusLineIsInstalled(t *testing.T) {
	f := newFixture(t, `{"statusLine": {"type": "command", "command": "/opt/tools/cc-settings statusline", "hideVimModeIndicator": true}}`).start(t)
	press(f.model, "2", "b", "+", "+", "R")
	value, _ := userValue(f.model, "statusLine")
	want := `{"type":"command","command":"/opt/tools/cc-settings statusline --padding 2","hideVimModeIndicator":true,"padding":2,"refreshInterval":1}`
	if got := jsondoc.Compact(value); got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
	if f.model.unsavedCount() != 1 {
		t.Fatalf("one setting changed, got %d unsaved", f.model.unsavedCount())
	}
	if isQuit(press(f.model, "q")) {
		t.Fatal("quitting with unsaved padding must ask first")
	}
	press(f.model, "n", "-", "-", "R", "R", "R", "R", "R", "R")
	if f.model.unsavedCount() != 0 {
		t.Fatalf("back at the saved values nothing is unsaved, got %d", f.model.unsavedCount())
	}
	press(f.model, "+", "ctrl+s")
	if saved := fileBytes(t, f.userPath); !strings.Contains(saved, `"padding": 1`) || !strings.Contains(saved, "statusline --padding 1") {
		t.Fatalf("ctrl+s should save the padding: %s", saved)
	}
	if _, err := os.Stat(f.projectPath); !os.IsNotExist(err) {
		t.Fatal("the project file must not be created")
	}
}

func TestRefreshCyclesOnFromAHandWrittenInterval(t *testing.T) {
	f := newFixture(t, `{"statusLine": {"type": "command", "command": "/opt/tools/cc-settings statusline", "refreshInterval": 3}}`).start(t)
	press(f.model, "b", "R")
	if got := f.model.builder.refreshInterval; got != 5 {
		t.Fatalf("after 3 seconds comes 5, got %d", got)
	}
	f.model.builder.refreshInterval = 90
	press(f.model, "R")
	if got := f.model.builder.refreshInterval; got != 0 {
		t.Fatalf("after the longest choice comes events only, got %d", got)
	}
}

func TestPaddingWithoutAnInstallCountsAsUnsaved(t *testing.T) {
	f := startFixture(t, "")
	press(f.model, "b", "-")
	if f.model.unsavedCount() != 0 {
		t.Fatal("- at zero padding changes nothing")
	}
	press(f.model, "+")
	if isQuit(press(f.model, "q")) {
		t.Fatal("quitting with unsaved padding must ask first")
	}
	if isQuit(press(f.model, "s")) {
		t.Fatal("padding cannot be saved without an install, so save and quit must stay")
	}
	if !strings.Contains(f.model.message, "press i") {
		t.Fatalf("the message should say how to save it: %q", f.model.message)
	}
	press(f.model, "i", "ctrl+s")
	if f.model.unsavedCount() != 0 || !isQuit(press(f.model, "q")) {
		t.Fatalf("the install saves the padding, got %d unsaved", f.model.unsavedCount())
	}
	if saved := fileBytes(t, f.userPath); !strings.Contains(saved, `"padding": 1`) {
		t.Fatalf("got %s", saved)
	}
}

func TestRevertingTheSettingResetsThePadding(t *testing.T) {
	f := startFixture(t, installedStatusLine)
	press(f.model, "b", "+", "+")
	selectSection(t, f.model, "Permission settings")
	selectRow(t, f.model, "statusLine")
	press(f.model, "u", "b")
	if f.model.builder.padding != 0 || f.model.unsavedCount() != 0 {
		t.Fatalf("padding %d, %d unsaved", f.model.builder.padding, f.model.unsavedCount())
	}
}
