package tui

import (
	"reflect"

	"github.com/jorden-parker/cc-settings/internal/statusline"
)

type layoutSnapshot struct {
	config        statusline.Config
	line, segment int
}

func cloneConfig(config statusline.Config) statusline.Config {
	cloned := config
	cloned.Lines = make([][]statusline.Segment, len(config.Lines))
	for index, line := range config.Lines {
		cloned.Lines[index] = append([]statusline.Segment{}, line...)
	}
	return cloned
}

func (b *builder) snapshot() layoutSnapshot {
	return layoutSnapshot{config: cloneConfig(b.config), line: b.line, segment: b.segment}
}

func (b *builder) recordHistory() {
	current := b.snapshot()
	if !reflect.DeepEqual(current.config, b.recorded.config) {
		b.history = append(b.history, b.recorded)
	}
	b.recorded = current
}

func (b *builder) undo(m *Model) {
	if len(b.history) == 0 {
		m.say("Nothing to undo.")
		return
	}
	previous := b.history[len(b.history)-1]
	b.history = b.history[:len(b.history)-1]
	b.config, b.line, b.segment = cloneConfig(previous.config), previous.line, previous.segment
	b.recorded = previous
	b.dirty = !reflect.DeepEqual(previous.config, b.saved)
	m.say("Undone. %s left.", countLabel(len(b.history), "earlier change", "earlier changes"))
}
