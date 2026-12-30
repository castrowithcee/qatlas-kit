package tui

import (
	"math"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	// editorBlockBytes is how far the wrapping of a line depends on the text before it: a longer line wraps
	// anew after each block, so the rows around the cursor are found without the rest of the line.
	editorBlockBytes = 8192
	// editorWordBytes is how far before the end of a block a place between two words is looked for.
	editorWordBytes = 2048
	// editorShiftCells is how far the lines beside that of the cursor move along to the side.
	editorShiftCells = 1024
	// editorGoalBytes is how far into a line up and down count its cells; further in they keep to the byte.
	editorGoalBytes = 16384
	// editorRowBytes is how much of a line is read for one row without wrapping. Only characters of very many
	// bytes fill less than a row with it.
	editorRowBytes = 8192
	// editorDragRows is how many rows one motion outside of the text scrolls at most.
	editorDragRows = 3
)

// editorUnit is one grapheme cluster as it is drawn, in whole cells. A mark is a cell the drawing adds at off.
type editorUnit struct {
	off   int
	text  string
	cells int
	mark  bool
}

// unitRoom is the width left for characters between the marks of a row and beside the cursor. Without
// attributes the cursor and the end of the selection take cells of their own.
func (e *Editor) unitRoom() int {
	if e.plain {
		return max(e.room-4, 1)
	}
	return max(e.room-2, 1)
}

// unit is the first cluster of s: its length, what is drawn for it and the cells that takes. One wider than the
// view is cut to it as question marks.
func (e *Editor) unit(s string) (n int, text string, cells int) {
	n, text, cells = e.cluster(s)
	if most := e.unitRoom(); cells > most {
		return n, strings.Repeat("?", most), most
	}
	return n, text, cells
}

// cluster is unit in any width.
func (e *Editor) cluster(s string) (n int, text string, cells int) { return drawnCluster(s, e.tab) }

// drawnCluster is the first cluster of s: its length, what is drawn for it and the cells that takes. A tab is drawn
// as tab; what a terminal would not draw as a character of its own is an escape.
func drawnCluster(s, tab string) (n int, text string, cells int) {
	if c := s[0]; c >= ' ' && c < 0x7f && (len(s) == 1 || s[1] < utf8.RuneSelf) {
		return 1, s[:1], 1
	} else if c == '\t' {
		return 1, tab, len(tab)
	}
	first, size := utf8.DecodeRuneInString(s)
	if wideAlone(first) {
		if after, _ := utf8.DecodeRuneInString(s[size:]); size == len(s) || s[size] < utf8.RuneSelf || wideAlone(after) {
			return size, s[:size], 2
		}
	}
	n = clusterLen(s)
	cluster := s[:n]
	if first == utf8.RuneError && size == 1 {
		text = `\x` + strconv.FormatUint(uint64(cluster[0])|0x100, 16)[1:]
		return n, text, len(text)
	}
	text = cluster
	if strings.ContainsFunc(cluster, func(r rune) bool { return !unicode.IsPrint(r) }) {
		text = Escape(cluster)
	}
	cells = ansi.StringWidth(text)
	// It may be one that joins what is drawn before it, such as a combining mark behind a tab.
	if joined, _ := ansi.FirstGraphemeCluster("x"+text, ansi.GraphemeWidth); cells == 0 || len(joined) > 1 {
		text = strconv.QuoteToASCII(cluster)
		text = text[1 : len(text)-1]
		cells = len(text)
	}
	return n, text, cells
}

// wideAlone reports whether r is a letter of two cells that joins no other such letter: kana, the common
// ideographs and the syllables of Hangul. It spares long texts of them the segmentation.
func wideAlone(r rune) bool {
	return r >= 0x4e00 && r <= 0x9fff || r >= 0xac00 && r <= 0xd7a3 || r >= 0x3041 && r <= 0x3096 || r >= 0x30a1 && r <= 0x30fa
}

// editorRow is one row of the text: the bytes from start to end of line, which lies from lineStart to lineEnd.
// Without wrapping the row is the whole line. One that is drawn is the row at of the formatted block from lineStart to
// lineEnd, which starts in line; its piece counts from the first of the block.
type editorRow struct {
	line, lineStart, lineEnd int
	start, end               int
	drawn                    bool
	at                       markdownPlace
}

func (r editorRow) last() bool { return r.end == r.lineEnd }

