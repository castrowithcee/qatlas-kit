package tui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
)

// editorCursor is the style of the cursor: reverse, underlined too where the selection is reverse as well.
const editorCursor = StyleInfo + 1

// editorMatch is the style of a match of the search: the accent, underlined.
const editorMatch = editorCursor + 1

// editorMoreButtons is the Item of the sign for the buttons that do not fit.
const editorMoreButtons = "\x00m"

// editorPainter writes text in the styles of a drawing with their opening sequences made once, since a screen
// of code has many short sections.
type editorPainter struct {
	b    strings.Builder
	open [editorMatch + 1]string
}

func newEditorPainter(styles Styles) *editorPainter {
	p := &editorPainter{}
	for t := range editorCursor {
		p.open[t] = openingOf(styles.Style(t))
	}
	switch {
	case styles.profile == ProfileNone || styles.profile > ProfileTrueColor:
	case styles.profile == ProfileMono || styles.palette.Selection == "":
		p.open[editorCursor] = "\x1b[4;7m"
	default:
		p.open[editorCursor] = openingOf(styles.Style(StyleText).Reverse(true))
	}
	if styles.profile != ProfileNone && styles.profile <= ProfileTrueColor {
		p.open[editorMatch] = openingOf(styles.Style(StyleActive).Underline(true))
	}
	return p
}

func (p *editorPainter) write(t TextStyle, text string) {
	if open := p.open[t]; open != "" {
		p.b.WriteString(open)
		p.b.WriteString(text)
		p.b.WriteString("\x1b[m")
		return
	}
	p.b.WriteString(text)
}

// View draws the editor with styles in width by height cells: the rows of the text around the cursor, with the last
// column for the scroll bar of a text that does not fit, and in the last row the buttons, the mark of a change and the
// position, with the fields of an open search above it. It returns a target for the whole area, one for the text, which
// Mouse reads, one for the scroll bar and one per field and button, counted from the top left of the editor. Where not
// all buttons fit, a sign counts the others and a click on it shows the next ones.
func (e *Editor) View(styles Styles, width, height int) (string, []Target) {
	width, height = max(width, 0), max(height, 0)
	if width == 0 || height == 0 {
		return finishPage(nil, nil, width, height)
	}
	// The text keeps a row, then come the field with the focus, the status row and the other field.
	e.body = height
	status := height >= 2
	var bar []string
	var barTargets []Target
	if e.search.open && height >= 2 {
		status = height >= 3
		most := max(min(height-2, 2), 1)
		bar, barTargets = e.searchRows(styles, width, height, most, height-1-boolInt(status)-most)
	}
	if e.body -= len(bar); status {
		e.body--
	}
	e.plain = styles.profile == ProfileNone || styles.profile > ProfileTrueColor
	e.num, e.mark, e.search.near = 0, 0, editorNear{}
	if e.search.open {
		e.mark = logGutter
	}
	if e.numbers {
		e.num = len(strconv.Itoa(e.m.text.lines())) + 1
	}
	text := max(width-1, 1)
	if text-e.mark-e.num < logMinText {
		e.num = 0
	}
	if text-e.mark < logMinText/2 {
		e.mark = 0
	}
	if room := text - e.mark - e.num; room != e.room {
		e.room, e.goal = room, editorGoal{}
	}
	e.setForm(markdownFormOf(styles, e.room))
	e.reshape(-1)
	if e.follow {
		e.reveal()
	}
	rows := e.page()
	lines := make([]string, 0, height)
	p, mp := newEditorPainter(styles), newMarkdownPainter(styles)
	cursor := e.rowAt(e.m.sel.head)
	for _, r := range rows {
		if r.drawn {
			lines = append(lines, e.drawBlockRow(p, mp, r))
			continue
		}
		lines = append(lines, e.drawRow(styles, p, r, r.line == cursor.line, r == cursor))
	}
	targets := []Target{{Rect: Rect{Width: width, Height: height}, Zone: ZoneRows},
		{Rect: Rect{Width: width, Height: e.body}, Zone: ZoneRows, editor: e}}
	lines = padLines(lines, e.body)
	lines, targets = styles.scrollBar(lines, targets, e.scrollbar(rows), width-1, 0, e.body, ZoneRows)
	if e.format.cells > markdownKeptCells {
		e.format.forget()
	}
	targets = append(targets, OffsetTargets(barTargets, 0, len(lines))...)
	lines = append(lines, bar...)
	if status {
		line, st := e.status(styles, width)
		targets = append(targets, OffsetTargets(st, 0, len(lines))...)
		lines = append(lines, line)
	}
	return finishPage(lines, targets, width, height)
}

