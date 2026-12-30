package tui

import (
	"fmt"
	"strconv"
)

// Palette names one colour per role. Screen code takes colours only from styles built on a palette, never
// as a literal. An empty role is one the theme leaves to the terminal; the palette of a profile without
// colour is the zero value.
type Palette struct {
	Base, Surface, Panel, Border, BorderFocus        Color
	Text, TextDim, Accent, Selection, OK, Warn, Fail Color
	// Info is the colour of an information, such as the frame of a Notice. An empty one takes the accent
	// colour, so a palette written before it existed stays valid.
	Info Color
	// Heat are the levels of a heatmap: 0 is an empty cell, 4 the strongest.
	Heat [5]Color
	// The syntax roles colour the sections of a text view that carry a role. An empty one takes the text colour,
	// so a palette written before they existed stays valid. A filled one must read on the base and the panel.
	SyntaxKey, SyntaxString, SyntaxNumber, SyntaxComment, SyntaxKeyword, SyntaxType, SyntaxFunction Color
	// Brand is a fixed row of category colours; CategoryColor picks one per name.
	Brand [8]Color
	// Elements are the named colours that tell kinds of elements apart. An empty shade is derived from the other
	// colours of the theme, so a palette written before they existed stays valid. A filled one must read where
	// ElementShades says it is drawn.
	Elements ElementColors
}

// roles lists the roles of p with their names, for checks that treat every role alike.
func (p *Palette) roles() []namedColor {
	out := []namedColor{
		{"base", &p.Base, false}, {"surface", &p.Surface, false}, {"panel", &p.Panel, false}, {"border", &p.Border, false},
		{"borderFocus", &p.BorderFocus, false}, {"text", &p.Text, false}, {"textDim", &p.TextDim, false}, {"accent", &p.Accent, false},
		{"selection", &p.Selection, false}, {"ok", &p.OK, false}, {"warn", &p.Warn, false}, {"fail", &p.Fail, false},
	}
	out = append(out, namedColor{"info", &p.Info, true})
	for _, r := range p.syntaxRoles() {
		out = append(out, namedColor{r.name, r.color, true})
	}
	for i := range p.Heat {
		out = append(out, namedColor{"heat" + strconv.Itoa(i), &p.Heat[i], false})
	}
	for i := range p.Brand {
		out = append(out, namedColor{"brand" + strconv.Itoa(i), &p.Brand[i], false})
	}
	for i := ElementPlain + 1; i < elementCount; i++ {
		e, name := &p.Elements[i], elementNames[i]
		out = append(out, namedColor{name, &e.Full, true}, namedColor{name + "Dim", &e.Dim, true}, namedColor{name + "Fill", &e.Fill, true})
	}
	return out
}

// syntaxColor is c, or the text colour where a theme leaves the syntax role empty.
func (p Palette) syntaxColor(c Color) Color {
	if c == "" {
		return p.Text
	}
	return c
}

type namedColor struct {
	name  string
	color *Color
	// optional marks a role that may stay empty.
	optional bool
}

// syntaxRole is a syntax role of a palette with the least contrast it keeps on the base and the panel.
type syntaxRole struct {
	name  string
	color *Color
	least float64
}

// syntaxRoles lists the syntax roles of p. The comment is secondary text and keeps the contrast of dimmed text.
func (p *Palette) syntaxRoles() []syntaxRole {
	return []syntaxRole{
		{"syntaxKey", &p.SyntaxKey, textContrast}, {"syntaxString", &p.SyntaxString, textContrast},
		{"syntaxNumber", &p.SyntaxNumber, textContrast}, {"syntaxComment", &p.SyntaxComment, dimContrast},
		{"syntaxKeyword", &p.SyntaxKeyword, textContrast}, {"syntaxType", &p.SyntaxType, textContrast},
		{"syntaxFunction", &p.SyntaxFunction, textContrast},
	}
}

// The least contrast of text and of dimmed text on the colours a palette puts behind them (WCAG).
const (
	textContrast = 4.5
	dimContrast  = 3.0
)