// editorBlock is the rows of the wrapped block laid out last.
type editorBlock struct {
	revision       uint64
	room, unitRoom int
	start, end     int
	starts         []int
}

// wrapRoom is the width rows wrap at. The cell right of it is for the cursor at the end of a line or on a blank that is
// not drawn, and without attributes one more for the end of the selection.
func (e *Editor) wrapRoom() int {
	if e.plain {
		return max(e.room-2, 1)
	}
	return max(e.room-1, 1)
}

// blockStart is where block k of a line starts, at a word where one starts shortly before.
func (e *Editor) blockStart(lineStart, lineEnd, k int) int {
	if k == 0 {
		return lineStart
	}
	_, at := e.m.text.cluster(min(lineStart+k*editorBlockBytes, lineEnd))
	if at == lineEnd {
		return at
	}
	_, from := e.m.text.cluster(at - editorWordBytes)
	var last wrapClass
	e.units(from, e.m.text.next(at), func(u editorUnit) bool {
		class := wrapClassOf(u.text)
		if u.off > from && wrapsBetween(last, class) {
			at = u.off
		}
		last = class
		return true
	})
	return at
}

// rowIn is the row of a line that holds off.
func (e *Editor) rowIn(line, lineStart, lineEnd, off int) editorRow {
	if !e.wrap {
		return editorRow{line: line, lineStart: lineStart, lineEnd: lineEnd, start: lineStart, end: lineEnd}
	}
	b := &e.block
	if b.starts == nil || b.revision != e.m.revision() || b.room != e.wrapRoom() || b.unitRoom != e.unitRoom() ||
		b.start < lineStart || off < b.start || off >= b.end && (off > b.end || b.end != lineEnd) {
		e.layBlock(lineStart, lineEnd, off)
	}
	i := len(b.starts) - 1
	for i > 0 && b.starts[i] > off {
		i--
	}
	row := editorRow{line: line, lineStart: lineStart, lineEnd: lineEnd, start: b.starts[i], end: b.end}
	if i+1 < len(b.starts) {
		row.end = b.starts[i+1]
	}
	return row
}

// layBlock lays out the block of a line that holds off.
func (e *Editor) layBlock(lineStart, lineEnd, off int) {
	k := (off - lineStart) / editorBlockBytes
	start := e.blockStart(lineStart, lineEnd, k)
	for k > 0 && (start > off || start >= lineEnd) {
		k--
		start = e.blockStart(lineStart, lineEnd, k)
	}
	end := e.blockStart(lineStart, lineEnd, k+1)
	for end <= off && end < lineEnd {
		k++
		start, end = end, e.blockStart(lineStart, lineEnd, k+1)
	}
	b := &e.block
	b.revision, b.room, b.unitRoom = e.m.revision(), e.wrapRoom(), e.unitRoom()
	b.start, b.end = start, end
	b.starts = append(b.starts[:0], start)
	w := wordWrap{room: b.room, from: start, brk: start}
	next := func(at int) { b.starts = append(b.starts, at) }
	e.units(start, b.end, func(u editorUnit) bool {
		w.add(u.off, u.text, u.cells, next)
		return true
	})
}

func (e *Editor) rowOfLine(line int, first bool) editorRow {
	start, end := e.m.text.lineStart(line), e.m.text.lineEnd(line)
	if i := e.blockAt(start); i >= 0 {
		return e.blockRow(i, !first)
	}
	if first {
		return e.rowIn(line, start, end, start)
	}
	return e.rowIn(line, start, end, end)
}

func (e *Editor) rowAt(off int) editorRow {
	line := e.m.text.lineAt(off)
	start := e.m.text.lineStart(line)
	if i := e.blockAt(start); i >= 0 {
		return e.blockRowAt(i, off)
	}
	return e.rowIn(line, start, e.m.text.lineEnd(line), off)
}

// step is the row n rows below r, above it for a negative n, or the last row there is on the way.
func (e *Editor) step(r editorRow, n int) editorRow {
	for ; n > 0; n-- {
		switch {
		case r.drawn:
			next := e.stepDrawn(r, true)
			if next == r {
				return r
			}
			r = next
		case !r.last():
			r = e.rowIn(r.line, r.lineStart, r.lineEnd, r.end)
		case r.line+1 < e.m.text.lines():
			r = e.rowOfLine(r.line+1, true)
		default:
			return r
		}
	}
	for ; n < 0; n++ {
		switch {
		case r.drawn:
			next := e.stepDrawn(r, false)
			if next == r {
				return r
			}
			r = next
		case r.start > r.lineStart:
			r = e.rowIn(r.line, r.lineStart, r.lineEnd, r.start-1)
		case r.line > 0:
			r = e.rowOfLine(r.line-1, false)
		default:
			return r
		}
	}
	return r
}

