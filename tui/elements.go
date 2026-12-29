package tui

import (
	"cmp"
	"math"
	"slices"
	"strconv"

	"charm.land/lipgloss/v2"
)

// ElementColor names a colour that tells kinds of elements apart, such as the icon of a file type, the number in a
// tile or a tag. It repeats what a word or a glyph says and never carries a meaning alone. A state keeps its own
// roles: StyleOK, StyleWarn, StyleFail and Palette.Info. The zero value is no colour of its own.
type ElementColor uint8

const (
	// ElementPlain is the text colour.
	ElementPlain ElementColor = iota
	ElementTurquoise
	ElementBlue
	ElementViolet
	ElementPink
	ElementOrange
	ElementYellow
	ElementGreen
	ElementRed
	// ElementSecondary is the second emphasis beside the accent, such as a tag or the title of a group: violet
	// unless the theme names another.
	ElementSecondary
	elementCount
)

// ElementShades are one element colour in its three strengths. A theme may leave any of them empty.
type ElementShades struct {
	// Full draws an icon or text. It reads on the ground, a panel, the selected row and Fill.
	Full Color
	// Dim is the quiet form for the ground and a panel, not for the selected row. Where the palette cannot mix it,
	// it stays empty and Styles.ElementDim draws Full faint.
	Dim Color
	// Fill is the weak area behind Full. It is empty where the palette has no fills.
	Fill Color
}

// ElementColors are the element colours of a palette, indexed by ElementColor; ElementPlain stays empty.
type ElementColors [elementCount]ElementShades

// elementNames are the names of the element colours in the errors of a theme.
var elementNames = [elementCount]string{
	"plain", "turquoise", "blue", "violet", "pink", "orange", "yellow", "green", "red", "secondary",
}

// elementWheel are the element colours in the order of their hues, in degrees.
var elementWheel = [...]struct {
	color ElementColor
	hue   float64
}{
	{ElementRed, 357}, {ElementOrange, 25}, {ElementYellow, 45}, {ElementGreen, 145},
	{ElementTurquoise, 188}, {ElementBlue, 214}, {ElementViolet, 262}, {ElementPink, 327},
}

// The ANSI slots of the element colours that no other role of a palette names, for a palette on dark slots and for
// one on bright slots. Many schemes keep an orange in the bright red.
var (
	elementSlots       = ElementColors{ElementTurquoise: {Full: "6"}, ElementBlue: {Full: "4"}, ElementViolet: {Full: "5"}, ElementPink: {Full: "13"}, ElementOrange: {Full: "9"}}
	elementBrightSlots = ElementColors{ElementTurquoise: {Full: "14"}, ElementBlue: {Full: "12"}, ElementViolet: {Full: "5"}, ElementPink: {Full: "13"}, ElementOrange: {Full: "3"}}
)

const (
	iconContrast = 3.0 // WCAG 1.4.11, non-text contrast
	// The shares of the colour in its dimmed form and its fill, unless the contrast needs others.
	shareElementDim  = 0.55
	shareElementFill = 0.17
	leastElementFill = 0.08
	// leastChroma is the least distance between the channels of a colour that has a hue.
	leastChroma = 24
	// weakChroma is one step of the cube, the most a fill of an indexed palette is coloured.
	weakChroma = 40
)

// withElements fills the empty shades of the element colours from the other colours of p.
func (p Palette) withElements() Palette { return p.withElementsFrom([elementCount]Color{}) }

// withElementsFrom is withElements with the colours to start from where they are known.
func (p Palette) withElementsFrom(from [elementCount]Color) Palette {
	base, okBase := rgbOfColor(p.Base)
	panel, okPanel := rgbOfColor(p.Panel)
	selection, okSelection := rgbOfColor(p.Selection)
	text, okText := rgbOfColor(p.Text)
	raw, okRaw := p.elementSources(from)
	if !okBase || !okPanel || !okSelection || !okText || !okRaw {
		return p.withElementSlots()
	}
	g := elementGround{base, panel, selection, poleOf(text, base), !p.Base.isHex()}
	for i := ElementPlain + 1; i < elementCount; i++ {
		e := &p.Elements[i]
		full, known := rgbOfColor(e.Full)
		if !known {
			full = g.full(raw[i])
			e.Full = g.color(full)
		}
		if e.Fill == "" {
			fill, _ := g.fill(raw[i], full, 0)
			e.Fill = g.color(fill)
		}
		if e.Dim == "" {
			e.Dim = g.color(g.dim(full))
		}
	}
	return p
}