// contrastError reports the first role pair of p that is known on both sides and reads below its limit:
// text on the ground and every fill, dimmed text on the ground and the panel, each syntax role on the ground
// and the panel, and each shade of an element colour where it is drawn.
func contrastError(p Palette) error {
	type contrastPair struct {
		fg, bg   Color
		fgn, bgn string
		least    float64
	}
	pairs := []contrastPair{
		{p.Text, p.Base, "text", "base", textContrast},
		{p.Text, p.Surface, "text", "surface", textContrast},
		{p.Text, p.Panel, "text", "panel", textContrast},
		{p.Text, p.Selection, "text", "selection", textContrast},
		{p.TextDim, p.Base, "textDim", "base", dimContrast},
		{p.TextDim, p.Panel, "textDim", "panel", dimContrast},
	}
	for _, r := range p.syntaxRoles() {
		pairs = append(pairs, contrastPair{*r.color, p.Base, r.name, "base", r.least},
			contrastPair{*r.color, p.Panel, r.name, "panel", r.least})
	}
	for i, e := range p.Elements {
		name := elementNames[i]
		pairs = append(pairs, contrastPair{e.Full, p.Base, name, "base", textContrast},
			contrastPair{e.Full, p.Panel, name, "panel", textContrast},
			contrastPair{e.Full, p.Selection, name, "selection", iconContrast},
			contrastPair{e.Full, e.Fill, name, "its fill", textContrast},
			contrastPair{e.Dim, p.Base, name + "Dim", "base", dimContrast},
			contrastPair{e.Dim, p.Panel, name + "Dim", "panel", dimContrast})
	}
	for _, pair := range pairs {
		fg, okFg := rgbOfColor(pair.fg)
		bg, okBg := rgbOfColor(pair.bg)
		if !okFg || !okBg {
			continue
		}
		if got := contrast(fg, bg); got < pair.least {
			return fmt.Errorf("%s on %s is %.2f:1, below %.1f:1", pair.fgn, pair.bgn, got, pair.least)
		}
	}
	return nil
}

// The shares of the foreground in the mixed roles. The fills are the most a pair with a contrast well above
// textContrast keeps; a tighter pair scales them down together.
const (
	sharePanel     = 0.06
	shareSurface   = 0.12
	shareSelection = 0.20
	shareBorder    = 0.28
	shareTextDim   = 0.60
)

// shareHeat are the shares of the heat levels; level 0, the empty cell, is a step of the foreground, the
// others lead to the green of the scheme where it is known and to the foreground where it is not.
var shareHeat = [5]float64{0.15, 0.35, 0.55, 0.78, 1}

// The ANSI slots of the roles a derived palette takes from the colours of a scheme or the terminal.
const (
	slotFail, slotOK, slotWarn, slotAccent, slotDim = 1, 2, 3, 4, 8
)

// The ANSI slots of the syntax roles; the comment takes the dimmed text. The type takes the bright cyan where
// the colour is known and can be moved until it reads, and elsewhere the plain one.
const (
	slotSyntaxString, slotSyntaxKeyword, slotSyntaxNumber = 2, 5, 6
	slotSyntaxFunction, slotSyntaxType, slotKnownType     = 3, 6, 14
)

// brandSlots avoid the bright yellow and green, which vanish on a light background.
var brandSlots = [8]int{3, 4, 2, 6, 5, 1, 13, 12}

