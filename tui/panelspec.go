package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// PanelSpec describes a Panel with a key mark and a colour. The zero Key and Color give the Panel look.
type PanelSpec struct {
	Title, Note string
	// Key is the short text of the key that focuses the panel, as the application's key table spells it. It
	// stands as "[key]" before the title: bold in the accent colour, bold without colour. It is escaped.
	Key string
	// Color is the colour of the panel, such as Styles.CategoryColor or a role of the palette. It stands on the
	// key mark and the title only, the frame stays in Border. Empty, and without colour at all, the panel has none.
	Color         Color
	Lines         []string
	Width, Height int
	// Focused draws the focus: the frame in BorderFocus and, without colour, the double frame.
	Focused bool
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
	frame, title, mark := s.panelStyles(p)
	h, v, c := s.frameChars(p.Focused)
	note := Escape(p.Note)
	head := ""
	if key := Escape(p.Key); key != "" {
		head = "[" + key + "] "
	}
	label := ""
	if t := Escape(p.Title); t != "" || head != "" {
		label = s.Truncate(" "+head+t+" ", inner+1)
	}
	tail := ""
	if note != "" {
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
		text = keepOpen(Pad(Clip(text, inner), inner), opening)
		out = append(out, frame.Render(v)+body.Render(" "+text+" ")+frame.Render(v))
	}
	return append(out, frame.Render(c[2]+strings.Repeat(h, inner+2)+c[3]))
}

// panelStyles are the styles of the frame, the title and the key mark of a panel.
func (s Styles) panelStyles(p PanelSpec) (frame, title, mark lipgloss.Style) {
	frame, title, mark = s.Style(StyleBorder), s.Style(StyleTitle), s.Style(StyleActive)
	if p.Focused {
		frame = s.Style(StyleBorderFocus)
	}
	if p.Color == "" || s.profile.Colorless() {
		return
	}
	fg := lipgloss.Color(string(p.Color))
	return frame, title.Foreground(fg), mark.Foreground(fg)
}
