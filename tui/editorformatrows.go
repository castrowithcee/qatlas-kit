package tui

import (
	"fmt"
	"sort"
	"strings"
)

// blockAt is the formatted block the line that starts at off belongs to, or -1 where the line shows its source.
func (e *Editor) blockAt(off int) int {
	f := &e.format
	if !f.active {
		return -1
	}
	i := f.behind(off)
	if i == len(f.blocks) || f.start(i) > off || f.blocks[i].doc == nil || f.blocks[i].n == 0 ||
		f.start(i) <= f.srcTo && f.end(i) > f.srcFrom {
		return -1
	}
	return i
}

// blockRow is the first or the last row of a formatted block.
func (e *Editor) blockRow(i int, last bool) editorRow {
	start, end := e.format.start(i), e.format.end(i)
	r := editorRow{line: e.m.text.lineAt(start), lineStart: start, lineEnd: end, start: start, end: end, drawn: true}
	if last {
		r.at.piece = e.format.blocks[i].n - 1
		r.at.row = len(e.pieceRows(i, r.at.piece)) - 1
	}
	return r
}

// pieceRows are the rows of piece k of a block.
func (e *Editor) pieceRows(i, k int) []markdownRow {
	f := &e.format
	b := &f.blocks[i]
	p := &b.doc.pieces[b.first+k]
	rows, ok := f.kept[p]
	if !ok {
		out := b.doc.layout(b.first+k, f.form)
		if rows = out.rows; f.kept == nil {
			f.kept = map[*markdownPiece][]markdownRow{}
		}
		f.kept[p] = rows
		f.cells += out.count + len(rows)
	}
	return rows
}

// pieceStart is the byte in the text of doc where the text of piece k starts, for a line of code behind the fence.
func (b *formatBlock) pieceStart(k int) int {
	p := &b.doc.pieces[b.first+k]
	if (p.kind == markdownCode || p.kind == markdownPlain) && len(p.block.Lines) > 0 {
		return p.block.Lines[p.idx].Offset(p.from)
	}
	return b.doc.srcOf(b.first + k)
}

// blockRowAt is the row of a formatted block that shows byte off, or what stands before it.
func (e *Editor) blockRowAt(i, off int) editorRow {
	b, r := &e.format.blocks[i], e.blockRow(i, false)
	off += b.src - r.start
	r.at.piece = max(sort.Search(b.n, func(k int) bool { return b.pieceStart(k) > off })-1, 0)
	best := -1
	for k, row := range e.pieceRows(i, r.at.piece) {
		for _, c := range row.cells {
			if c.at >= 0 && c.src <= off && c.src > best {
				best, r.at.row = c.src, k
			}
		}
	}
	return r
}

// stepDrawn is the row below or above a row of a formatted block, or r where there is none.
func (e *Editor) stepDrawn(r editorRow, down bool) editorRow {
	i := e.blockAt(r.lineStart)
	switch {
	case i < 0:
		return r
	case down && r.at.row+1 < len(e.pieceRows(i, r.at.piece)):
		r.at.row++
	case down && r.at.piece+1 < e.format.blocks[i].n:
		r.at = markdownPlace{r.at.piece + 1, 0}
	case down:
		if line := e.m.text.lineAt(r.lineEnd); e.m.text.lineStart(line) == r.lineEnd {
			return e.rowOfLine(line, true)
		}
	case r.at.row > 0:
		r.at.row--
	case r.at.piece > 0:
		r.at = markdownPlace{r.at.piece - 1, len(e.pieceRows(i, r.at.piece-1)) - 1}
	case r.line > 0:
		return e.rowOfLine(r.line-1, false)
	}
	return r
}

// rowStart is the first byte of the text a row shows.
func (e *Editor) rowStart(r editorRow) int {
	if !r.drawn {
		return r.start
	}
	i := e.blockAt(r.lineStart)
	b := &e.format.blocks[i]
	for _, c := range e.pieceRows(i, r.at.piece)[r.at.row].cells {
		if c.at >= 0 {
			return c.src - b.src + r.start
		}
	}
	return b.pieceStart(r.at.piece) - b.src + r.start
}

// screenRow is the place of r among the rows of the view, or -1.
func (e *Editor) screenRow(r editorRow) int {
	for y, at := 0, e.topRow(); y < e.body; y++ {
		if at == r {
			return y
		}
		next := e.step(at, 1)
		if next == at {
			break
		}
		at = next
	}
	return -1
}

// keep runs a change of what is formatted and leaves the row of the cursor at row y of the view, for -1 at the one
// where it is. Where it is out of sight, the text on top stays.
func (e *Editor) keep(y int, change func()) {
	top := e.topRow()
	first := e.rowStart(top)
	if y < 0 {
		y = e.screenRow(e.rowAt(e.m.sel.head))
	}
	change()
	if y >= 0 {
		e.setTop(e.step(e.rowAt(e.m.sel.head), -y))
	} else if e.topRow() != top {
		e.setTop(e.rowAt(first))
	}
}

