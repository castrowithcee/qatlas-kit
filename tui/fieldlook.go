package tui

import "strings"

// fieldRows is the number of screen rows a field of one line takes: its surface and the line below it.
const fieldRows = 2

// flatInput draws a one-line input in width cells: text, already fitted to width-2, on the surface and, where under
// is set, the line below it. A part without room for both leaves the line out, never the input.
func (s Styles) flatInput(text string, width int, focused, under bool) []string {
	rows := []string{s.fieldSurface(" "+text, width)}
	if under {
		rows = append(rows, s.fieldRule(width, focused))
	}
	return rows
}

// fieldSurface draws row, cut and padded to width cells, on the faint surface of a field.
func (s Styles) fieldSurface(row string, width int) string {
	surface := fieldStyle(s, false)
	return surface.Render(keepOpen(Pad(Clip(row, width), width), openingOf(surface)))
}

// fieldRule is the line below a field. The focused one differs in its character too, so the focus shows
// without colour.
func (s Styles) fieldRule(width int, focused bool) string {
	line, style := s.Glyph(GlyphRule), StyleBorder
	if focused {
		line, style = "━", StyleActive
		if s.charset != CharsetUnicode {
			line = "="
		}
	}
	return s.Render(style, strings.Repeat(line, max(width, 0)))
}
