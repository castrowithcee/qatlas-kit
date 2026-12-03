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
	barEighths = [8]string{"▏", "▎", "▍", "▌", "▋", "▊", "▉", "█"}
	barTrack   = [2]string{"░", "-"}
	barFill    = "#"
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

// Card draws a metric as a Panel of width by height cells: the title in the top edge, below it value
// highlighted and centred, then note dimmed and centred where there is one, the block centred vertically.
// A selected card shows "> " before its title and the frame of focus, so the selection reads without colour.
// The lines are exactly width cells, like those of Panel, and the caller places the click target.
func (s Styles) Card(title, value, note string, width, height int, selected bool) []string {
	return s.CardWith(title, value, note, width, height, selected, CardTrend{})
}

// CardTrend is the optional line of a card under its value: Values as a SparklineWith over Lo to Hi. A trend
// without values draws no line.
type CardTrend struct {
	Values []float64
	Lo, Hi float64
	Chart  ChartOptions
}

// CardWith draws a Card with a trend line between the value and the note, as wide as the card's content.
func (s Styles) CardWith(title, value, note string, width, height int, selected bool, trend CardTrend) []string {
	if selected {
		title = "> " + title
	}
	inner := max(width-4, 0)
	centred := func(style TextStyle, text string) string {
		text = s.Truncate(Escape(text), inner)
		return strings.Repeat(" ", (inner-lipgloss.Width(text))/2) + s.Render(style, text)
	}
	content := []string{centred(StyleActive, value)}
	if len(trend.Values) > 0 {
		content = append(content, s.SparklineWith(trend.Values, trend.Lo, trend.Hi, inner, trend.Chart))
	}
	if note != "" {
		content = append(content, centred(StyleHint, note))
	}
	lines := make([]string, max((height-2-len(content))/2, 0))
	return s.Panel(title, "", append(lines, content...), width, height, selected)
}
