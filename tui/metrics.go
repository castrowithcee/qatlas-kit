package tui

import (
	"math"
	"strings"

	"charm.land/lipgloss/v2"
)

// BarLevel is the state a bar shows: the application decides it, the bar only colours its fill. The level
// carries no meaning without colour, so the value beside a bar says it in words.
type BarLevel uint8

const (
	BarNormal   BarLevel = iota // the fill in the colour of OK
	BarWarn                     // the fill in the colour of a warning
	BarCritical                 // the fill in the colour of a failure
)

// Index 0 is the Unicode form, index 1 the ASCII form, as in glyphs.
var (
	barEighths   = [8]string{"▏", "▎", "▍", "▌", "▋", "▊", "▉", "█"}
	barTrack     = [2]string{"░", "-"}
	barFill      = "#"
	sparkLevels  = [2][]string{{"▁", "▂", "▃", "▄", "▅", "▆", "▇", "█"}, {"_", ".", ":", "-", "=", "+", "*", "#"}}
	sparkMissing = " "
)

func (s Styles) form() int {
	if s.charset == CharsetUnicode {
		return 0
	}
	return 1
}

// Bar draws fraction, 0 to 1, as a bar of exactly width cells. The fill grows from the left in eighths of a
// cell and the rest is a dimmed track; in an ASCII terminal the fill is "#" and the track "-", rounded to
// whole cells. fraction is held to 0 to 1, NaN counts as 0.
func (s Styles) Bar(fraction float64, level BarLevel, width int) string {
	if width <= 0 {
		return ""
	}
	if math.IsNaN(fraction) {
		fraction = 0
	}
	fraction = min(max(fraction, 0), 1)
	fill, used := "", 0
	if s.charset == CharsetUnicode {
		eighths := int(math.Round(fraction * float64(width) * 8))
		used = eighths / 8
		fill = strings.Repeat(barEighths[7], used)
		if part := eighths % 8; part > 0 {
			fill += barEighths[part-1]
			used++
		}
	} else {
		used = int(math.Round(fraction * float64(width)))
		fill = strings.Repeat(barFill, used)
	}
	style := StyleOK
	switch level {
	case BarWarn:
		style = StyleWarn
	case BarCritical:
		style = StyleFail
	}
	out := ""
	if fill != "" {
		out = s.Render(style, fill)
	}
	if used < width {
		out += s.Render(StyleHint, strings.Repeat(barTrack[s.form()], width-used))
	}
	return out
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
