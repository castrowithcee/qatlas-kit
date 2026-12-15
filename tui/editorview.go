package tui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// editorCursor is the style of the cursor: reverse, underlined too where the selection is reverse as well.
const editorCursor = StyleBusy + 1

// editorMoreButtons is the Item of the sign for the buttons that do not fit.
const editorMoreButtons = "\x00m"

// editorPainter writes text in the styles of a drawing with their opening sequences made once, since a screen
// of code has many short sections.
type editorPainter struct {
	b    strings.Builder
	open [editorCursor + 1]string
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

// View draws the editor with styles in width by height cells: the rows of the text around the cursor and in
// the last row the buttons, the mark of a change and the position. It returns a target for the whole area, one
// for the text, which Mouse reads, and one per button, counted from the top left of the editor. Where not
// all buttons fit, a sign counts the others and a click on it shows the next ones.
func (e *Editor) View(styles Styles, width, height int) (string, []Target) {
	width, height = max(width, 0), max(height, 0)
	if width == 0 || height == 0 {
		return finishPage(nil, nil, width, height)
	}
	e.body = height
	if height >= 2 {
		e.body = height - 1
	}
	e.plain = styles.profile == ProfileNone || styles.profile > ProfileTrueColor
	e.num = 0
	if e.numbers {
		e.num = len(strconv.Itoa(e.m.text.lines())) + 1
	}
	if width-e.num < logMinText {
		e.num = 0
	}
	if room := width - e.num; room != e.room {
		e.room, e.goal = room, editorGoal{}
	}
	if e.follow {
		e.reveal()
	}
	rows := e.page()
	lines := make([]string, 0, height)
	p := newEditorPainter(styles)
	cursor := e.rowAt(e.m.sel.head)
	for _, r := range rows {
		lines = append(lines, e.drawRow(p, r, r.line == cursor.line, r == cursor, styles.Glyph(GlyphEllipsis)))
	}
	targets := []Target{{Rect: Rect{Width: width, Height: height}, Zone: ZoneRows},
		{Rect: Rect{Width: width, Height: e.body}, Zone: ZoneRows, editor: e}}
	if height >= 2 {
		for len(lines) < e.body {
			lines = append(lines, "")
		}
		status, st := e.status(styles, width)
		targets = append(targets, OffsetTargets(st, 0, e.body)...)
		lines = append(lines, status)
	}
	return finishPage(lines, targets, width, height)
}

// drawRow draws one row: the line number, the text in its colours with the selection and the cursor, and the
// marks where the line goes on at a side.
func (e *Editor) drawRow(p *editorPainter, r editorRow, current, hasCursor bool, more string) string {
	p.b.Reset()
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
	l := e.layout(r)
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
	from, to := e.m.sel.span()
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
		if !u.mark && u.off >= from && u.off < to {
			style = StyleActiveRow
		}
		if hasCursor && !e.blurred && !e.plain && u.off == e.m.sel.head {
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
	case hasCursor && !e.blurred && e.m.sel.head == end:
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
	add := func(id ActionID, rank int, kind ButtonKind, label TextID, state string) {
		key, _ := e.keys.barKey(id, e.Input())
		full := strings.TrimSpace(key + " " + e.text.Lookup(label))
		if state != "" {
			full += " " + state
			key += " " + state
		}
		btns = append(btns, logButton{action: id, rank: rank, kind: kind, full: full, short: strings.TrimSpace(key)})
	}
	toggle := func(id ActionID, rank int, label TextID, on bool) {
		if on {
			add(id, rank, ButtonPrimary, label, e.text.Lookup(TextLogOn))
		} else {
			add(id, rank, ButtonNormal, label, e.text.Lookup(TextLogOff))
		}
	}
	if k.Save != "" {
		add(k.Save, 0, ButtonNormal, TextKeySave, "")
	}
	if !e.readOnly {
		add(k.Undo, 1, ButtonNormal, TextEditorUndo, "")
		add(k.Redo, 4, ButtonNormal, TextEditorRedo, "")
	}
	if from, to := e.m.sel.span(); from != to {
		add(k.Copy, 2, ButtonNormal, TextKeyCopy, "")
		if !e.readOnly {
			add(k.Cut, 3, ButtonNormal, TextEditorCut, "")
		}
	}
	if !e.readOnly {
		add(k.Indent, 7, ButtonNormal, TextEditorIndent, "")
		add(k.Outdent, 8, ButtonNormal, TextEditorOutdent, "")
	}
	add(k.SelectAll, 9, ButtonNormal, TextEditorSelectAll, "")
	toggle(k.Wrap, 5, TextLogWrap, e.wrap)
	toggle(k.Numbers, 6, TextViewNumbers, e.numbers)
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
	btns := e.buttons()
	slices.SortStableFunc(btns, func(a, b logButton) int { return a.rank - b.rank })
	draw := func(b logButton) statusItem { return statusItem{styles.Button(b.kind, b.full, false), b.action} }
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
		return statusItem{styles.Button(ButtonNormal, fmt.Sprintf("+%d %s", hidden, styles.Glyph(GlyphPathSeparator)), false), ""}
	}
	for i, pos := range []string{long, short, "", short, ""} {
		if i == 3 {
			btns[e.firstButton].full = btns[e.firstButton].short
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
