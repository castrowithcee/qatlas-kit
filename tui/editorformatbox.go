package tui

import "strings"

// pressBox takes a press on the check box of a formatted block, which the release ticks: the cursor stays and no
// source shows. A read-only editor treats a box like the text around it.
func (e *Editor) pressBox(x, y int) bool {
	row, col := e.cellAt(x, y)
	if e.readOnly || !row.drawn || col < 0 {
		return false
	}
	i := e.blockAt(row.lineStart)
	for _, c := range e.pieceRows(i, row.at.piece)[row.at.row].cells {
		if col < c.cells {
			if c.box {
				e.dragX, e.dragY = x, y
				e.format.box, e.format.clicked = c.src-e.format.blocks[i].src+row.start, true
				e.search.seek, e.search.note = editorSeek{}, ""
			}
			return c.box
		}
		col -= c.cells
	}
	return false
}

// tick ticks or unticks the check box whose "[" is byte off, as one undo step. It changes the byte between the
// brackets and leaves the cursor, the selection and the scrolling.
func (e *Editor) tick(off int) {
	f := &e.format
	i := f.behind(off)
	if e.readOnly || !f.active || i == len(f.blocks) || f.start(i) > off || f.blocks[i].doc == nil || off+3 > e.m.text.size {
		return
	}
	mark := " "
	switch box := e.m.text.slice(off, off+3); {
	case box == "[ ]":
		mark = "x"
	case !strings.EqualFold(box, "[x]"):
		return
	}
	b := f.blocks[i]
	for k := b.first; k < b.first+b.n; k++ {
		for l := b.doc.pieces[k].lead; l != nil; l = l.parent {
			if l.task == nil || l.task.Offset-b.src+f.start(i) != off {
				continue
			}
			dirty, running := f.dirty, f.running
			if e.m.replaceAll(func(yield func(editorReplacement) bool) { yield(editorReplacement{off + 1, off + 2, mark}) }) != nil {
				return
			}
			// The box is all that changes in the drawing, so the block stays formatted and needs no new split. A split
			// that is under way would drop it, so its result is not taken.
			l.task.Checked = mark == "x"
			f.blocks[i].doc, f.dirty = b.doc, dirty
			if running {
				f.generation++
			}
			f.forget()
			return
		}
	}
}
