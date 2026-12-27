package tui

import (
	"errors"
	"regexp"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

const (
	// editorSearchBytes is the most text searched at once while a key waits. More is left to the command of
	// Recolor.
	editorSearchBytes = 32 << 10
	// editorNearBytes is how far around the rows shown a long line is searched while that command runs.
	editorNearBytes = 4096
	// editorQueryBytes is the longest selection the search takes as its text when it opens.
	editorQueryBytes = 1024
	// editorMinField is the narrowest field beside the count of the matches.
	editorMinField = 10
)

// The Items of the fields of the search.
const (
	editorFindItem    = "\x00f"
	editorReplaceItem = "\x00r"
)

// editorField is the part of an editor that has the focus.
type editorField uint8

const (
	editorInText editorField = iota
	editorInFind
	editorInReplace
)

// editorSearch is the search of an editor. A match lies within one line, so an edit changes the matches of the
// lines it touches only.
type editorSearch struct {
	open          bool
	field         editorField
	find, replace textLine

	matchCase, isRegexp bool
	// inSelection limits the search to the bytes from scopeFrom to scopeTo, which move along with the text.
	inSelection        bool
	scopeFrom, scopeTo int

	pattern *editorPattern // nil without a search text and where it is no pattern
	problem error
	note    string // what the last action did, until the next one

	// hits are all matches but those of the lines from dirtyFrom to dirtyTo, and nil where they have to be found
	// anew.
	hits               *matchSet
	dirty              bool
	dirtyFrom, dirtyTo int
	// generation counts what was searched for, so a late result of another search is told apart.
	generation uint64
	running    bool
	// seek is a jump that waits for the matches.
	seek editorSeek

	near editorNear
}

// editorSeek is a jump to the first match from an offset on, or to the last one before it.
type editorSeek struct {
	set, back bool
	from      int
	// replaced says that the text from inserted to end was just put in; no match is looked for in it.
	replaced      bool
	inserted, end int
}

// editorNear are the matches around the rows shown of one line, for the drawing until hits are there.
type editorNear struct {
	line, from, to int
	spans          [][2]int
}

// editorFound is the result of a search in the whole text.
type editorFound struct {
	editor               *Editor
	revision, generation uint64
	hits                 *matchSet
}

// changed drops the matches, since what is looked for or where it is looked for is another.
func (s *editorSearch) changed() {
	s.generation++
	s.hits, s.dirty, s.seek, s.note = nil, false, editorSeek{}, ""
}

// in reports whether a match lies in the part of the text that is searched.
func (s *editorSearch) in(from, to int) bool {
	return !s.inSelection || from >= s.scopeFrom && to <= s.scopeTo
}

// swap moves the matches and the scope along before a text of size bytes takes a replacement.
func (s *editorSearch) swap(at, removed, inserted, size int) {
	end, shift := at+removed, inserted-removed
	if s.inSelection {
		switch {
		case end < s.scopeFrom || end == s.scopeFrom && removed > 0:
			s.scopeFrom += shift
			s.scopeTo += shift
		case at > s.scopeTo:
		default:
			if at < s.scopeFrom {
				s.scopeFrom = at + inserted
			}
			if end <= s.scopeTo {
				s.scopeTo += shift
			} else {
				s.scopeTo = max(at, s.scopeFrom)
			}
		}
	}
	if s.hits == nil {
		return
	}
	if s.dirty {
		s.dirtyFrom, s.dirtyTo = min(s.dirtyFrom, at), max(s.dirtyTo, end)+shift
	} else {
		s.dirty, s.dirtyFrom, s.dirtyTo = true, at, at+inserted
	}
	if s.dirtyTo-s.dirtyFrom > editorSearchBytes {
		s.hits, s.dirty = nil, false
		return
	}
	s.hits.swap(at, removed, inserted, size+shift)
}

// findIn adds the matches of the lines of text, which starts at base, to hits.
func (s *editorSearch) findIn(hits *matchSet, text string, base int) {
	eachLine(text, base, func(start int, line string) bool {
		if s.inSelection && (start > s.scopeTo || start+len(line) < s.scopeFrom) {
			return start <= s.scopeTo
		}
		return s.pattern.each(line, false, func(m []int) bool {
			if from, to := start+m[0], start+m[1]; s.in(from, to) {
				hits.add(from, to)
			}
			return true
		})
	})
}

// eachLine calls f with every line of text, which starts at base, until it returns false.
func eachLine(text string, base int, f func(start int, line string) bool) {
	for {
		line, rest, more := strings.Cut(text, "\n")
		next := base + len(line) + 1
		if more {
			line = strings.TrimSuffix(line, "\r")
		}
		if !f(base, line) || !more {
			return
		}
		text, base = rest, next
	}
}

// matches are the matches of the whole text, or nil while only the command of Recolor can find them.
func (e *Editor) matches() *matchSet {
	s, t := &e.search, e.m.text
	if !s.open || s.pattern == nil {
		return nil
	}
	if s.hits != nil && s.dirty {
		s.dirty = false
		from := t.lineStart(t.lineAt(s.dirtyFrom))
		to := t.lineEnd(t.lineAt(min(s.dirtyTo, t.size)))
		if to-from > editorSearchBytes {
			s.hits = nil
		} else {
			s.hits.clear(from, to)
			s.findIn(s.hits, t.slice(from, to), from)
		}
	}
	if s.hits == nil && t.size <= editorSearchBytes {
		s.hits = newMatchSet(t.size)
		s.findIn(s.hits, t.String(), 0)
	}
	return s.hits
}

// searchAll returns the command that searches a large text.
func (e *Editor) searchAll() tea.Cmd {
	if s := &e.search; !s.open || s.pattern == nil || s.running || e.matches() != nil {
		return nil
	}
	e.search.running = true
	text, s, revision := e.m.text.frozen(), e.search, e.m.revision()
	return func() tea.Msg {
		hits := newMatchSet(text.size)
		s.findIn(hits, text.String(), 0)
		return editorFound{e, revision, s.generation, hits}
	}
}

func (e *Editor) found(m editorFound) {
	s := &e.search
	s.running = false
	if !s.open || m.revision != e.m.revision() || m.generation != s.generation {
		return
	}
	s.hits, s.dirty = m.hits, false
	if s.seek.set {
		e.seek(s.seek)
	}
}

// field is the part that has the focus. A read-only editor has no field for the replacement.
func (e *Editor) field() editorField {
	switch {
	case !e.search.open:
		return editorInText
	case e.readOnly && e.search.field == editorInReplace:
		return editorInFind
	}
	return e.search.field
}

func (e *Editor) fieldLine() *textLine {
	switch e.field() {
	case editorInFind:
		return &e.search.find
	case editorInReplace:
		return &e.search.replace
	}
	return nil
}

func (e *Editor) otherField() {
	if e.field() == editorInFind {
		e.search.field = editorInReplace
	} else {
		e.search.field = editorInFind
	}
}

func (e *Editor) showsCursor() bool { return !e.blurred && e.field() == editorInText }

// fieldChanged reads the fields again after one was edited.
func (e *Editor) fieldChanged() {
	if e.field() == editorInFind {
		e.compile()
	}
	e.search.note = ""
}

// compile makes the pattern of the search text.
func (e *Editor) compile() {
	s := &e.search
	s.changed()
	s.pattern, s.problem = nil, nil
	if text := s.find.String(); text != "" {
		s.pattern, s.problem = newEditorPattern(text, s.isRegexp, s.matchCase)
	}
}

// fieldKey handles a key in a field of the search: enter jumps on, and with shift back, or replaces, up and
// down change the field, and the page keys scroll the text.
func (e *Editor) fieldKey(msg tea.KeyPressMsg) (EditorResult, bool) {
	k, line := e.spec.Keys, e.fieldLine()
	key, fixed := editorKeyOf(msg)
	switch {
	case key.newLine && msg.Mod&tea.ModShift != 0:
		return e.searchAct(k.PrevMatch)
	case key.newLine && e.field() == editorInReplace:
		return e.searchAct(k.Replace)
	case key.newLine:
		return e.searchAct(k.NextMatch)
	case key.move == moveUp && !key.extend:
		e.search.field = editorInFind
		return EditorResult{}, true
	case key.move == moveDown && !key.extend:
		e.search.field = editorInReplace
		return EditorResult{}, true
	case key.move == movePageUp:
		e.scroll(-max(e.body-1, 1))
		e.follow = false
		return EditorResult{}, true
	case key.move == movePageDown:
		e.scroll(max(e.body-1, 1))
		e.follow = false
		return EditorResult{}, true
	}
	handled, changed := line.edit(msg, false, e.keys)
	if changed {
		e.fieldChanged()
	}
	name := KeyName(msg)
	if handled && (name == copyKey || name == cutKey) {
		if text, ok := e.keys.TakeCopy(); ok {
			return EditorResult{Copy: true, Text: text}, true
		}
	}
	// Never the text's while a field has the focus, also with nothing to do in the field.
	handled = handled || name == selectAllKey || name == cutKey || name == undoKey || name == redoKey
	return EditorResult{}, handled || fixed
}

// searchAct runs an action of the search.
func (e *Editor) searchAct(id ActionID) (EditorResult, bool) {
	k, s := e.spec.Keys, &e.search
	if k.Find == "" || id == "" || !s.open && id != k.Find && id != k.NextMatch && id != k.PrevMatch ||
		e.readOnly && (id == k.Replace || id == k.ReplaceAll) {
		return EditorResult{}, false
	}
	s.note = ""
	switch id {
	case k.Find:
		e.openSearch()
	case k.Back:
		*s = editorSearch{find: s.find, replace: s.replace, matchCase: s.matchCase, isRegexp: s.isRegexp,
			generation: s.generation, running: s.running}
	case k.NextMatch, k.PrevMatch:
		if !s.open {
			s.open = true
			e.compile()
		}
		if s.pattern == nil {
			s.field = editorInFind
			break
		}
		from, to := e.m.sel.span()
		seek := editorSeek{set: true, back: id == k.PrevMatch, from: from}
		// Behind the current match, and where the matches are not known yet, behind a selection of one.
		if _, current := e.current(); !seek.back && (current || s.hits == nil && from != to) {
			seek.from++
		}
		e.seek(seek)
	case k.MatchCase:
		s.matchCase = !s.matchCase
		e.compile()
	case k.Regexp:
		s.isRegexp = !s.isRegexp
		e.compile()
	case k.InSelection:
		from, to := e.m.sel.span()
		switch {
		case s.inSelection:
			s.inSelection = false
			s.changed()
		case from == to:
			s.note = e.text.Lookup(TextEditorNothingSelected)
		default:
			s.inSelection, s.scopeFrom, s.scopeTo = true, from, to
			s.changed()
		}
	case k.Replace:
		return e.replaceCurrent()
	case k.ReplaceAll:
		return e.replaceMatches()
	default:
		return EditorResult{}, false
	}
	return EditorResult{}, true
}

// openSearch opens the search, or returns to its field. A selection within one line becomes the search text,
// unless it is the current match already or holds what a field cannot.
func (e *Editor) openSearch() {
	s := &e.search
	_, current := e.current()
	inText := e.field() == editorInText
	if from, to := e.m.sel.span(); inText && !current && to-from > 0 && to-from <= editorQueryBytes {
		selected := e.m.text.slice(from, to)
		var line textLine
		if line.insert(selected); line.String() == selected {
			if s.isRegexp {
				selected = regexp.QuoteMeta(selected)
			}
			s.find.clear()
			s.find = newTextLine(selected)
			s.open = false // the matches of the old text are gone in any case
		}
	}
	s.field = editorInFind
	if !s.open {
		s.open = true
		e.compile()
	}
}

// current is the number of the match that is selected, counted from 1. An empty match is the one at the cursor.
func (e *Editor) current() (int, bool) {
	hits := e.matches()
	if hits == nil {
		return 0, false
	}
	from, to := e.m.sel.span()
	if at, end, ok := hits.next(from); !ok || at != from || end != to {
		return 0, false
	}
	return hits.before(from) + 1, true
}

// seek jumps to a match, past the ends of the text to the other one, or waits until the matches are found.
func (e *Editor) seek(to editorSeek) {
	hits := e.matches()
	if hits == nil {
		e.search.seek = to
		return
	}
	e.search.seek = editorSeek{}
	var from, end int
	var ok bool
	if to.back {
		if from, end, ok = hits.prev(to.from); !ok {
			from, end, ok = hits.prev(e.m.text.size + 1)
		}
	} else {
		from, end, ok = hits.next(to.from)
		if ok && to.replaced && from == end && from == to.end {
			from, end, ok = hits.next(from + 1) // an empty match right behind a match is none
		}
		if !ok {
			if from, end, ok = hits.next(0); to.replaced && from >= to.inserted {
				return
			}
		}
	}
	if ok {
		e.goal, e.follow = editorGoal{}, true
		e.m.choose(from, end)
	}
}

// replaceCurrent replaces the match that is selected and jumps to the next one, or without one jumps only.
func (e *Editor) replaceCurrent() (EditorResult, bool) {
	k, s := e.spec.Keys, &e.search
	if _, ok := e.current(); !ok {
		return e.searchAct(k.NextMatch)
	}
	template, ok := e.template()
	if !ok {
		return EditorResult{}, true
	}
	from, to := e.m.sel.span()
	t := e.m.text
	line := t.lineAt(from)
	start := t.lineStart(line)
	s0 := t.slice(start, t.lineEnd(line))
	text := template.expand(s0, s.pattern.groupsAt(s0, from-start))
	result, handled := e.edit(func() error {
		return e.m.replaceAll(slices.Values([]editorReplacement{{from, to, text}}))
	})
	if result.Err != nil {
		return result, handled
	}
	end := from + len(text)
	e.m.choose(end, end)
	seek := editorSeek{set: true, from: end, replaced: true, inserted: from, end: end}
	if from == to {
		seek.from++ // the character behind an empty match is looked at once only
	}
	e.seek(seek)
	return result, handled
}

// replaceMatches replaces every match as one step. The matches are those of the text before it.
func (e *Editor) replaceMatches() (EditorResult, bool) {
	s := &e.search
	if s.pattern == nil {
		return EditorResult{}, true
	}
	template, ok := e.template()
	if !ok {
		return EditorResult{}, true
	}
	count := 0
	groups := slices.ContainsFunc(template, func(part editorTemplatePart) bool { return part.group >= 0 })
	result, handled := e.edit(func() error {
		return e.m.replaceAll(func(yield func(editorReplacement) bool) {
			eachLine(e.m.text.String(), 0, func(start int, line string) bool {
				return s.pattern.each(line, groups, func(m []int) bool {
					from, to := start+m[0], start+m[1]
					if !s.in(from, to) {
						return !s.inSelection || from <= s.scopeTo
					}
					count++
					return yield(editorReplacement{from, to, template.expand(line, m)})
				})
			})
		})
	})
	if result.Err == nil {
		s.note = e.text.Lookup(TextEditorReplaced, count)
	}
	return result, handled
}

// template reads the replacement text; a group the pattern does not have is reported in the bar.
func (e *Editor) template() (editorTemplate, bool) {
	template, unknown := e.search.pattern.newTemplate(e.search.replace.String())
	if unknown != "" {
		e.search.note = e.text.Lookup(TextEditorUnknownGroup, unknown)
	}
	return template, unknown == ""
}

// matchesIn calls f with the matches that touch the bytes from from to to of row r. They are right even while
// the rest of the text is still searched, but for a line of more than editorNearBytes: there they are those of
// the part around the rows shown.
func (e *Editor) matchesIn(r editorRow, from, to int, f func(from, to int)) {
	s := &e.search
	if !s.open || s.pattern == nil {
		return
	}
	if hits := e.matches(); hits != nil {
		if a, b, ok := hits.prev(from); ok && b > from {
			f(a, b)
		}
		for a, b, ok := hits.next(from); ok && a <= to; a, b, ok = hits.next(a + 1) {
			f(a, b)
		}
		return
	}
	n := &s.near
	if n.spans == nil || n.line != r.line || from < n.from || to > n.to {
		t := e.m.text
		*n = editorNear{line: r.line, from: r.lineStart, to: r.lineEnd, spans: [][2]int{}}
		if r.lineEnd-r.lineStart > editorNearBytes {
			_, n.from = t.cluster(max(from-editorNearBytes, r.lineStart))
			_, n.to = t.cluster(min(to+4*editorNearBytes, r.lineEnd))
		}
		s.pattern.each(t.slice(n.from, n.to), false, func(m []int) bool {
			a, b := n.from+m[0], n.from+m[1]
			cut := a == n.from && a > r.lineStart || b == n.to && b < r.lineEnd
			if !cut && s.in(a, b) {
				n.spans = append(n.spans, [2]int{a, b})
			}
			return true
		})
	}
	for _, m := range n.spans {
		if m[0] <= to && (m[1] > from || m[0] == from) {
			f(m[0], m[1])
		}
	}
}

// searchInfo is what stands beside the search text: the problem of the pattern, what the last action did or the
// count of the matches. bad says that it is a problem.
func (e *Editor) searchInfo(styles Styles) (info string, bad bool) {
	s := &e.search
	if s.problem != nil {
		var p *editorPatternError
		if !errors.As(s.problem, &p) {
			return e.text.Lookup(TextEditorPatternInvalid), true
		}
		if p.part == "" {
			return e.text.Lookup(p.id), true
		}
		return e.text.Lookup(p.id, p.part), true
	}
	if s.note != "" {
		return s.note, false
	}
	if s.pattern == nil {
		return "", false
	}
	hits := e.matches()
	if hits == nil {
		return styles.Glyph(GlyphEllipsis), false
	}
	count := hits.count()
	if i, ok := e.current(); ok {
		return e.text.Lookup(TextLogMatch, i, count), false
	}
	switch count {
	case 0:
		return e.text.Lookup(TextLogNoMatches), false
	case 1:
		return e.text.Lookup(TextLogOneMatch), false
	}
	return e.text.Lookup(TextLogMatches, count), false
}

// searchRows draws the fields of the search in at most most rows, the one with the focus first of all. Flat, it
// draws the line below each field as well where spare, the rows left beside the fields, holds them all.
func (e *Editor) searchRows(styles Styles, width, most, spare int) (lines []string, targets []Target) {
	fields := min(most, 2)
	if e.readOnly {
		fields = 1
	}
	flat := e.keys.lookOf(e.spec.FieldLook) == FieldsFlat
	under := flat && spare >= fields
	find, replace := e.text.Lookup(TextKeySearch), e.text.Lookup(TextEditorReplace)
	label := max(lipgloss.Width(Escape(find)), lipgloss.Width(Escape(replace)))
	drawn, barW := 0, width
	row := func(name string, line *textLine, field editorField, item, info string, bad bool) {
		drawn++
		style := StyleHint
		if e.field() == field && !e.blurred {
			style = StyleActive
		}
		// Framed, the label stands at the left of its field; flat, the hint of the bar names the field.
		room := width - label - 1
		if flat {
			room = width
		}
		if info != "" {
			if bad {
				info = styles.Glyph(GlyphWarning) + " " + info
			}
			info = styles.Truncate(Escape(info), max(room-editorMinField-1, 0))
		}
		if info != "" {
			room -= lipgloss.Width(info) + 1
		}
		var text string
		var rule []string
		var at Target
		if flat {
			// The replace field is as wide as the search bar above it and starts its text in the same column.
			var bar []string
			if field == editorInFind {
				barW = max(room, 0)
				bar = styles.searchBar(e.text, line, barW, style == StyleActive)
			} else {
				_, col := styles.searchLead(barW)
				bar = styles.searchLine(line, barW, style == StyleActive, strings.Repeat(" ", col-1), e.text.Lookup(TextEditorReplaceBar))
			}
			text, rule = bar[0], bar[1:1+b2i(under)]
			at = styles.searchTarget(line, 0, len(lines), barW)
		} else {
			head := styles.Render(style, Pad(Escape(name), label)) + " "
			text = head + styles.Field(line.view(max(room, 1), styles, style == StyleActive, ""))
			at = lineTarget(line, label+1, len(lines), max(room, 1))
		}
		switch {
		case info == "":
		case bad:
			text += " " + styles.Render(StyleWarn, info)
		default:
			text += " " + styles.Render(StyleHint, info)
		}
		targets = append(targets, Target{Rect: Rect{Y: len(lines), Width: width, Height: 1 + len(rule)}, Zone: ZoneRows, Item: item}, at)
		lines = append(append(lines, text), rule...)
	}
	if most >= 2 || e.field() != editorInReplace {
		info, bad := e.searchInfo(styles)
		row(find, &e.search.find, editorInFind, editorFindItem, info, bad)
	}
	if !e.readOnly && drawn < most {
		row(replace, &e.search.replace, editorInReplace, editorReplaceItem, "", false)
	}
	return lines, targets
}

// searchHints are the keys of the search for a key line.
func (e *Editor) searchHints() []Hint {
	k := e.spec.Keys
	if k.Find == "" {
		return nil
	}
	if !e.search.open {
		return []Hint{{Action: k.Find, Label: TextKeySearch, Priority: 1}}
	}
	hints := []Hint{{Action: k.NextMatch, Label: TextLogNextMatch}, {Action: k.PrevMatch, Label: TextLogPrevMatch, Priority: 1}}
	if !e.readOnly {
		hints = append(hints, Hint{Action: k.Replace, Label: TextEditorReplace, Priority: 1}, Hint{Action: k.ReplaceAll, Label: TextEditorReplaceAll, Priority: 1})
	}
	if e.field() == editorInText {
		hints = append(hints, Hint{Action: k.Find, Label: TextKeySearch, Priority: 2})
	} else if !e.readOnly {
		hints = append(hints, Hint{Action: k.Indent, Label: TextKeyNext, Kind: HintNavigation})
	}
	return append(hints, Hint{Action: k.MatchCase, Label: TextEditorMatchCase, Priority: 3}, Hint{Action: k.Regexp, Label: TextEditorRegexp, Priority: 3},
		Hint{Action: k.InSelection, Label: TextEditorInSelection, Priority: 3}, Hint{Action: k.Back, Label: TextKeyBack, Kind: HintAlways})
}