// drawRow draws one row: the mark of a match, which reads without colour, the line number, the text in its
// colours with the matches, the selection and the cursor, and the marks where the line goes on at a side.
func (e *Editor) drawRow(styles Styles, p *editorPainter, r editorRow, current, hasCursor bool) string {
	p.b.Reset()
	more := styles.Glyph(GlyphEllipsis)
	l := e.layout(r)
	from, to := e.m.sel.span()
	var found [][2]int
	if e.search.open {
		first, last := r.end, r.end
		if len(l.units) > 0 {
			first = l.units[0].off
			if l.right || !r.last() {
				last = l.units[len(l.units)-1].off
			}
		}
		selected := false
		e.matchesIn(r, first, last, func(a, b int) {
			found = append(found, [2]int{a, b})
			selected = selected || a == from && b == to
		})
		switch {
		case e.mark == 0:
		case selected:
			p.write(StyleSelectionMark, styles.SelectionMark())
			p.b.WriteByte(' ')
		case len(found) > 0:
			p.write(StyleActive, styles.Glyph(GlyphStatus))
			p.b.WriteByte(' ')
		default:
			p.b.WriteString("  ")
		}
	}
	if e.num > 0 {
		number := strings.Repeat(" ", e.num)
		if r.start == r.lineStart {
			number = fmt.Sprintf("%*d ", e.num-1, r.line+1)
		}
		style := StyleHint
		if current {
			style = StyleActive
		}
		p.write(style, number)
	}
	if l.left {
		p.write(StyleHint, more)
	}
	var runs []textRun
	if r.line < len(e.colors.lines) {
		runs = e.colors.lines[r.line]
	}
	if len(l.units) > 0 {
		at := l.units[0].off - r.lineStart
		i, _ := slices.BinarySearchFunc(runs, at+1, func(run textRun, n int) int { return run.end - n })
		runs = runs[i:]
	}
	var part strings.Builder
	was, used := StyleText, 0
	flush := func(next TextStyle) {
		if next != was && part.Len() > 0 {
			p.write(was, part.String())
			part.Reset()
		}
		was = next
	}
	for _, u := range l.units {
		used += u.cells
		for len(runs) > 0 && runs[0].end <= u.off-r.lineStart {
			runs = runs[1:]
		}
		style := StyleText
		if len(runs) > 0 {
			style = syntaxStyle(runs[0].role)
		}
		for len(found) > 0 && found[0][1] <= u.off {
			found = found[1:]
		}
		switch {
		case u.mark:
		case u.off >= from && u.off < to:
			style = StyleActiveRow
		case len(found) > 0 && found[0][0] <= u.off:
			style = editorMatch
		}
		if hasCursor && e.showsCursor() && !e.plain && u.off == e.m.sel.head {
			flush(editorCursor)
			// A tab is wide, so the cursor takes its first cell only.
			n := len(u.text)
			if u.text == e.tab {
				n = 1
			}
			part.WriteString(u.text[:n])
			flush(style)
			part.WriteString(u.text[n:])
			continue
		}
		flush(style)
		part.WriteString(u.text)
	}
	switch end := r.lineEnd; {
	case l.right:
		flush(StyleHint)
		part.WriteString(more)
	case !r.last() || used >= e.room || e.plain:
	case hasCursor && e.showsCursor() && e.m.sel.head == end:
		flush(editorCursor)
		part.WriteByte(' ')
	case end >= from && end < to:
		flush(StyleActiveRow) // the line break is selected
		part.WriteByte(' ')
	}
	if part.Len() > 0 {
		p.write(was, part.String())
	}
	return p.b.String()
}