// mixPalette is the palette of foreground fg on background bg: the surfaces, the borders and the dimmed text
// are steps between the two, the accents the ANSI colours. Without ansi the accents name the ANSI slots, so
// the terminal colours them, and the text keeps the terminal's own foreground. It reports false for a pair
// whose own contrast is below textContrast, since every fill would lower it further, and for one so close to
// it that the fills could not be told apart.
func mixPalette(fg, bg rgb, ansi *[16]rgb) (Palette, bool) {
	if contrast(fg, bg) < textContrast {
		return Palette{}, false
	}
	fill := func(share float64) rgb { return mix(bg, fg, share) }
	var scale float64
	for step := 20; step >= 0; step-- {
		scale = float64(step) / 20
		if contrast(fg, fill(sharePanel*scale)) >= textContrast && contrast(fg, fill(shareSurface*scale)) >= textContrast &&
			contrast(fg, fill(shareSelection*scale)) >= textContrast {
			break
		}
	}
	panel, surface, selection := fill(sharePanel*scale), fill(shareSurface*scale), fill(shareSelection*scale)
	if panel == bg || surface == panel || selection == surface {
		return Palette{}, false
	}
	// The dimmed text moves towards the text until it reads; at the text itself it always does.
	var dim rgb
	for step := int(shareTextDim * 100); step <= 100; step++ {
		dim = fill(float64(step) / 100)
		if contrast(dim, bg) >= dimContrast && contrast(dim, panel) >= dimContrast {
			break
		}
	}
	slot := func(i int) Color {
		if ansi == nil {
			return Color(strconv.Itoa(i))
		}
		return ansi[i].hex()
	}
	reads := func(v rgb) bool { return contrast(v, bg) >= textContrast && contrast(v, panel) >= textContrast }
	// A signal colour of the scheme that does not read moves to black or white, which keeps its hue.
	signal := func(i int) Color {
		if ansi == nil {
			return slot(i)
		}
		return nearestReading(ansi[i], poleOf(fg, bg), false, reads).hex()
	}
	p := Palette{
		Base: bg.hex(), Surface: surface.hex(), Panel: panel.hex(),
		Border: fill(shareBorder).hex(), BorderFocus: signal(slotAccent),
		TextDim: dim.hex(),
		Accent:  signal(slotAccent), OK: signal(slotOK), Fail: signal(slotFail), Warn: signal(slotWarn),
		Selection: selection.hex(),
		Info:      signal(slotAccent),
	}
	p.SyntaxComment = dim.hex()
	green := fg
	if ansi != nil {
		p.Text = fg.hex()
		green = ansi[slotOK]
		// A syntax colour that does not read moves towards the text, which always does.
		readable := func(i int) Color { return nearestReading(ansi[i], fg, false, reads).hex() }
		p.SyntaxKey, p.SyntaxString = readable(slotAccent), readable(slotSyntaxString)
		p.SyntaxNumber, p.SyntaxKeyword = readable(slotSyntaxNumber), readable(slotSyntaxKeyword)
		p.SyntaxType, p.SyntaxFunction = readable(slotKnownType), readable(slotSyntaxFunction)
	} else {
		p.SyntaxKey, p.SyntaxString = slot(slotAccent), slot(slotSyntaxString)
		p.SyntaxNumber, p.SyntaxKeyword = slot(slotSyntaxNumber), slot(slotSyntaxKeyword)
		p.SyntaxType, p.SyntaxFunction = slot(slotSyntaxType), slot(slotSyntaxFunction)
	}
	p.Heat[0] = fill(shareHeat[0]).hex()
	for i := 1; i < len(p.Heat); i++ {
		p.Heat[i] = mix(bg, green, shareHeat[i]).hex()
	}
	for i, s := range brandSlots {
		p.Brand[i] = slot(s)
	}
	return p.withElementsFrom([elementCount]Color{
		ElementYellow: slot(slotWarn), ElementGreen: slot(slotOK), ElementRed: slot(slotFail),
	}), true
}

