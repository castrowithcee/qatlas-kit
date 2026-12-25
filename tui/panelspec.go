package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// PanelLook is how a PanelSpec with a Color shows its colour and its focus. Both looks stay selectable.
type PanelLook uint8

const (
	// PanelQuiet keeps the frame calm: Border, and BorderFocus with the focus. The panel colour stands only
	// on the key mark and the title. This is the zero value.
	PanelQuiet PanelLook = iota
	// PanelTinted draws the frame in the panel colour, dampened without the focus and in full with it, and
	// leads the bold title of the focused panel with "> ".
	PanelTinted
)

// tintShare is the share of the panel colour that remains in the frame of a PanelTinted panel without the
// focus, mixed into the panel fill. Colours that cannot be mixed (indexes, the 16 terminal colours) are
// dimmed with the faint attribute instead.
const tintShare = 0.45

// PanelSpec describes a Panel with a key mark and a colour. The zero Key and Color give the Panel look.
type PanelSpec struct {
	Title, Note string
	// Key is the short text of the key that focuses the panel, as the application's key table spells it. It
	// stands as "[key]" before the title: bold in the accent colour, bold without colour. It is escaped.
	Key string
	// Color is the colour of the panel, such as Styles.CategoryColor or a role of the palette. Empty, and
	// without colour at all, the panel has none and Look has no effect.
	Color         Color
	Look          PanelLook
	Lines         []string
	Width, Height int
	// Focused draws the focus: the frame as Look says and, without colour, the double frame.
	Focused bool
	// flush gives Lines the cell of padding at the right too, for a scroll bar.
	flush bool
	// closeSign ends the head in the sign that closes a window, in place of Note.
	closeSign bool
}

// PanelWith is Panel with a key mark and a colour. Size, clipping and the panel fill are those of Panel.
func (s Styles) PanelWith(p PanelSpec) []string {
	width, height := max(p.Width, 0), max(p.Height, 0)
	if width < 4 || height < 2 {
		out := make([]string, height)
		for i := range out {
			if i < len(p.Lines) {
				out[i] = Pad(Clip(p.Lines[i], width), width)
			} else {
				out[i] = strings.Repeat(" ", width)
			}
		}
		return out
	}
	inner, rows := width-4, height-2
	frame, title, mark, lead := s.panelStyles(p)
	h, v, c := s.frameChars(p.Focused)
	note := Escape(p.Note)
	head := ""
	if key := Escape(p.Key); key != "" {
		head = "[" + key + "] "
	}
	head = lead + head
	label := ""
	if t := Escape(p.Title); t != "" || head != "" {
		room := inner + 1
		if p.closeSign {
			room -= closeSignWidth + 1 // at least one cell of rule stands before the tail
		}
		label = s.Truncate(" "+head+t+" ", room)
	}
	tail := ""
	if p.closeSign {
		tail = " " + s.Glyph(GlyphClose) + " "
	} else if note != "" {
		if t := " " + note + " "; lipgloss.Width(t) <= inner+1-lipgloss.Width(label)-2 {
			tail = t
		}
	}
	rule := inner + 1 - lipgloss.Width(label) - lipgloss.Width(tail)
	styled := title.Render(label)
	if head != "" {
		n := 1 + lipgloss.Width(head)
		styled = mark.Render(ansi.Truncate(label, n, "")) + title.Render(ansi.TruncateLeft(label, n, ""))
	}
	top := frame.Render(c[0]+h) + styled
	if tail != "" {
		top += frame.Render(strings.Repeat(h, rule-1)) + s.Render(StyleHint, tail) + frame.Render(h+c[1])
	} else {
		top += frame.Render(strings.Repeat(h, rule) + c[1])
	}
	out := []string{top}
	body, opening := lipgloss.NewStyle(), ""
	if bg := s.palette.Panel; bg != "" && !s.profile.Colorless() {
		body = body.Background(lipgloss.Color(string(bg)))
		opening = openingOf(body)
	}
	for i := 0; i < rows; i++ {
		text := ""
		if i < len(p.Lines) {
			text = p.Lines[i]
		}
		if !p.flush {
			text = Clip(text, inner)
		}
		text = keepOpen(Pad(Clip(text, inner+1), inner+1), opening)
		out = append(out, frame.Render(v)+body.Render(" "+text)+frame.Render(v))
	}
	return append(out, frame.Render(c[2]+strings.Repeat(h, inner+2)+c[3]))
}

// panelStyles are the styles of the frame, the title and the key mark of a panel, and the focus lead that
// stands before the key mark.
func (s Styles) panelStyles(p PanelSpec) (frame, title, mark lipgloss.Style, lead string) {
	frame, title, mark = s.Style(StyleBorder), s.Style(StyleTitle), s.Style(StyleActive)
	if p.Focused {
		frame = s.Style(StyleBorderFocus)
	}
	if p.Color == "" || s.profile.Colorless() {
		return
	}
	fg := lipgloss.Color(string(p.Color))
	title, mark = title.Foreground(fg), mark.Foreground(fg)
	if p.Look != PanelTinted {
		return
	}
	if p.Focused {
		return lipgloss.NewStyle().Foreground(fg), title, mark, "> "
	}
	return s.dimmed(p.Color), title, mark, ""
}

// dimmed is the foreground c at a lower strength: mixed into the panel fill where both are hex colours, else
// faint.
func (s Styles) dimmed(c Color) lipgloss.Style {
	st := lipgloss.NewStyle().Foreground(lipgloss.Color(string(c)))
	back := s.palette.Panel
	if back == "" {
		back = s.palette.Base
	}
	if fg, ok := rgbOfColor(c); ok && c.isHex() && back.isHex() {
		bg, _ := rgbOfColor(back)
		return st.Foreground(lipgloss.Color(string(mix(bg, fg, tintShare).hex())))
	}
	return st.Faint(true)
}