// buttons are the buttons of the status row, in the order they stand.
func (e *Editor) buttons() []logButton {
	k := e.spec.Keys
	var btns []logButton
	add := func(id ActionID, rank int, label TextID, state string) {
		full := e.text.Lookup(label)
		if state != "" {
			full += " " + state
		}
		btns = append(btns, logButton{action: id, rank: rank, full: full})
	}
	toggle := func(id ActionID, rank int, label TextID, on bool) {
		if on {
			add(id, rank, label, e.text.Lookup(TextLogOn))
		} else {
			add(id, rank, label, e.text.Lookup(TextLogOff))
		}
	}
	inText := e.field() == editorInText
	if e.search.open {
		add(k.NextMatch, -9, TextLogNextMatch, "")
		add(k.PrevMatch, -8, TextLogPrevMatch, "")
		if !e.readOnly {
			add(k.Replace, -7, TextEditorReplace, "")
			add(k.ReplaceAll, -6, TextEditorReplaceAll, "")
		}
		toggle(k.MatchCase, -5, TextEditorMatchCase, e.search.matchCase)
		toggle(k.Regexp, -4, TextEditorRegexp, e.search.isRegexp)
		toggle(k.InSelection, -3, TextEditorInSelection, e.search.inSelection)
		add(k.Back, -2, TextKeyBack, "")
	} else if k.Find != "" {
		add(k.Find, 2, TextKeySearch, "")
	}
	if k.Save != "" {
		add(k.Save, 0, TextKeySave, "")
	}
	if !e.readOnly {
		add(k.Undo, 1, TextEditorUndo, "")
		add(k.Redo, 5, TextEditorRedo, "")
	}
	if from, to := e.m.sel.span(); from != to {
		add(k.Copy, 3, TextKeyCopy, "")
		if !e.readOnly {
			add(k.Cut, 4, TextEditorCut, "")
		}
	}
	if !e.readOnly && inText {
		add(k.Indent, 8, TextEditorIndent, "")
		add(k.Outdent, 9, TextEditorOutdent, "")
	}
	add(k.SelectAll, 10, TextEditorSelectAll, "")
	if k.Formatted != "" {
		toggle(k.Formatted, 6, TextEditorFormatted, e.format.on)
	}
	toggle(k.Wrap, 6, TextLogWrap, e.wrap)
	toggle(k.Numbers, 7, TextViewNumbers, e.numbers)
	return btns
}

// status is the last row: the buttons from the left and at the right the states in words and the position.
func (e *Editor) status(styles Styles, width int) (string, []Target) {
	line, column := e.Position()
	long, short := e.text.Lookup(TextEditorPosition, line, column), e.text.Lookup(TextEditorPositionShort, line, column)
	if e.Modified() {
		glyph := styles.Glyph(GlyphStatus)
		long = glyph + " " + e.text.Lookup(TextEditorModified) + "  " + long
		short = glyph + " " + short
	}
	if e.readOnly {
		word := e.text.Lookup(TextEditorReadOnly)
		long, short = word+"  "+long, word+" "+short
	}
	switch {
	case !e.format.on:
	case !e.formats():
		long = e.text.Lookup(TextMarkdownLarge) + "  " + long
		short = e.text.Lookup(TextMarkdownLargeShort) + " " + short
	case !e.format.split && e.m.text.size > 0:
		long = e.text.Lookup(TextMarkdownBusy) + "  " + long
	}
	btns := e.buttons()
	slices.SortStableFunc(btns, func(a, b logButton) int { return a.rank - b.rank })
	draw := func(b logButton) statusItem {
		return statusItem{text: styles.Button(ButtonNormal, b.full, false), action: b.action}
	}
	var items []statusItem
	for _, b := range btns {
		items = append(items, draw(b))
	}
	if statusFits(items, long, width) {
		e.firstButton = 0
		return statusLine(styles, width, items, long)
	}
	if e.firstButton >= len(btns) {
		e.firstButton = 0
	}
	more := func(hidden int) statusItem {
		return statusItem{text: styles.Button(ButtonNormal, fmt.Sprintf("+%d %s", hidden, styles.Glyph(GlyphPathSeparator)), false)}
	}
	for i, pos := range []string{long, short, "", ""} {
		if i == 3 { // too long even alone: cut the label, so the sign still leads past this button
			room := width - lipgloss.Width(more(len(btns)).text) - len(buttonGap) - lipgloss.Width(styles.Button(ButtonNormal, "", false))
			btns[e.firstButton].full = styles.Truncate(btns[e.firstButton].full, max(room, 1))
		}
		items = nil
		for _, b := range btns[e.firstButton:] {
			if !statusFits(append(slices.Clone(items), draw(b), more(len(btns))), pos, width) {
				break
			}
			items = append(items, draw(b))
		}
		if n := len(items); n > 0 {
			e.nextButton = (e.firstButton + n) % len(btns)
			line, targets := statusLine(styles, width, append(items, more(len(btns)-n)), pos)
			targets[n].Item = editorMoreButtons
			return line, targets
		}
	}
	items, pos := fitButtons(styles, width, btns, long, short)
	return statusLine(styles, width, items, pos)
}
