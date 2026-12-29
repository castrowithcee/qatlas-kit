package tui

import (
	"regexp"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Styles are the resolved look of one theme under one terminal: its palette, colour profile and character
// set. Styles is a value; the zero value draws plain ASCII text without colour or attributes. Build one with
// ThemeSet.Resolve.
type Styles struct {
	palette Palette
	profile ColorProfile
	charset CharsetMode
	paints  bool
	icons   iconLook
	spinner Spinner
}

// Palette is the palette of the styles, the zero value without colour.
func (s Styles) Palette() Palette { return s.palette }

// Profile is the colour profile the styles draw for.
func (s Styles) Profile() ColorProfile { return s.profile }

// Charset is the character set the styles draw with.
func (s Styles) Charset() CharsetMode { return s.charset }

// Paints reports whether every cell of the screen carries the ground and text colour; see Paint.
func (s Styles) Paints() bool { return s.paints }

// TextStyle names a text style built from the palette roles. None of them carries meaning alone: focus has
// its mark and frame, a result its word, so a terminal without colour loses nothing.
type TextStyle uint8

const (
	// StyleText is content text: names, values, descriptions.
	StyleText TextStyle = iota
	// StyleTitle is a title: bold.
	StyleTitle
	// StyleActive is the active element: bold in the accent colour.
	StyleActive
	// StyleHint is secondary text: hints, side columns, the action of a key.
	StyleHint
	// StyleOK, StyleWarn and StyleFail are results and states: bold in their colour.
	StyleOK
	StyleWarn
	StyleFail
	// StyleKey is a key in a hint: bold.
	StyleKey
	// StyleFooterKey is a key in a key line: bold in the accent colour.
	StyleFooterKey
	// StyleActiveRow is the selected row across its full width: the selection fill, reverse without one.
	StyleActiveRow
	// StyleSelectionMark is the mark that leads the selected row.
	StyleSelectionMark
	// StyleBorder and StyleBorderFocus are the quiet frame and the frame of the zone with the focus.
	StyleBorder
	StyleBorderFocus
	// The syntax styles colour a section of a text view by its role. They add no attribute, so where there is
	// no colour they are plain text.
	StyleSyntaxKey
	StyleSyntaxString
	StyleSyntaxNumber
	StyleSyntaxComment
	StyleSyntaxKeyword
	StyleSyntaxType
	StyleSyntaxFunction
	// StyleBusy is work that runs: bold ground colour on the accent colour, bold reverse without that pair or
	// with attributes only. Without colour the glyph and the word carry the state.
	StyleBusy
	// StyleInfo is an information in the text, in the colour of an information; plain without colour.
	StyleInfo
)

// Style is the Lip Gloss style of t, for composing with styles of an application's own roles.
func (s Styles) Style(t TextStyle) lipgloss.Style {
	plain := lipgloss.NewStyle()
	if s.profile == ProfileNone || s.profile > ProfileTrueColor {
		return plain
	}
	bold := plain.Bold(true)
	if s.profile == ProfileMono {
		switch t {
		case StyleTitle, StyleActive, StyleOK, StyleWarn, StyleFail, StyleKey, StyleFooterKey:
			return bold
		case StyleHint, StyleBorder:
			return plain.Faint(true)
		case StyleActiveRow, StyleSelectionMark, StyleBusy:
			return bold.Reverse(true)
		}
		return plain
	}
	p := s.palette
	fg := func(st lipgloss.Style, c Color) lipgloss.Style {
		if c == "" {
			return st
		}
		return st.Foreground(lipgloss.Color(string(c)))
	}
	switch t {
	case StyleText:
		return fg(plain, p.Text)
	case StyleTitle, StyleKey:
		return fg(bold, p.Text)
	case StyleActive, StyleFooterKey:
		return fg(bold, p.Accent)
	case StyleHint:
		return fg(plain, p.TextDim)
	case StyleOK:
		return fg(bold, p.OK)
	case StyleWarn:
		return fg(bold, p.Warn)
	case StyleFail:
		return fg(bold, p.Fail)
	case StyleBorder:
		return fg(plain, p.Border)
	case StyleBorderFocus:
		return fg(plain, p.BorderFocus)
	case StyleSyntaxKey:
		return fg(plain, p.syntaxColor(p.SyntaxKey))
	case StyleSyntaxString:
		return fg(plain, p.syntaxColor(p.SyntaxString))
	case StyleSyntaxNumber:
		return fg(plain, p.syntaxColor(p.SyntaxNumber))
	case StyleSyntaxComment:
		return fg(plain, p.syntaxColor(p.SyntaxComment))
	case StyleSyntaxKeyword:
		return fg(plain, p.syntaxColor(p.SyntaxKeyword))
	case StyleSyntaxType:
		return fg(plain, p.syntaxColor(p.SyntaxType))
	case StyleSyntaxFunction:
		return fg(plain, p.syntaxColor(p.SyntaxFunction))
	case StyleInfo:
		if p.Info == "" {
			return fg(plain, p.Accent)
		}
		return fg(plain, p.Info)
	case StyleBusy:
		if p.Base == "" || p.Accent == "" {
			return bold.Reverse(true)
		}
		return fg(bold, p.Base).Background(lipgloss.Color(string(p.Accent)))
	case StyleActiveRow, StyleSelectionMark:
		if p.Selection == "" {
			return bold.Reverse(true)
		}
		c := p.Text
		if t == StyleSelectionMark {
			c = p.Accent
		}
		return fg(bold, c).Background(lipgloss.Color(string(p.Selection)))
	}
	return plain
}

// placeholder draws the text of an empty search field: italic in Mono, italic in the accent colour with
// colour, so it stands out and still differs from typed text; plain without colour and attributes.
func (s Styles) placeholder(text string) string {
	st := s.Style(StyleText)
	if s.profile == ProfileNone || s.profile > ProfileTrueColor {
		return st.Render(text)
	}
	st = st.Italic(true)
	if s.profile != ProfileMono && s.palette.Accent != "" {
		st = st.Foreground(lipgloss.Color(string(s.palette.Accent)))
	}
	return st.Render(text)
}

// Render draws text in the style t.
func (s Styles) Render(t TextStyle, text string) string { return s.Style(t).Render(text) }

// hyperlinks reports whether the terminal takes the escapes of a hyperlink.
func (s Styles) hyperlinks() bool { return s.profile != ProfileNone && s.profile <= ProfileTrueColor }

// Glyph names a character that carries meaning; each has a Unicode and an ASCII form.
type Glyph uint8

const (
	GlyphStatus        Glyph = iota // leads a status word
	GlyphOK                         // a result that succeeded
	GlyphFail                       // a result that failed
	GlyphWarning                    // a warning or question
	GlyphCollapsed                  // a closed group
	GlyphExpanded                   // an open group, and the end of a choice field
	GlyphCategory                   // a category mark
	GlyphEllipsis                   // the end of a shortened text
	GlyphKeySeparator               // between groups of key hints
	GlyphTabSeparator               // between groups of tabs
	GlyphInfo                       // more explanation on request
	GlyphMask                       // one typed character of a masked field
	GlyphCalendar                   // the symbol of a date field that opens its calendar
	GlyphPathSeparator              // between the sections of the path line
	GlyphRule                       // the horizontal line under column titles
	GlyphClose                      // closes a tab or a window
	GlyphSortUp                     // a column sorted in ascending order
	GlyphSortDown                   // a column sorted in descending order
	GlyphScrollTrack                // a row of a scroll bar
	GlyphScrollThumb                // a row of a scroll bar where the part in sight stands
	GlyphNotice                     // leads the title of an information
	GlyphBarSeparator               // between two buttons of the action bar
	GlyphSidebarClose               // collapses the sidebar
	GlyphSidebarOpen                // expands the sidebar
	glyphCount
)

// glyphs are the Unicode and ASCII forms of every glyph, in one place.
var glyphs = [glyphCount][2]string{
	GlyphStatus:        {"●", "*"},
	GlyphOK:            {"✓", "+"},
	GlyphFail:          {"✗", "x"},
	GlyphWarning:       {"⚠", "!"},
	GlyphCollapsed:     {"▸", ">"},
	GlyphExpanded:      {"▾", "v"},
	GlyphCategory:      {"■", "#"},
	GlyphEllipsis:      {"…", "~"},
	GlyphKeySeparator:  {" · ", " - "},
	GlyphTabSeparator:  {"|", "|"},
	GlyphInfo:          {" (i)", " (i)"},
	GlyphMask:          {"•", "*"},
	GlyphCalendar:      {"▦", "[#]"},
	GlyphPathSeparator: {"›", ">"},
	GlyphRule:          {"─", "-"},
	GlyphClose:         {"×", "x"},
	GlyphSortUp:        {"▲", "^"},
	GlyphSortDown:      {"▼", "v"},
	GlyphScrollTrack:   {"▕", "|"},
	GlyphScrollThumb:   {"▐", "#"},
	GlyphNotice:        {"ⓘ", "i"},
	GlyphBarSeparator:  {"•", "|"},
	GlyphSidebarClose:  {"«", "<<"},
	GlyphSidebarOpen:   {"»", ">>"},
}

// Glyph is the form of g in the character set of the styles.
func (s Styles) Glyph(g Glyph) string {
	if g >= glyphCount {
		return ""
	}
	if s.charset == CharsetUnicode {
		return glyphs[g][0]
	}
	return glyphs[g][1]
}

// Field draws text, already padded to the width of a text field, as a field: on a tinted fill where there
// is colour, underlined where there are attributes only, and as it is where there are neither. The fill
// stays behind styled text inside it.
func (s Styles) Field(text string) string {
	if s.profile == ProfileNone || s.profile > ProfileTrueColor {
		return text
	}
	bg := s.palette.Panel
	if bg == "" {
		bg = s.palette.Surface
	}
	if s.profile.Colorless() || bg == "" {
		// Written by hand: Lip Gloss underlines cell by cell and cuts into the sequences of styled text.
		const underline = "\x1b[4m"
		return underline + keepOpen(text, underline) + "\x1b[m"
	}
	fill := lipgloss.NewStyle().Foreground(lipgloss.Color(string(s.palette.Text))).Background(lipgloss.Color(string(bg)))
	return fill.Render(keepOpen(text, openingOf(fill)))
}

// SelectionMark leads the selected row: a narrow bar where colour shows it on a selection fill, and ">"
// where it does not, so the selection never depends on colour alone.
func (s Styles) SelectionMark() string {
	if s.charset != CharsetUnicode || s.profile.Colorless() || s.palette.Selection == "" {
		return ">"
	}
	return "▌"
}

// Paint gives every cell of a width by height screen the ground and text colour of a painting theme: the
// colours open each line and follow every reset inside it, lines are padded with spaces to width, and
// missing lines are added. Only escape sequences and spaces are added, so no cell moves. Styles that do not
// paint return view unchanged.
func (s Styles) Paint(view string, width, height int) string {
	prefix := s.canvasPrefix()
	if prefix == "" {
		return view
	}
	lines := strings.Split(view, "\n")
	for height > len(lines) {
		lines = append(lines, "")
	}
	for i, line := range lines {
		line = sgrSequence.ReplaceAllStringFunc(line, func(seq string) string {
			if resetsColor(seq) {
				return seq + prefix
			}
			return seq
		})
		if pad := width - ansi.StringWidth(line); pad > 0 {
			line += prefix + strings.Repeat(" ", pad)
		}
		lines[i] = prefix + line + "\x1b[0m"
	}
	return strings.Join(lines, "\n")
}

// canvasPrefix is the escape sequence that sets the ground and text colour; empty where the styles do not
// paint.
func (s Styles) canvasPrefix() string {
	if !s.paints || s.profile.Colorless() {
		return ""
	}
	return openingOf(lipgloss.NewStyle().Foreground(lipgloss.Color(string(s.palette.Text))).
		Background(lipgloss.Color(string(s.palette.Base))))
}

// openingOf is the escape sequence style opens its text with.
func openingOf(style lipgloss.Style) string {
	const probe = "x"
	prefix, _, _ := strings.Cut(style.Render(probe), probe)
	return prefix
}

var sgrSequence = regexp.MustCompile("\x1b\\[[0-9;]*m")

// resetsColor reports whether an SGR sequence drops the background or the foreground: a full reset (also
// the empty form), or the default-colour codes. The extended colour codes carry arguments that may be 0.
func resetsColor(seq string) bool {
	params := strings.Split(seq[2:len(seq)-1], ";")
	for i := 0; i < len(params); i++ {
		switch p := params[i]; {
		case slices.Contains([]string{"", "0", "39", "49"}, p):
			return true
		case p == "38" || p == "48":
			if i+1 < len(params) && params[i+1] == "5" {
				i += 2
			} else {
				i += 4
			}
		}
	}
	return false
}

// keepOpen makes a finished line keep the style opening open across the resets of its own styles, so a
// filled area stays filled behind styled text.
func keepOpen(text, opening string) string {
	if opening == "" || !strings.Contains(text, "\x1b[") {
		return text
	}
	return strings.NewReplacer("\x1b[0m", "\x1b[0m"+opening, "\x1b[m", "\x1b[m"+opening).Replace(text)
}
