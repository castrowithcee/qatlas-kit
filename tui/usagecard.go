package tui

import (
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
)

// usageCard is what the target of a drawn usage value opens in a Tooltip: the card of all values.
type usageCard struct {
	values []UsageValue
	id     string // the value of the target
	// from and to are the columns the drawn values take, so the gaps between them keep the card open.
	from, to int
	// below puts the card under its row, for the usage line; else it stands over it. right puts it at the right end.
	below, right bool
}

// addUsageCards completes the cards of targets, the drawn values of one row from left to right.
func addUsageCards(targets []Target, values []UsageValue, below, right bool) {
	if len(targets) == 0 {
		return
	}
	values = slices.Clone(values)
	last := targets[len(targets)-1].Rect
	for _, t := range targets {
		c := t.card
		c.values, c.from, c.to, c.below, c.right = values, targets[0].Rect.X, last.X+last.Width, below, right
	}
}

// drawCard is Draw for the card of the usage values. The card never gets narrower while it is open, so new
// numbers move nothing.
func (t *Tooltip) drawCard(styles Styles, rows []string, view string, target Target, spec TooltipSpec) string {
	c := target.card
	names := 0
	for _, v := range c.values {
		names = max(names, lipgloss.Width(v.cardName()))
	}
	lines := make([]string, len(c.values))
	widest := 0
	for i, v := range c.values {
		name := v.cardName()
		lines[i] = name + strings.Repeat(" ", names-lipgloss.Width(name)+2) + styles.cardValue(v)
		widest = max(widest, lipgloss.Width(lines[i]))
	}
	// two cells of the selection mark and two of padding at each side of the panel
	width := min(max(widest+6, t.wide), spec.Width)
	height := len(lines) + 2
	y := target.Rect.Y - height
	if c.below {
		y = target.Rect.Y + 1
	}
	if y < 0 || y+height > len(rows) || width < 8 {
		return view
	}
	t.wide = width
	x := 0
	if c.right {
		x = spec.Width - width
	}
	for i, v := range c.values {
		lines[i] = styles.Row(lines[i], width-4, v.ID == c.id)
	}
	box := strings.Join(styles.PanelWith(PanelSpec{Lines: lines, Width: width, Height: height}), "\n")
	for i, line := range strings.Split(styles.Paint(box, width, height), "\n") {
		rows[y+i] = pasteCells(rows[y+i], line, x, width, spec.Width)
	}
	t.place = Rect{X: x, Y: y, Width: width, Height: height}
	return strings.Join(rows, "\n")
}

func (v UsageValue) cardName() string {
	if v.Label == "" {
		return Escape(v.Short)
	}
	return Escape(v.Label)
}

// cardValue is what the card says after the name of v, in the colour of its level and, without colour, with its mark.
func (s Styles) cardValue(v UsageValue) string {
	text := Escape(v.Card)
	if v.Card == "" {
		text = Escape(v.Text)
		text = strings.Repeat(" ", max(usageDefaultWidth-lipgloss.Width(text), 0)) + text // percentages align
	}
	style, mark := StyleText, " "
	switch v.Level {
	case UsageWarn:
		style, mark = StyleWarn, s.Glyph(GlyphWarning)
	case UsageFail:
		style, mark = StyleFail, s.Glyph(GlyphFail)
	}
	if !s.profile.Colorless() {
		mark = ""
	}
	return s.Render(style, text+mark)
}