// plainPalette is the palette where colours are unknown or cannot be mixed: no ground and no fills, panels
// stand by their frames, and the selection is reverse video. The marks keep telling focus and selection
// apart, as they do without colour.
func plainPalette() Palette {
	slot := func(i int) Color { return Color(strconv.Itoa(i)) }
	p := Palette{
		Border: slot(slotDim), BorderFocus: slot(slotAccent), TextDim: slot(slotDim),
		Accent: slot(slotAccent), OK: slot(slotOK), Fail: slot(slotFail), Warn: slot(slotWarn), Info: slot(slotAccent),
		SyntaxKey: slot(slotAccent), SyntaxString: slot(slotSyntaxString), SyntaxNumber: slot(slotSyntaxNumber),
		SyntaxComment: slot(slotDim), SyntaxKeyword: slot(slotSyntaxKeyword),
		SyntaxType: slot(slotSyntaxType), SyntaxFunction: slot(slotSyntaxFunction),
	}
	for i, s := range brandSlots {
		p.Brand[i] = slot(s)
	}
	return p.withElements()
}

// steppedTo256 names every hex role of p, a palette of foreground fg on background bg, by its nearest index,
// since a generic step-down may give a grey a coloured neighbour. It reports false where the steps lose
// their contrast, on the fills and on bg itself, or can no longer be told apart.
func steppedTo256(p Palette, fg, bg rgb) (Palette, bool) {
	var elements [elementCount]Color
	for i, e := range p.Elements {
		elements[i] = e.Full
	}
	p.Elements = ElementColors{}
	for _, r := range p.roles() {
		if v, ok := rgbOfColor(*r.color); ok && r.color.isHex() {
			*r.color = Color(strconv.Itoa(nearest256(v)))
		}
	}
	// A signal colour that loses its contrast in the steps takes the closest index that keeps it.
	if base, ok := rgbOfColor(p.Base); ok {
		for _, c := range []*Color{&p.Accent, &p.BorderFocus, &p.OK, &p.Warn, &p.Fail, &p.Info} {
			v, known := rgbOfColor(*c)
			if i, ok := nearest256Where(v, func(v rgb) bool { return contrast(v, base) >= textContrast }); known && ok {
				*c = Color(strconv.Itoa(i))
			}
		}
	}
	// A syntax role that loses its contrast in the steps takes the text colour.
	for _, r := range p.syntaxRoles() {
		c, okC := rgbOfColor(*r.color)
		base, okBase := rgbOfColor(p.Base)
		panel, okPanel := rgbOfColor(p.Panel)
		if okC && p.Text != "" && ((okBase && contrast(c, base) < r.least) || (okPanel && contrast(c, panel) < r.least)) {
			*r.color = p.Text
		}
	}
	check := p
	if check.Text == "" {
		// The text is the terminal's own foreground, which the terminal draws unchanged.
		check.Text = fg.hex()
	}
	text, _ := rgbOfColor(check.Text)
	dim, _ := rgbOfColor(check.TextDim)
	if contrastError(check) != nil || contrast(text, bg) < textContrast || contrast(dim, bg) < dimContrast ||
		p.Panel == p.Base || p.Surface == p.Panel || p.Selection == p.Surface {
		return Palette{}, false
	}
	return p.withElementsFrom(elements), true
}