// elementGround is what the element colours of a palette of known colours are drawn on. pole is black or white,
// where a colour moves to read without losing its hue.
type elementGround struct {
	base, panel, selection, pole rgb
	indexed                      bool
}

func (g elementGround) color(c rgb) Color {
	if g.indexed {
		return Color(strconv.Itoa(nearest256(c)))
	}
	return c.hex()
}

// full is the colour closest to c that reads on the ground, a panel, the selected row and a fill of its own.
func (g elementGround) full(c rgb) rgb {
	reads := func(v rgb) bool {
		if contrast(v, g.base) < textContrast || contrast(v, g.panel) < textContrast || contrast(v, g.selection) < iconContrast {
			return false
		}
		_, ok := g.fill(c, v, leastElementFill)
		return ok
	}
	if g.indexed {
		// The closest index is often a grey.
		if i, ok := nearest256Where(c, func(v rgb) bool { return sameHue(c, v) && reads(v) }); ok {
			return xterm256(i)
		}
	}
	return nearestReading(c, g.pole, g.indexed, reads)
}

// fill is the strongest weak area of c, down to the share least, on which full reads as text; false and the ground
// where there is none.
func (g elementGround) fill(c, full rgb, least float64) (rgb, bool) {
	if g.indexed {
		i, ok := nearest256Where(mix(g.base, c, shareElementFill), func(v rgb) bool {
			chroma := chromaOf(v)
			return (chroma < leastChroma || chroma <= weakChroma && sameHue(c, v)) && v != g.panel &&
				contrast(v, g.pole) < contrast(g.base, g.pole) && contrast(full, v) >= textContrast
		})
		if !ok {
			return g.base, false
		}
		return xterm256(i), true
	}
	for share := shareElementFill; share > least; share -= 0.01 {
		if v := mix(g.base, c, share); contrast(full, v) >= textContrast {
			return v, true
		}
	}
	return g.base, false
}

func (g elementGround) dim(full rgb) rgb {
	return nearestReading(mix(g.base, full, shareElementDim), full, g.indexed, func(v rgb) bool {
		return contrast(v, g.base) >= dimContrast && contrast(v, g.panel) >= dimContrast
	})
}

// withElementSlots fills the element colours of a palette whose colours the terminal defines: by slot, with the
// neutral fill of the palette, and without a dimmed form.
func (p Palette) withElementSlots() Palette {
	slots := elementSlots
	if i, ok := p.Accent.index(); ok && i >= 8 && i < 16 {
		slots = elementBrightSlots
	}
	slots[ElementYellow].Full, slots[ElementGreen].Full, slots[ElementRed].Full = p.Warn, p.OK, p.Fail
	slots[ElementSecondary].Full = cmp.Or(p.Elements[ElementViolet].Full, slots[ElementViolet].Full)
	for i := ElementPlain + 1; i < elementCount; i++ {
		e := &p.Elements[i]
		if e.Full == "" {
			e.Full = slots[i].Full
		}
		if e.Fill == "" && p.Surface != p.Base {
			e.Fill = p.Surface
		}
	}
	return p
}

// elementSources are the colours the element colours of p start from: its own and those of from, then the results for
// green, yellow and red, and for every other one the first category colour whose hue is closest to it. One without
// such a colour is mixed from its neighbours. It reports false where a result has no known colour.
func (p Palette) elementSources(from [elementCount]Color) (raw [elementCount]rgb, ok bool) {
	from[ElementGreen] = cmp.Or(from[ElementGreen], p.OK)
	from[ElementYellow] = cmp.Or(from[ElementYellow], p.Warn)
	from[ElementRed] = cmp.Or(from[ElementRed], p.Fail)
	var found [elementCount]bool
	for i := range raw {
		raw[i], found[i] = rgbOfColor(cmp.Or(p.Elements[i].Full, from[i]))
	}
	if !found[ElementGreen] || !found[ElementYellow] || !found[ElementRed] {
		return raw, false
	}
	for _, c := range append(p.Brand[:], p.Accent, p.Info) {
		v, known := rgbOfColor(c)
		h, colored := hueOf(v)
		if !known || !colored || slices.Contains(from[:], c) {
			continue
		}
		at, distance := ElementPlain, math.Inf(1)
		for _, w := range elementWheel {
			if d := hueDistance(h, w.hue); d < distance {
				at, distance = w.color, d
			}
		}
		if !found[at] {
			raw[at], found[at] = v, true
		}
	}
	for i, w := range elementWheel {
		if found[w.color] {
			continue
		}
		before, after := 1, 1
		n := len(elementWheel)
		for !found[elementWheel[(i+n-before)%n].color] {
			before++
		}
		for !found[elementWheel[(i+after)%n].color] {
			after++
		}
		raw[w.color] = mix(raw[elementWheel[(i+n-before)%n].color], raw[elementWheel[(i+after)%n].color], float64(before)/float64(before+after))
	}
	if !found[ElementSecondary] {
		raw[ElementSecondary] = raw[ElementViolet]
	}
	return raw, true
}

