package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"
)

// viewSearch is the search of a read-only view: the typed text and the places with a match, in ascending order.
type viewSearch struct {
	query     textLine
	needle    string // the query as the drawn text holds it, folded
	searching bool
	hits      []int
	cur       int
	hasCur    bool
}

func (s *viewSearch) focus() InputFocus {
	if s.searching {
		return InputText
	}
	return InputNavigation
}

// reset takes the typed text over and drops the matches of the one before.
func (s *viewSearch) reset() {
	s.needle = string(foldRunes(Escape(s.query.String())))
	s.hits, s.hasCur = s.hits[:0], false
}

// update gives a key to act, or to the field while a search is typed; changed finds the matches of a changed text.
func (s *viewSearch) update(msg tea.KeyPressMsg, keys *Keymap, ids []ActionID, act func(ActionID) bool, changed func()) (handled bool) {
	focus := s.focus()
	if focus == InputText && s.query.takesEnd(msg) {
		s.query.edit(msg, false, keys)
		return true
	}
	for _, id := range ids {
		if id != "" && keys.Is(msg, id, focus) {
			return act(id)
		}
	}
	if focus == InputText {
		handled, edited := s.query.edit(msg, false, keys)
		if edited {
			changed()
		}
		return handled
	}
	return false
}

func (s *viewSearch) paste(text string, changed func()) bool {
	if !s.searching || !s.query.insert(text) {
		return false
	}
	changed()
	return true
}

// open starts typing at the end of the search text.
func (s *viewSearch) open() {
	if !s.searching {
		s.query.move(len(s.query.runes))
	}
	s.searching = true
}

// drop cancels or clears the search and reports whether there was one.
func (s *viewSearch) drop(changed func()) bool {
	if !s.searching && s.needle == "" {
		return false
	}
	s.searching = false
	s.query.clear()
	changed()
	return true
}

// next is the next or previous place with a match, with wrap-around; from no current one it starts at top.
func (s *viewSearch) next(forward bool, top int) (place int, ok bool) {
	if len(s.hits) == 0 {
		return 0, false
	}
	at := top
	if s.hasCur {
		at = s.cur + b2i(forward)
	}
	i, _ := slices.BinarySearch(s.hits, at)
	if !forward {
		i--
	}
	return s.hits[(i%len(s.hits)+len(s.hits))%len(s.hits)], true
}

// info says how many places have a match, or which one is current.
func (s *viewSearch) info(text Translator) string {
	switch n := len(s.hits); {
	case n > 0 && s.hasCur:
		i, _ := slices.BinarySearch(s.hits, s.cur)
		return text.Lookup(TextLogMatch, i+1, n)
	case n == 1:
		return text.Lookup(TextLogOneMatch)
	case n > 0:
		return text.Lookup(TextLogMatches, n)
	}
	return text.Lookup(TextLogNoMatches)
}

// button is the button of the search, with its text and matches where there is one.
func (s *viewSearch) button(id ActionID, text Translator, info string, styles Styles) logButton {
	b := logButton{action: id, full: text.Lookup(TextKeySearch)}
	if s.needle != "" {
		b.verbatim = true
		b.full = logQueryTail(s.query.String(), styles.Glyph(GlyphEllipsis))
		if info != "" {
			b.full += " " + info
		}
	}
	return b
}

// room splits the height of a view: the rows of its text and those of the search field, while one of the text is left.
func (s *viewSearch) room(height int) (body, field int) {
	body, field = height, 1
	if height >= 2 {
		body--
	}
	if s.searching {
		field = searchHeight(height, height >= 3)
		body -= field - 1
	}
	return body, field
}

// matchLead is the mark column of a row: that of the current match or of another one.
func matchLead(styles Styles, current, hit bool) string {
	switch {
	case current:
		return styles.Render(StyleSelectionMark, styles.SelectionMark()) + " "
	case hit:
		return styles.Render(StyleActive, styles.Glyph(GlyphStatus)) + " "
	}
	return "  "
}
