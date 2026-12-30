package tui

import (
	"slices"
	"sort"
	"strings"
)

// editorCountBytes is the largest wrapped text whose rows are counted, at the first drawing after every change of the
// text or the width.
// shortcut: in a larger one a row stands for its line and the bytes a row holds, so the thumb is only about right in
// the middle of the text; count the rows of the changed lines alone when that is too coarse.
const editorCountBytes = 256 << 10

// editorRowsAbove is how many rows stand above each line of a wrapped text, and behind the last one all of them.
type editorRowsAbove struct {
	revision       uint64
	room, unitRoom int
	rows           []int
}

// rowsAbove counts the rows above each line where the text or the width is another than at the last count.
func (e *Editor) rowsAbove() []int {
	a := &e.above
	if a.rows != nil && a.revision == e.m.revision() && a.room == e.wrapRoom() && a.unitRoom == e.unitRoom() {
		return a.rows
	}
	a.revision, a.room, a.unitRoom = e.m.revision(), e.wrapRoom(), e.unitRoom()
	a.rows = append(a.rows[:0], 0)
	n, start := 0, 0
	for i, line := range strings.SplitAfter(e.m.text.String(), "\n") {
		body, broken := strings.CutSuffix(line, "\n")
		if broken {
			body = strings.TrimSuffix(body, "\r")
		}
		end := start + len(body)
		n += e.rowInLine(editorRow{line: i, lineStart: start, lineEnd: end, start: end}) + 1
		a.rows = append(a.rows, n)
		start += len(line)
	}
	return a.rows
}

// rowInLine is how many rows of its line stand above r.
func (e *Editor) rowInLine(r editorRow) int {
	n := 0
	for start := r.lineStart; ; start = e.block.end {
		e.rowIn(r.line, r.lineStart, r.lineEnd, start)
		if r.start < e.block.end || e.block.end >= r.lineEnd {
			i, found := slices.BinarySearch(e.block.starts, r.start)
			if !found {
				i--
			}
			return n + i
		}
		n += len(e.block.starts)
	}
}

// rowOfAll is the place of a row among all rows of the text.
func (e *Editor) rowOfAll(r editorRow) int {
	switch {
	case !e.wrap:
		return r.line
	case e.m.text.size > editorCountBytes:
		return r.line + r.start/e.wrapRoom()
	}
	return e.rowsAbove()[r.line] + e.rowInLine(r)
}

// rowNumber is the row at place n among all rows.
func (e *Editor) rowNumber(n int) editorRow {
	switch {
	case !e.wrap:
		return e.rowOfLine(n, true)
	case e.m.text.size > editorCountBytes:
		off := sort.Search(e.m.text.size, func(off int) bool { return e.m.text.lineAt(off)+off/e.wrapRoom() >= n })
		return e.rowAt(off)
	}
	above := e.rowsAbove()
	line, found := slices.BinarySearch(above, n)
	if !found {
		line--
	}
	n -= above[line]
	r := e.rowOfLine(line, true)
	for n >= len(e.block.starts) && e.block.end < r.lineEnd {
		n -= len(e.block.starts)
		r = e.rowIn(line, r.lineStart, r.lineEnd, e.block.end)
	}
	return e.rowIn(line, r.lineStart, r.lineEnd, e.block.starts[n])
}

// lastRow is the last row of the text.
func (e *Editor) lastRow() editorRow { return e.rowOfLine(e.m.text.lines()-1, false) }

// scrollbar is the scroll bar of the rows drawn.
func (e *Editor) scrollbar(rows []editorRow) scrollbar {
	if e.format.active {
		return e.formatBar(rows)
	}
	first, last := rows[0], rows[len(rows)-1]
	atStart := first.line == 0 && first.start == 0
	atEnd := last.last() && last.line == e.m.text.lines()-1
	if atStart && atEnd {
		return scrollbar{}
	}
	b := scrollbar{part: e, shown: len(rows), total: max(e.rowOfAll(e.lastRow())+1, len(rows)+1)}
	switch {
	case atStart:
	case atEnd:
		b.at = b.last()
	default:
		b.at = max(min(e.rowOfAll(first), b.last()-1), 1)
	}
	return b
}

// formatBar is scrollbar with the place in bytes, as in a MarkdownView, so no row out of sight is laid out.
func (e *Editor) formatBar(rows []editorRow) scrollbar {
	atStart, atEnd := rows[0] == e.rowOfLine(0, true), rows[len(rows)-1] == e.lastRow()
	if atStart && atEnd {
		return scrollbar{}
	}
	size := max(e.m.text.size, 3)
	all := max(e.m.text.lines()+size/e.wrapRoom(), e.body+1)
	b := scrollbar{part: e, total: size, shown: min(max(int(float64(size)*float64(e.body)/float64(all)), 1), size-2)}
	switch {
	case atStart:
	case atEnd:
		b.at = b.last()
	default:
		b.at = max(min(e.rowStart(rows[0]), b.last()-1), 1)
	}
	return b
}

// scrollTo makes the row at place at the first one shown and stops at the ends. The cursor stays where it is.
func (e *Editor) scrollTo(at int) {
	e.follow = false
	last := e.lastRow()
	switch {
	case e.format.active && at > 0:
		if at >= e.formatBar(e.page()).last() {
			e.setTop(e.step(last, 1-e.body))
			return
		}
		e.setTop(e.rowAt(at))
	case at <= 0:
		e.setTop(e.rowOfLine(0, true))
	case at > e.rowOfAll(last)-e.body:
		e.setTop(e.step(last, 1-e.body))
	default:
		e.setTop(e.rowNumber(at))
	}
}
