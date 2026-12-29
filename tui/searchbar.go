package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
)

// searchIcon is the icon of the set that leads the search bar.
const searchIcon IconName = "search"

// Every search is drawn with searchBar, so each shows the same field in the same width and state: the magnifier
// of the icon set and the typed text or one hint, in a frame with rounded corners. The icon goes without a gap
// where the styles show none or the width has no room for it.

// searchFrameFrom is the least height in rows of the view a search stands in at which it has its frame. It
// depends on that height alone, so typing, scrolling and the focus never move it.
const searchFrameFrom = 10

func searchFramed(height int) bool { return height >= searchFrameFrom }

// searchHeight is the rows of a search bar in a view of height rows: 3 with its frame, else 2 with the line
// below it where under leaves room for that, else 1.
func searchHeight(height int, under bool) int {
	switch {
	case searchFramed(height):
		return 3
	case under:
		return 2
	}
	return 1
}

// searchLead is what stands before the text of a search bar of width cells, and the column the text starts in
// without the frame.
func (s Styles) searchLead(width int) (lead string, col int) {
	if icon := s.Icon(searchIcon); icon != "" && width-2 > lipgloss.Width(icon)+1 {
		lead = icon + " "
	}
	return lead, 1 + lipgloss.Width(lead)
}

// searchSides is the cells the frame takes at each side of a search bar of rows rows in width cells.
func searchSides(width, rows int) int { return b2i(rows == 3 && width >= 4) }

// searchBar is the search bar in width cells and rows rows, as searchHeight tells them. Focused, it shows the
// cursor, also before the hint, so the focus shows without the lines and without colour.
func (s Styles) searchBar(text Translator, query *textLine, width int, focused bool, rows int) []string {
	lead, _ := s.searchLead(width - 2*searchSides(width, rows))
	return s.searchLine(query, width, focused, rows, lead, text.Lookup(TextSearchBar))
}

// searchLine is searchBar with its own lead and hint, for the field that replaces what the bar finds.
func (s Styles) searchLine(query *textLine, width int, focused bool, rows int, lead, hint string) []string {
	side := searchSides(width, rows)
	room := max(width-2-2*side-lipgloss.Width(lead), 0)
	var body string
	switch {
	case len(query.runes) > 0:
		body = query.view(room, s, focused, "")
	default:
		if focused {
			body = query.view(min(room, 1), s, true, "")
		}
		body += s.placeholder(s.Truncate(Escape(hint), max(room-lipgloss.Width(body), 0)))
	}
	body = lead + Clip(body, room) + strings.Repeat(" ", max(room-lipgloss.Width(body), 0))
	switch {
	case rows < 3:
		return s.flatInput(body, width, focused, rows == 2)
	case side == 0:
		blank := strings.Repeat(" ", max(width, 0))
		return []string{blank, s.fieldSurface(" "+body, width), blank}
	}
	return s.searchFrame(" "+body, width, focused)
}

// searchFrame draws row, the content of width-2 cells, in the frame of a search. The focused frame differs in
// its characters too, so the focus shows without colour.
func (s Styles) searchFrame(row string, width int, focused bool) []string {
	h, v, c := s.frameChars(false)
	style := StyleBorderFocus
	if focused {
		style, h, v = StyleActive, "━", "┃"
		if s.charset != CharsetUnicode {
			h, v = "=", "|"
		}
	}
	bar := strings.Repeat(h, width-2)
	side := s.Render(style, v)
	return []string{s.Render(style, c[0]+bar+c[1]), side + s.fieldSurface(row, width-2) + side,
		s.Render(style, c[2]+bar+c[3])}
}

// searchTarget marks the text of a search bar of width cells and rows rows whose first row starts at column x
// of row y.
func (s Styles) searchTarget(query *textLine, x, y, width, rows int) Target {
	side := searchSides(width, rows)
	_, col := s.searchLead(width - 2*side)
	return lineTarget(query, x+col+side, y+b2i(rows == 3), max(width-col-1-2*side, 0))
}
