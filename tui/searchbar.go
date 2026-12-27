package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
)

// searchIcon is the icon of the set that leads the search bar.
const searchIcon IconName = "search"

// The flat look draws every search with searchBar, so each shows the same line in the same width and state: the
// magnifier of the icon set, the typed text or one hint, and the line below. The icon goes without a gap where the
// styles show none or the width has no room for it.

// searchLead is what stands before the text of a search bar of width cells, and the column the text starts in.
func (s Styles) searchLead(width int) (lead string, col int) {
	if icon := s.Icon(searchIcon); icon != "" && width-2 > lipgloss.Width(icon)+1 {
		lead = icon + " "
	}
	return lead, 1 + lipgloss.Width(lead)
}

// searchBar is the search bar in width cells: its row and the line below it, which a part without room leaves out.
// Focused, it shows the cursor, also before the hint, so the focus shows without the line and without colour.
func (s Styles) searchBar(text Translator, query *textLine, width int, focused bool) []string {
	lead, _ := s.searchLead(width)
	return s.searchLine(query, width, focused, lead, text.Lookup(TextSearchBar))
}

// searchLine is searchBar with its own lead and hint, for the field that replaces what the bar finds.
func (s Styles) searchLine(query *textLine, width int, focused bool, lead, hint string) []string {
	room := max(width-2-lipgloss.Width(lead), 0)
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
	return s.flatInput(lead+Clip(body, room)+strings.Repeat(" ", max(room-lipgloss.Width(body), 0)), width, focused, true)
}

// searchTarget marks the text of a search bar of width cells whose row starts at column x of row y.
func (s Styles) searchTarget(query *textLine, x, y, width int) Target {
	_, col := s.searchLead(width)
	return lineTarget(query, x+col, y, max(width-col-1, 0))
}
