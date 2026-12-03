package tui

import (
	"math"
	"strings"

	"charm.land/lipgloss/v2"
)

// BarLevel is the state a bar shows: the application decides it, the bar only colours it. The level carries
// no meaning without colour, so the value beside a bar says it in words, and a critical level leads it with
// the warning glyph.
type BarLevel uint8

const (
	BarNormal   BarLevel = iota // the colour of OK
	BarWarn                     // the colour of a warning
	BarCritical                 // the colour of a failure
)

// Index 0 is the Unicode form, index 1 the ASCII form, as in glyphs.
var (
	sparkLevels  = [2][]string{{"▁", "▂", "▃", "▄", "▅", "▆", "▇", "█"}, {"_", ".", ":", "-", "=", "+", "*", "#"}}
	sparkMissing = " "
)

func (s Styles) form() int {
	if s.charset == CharsetUnicode {
		return 0
	}
	return 1
}

// Sparkline draws values as one line of exactly width cells, one cell per value with one of eight heights
// from lo (lowest) to hi (highest); values outside the range are held to it. A value that is NaN or infinite
// is a gap and draws a blank. A series longer than width shows its last values, a shorter one leaves the rest
// of the line blank. Where hi is not above lo every value draws the lowest height. In an ASCII terminal the
// heights are "_.:-=+*#".
func (s Styles) Sparkline(values []float64, lo, hi float64, width int) string {
	if width <= 0 {
		return ""
	}
	values = values[max(len(values)-width, 0):]
	levels := sparkLevels[s.form()]
	var b strings.Builder
	for _, v := range values {
		switch {
		case math.IsNaN(v) || math.IsInf(v, 0):
			b.WriteString(sparkMissing)
		case !(hi > lo):
			b.WriteString(levels[0])
		default:
			t := min(max((v-lo)/(hi-lo), 0), 1)
			b.WriteString(levels[int(math.Round(t*float64(len(levels)-1)))])
		}
	}
	line := b.String()
	return s.Render(StyleText, line) + strings.Repeat(" ", width-len(values))
}

// Card draws a metric as a Panel of width by height cells: the title in the top edge, below it value
// highlighted and centred, then note dimmed and centred where there is one, the block centred vertically.
// A selected card shows "> " before its title and the frame of focus, so the selection reads without colour.
// The lines are exactly width cells, like those of Panel, and the caller places the click target.
func (s Styles) Card(title, value, note string, width, height int, selected bool) []string {
	if selected {
		title = "> " + title
	}
	inner := max(width-4, 0)
	centred := func(style TextStyle, text string) string {
		text = s.Truncate(Escape(text), inner)
		return strings.Repeat(" ", (inner-lipgloss.Width(text))/2) + s.Render(style, text)
	}
	content := []string{centred(StyleActive, value)}
	if note != "" {
		content = append(content, centred(StyleHint, note))
	}
	lines := make([]string, max((height-2-len(content))/2, 0))
	return s.Panel(title, "", append(lines, content...), width, height, selected)
}
