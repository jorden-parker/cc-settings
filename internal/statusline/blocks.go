package statusline

import (
	"math"
	"strings"
)

type BlockStyle struct {
	Name  string
	Title string
	joint string
	end   string
}

const (
	arrowBetweenColours = "\ue0b0"
	arrowWithinColour   = "\ue0b1"
	darkInk             = "#11111b"
	lightInk            = "#ffffff"
)

var BlockStyles = []BlockStyle{
	{Name: "flat", Title: "Flat blocks", joint: " "},
	{Name: "arrows", Title: "Powerline blocks, need a Nerd Font", joint: arrowBetweenColours, end: arrowBetweenColours},
}

func (c Config) BlockStyle() (BlockStyle, bool) {
	for _, style := range BlockStyles {
		if style.Name == c.Blocks {
			return style, true
		}
	}
	return BlockStyle{}, false
}

type piece struct {
	text  string
	ink   string
	fill  string
	width int
}

func (t Theme) blockCodes(color string) (ink, fill string) {
	if hex, known := t.colors[color]; known {
		return hexCode(readableInk(hex)), hexCode(hex)
	}
	if t.colors != nil {
		return hexCode(readableInk(t.colors["gray"])), hexCode(t.colors["gray"])
	}
	fill = t.colorCode(color)
	if fill == "" || fill == colorCodes["gray"] {
		return "97", colorCodes["gray"]
	}
	return "30", fill
}

func behindText(code string) string {
	if strings.HasPrefix(code, "9") {
		return "10" + code[1:]
	}
	return "4" + code[1:]
}

func luminance(hex string) float64 {
	red, green, blue := channels(hex)
	linear := func(channel int64) float64 {
		share := float64(channel) / 255
		if share <= 0.04045 {
			return share / 12.92
		}
		return math.Pow((share+0.055)/1.055, 2.4)
	}
	return 0.2126*linear(red) + 0.7152*linear(green) + 0.0722*linear(blue)
}

func readableInk(fill string) string {
	contrastWithLight := (luminance(lightInk) + 0.05) / (luminance(fill) + 0.05)
	contrastWithDark := (luminance(fill) + 0.05) / (luminance(darkInk) + 0.05)
	if contrastWithLight > contrastWithDark {
		return lightInk
	}
	return darkInk
}

func (s BlockStyle) join(pieces []piece) string {
	var line strings.Builder
	for index, current := range pieces {
		line.WriteString(current.text)
		if s.end == "" {
			if index < len(pieces)-1 {
				line.WriteString(s.joint)
			}
			continue
		}
		switch {
		case index == len(pieces)-1:
			line.WriteString(painted(s.end, []string{current.fill}))
		case pieces[index+1].fill == current.fill:
			line.WriteString(painted(arrowWithinColour, []string{current.ink, behindText(current.fill)}))
		default:
			line.WriteString(painted(s.joint, []string{current.fill, behindText(pieces[index+1].fill)}))
		}
	}
	return line.String()
}

func (s BlockStyle) edge(pieces []piece, cell string, codes ...string) string {
	var line strings.Builder
	for index, current := range pieces {
		width := current.width
		if index > 0 {
			if s.end == "" {
				line.WriteString(s.joint)
			} else {
				width++
			}
		}
		line.WriteString(painted(strings.Repeat(cell, width), append(codes[:len(codes):len(codes)], current.fill)))
	}
	return line.String()
}

func (s BlockStyle) edgeAbove(pieces []piece, eighths int) string {
	return s.edge(pieces, lowerBlock(eighths))
}

func (s BlockStyle) edgeBelow(pieces []piece, eighths int) string {
	switch eighths {
	case MaxEdge:
		return s.edge(pieces, lowerBlock(MaxEdge))
	case MaxEdge / 2:
		return s.edge(pieces, "▀")
	}
	return s.edge(pieces, lowerBlock(MaxEdge-eighths), "7")
}

func lowerBlock(eighths int) string {
	return string(rune('▁' + eighths - 1))
}