func (e *Editor) topRow() editorRow {
	line := min(e.topLine, e.m.text.lines()-1)
	start, end := e.m.text.lineStart(line), e.m.text.lineEnd(line)
	i := e.blockAt(start)
	switch {
	case i < 0:
		return e.rowIn(line, start, end, min(start+e.topByte, end))
	case e.topByte > 0 || e.format.start(i) != start:
		return e.blockRowAt(i, min(start+e.topByte, end))
	}
	r := e.blockRow(i, false)
	r.at.piece = min(e.topAt.piece, e.format.blocks[i].n-1)
	r.at.row = min(e.topAt.row, len(e.pieceRows(i, r.at.piece))-1)
	return r
}

func (e *Editor) setTop(r editorRow) {
	e.topLine, e.topByte, e.topAt = r.line, r.start-r.lineStart, r.at
}

func (e *Editor) scroll(n int) { e.setTop(e.step(e.topRow(), n)) }

// Wheel scrolls by the notches of the wheel, WheelTextLines a notch. The cursor stays where it is.
func (e *Editor) Wheel(steps int) {
	e.scroll(steps * WheelTextLines)
	e.follow = false
}

// page are the rows of the view. Where the text ends above the last row of the view, the view moves up.
func (e *Editor) page() []editorRow {
	rows := make([]editorRow, 0, e.body)
	for top := e.topRow(); ; top = e.step(rows[len(rows)-1], 1-e.body) {
		rows = append(rows[:0], top)
		for len(rows) < e.body {
			r := rows[len(rows)-1]
			next := e.step(r, 1)
			if next == r {
				break
			}
			rows = append(rows, next)
		}
		if len(rows) == e.body || top.line == 0 && top.start == 0 && top.at == (markdownPlace{}) {
			e.setTop(top)
			return rows
		}
	}
}

// reveal scrolls as little as it takes to show the cursor.
func (e *Editor) reveal() {
	cur, top := e.rowAt(e.m.sel.head), e.topRow()
	switch {
	case cur.start <= top.start:
		e.setTop(cur)
	default:
		// Formatted, many lines may stand in one row.
		if !e.format.active && cur.line-top.line >= e.body || e.screenRow(cur) < 0 {
			e.setTop(e.step(cur, 1-e.body))
		}
	}
	if !e.wrap {
		e.revealColumn(cur)
	}
}

// revealColumn moves the line of the cursor to the side where the cursor would not show.
func (e *Editor) revealColumn(r editorRow) {
	head := e.m.sel.head
	from := e.skip(r, e.shift)
	if r.line == e.leftLine {
		_, from = e.m.text.cluster(min(r.lineStart+e.leftByte, r.lineEnd))
	}
	e.leftLine = r.line
	// The character at the cursor shows whole, between the marks of text that goes on at either side.
	width := 1
	e.units(head, r.lineEnd, func(u editorUnit) bool { width = u.cells; return false })
	room := e.unitRoom() - width
	if from > head || e.cellsUpTo(from, head, room) > room || from > r.lineStart && from == head {
		switch {
		case e.cellsUpTo(r.lineStart, head, room) <= room:
			from = r.lineStart
		case from >= head:
			from = e.back(r.lineStart, head, room/3)
		default:
			from = e.back(r.lineStart, head, room*2/3)
		}
	}
	e.leftByte = from - r.lineStart
	e.shift = min(e.cellsUpTo(r.lineStart, from, editorShiftCells), editorShiftCells)
}

// cellsUpTo is the cells between two boundaries, and where they are more than most, some number above it.
func (e *Editor) cellsUpTo(from, to, most int) int {
	used := 0
	e.units(from, to, func(u editorUnit) bool {
		used += u.cells
		return used <= most
	})
	return used
}

// units calls f for the clusters from from up to to until it returns false.
func (e *Editor) units(from, to int, f func(u editorUnit) bool) {
	for from < to {
		end := to
		if to-from > editorRowBytes {
			_, end = e.m.text.cluster(from + editorRowBytes)
		}
		s := e.m.text.slice(from, end)
		for i := 0; i < len(s); {
			n, text, cells := e.unit(s[i:])
			if !f(editorUnit{off: from + i, text: text, cells: cells}) {
				return
			}
			i += n
		}
		from = end
	}
}

