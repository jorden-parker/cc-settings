package tui

import (
	"fmt"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/jorden-parker/cc-settings/internal/statusline"
)

type segmentField struct {
	label string
	value string
	step  func(offset int)
	open  func(m *Model) editor
}

type segmentEditor struct {
	builder *builder
	cursor  int
}

func segmentTitle(segment statusline.Segment) string {
	if kind, known := statusline.KindNamed(segment.Kind); known {
		return kind.Title
	}
	return segment.Kind
}

func colorTitle(color string) string {
	switch color {
	case "":
		return "terminal default"
	case "auto":
		return "auto (changes with the value)"
	}
	return color
}

func paintedSample(text, color string) string {
	return statusline.RenderSegment(statusline.Segment{Kind: "text", Text: text, Color: color}, statusline.Payload{}, statusline.Environment{})
}

func (s *segmentEditor) fields() []segmentField {
	b := s.builder
	segment := b.selected()
	var fields []segmentField
	if segment.Kind == "text" {
		fields = append(fields, segmentField{
			label: "Text", value: strconv.Quote(segment.Text),
			step: func(int) {},
			open: func(*Model) editor { return b.customTextInput(s) },
		})
	}
	if names := styleNames(*segment); len(names) > 1 {
		fields = append(fields, segmentField{
			label: "Style", value: styleTitle(*segment),
			step: b.stepStyle,
			open: func(*Model) editor { return b.stylePicker(s) },
		})
	}
	bold := "no"
	if segment.Bold {
		bold = "yes"
	}
	return append(fields,
		segmentField{
			label: "Colour", value: paintedSample(colorTitle(segment.Color), segment.Color),
			step: b.stepColor,
			open: func(*Model) editor { return b.colorPicker(s) },
		},
		segmentField{
			label: "Bold", value: bold,
			step: func(int) { b.toggleBold() },
			open: func(*Model) editor { b.toggleBold(); return s },
		},
		segmentField{
			label: "Prefix", value: strconv.Quote(segment.Prefix),
			step: func(int) {},
			open: func(*Model) editor { return b.prefixInput(s) },
		},
	)
}

func (s *segmentEditor) update(m *Model, msg tea.Msg) (editor, tea.Cmd) {
	key, isKey := msg.(tea.KeyPressMsg)
	if !isKey {
		return s, nil
	}
	fields := s.fields()
	field := fields[s.cursor]
	switch key.String() {
	case "up", "k":
		s.cursor = max(0, s.cursor-1)
	case "down", "j":
		s.cursor = min(len(fields)-1, s.cursor+1)
	case "left", "h":
		field.step(-1)
	case "right", "l":
		field.step(1)
	case "enter", "space":
		return field.open(m), nil
	case "esc", "q":
		return nil, nil
	}
	return s, nil
}

func (s *segmentEditor) hints() string {
	return "↑↓ option · ←→ change · enter list or text · esc done"
}

func (s *segmentEditor) view(width, height int) string {
	lines := []string{styleHeading.Render("Edit " + segmentTitle(*s.builder.selected())), ""}
	for index, field := range s.fields() {
		marker, labelStyle := "  ", styleNormal
		if index == s.cursor {
			marker, labelStyle = styleAccent.Render("▸ "), styleSelected
		}
		lines = append(lines, marker+labelStyle.Render(fmt.Sprintf("%-8s", field.label))+field.value)
	}
	return strings.Join(append(lines, "", styleDim.Render(wrap("Changes show in the preview below. Back in the builder, u undoes them.", width))), "\n")
}

func styleNames(segment statusline.Segment) []string {
	kind, _ := statusline.KindNamed(segment.Kind)
	names := make([]string, len(kind.Styles))
	for index, style := range kind.Styles {
		names[index] = style.Name
	}
	return names
}

func styleTitle(segment statusline.Segment) string {
	kind, _ := statusline.KindNamed(segment.Kind)
	for _, style := range kind.Styles {
		if style.Name == segment.Style {
			return style.Title
		}
	}
	return segment.Style
}

func colorChoices(segment statusline.Segment) []string {
	kind, _ := statusline.KindNamed(segment.Kind)
	var choices []string
	for _, name := range statusline.ColorNames {
		if name != "auto" || kind.AutoColor {
			choices = append(choices, name)
		}
	}
	return choices
}