// reshape shows the source of the blocks the selection touches, those of the cursor without one, and the others
// formatted. y is as for keep.
func (e *Editor) reshape(y int) {
	f := &e.format
	active := f.on && e.formats()
	if !active && !f.active {
		return
	}
	from, to := e.m.sel.span()
	from = e.m.text.lineStart(e.m.text.lineAt(from))
	if active == f.active && f.behind(from) == f.behind(f.srcFrom) && f.from(to) == f.from(f.srcTo) {
		f.srcFrom, f.srcTo = from, to
		return
	}
	e.keep(y, func() { f.active, f.srcFrom, f.srcTo = active, from, to })
}

// setForm lays the formatted blocks out anew for another width or look and keeps the text on top.
func (e *Editor) setForm(form markdownForm) {
	f := &e.format
	if form == f.form {
		return
	}
	top := e.topRow()
	first := 0
	if top.drawn {
		first = e.rowStart(top)
	}
	f.form = form
	if f.forget(); top.drawn {
		e.setTop(e.rowAt(first))
	}
}

// intoBlock is the row of the source that the row next to a formatted block leads to, its first line from above and its
// last one from below.
func (e *Editor) intoBlock(r editorRow, down bool) editorRow {
	f := &e.format
	from, to := f.srcFrom, f.srcTo
	f.srcFrom, f.srcTo = r.lineStart, r.lineStart
	line := r.line
	if !down {
		line = e.m.text.lineAt(max(r.lineEnd-1, r.lineStart))
	}
	r = e.rowOfLine(line, down)
	f.srcFrom, f.srcTo = from, to
	return r
}

// drawnOffset is the place in the text of cell x of a row of a formatted block: the character there, and right of the
// last one the end of what it belongs to.
func (e *Editor) drawnOffset(r editorRow, x int) int {
	i := e.blockAt(r.lineStart)
	b := &e.format.blocks[i]
	p := b.first + r.at.piece
	rows := e.pieceRows(i, r.at.piece)[r.at.row:]
	base := r.start - b.src
	var before *markdownCell // the last character left of x with nothing but blanks between
	after := 0
	for k := range rows[0].cells {
		c := &rows[0].cells[k]
		if x < c.cells {
			table := b.doc.pieces[p].kind == markdownTableRow
			switch {
			case c.at == markdownAdded && before == nil && (!table || c.src+base < r.start):
				return e.rowStart(r) // a column before the text, which may start in a block above
			case c.at >= 0 || before == nil:
				return c.src + base
			}
			after = k
			break
		}
		if after = k + 1; c.at >= 0 {
			before = c
		} else if c.look.role == markdownLine {
			before = nil
		}
		x -= c.cells
	}
	if before == nil {
		return b.pieceStart(r.at.piece) + base
	}
	off := before.src + base
	next, end := e.m.text.next(off), e.m.text.lineEnd(e.m.text.lineAt(off))
	if b.doc.pieces[p].kind == markdownTableRow {
		return min(next, end)
	}
	for k, row := range rows {
		cells := row.cells
		if k == 0 {
			cells = cells[after:]
		}
		for _, c := range cells {
			if c.at >= 0 && c.src+base < end {
				return min(next, end)
			} else if c.at >= 0 {
				return end
			}
		}
	}
	return end
}

// drawBlockRow draws a row of a formatted block: the marks and the line number as drawRow does, and the text with the
// matches of the search. The cursor and the selection never stand in one.
func (e *Editor) drawBlockRow(p *editorPainter, mp *markdownPainter, r editorRow) string {
	i := e.blockAt(r.lineStart)
	b := &e.format.blocks[i]
	cells := e.pieceRows(i, r.at.piece)[r.at.row].cells
	base := r.start - b.src
	found := e.matchesOf(cells, base)
	p.b.Reset()
	if e.mark > 0 {
		if len(found) > 0 {
			p.write(StyleActive, mp.styles.Glyph(GlyphStatus))
			p.b.WriteByte(' ')
		} else {
			p.b.WriteString("  ")
		}
	}
	if e.num > 0 {
		number := strings.Repeat(" ", e.num)
		if r.at.row == 0 && !b.doc.pieces[b.first+r.at.piece].cont {
			number = fmt.Sprintf("%*d ", e.num-1, e.m.text.lineAt(b.pieceStart(r.at.piece)+base)+1)
		}
		p.write(StyleHint, number)
	}
	return p.b.String() + mp.row(cells, func(c *markdownCell) TextStyle {
		if matchedCell(c) {
			for _, m := range found {
				if off := c.src + base; m[0] <= off && off < m[1] {
					return StyleActive
				}
			}
		}
		return StyleText
	})
}

// matchedCell reports whether a match may show in c: not in what the drawing adds, such as the target of a link.
func matchedCell(c *markdownCell) bool {
	return c.at >= 0 && (c.link == nil || c.look.role == markdownLink)
}

// matchesOf are the known matches in the bytes that cells show.
func (e *Editor) matchesOf(cells []markdownCell, base int) (found [][2]int) {
	hits := e.matches()
	first, last := -1, -1
	for k := range cells {
		if c := &cells[k]; matchedCell(c) {
			if first < 0 || c.src < first {
				first = c.src
			}
			last = max(last, c.src)
		}
	}
	if hits == nil || first < 0 {
		return nil
	}
	first, last = first+base, last+base
	if a, b, ok := hits.prev(first); ok && b > first {
		found = append(found, [2]int{a, b})
	}
	for a, b, ok := hits.next(first); ok && a <= last; a, b, ok = hits.next(a + 1) {
		found = append(found, [2]int{a, b})
	}
	return found
}