// skip is the first boundary of a line at least cells from its start.
func (e *Editor) skip(r editorRow, cells int) int {
	if cells == 0 {
		return r.lineStart
	}
	at, used := r.lineEnd, 0
	e.units(r.lineStart, r.lineEnd, func(u editorUnit) bool {
		if used >= cells {
			at = u.off
			return false
		}
		used += u.cells
		return true
	})
	return at
}

// back is the boundary about cells before off, not before start.
func (e *Editor) back(start, off, cells int) int {
	_, from := e.m.text.cluster(max(off-editorRowBytes, start))
	var units []editorUnit
	e.units(min(from, off), off, func(u editorUnit) bool {
		units = append(units, u)
		return true
	})
	for i := len(units) - 1; i >= 0 && units[i].cells <= cells; i-- {
		cells -= units[i].cells
		off = units[i].off
	}
	return off
}

// rowLayout is what a row shows: its units, and whether text goes on left or right of them.
type rowLayout struct {
	units       []editorUnit
	left, right bool
}

// layout is what row r shows in the width of the last drawing.
func (e *Editor) layout(r editorRow) rowLayout {
	from := r.start
	if !e.wrap {
		if from = e.skip(r, e.shift); r.line == e.leftLine {
			_, from = e.m.text.cluster(min(r.lineStart+e.leftByte, r.lineEnd))
		}
	}
	l := rowLayout{left: from > r.start}
	used := 0
	if l.left {
		used = 1
	}
	// Without attributes marks stand in the text: "|" for the cursor, a bracket for an end of the selection.
	mark := func(off int, glyph string) {
		l.units = append(l.units, editorUnit{off, glyph, 1, true})
		used++
	}
	marks := func(off int) {
		if !e.plain {
			return
		}
		from, to := e.m.sel.span()
		switch {
		case off == e.m.sel.head && e.showsCursor():
			mark(off, "|")
		case from != to && off == from:
			mark(off, "[")
		case from != to && off == to:
			mark(off, "]")
		}
	}
	taken := 0 // the cells with those of the blanks not drawn
	e.units(from, r.end, func(u editorUnit) bool {
		marks(u.off)
		if taken += u.cells; e.wrap && taken > e.wrapRoom() && wrapClassOf(u.text) == wrapBlank {
			u.text, u.cells = "", 0
			if !e.plain && used < e.room && u.off == e.m.sel.head && e.showsCursor() {
				u.text, u.cells = " ", 1
			}
		}
		l.units = append(l.units, u)
		used += u.cells
		return used <= e.room
	})
	// The mark of text that goes on takes the last cell.
	for used > e.room && len(l.units) > 1 {
		l.right = true
		for len(l.units) > 1 && used > e.room-1 {
			used -= l.units[len(l.units)-1].cells
			l.units = l.units[:len(l.units)-1]
		}
	}
	if !l.right && r.last() {
		marks(r.lineEnd)
	}
	return l
}

// offsetAt is the place in the text of cell x of row r: the character there, right of a line its end, and
// beside a row that goes on the next character there.
func (e *Editor) offsetAt(r editorRow, x int) int {
	if r.drawn {
		return e.drawnOffset(r, x)
	}
	l := e.layout(r)
	if l.left {
		if x--; x < 0 && len(l.units) > 0 {
			return e.m.text.prev(l.units[0].off)
		}
	}
	end := r.lineEnd
	for _, u := range l.units {
		if x < u.cells {
			return u.off
		}
		x -= u.cells
		if end = r.lineEnd; !u.mark {
			end = u.off
		}
	}
	switch {
	case l.right:
		return e.m.text.next(end)
	case !r.last():
		return end
	}
	return r.lineEnd
}

// editorGoal is the column up and down keep to, in cells of the row or, far in a line without wrapping, in bytes.
type editorGoal struct {
	set, far bool
	at       int
}

