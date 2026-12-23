package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/jorden-parker/cc-settings/internal/statusline"
)

type side int

const (
	sideLeft side = iota
	sideRight
	sideAbove
	sideBelow
	sideCount
)

var sideTitles = [sideCount]string{"Left", "Right", "Above", "Below"}

var sideLimits = [sideCount]int{statusline.MaxSidePadding, statusline.MaxSidePadding, statusline.MaxVerticalPadding, statusline.MaxVerticalPadding}

func (s side) opposite() side {
	return s ^ 1
}

func (b *builder) paddingBySide() [sideCount]int {
	return [sideCount]int{b.padding + b.config.PaddingLeft, b.padding + b.config.PaddingRight, b.config.PaddingAbove, b.config.PaddingBelow}
}

func (b *builder) changePadding(m *Model, changed side, offset int, bothSides bool) {
	before := b.paddingBySide()
	after := before
	after[changed] += offset
	if bothSides {
		after[changed.opposite()] += offset
	}
	for index := range after {
		after[index] = max(0, min(after[index], sideLimits[index]))
	}
	if after == before || !b.movePaddingIntoTheLayout(m) {
		return
	}
	b.config.PaddingLeft, b.config.PaddingRight = after[sideLeft], after[sideRight]
	b.config.PaddingAbove, b.config.PaddingBelow = after[sideAbove], after[sideBelow]
	b.dirty = true
}

func (b *builder) movePaddingIntoTheLayout(m *Model) bool {
	moved := b.padding
	if moved == 0 {
		return true
	}
	b.padding = 0
	if installed, _ := b.installState(); installed {
		if _, err := b.updateInstalledSetting(); err != nil {
			b.padding = moved
			m.complain("%v", err)
			return false
		}
	}
	b.recorded.config.PaddingLeft += moved
	b.recorded.config.PaddingRight += moved
	for index := range b.history {
		b.history[index].config.PaddingLeft += moved
		b.history[index].config.PaddingRight += moved
	}
	return true
}

func (b *builder) paddingSummary() string {
	padding := b.paddingBySide()
	parts := make([]string, sideCount)
	for index, title := range sideTitles {
		parts[index] = fmt.Sprintf("%s %d", strings.ToLower(title), padding[index])
	}
	return strings.Join(parts, ", ")
}

type spacingEditor struct {
	builder *builder
	cursor  side
}

func (s *spacingEditor) update(m *Model, msg tea.Msg) (editor, tea.Cmd) {
	key, isKey := msg.(tea.KeyPressMsg)
	if !isKey {
		return s, nil
	}
	switch key.String() {
	case "up", "k":
		s.cursor = max(0, s.cursor-1)
	case "down", "j":
		s.cursor = min(sideCount-1, s.cursor+1)
	case "left", "h", "-":
		s.builder.changePadding(m, s.cursor, -1, false)
	case "right", "l", "+", "=":
		s.builder.changePadding(m, s.cursor, 1, false)
	case "shift+left", "H":
		s.builder.changePadding(m, s.cursor, -1, true)
	case "shift+right", "L":
		s.builder.changePadding(m, s.cursor, 1, true)
	case "enter", "esc", "q":
		return nil, nil
	}
	return s, nil
}

func (s *spacingEditor) hints() string {
	return "↑↓ side · ←→ this side only · shift+←→ both sides · esc done"
}

func (s *spacingEditor) view(width, height int) string {
	lines := []string{styleHeading.Render("Spacing around the status line"), ""}
	padding := s.builder.paddingBySide()
	for index, title := range sideTitles {
		marker, labelStyle := "  ", styleNormal
		if side(index) == s.cursor {
			marker, labelStyle = styleAccent.Render("▸ "), styleSelected
		}
		amount := countLabel(padding[index], "column", "columns")
		if side(index) >= sideAbove {
			amount = countLabel(padding[index], "row", "rows")
		}
		lines = append(lines, marker+labelStyle.Render(fmt.Sprintf("%-7s", title))+amount)
	}
	lines = append(lines, "", styleDim.Render(wrap("←→ changes one side; hold shift to change it and the opposite side together. Space on the right is kept free, so it shows only when a long line drops segments sooner.", width)))
	return strings.Join(lines, "\n")
}
