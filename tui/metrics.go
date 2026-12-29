package tui

import (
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
	return s.CardAs(title, value, note, width, height, selected, trend, CardLook{})
}

// CardLook is what the application adds to a card to tell kinds of cards apart. The zero value adds nothing.
type CardLook struct {
	// Icon is an icon of Styles.WithIcons before the value, IconColor its element colour.
	Icon      IconName
	IconColor ElementColor
	// ValueColor is the element colour of the value in place of the accent.
	ValueColor ElementColor
}

// CardAs draws a CardWith in the look of look.
func (s Styles) CardAs(title, value, note string, width, height int, selected bool, trend CardTrend, look CardLook) []string {
	if selected {
		title = "> " + title
	}
	inner := max(width-4, 0)
	centred := func(style TextStyle, text string) string {
		text = s.Truncate(Escape(text), inner)
		return strings.Repeat(" ", (inner-lipgloss.Width(text))/2) + s.Render(style, text)
	}
	icon := s.iconIn(look.IconColor, look.Icon)
	room := inner
	if icon != "" {
		icon += " "
		room = max(inner-lipgloss.Width(icon), 0)
	}
	style := s.Style(StyleActive)
	if _, ok := s.elementShades(look.ValueColor); ok {
		style = s.Element(look.ValueColor).Bold(true)
	}
	shown := s.Truncate(Escape(value), room)
	shown = icon + style.Render(shown)
	content := []string{strings.Repeat(" ", max(inner-lipgloss.Width(shown), 0)/2) + shown}
	if len(trend.Values) > 0 {
		content = append(content, s.SparklineWith(trend.Values, trend.Lo, trend.Hi, inner, trend.Chart))
	}
	if note != "" {
		content = append(content, centred(StyleHint, note))
	}
	lines := make([]string, max((height-2-len(content))/2, 0))
	return s.Panel(title, "", append(lines, content...), width, height, selected)
}