// DarkTheme is the vivid dark theme of this package, with a palette for true colour, 256 and 16 colours, under
// the name the application gives it.
func DarkTheme(name string) Theme {
	return Theme{Name: name, Profiles: map[ColorProfile]Palette{
		ProfileTrueColor: {
			Base: "#11151b", Surface: "#272c32", Panel: "#1b1f26",
			Border: "#4a4f56", BorderFocus: "#25c5dc",
			Text: "#dde5ee", TextDim: "#989ea6",
			Accent: "#25c5dc", OK: "#3fd584", Fail: "#ff626d", Warn: "#ffc742", Info: "#549fff",
			Selection: "#3c4147",
			SyntaxKey: "#549fff", SyntaxString: "#3fd584", SyntaxNumber: "#ff9548", SyntaxComment: "#989ea6", SyntaxKeyword: "#ab84ff",
			SyntaxType: "#25c5dc", SyntaxFunction: "#ffc742",
			Heat:  [5]Color{"#2c3036", "#215840", "#2a7f55", "#35ab6d", "#3fd584"},
			Brand: [8]Color{"#ff9548", "#549fff", "#ffc742", "#25c5dc", "#ab84ff", "#3fd584", "#ff74c0", "#ff626d"},
		},
		ProfileANSI256: {
			Base: "233", Surface: "236", Panel: "234",
			Border: "240", BorderFocus: "44",
			Text: "254", TextDim: "247",
			Accent: "44", OK: "78", Fail: "203", Warn: "221", Info: "75",
			Selection: "238",
			SyntaxKey: "75", SyntaxString: "78", SyntaxNumber: "208", SyntaxComment: "247", SyntaxKeyword: "141",
			SyntaxType: "44", SyntaxFunction: "221",
			Heat:  [5]Color{"236", "22", "29", "35", "78"},
			Brand: [8]Color{"208", "75", "221", "44", "141", "78", "212", "203"},
		},
		ProfileANSI16: darkANSI16(),
	}, Terminal: &TerminalColors{Foreground: "#dde5ee", Background: "#11151b", ANSI: [16]Color{
		"#272c32", "#ff626d", "#3fd584", "#ffc742",
		"#549fff", "#ff74c0", "#25c5dc", "#bbc2ca",
		"#989ea6", "#f7838d", "#67d99f", "#f7cf6d",
		"#76b1fb", "#f790cc", "#53cde1", "#dde5ee",
	}}}
}

// PastelTheme is the soft dark theme of this package, with a palette for true colour, 256 and 16 colours, under
// the name the application gives it.
func PastelTheme(name string) Theme {
	return Theme{Name: name, Profiles: map[ColorProfile]Palette{
		ProfileTrueColor: {
			Base: "#1b1e29", Surface: "#30333e", Panel: "#252833",
			Border: "#515460", BorderFocus: "#8fd6d9",
			Text: "#dce0ec", TextDim: "#9a9eaa",
			Accent: "#8fd6d9", OK: "#abdba6", Fail: "#f1a5ad", Warn: "#ecdaa2", Info: "#a6c5f4",
			Selection: "#444752",
			SyntaxKey: "#a6c5f4", SyntaxString: "#abdba6", SyntaxNumber: "#f2bf99", SyntaxComment: "#9a9eaa", SyntaxKeyword: "#c7b4f2",
			SyntaxType: "#8fd6d9", SyntaxFunction: "#ecdaa2",
			Heat:  [5]Color{"#343742", "#4d6055", "#6a866e", "#8bb18a", "#abdba6"},
			Brand: [8]Color{"#f2bf99", "#a6c5f4", "#ecdaa2", "#8fd6d9", "#c7b4f2", "#abdba6", "#efb8d8", "#f1a5ad"},
		},
		ProfileANSI256: {
			Base: "234", Surface: "237", Panel: "235",
			Border: "241", BorderFocus: "116",
			Text: "254", TextDim: "247",
			Accent: "116", OK: "151", Fail: "217", Warn: "222", Info: "111",
			Selection: "239",
			SyntaxKey: "111", SyntaxString: "151", SyntaxNumber: "216", SyntaxComment: "247", SyntaxKeyword: "183",
			SyntaxType: "116", SyntaxFunction: "222",
			Heat:  [5]Color{"237", "59", "65", "108", "151"},
			Brand: [8]Color{"216", "111", "222", "116", "183", "151", "218", "217"},
		},
		ProfileANSI16: darkANSI16(),
	}, Terminal: &TerminalColors{Foreground: "#dce0ec", Background: "#1b1e29", ANSI: [16]Color{
		"#30333e", "#f1a5ad", "#abdba6", "#ecdaa2",
		"#a6c5f4", "#efb8d8", "#8fd6d9", "#bbbfcb",
		"#9a9eaa", "#ecb4bd", "#b7dcb8", "#e8dcb5",
		"#b4ccf2", "#eac2dd", "#a2d9de", "#dce0ec",
	}}}
}