// nearestReading is the colour closest to c that reads accepts: a step from c towards to, or an index of the cube or
// grey ramp for an indexed palette. Where it accepts none it is to.
func nearestReading(c, to rgb, indexed bool, reads func(rgb) bool) rgb {
	if indexed {
		if i, ok := nearest256Where(c, reads); ok {
			return xterm256(i)
		}
		return to
	}
	for step := 0; step < 20; step++ {
		if v := mix(c, to, float64(step)/20); reads(v) {
			return v
		}
	}
	return to
}

// poleOf is black or white, whichever lies beyond text seen from the ground. It reads wherever text does.
func poleOf(text, ground rgb) rgb {
	if luminance(text) < luminance(ground) {
		return rgb{}
	}
	return rgb{255, 255, 255}
}

func chromaOf(c rgb) int { return int(max(c.r, c.g, c.b)) - int(min(c.r, c.g, c.b)) }

// hueOf is the hue of c in degrees; false for a colour that is close to a grey.
func hueOf(c rgb) (float64, bool) {
	r, g, b, chroma := float64(c.r), float64(c.g), float64(c.b), float64(chromaOf(c))
	if chroma < leastChroma {
		return 0, false
	}
	switch max(r, g, b) {
	case r:
		return math.Mod(60*(g-b)/chroma+360, 360), true
	case g:
		return 60*(b-r)/chroma + 120, true
	}
	return 60*(r-g)/chroma + 240, true
}

// sameHue reports whether both colours have a hue and look alike in it.
func sameHue(a, b rgb) bool {
	ha, okA := hueOf(a)
	hb, okB := hueOf(b)
	return okA && okB && hueDistance(ha, hb) <= 30
}

func hueDistance(a, b float64) float64 {
	d := math.Abs(a - b)
	return min(d, 360-d)
}

// elementShades are the shades of c in the palette of the styles; false for ElementPlain, an unknown value and
// without colour.
func (s Styles) elementShades(c ElementColor) (ElementShades, bool) {
	if c == ElementPlain || c >= elementCount || s.profile.Colorless() {
		return ElementShades{}, false
	}
	e := s.palette.Elements[c]
	return e, e.Full != ""
}

// Element is the style of an icon or a text in the element colour c. It sets the foreground only, so it keeps the
// fill of a selected row and adds nothing where there is no colour.
func (s Styles) Element(c ElementColor) lipgloss.Style {
	e, ok := s.elementShades(c)
	if !ok {
		return s.Style(StyleText)
	}
	return lipgloss.NewStyle().Foreground(lipgloss.Color(string(e.Full)))
}

// ElementDim is the quiet form of Element for the ground and a panel, faint where the palette has no dimmed colour,
// and the style of a hint for ElementPlain and without colour.
func (s Styles) ElementDim(c ElementColor) lipgloss.Style {
	e, ok := s.elementShades(c)
	switch {
	case !ok:
		return s.Style(StyleHint)
	case e.Dim == "":
		return s.Element(c).Faint(true)
	}
	return lipgloss.NewStyle().Foreground(lipgloss.Color(string(e.Dim)))
}

// Tag draws text as a tag: in the element colour c on its weak fill, with a blank on either side. Without a fill the
// blanks stay, so a tag takes the same cells in every theme.
func (s Styles) Tag(c ElementColor, text string) string {
	return s.tagStyle(c).Render(" " + Escape(text) + " ")
}

func (s Styles) tagStyle(c ElementColor) lipgloss.Style {
	e, ok := s.elementShades(c)
	if !ok && !s.profile.Colorless() && s.palette.Surface != s.palette.Base {
		e.Fill = s.palette.Surface
	}
	st := s.Element(c)
	if e.Fill != "" {
		st = st.Background(lipgloss.Color(string(e.Fill)))
	}
	return st
}