func (b *builder) stylePicker(returnTo editor) editor {
	segment := b.selected()
	original := segment.Style
	names := styleNames(*segment)
	options := make([]pickerOption, len(names))
	chosen := 0
	for index, name := range names {
		styled := *segment
		styled.Style = name
		options[index] = pickerOption{label: styleTitle(styled), description: b.valueNowDescription(styled)}
		if name == original {
			chosen = index
		}
	}
	return &pickerEditor{
		heading: "Style of " + segmentTitle(*segment), options: options, cursor: chosen, returnTo: returnTo,
		highlight: func(index int) { b.selected().Style = names[index] },
		cancel:    func() { b.selected().Style = original },
		choose: func(_ *Model, index int) editor {
			b.selected().Style = names[index]
			b.dirty = true
			return returnTo
		},
	}
}

func colorOptions(choices []string, current string) (options []pickerOption, chosen int) {
	for index, color := range choices {
		options = append(options, pickerOption{label: colorTitle(color), description: paintedSample("███", color)})
		if color == current {
			chosen = index
		}
	}
	return options, chosen
}

func (b *builder) colorPicker(returnTo editor) editor {
	segment := b.selected()
	original := segment.Color
	choices := colorChoices(*segment)
	options, chosen := colorOptions(choices, original)
	return &pickerEditor{
		heading: "Colour of " + segmentTitle(*segment), options: options, cursor: chosen, returnTo: returnTo,
		highlight: func(index int) { b.selected().Color = choices[index] },
		cancel:    func() { b.selected().Color = original },
		choose: func(_ *Model, index int) editor {
			b.selected().Color = choices[index]
			b.dirty = true
			return returnTo
		},
	}
}

func (b *builder) separatorInUse() string {
	if b.config.Separator == "" {
		return statusline.DefaultSeparator
	}
	return b.config.Separator
}

func (b *builder) separatorPicker() editor {
	original := b.config.Separator
	inUse := b.separatorInUse()
	ownText, colour := len(statusline.Separators), len(statusline.Separators)+1
	options := make([]pickerOption, 0, colour+1)
	chosen := ownText
	for index, separator := range statusline.Separators {
		options = append(options, pickerOption{label: separator.Title, description: "one" + separator.Text + "two"})
		if separator.Text == inUse {
			chosen = index
		}
	}
	ownDescription := "type any text"
	if chosen == ownText {
		ownDescription = "now " + strconv.Quote(inUse)
	}
	options = append(options,
		pickerOption{label: "your own", description: ownDescription},
		pickerOption{label: "Colour", description: "now " + separatorColorInUse(b.config)})
	picker := &pickerEditor{heading: "Separator between segments", options: options, cursor: chosen}
	picker.highlight = func(index int) {
		b.config.Separator = original
		if index < ownText {
			b.config.Separator = statusline.Separators[index].Text
		}
		if b.config.Separator == inUse {
			b.config.Separator = original
		}
	}
	picker.cancel = func() { b.config.Separator = original }
	picker.choose = func(_ *Model, index int) editor {
		picker.highlight(index)
		switch index {
		case ownText:
			return b.separatorInput(picker, chosen == ownText)
		case colour:
			return b.separatorColorPicker(picker)
		}
		b.dirty = b.dirty || b.config.Separator != original
		return nil
	}
	return picker
}

func (b *builder) separatorInput(returnTo editor, startWithCurrent bool) editor {
	initial := ""
	if startWithCurrent {
		initial = b.config.Separator
	}
	input := newInputEditor("Separator", "Spaces count, so \" / \" and \"/\" differ. Leave empty and press enter for the default line.", initial, func(_ *Model, text string) (editor, error) {
		b.config.Separator = text
		b.dirty = true
		return nil, nil
	})
	input.returnTo = returnTo
	return input
}

func separatorColorInUse(config statusline.Config) string {
	if config.SeparatorColor == "" {
		return "gray"
	}
	return config.SeparatorColor
}

func (b *builder) separatorColorPicker(returnTo editor) editor {
	original := b.config.SeparatorColor
	var choices []string
	for _, name := range statusline.ColorNames {
		if name != "" && name != "auto" {
			choices = append(choices, name)
		}
	}
	options, chosen := colorOptions(choices, separatorColorInUse(b.config))
	return &pickerEditor{
		heading: "Colour of the separator", options: options, cursor: chosen, returnTo: returnTo,
		highlight: func(index int) { b.config.SeparatorColor = choices[index] },
		cancel:    func() { b.config.SeparatorColor = original },
		choose: func(_ *Model, index int) editor {
			b.config.SeparatorColor = choices[index]
			b.dirty = true
			return nil
		},
	}
}