// vertical moves the cursor by n rows and keeps its column where the row is long enough. Beyond the first and
// the last row it goes to the start and the end of the text. Into a formatted block one row leads as it does in the
// source, to its first or last line, and more rows to the character drawn there.
func (e *Editor) vertical(n int, extend bool) {
	e.reshape(-1)
	head := e.m.sel.head
	r := e.rowAt(head)
	if !e.goal.set {
		e.goal = editorGoal{set: true, at: head - r.start, far: head-r.start > editorGoalBytes}
		if !e.goal.far {
			e.goal.at = e.cellsUpTo(r.start, head, math.MaxInt)
		}
	}
	to := e.step(r, n)
	var off int
	y := -1
	if to.drawn {
		if y = e.screenRow(to); n == 1 || n == -1 {
			to = e.intoBlock(to, n > 0)
		}
	}
	switch {
	case to == r && n < 0:
		off = r.start
	case to == r:
		off = r.end
	case to.drawn:
		off = e.drawnOffset(to, e.goal.at)
	case e.goal.far:
		off = min(to.start+e.goal.at, to.end)
	default:
		off = e.atCells(to, e.goal.at)
	}
	goal := e.goal
	e.m.move(off, extend)
	e.goal = goal
	e.reshape(y)
}

// atCells is the character of r that covers the cell at cells from its start. The end of a row that goes on
// belongs to the next one.
func (e *Editor) atCells(r editorRow, cells int) int {
	at, last := r.end, r.start
	e.units(r.start, r.end, func(u editorUnit) bool {
		if cells < u.cells {
			at = u.off
			return false
		}
		cells -= u.cells
		last = u.off
		return true
	})
	if at == r.end && !r.last() {
		return last
	}
	return at
}

// Mouse reads a mouse event on the text with the map of the frame on screen: a press of the left button puts
// the cursor there, with shift it selects up to there, and motion with the button held selects and scrolls at
// the edges. On a check box of a formatted block the release ticks it instead. It reports whether the event was the
// editor's; the application then gives the editor the focus and does nothing else with it. A TextSelection never
// selects the text of an editor, and the two take the same events in either order.
func (e *Editor) Mouse(m *MouseMap, msg tea.MouseMsg) (handled bool) {
	event := msg.Mouse()
	switch msg.(type) {
	case tea.MouseClickMsg:
		e.dragging = false
		if !m.presses(event) {
			return false
		}
		t, ok := m.top(event.X, event.Y)
		if !ok || t.editor != e {
			return false
		}
		e.dragging, e.origin, e.search.field = true, t.Rect, editorInText
		// The first click of a double click put the source where the formatted text was, so the second one hits another
		// character.
		if e.format.clicked && m.clicks.follows(event.X, event.Y) {
			e.format.clicked, e.dragX, e.dragY = false, event.X, event.Y
			return true
		}
		if extend := event.Mod&tea.ModShift != 0; extend || !e.pressBox(event.X, event.Y) {
			e.point(event.X, event.Y, extend)
		}
		return true
	case tea.MouseMotionMsg:
		// A view that scrolled to the press must not turn a hand at rest into a selection.
		if e.dragging && (event.X != e.dragX || event.Y != e.dragY) {
			// A drag that started on a check box selects from there.
			if e.format.box != 0 {
				e.format.box = 0
				e.point(e.dragX, e.dragY, false)
			}
			e.point(event.X, event.Y, true)
		}
		return e.dragging
	case tea.MouseReleaseMsg:
		was, box := e.dragging, e.format.box
		e.dragging, e.format.box = false, 0
		if was && box != 0 && event.X == e.dragX && event.Y == e.dragY {
			e.tick(box)
		}
		return was
	}
	return false
}

// cellAt is the row of the text at a cell of the screen and the column in it.
func (e *Editor) cellAt(x, y int) (editorRow, int) {
	x, y = x-e.origin.X-e.mark-e.num, y-e.origin.Y
	top, last := e.topRow(), e.body-1
	row := e.step(top, min(max(y, -editorDragRows), last+editorDragRows))
	if y > 0 && y <= last && e.step(top, y-1) == row {
		x = math.MaxInt // below the text
	}
	return row, x
}

// point moves the cursor to a cell of the screen; a cell above or below the text scrolls.
func (e *Editor) point(x, y int, extend bool) {
	e.dragX, e.dragY = x, y
	e.search.seek, e.search.note = editorSeek{}, ""
	row, x := e.cellAt(x, y)
	e.goal, e.follow = editorGoal{}, true
	at := -1
	if e.format.clicked = row.drawn; row.drawn {
		at = e.screenRow(row)
	}
	e.m.move(e.offsetAt(row, x), extend)
	if at >= 0 {
		e.reshape(at)
	}
}