// darkANSI16 is the 16-colour palette of the dark themes; the terminal defines how vivid its slots are. The surfaces
// stay black, since a dim grey slot would fall into the text colours, and the selection is reverse video, since no
// slot keeps every colour readable on it.
func darkANSI16() Palette {
	return Palette{
		Base: "0", Surface: "0", Panel: "0",
		Border: "8", BorderFocus: "14",
		Text: "15", TextDim: "7",
		Accent: "14", OK: "10", Fail: "9", Warn: "11", Info: "12",
		SyntaxKey: "12", SyntaxString: "10", SyntaxNumber: "3", SyntaxComment: "7", SyntaxKeyword: "13",
		SyntaxType: "14", SyntaxFunction: "11",
		Heat:  [5]Color{"8", "2", "2", "10", "10"},
		Brand: [8]Color{"3", "12", "11", "14", "5", "10", "13", "9"},
	}
}

// LightTheme is the hand-picked light theme of this package, with a palette for true colour, 256 and 16
// colours, under the name the application gives it.
func LightTheme(name string) Theme {
	return Theme{Name: name, Profiles: map[ColorProfile]Palette{
		ProfileTrueColor: {
			Base: "#f6f8fb", Surface: "#e0e7ef", Panel: "#edf1f6",
			Border: "#b8c4d2", BorderFocus: "#1d5fd6",
			Text: "#14202e", TextDim: "#566778",
			Accent: "#1d5fd6", OK: "#1a7f43", Fail: "#c62828", Warn: "#9a6700", Info: "#1d5fd6",
			Selection: "#cfe0fb",
			SyntaxKey: "#1d5fd6", SyntaxString: "#17703b", SyntaxNumber: "#8a4b00", SyntaxComment: "#566778", SyntaxKeyword: "#7b3fc4",
			SyntaxType: "#0b6b70", SyntaxFunction: "#6f5a00",
			Heat:  [5]Color{"#e1e8ef", "#b7e1c4", "#7cc794", "#3fa365", "#1b7a44"},
			Brand: [8]Color{"#c2570c", "#1d5fd6", "#9a6700", "#0f7f79", "#7b3fc4", "#1a7f43", "#b8346f", "#c62828"},
		},
		ProfileANSI256: {
			Base: "255", Surface: "253", Panel: "254",
			Border: "250", BorderFocus: "26",
			Text: "234", TextDim: "241",
			Accent: "26", OK: "22", Fail: "160", Warn: "94", Info: "26",
			Selection: "153",
			SyntaxKey: "25", SyntaxString: "22", SyntaxNumber: "94", SyntaxComment: "241", SyntaxKeyword: "90",
			SyntaxType: "23", SyntaxFunction: "58",
			Heat:  [5]Color{"254", "151", "114", "71", "28"},
			Brand: [8]Color{"166", "26", "130", "30", "91", "28", "125", "160"},
		},
		ProfileANSI16: {
			Base: "15", Surface: "15", Panel: "15",
			Border: "8", BorderFocus: "4",
			Text: "0", TextDim: "8",
			Accent: "4", OK: "2", Fail: "1", Warn: "3", Info: "4",
			Selection: "7",
			SyntaxKey: "4", SyntaxString: "2", SyntaxNumber: "6", SyntaxComment: "8", SyntaxKeyword: "5",
			SyntaxType: "6", SyntaxFunction: "3",
			Heat:  [5]Color{"7", "2", "2", "10", "10"},
			Brand: [8]Color{"3", "4", "3", "6", "5", "2", "5", "1"},
			// The bright magenta fades on a white ground.
			Elements: ElementColors{ElementPink: {Full: "5"}},
		},
	}, Terminal: &TerminalColors{Foreground: "#14202e", Background: "#f6f8fb", ANSI: [16]Color{
		"#e0e7ef", "#c62828", "#1a7f43", "#9a6700",
		"#1d5fd6", "#b8346f", "#0f7f79", "#354453",
		"#566778", "#9a262a", "#19673e", "#79550c",
		"#1b4fac", "#8f2f5f", "#106766", "#14202e",
	}}}
}
