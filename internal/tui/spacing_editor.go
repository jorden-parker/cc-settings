package tui

import (
	"fmt"
	"strconv"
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
	edgeTop
	edgeBottom
	sideCount
)

var sideTitles = [sideCount]string{"Left", "Right", "Above", "Below", "Top edge", "Bottom edge"}

var sideLimits = [sideCount]int{statusline.MaxSidePadding, statusline.MaxSidePadding, statusline.MaxVerticalPadding, statusline.MaxVerticalPadding, statusline.MaxEdge, statusline.MaxEdge}

func (s side) opposite() side {
	return s ^ 1
}

func (b *builder) paddingBySide() [sideCount]int {
	return [sideCount]int{b.padding + b.config.PaddingLeft, b.padding + b.config.PaddingRight, b.config.PaddingAbove, b.config.PaddingBelow, b.config.EdgeAbove, b.config.EdgeBelow}
}

func (b *builder) sidesInUse() side {
	if _, hasBlocks := b.config.BlockStyle(); hasBlocks {
		return sideCount
	}
	return edgeTop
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
	b.config.EdgeAbove, b.config.EdgeBelow = after[edgeTop], after[edgeBottom]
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
	parts := make([]string, b.sidesInUse())
	for index := range parts {
		parts[index] = strings.ToLower(sideTitles[index]) + " " + strconv.Itoa(padding[index])
		if side(index) >= edgeTop {
			parts[index] += "/8"
		}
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
		s.cursor = min(s.builder.sidesInUse()-1, s.cursor+1)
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
	for index, title := range sideTitles[:s.builder.sidesInUse()] {
		marker, labelStyle := "  ", styleNormal
		if side(index) == s.cursor {
			marker, labelStyle = styleAccent.Render("▸ "), styleSelected
		}
		amount := countLabel(padding[index], "column", "columns")
		switch {
		case side(index) >= edgeTop:
			amount = fmt.Sprintf("%d/8 row", padding[index])
		case side(index) >= sideAbove:
			amount = countLabel(padding[index], "row", "rows")
		}
		lines = append(lines, marker+labelStyle.Render(fmt.Sprintf("%-12s", title))+amount)
	}
	note := "←→ changes one side; hold shift to change it and the opposite side together. Space on the right is kept free, so it shows only when a long line drops segments sooner."
	if s.builder.sidesInUse() == sideCount {
		note = "Edges extend the coloured blocks in eighths of a row. " + note
	}
	lines = append(lines, "", styleDim.Render(wrap(note, width)))
	return strings.Join(lines, "\n")
}
