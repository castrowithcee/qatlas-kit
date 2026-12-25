package tui

import (
	"slices"
	"unicode"
)

const (
	lineUndoSteps = 100
	// lineUndoRunes bounds the text the undo history of one line holds; the newest step always stays.
	lineUndoRunes = 64 << 10
)

// lineState is a line as undo and redo bring it back.
type lineState struct {
	runes          []rune
	cursor, anchor int
	marked         bool
}

// setSecret masks or reveals the line. Masking it forgets what was kept of it.
func (t *textLine) setSecret(on bool) {
	if on {
		t.forget()
	}
	t.secret = on
}

// forget overwrites and drops the history.
func (t *textLine) forget() {
	wipeStates(t.undo)
	wipeStates(t.redo)
	t.undo, t.redo, t.group = nil, nil, groupNone
}

func wipeStates(states []lineState) {
	for _, s := range states {
		clear(s.runes)
	}
}

// selection is the selected range, if it holds anything.
func (t *textLine) selection() (from, to int, ok bool) {
	a := max(min(t.anchor, len(t.runes)), 0)
	from, to = min(a, t.cursor), max(a, t.cursor)
	return from, to, t.marked && from < to
}

func (t *textLine) selectAll() {
	t.anchor, t.cursor, t.marked, t.group = 0, len(t.runes), true, groupNone
}

// extend moves the cursor to to and keeps the other end of the selection.
func (t *textLine) extend(to int) {
	anchor := t.cursor
	if t.marked {
		anchor = t.anchor
	}
	t.move(to)
	t.anchor, t.marked = anchor, true
}

// stepCursor moves by one character; a selection ends at its side in that direction instead.
func (t *textLine) stepCursor(by int) {
	from, to, ok := t.selection()
	switch {
	case ok && by < 0:
		t.move(from)
	case ok:
		t.move(to)
	default:
		t.move(t.cursor + by)
	}
}

func (t *textLine) snapshot() lineState {
	return lineState{slices.Clone(t.runes), t.cursor, t.anchor, t.marked}
}

// record keeps the line as it is before a change of group, unless the change joins the step before. next is the
// character typed, so that a new word starts a step of its own.
func (t *textLine) record(group editorGroup, next rune) {
	if t.secret {
		return
	}
	join := group != groupNone && group == t.group && t.cursor == t.groupAt
	if join && group == groupTyped && !unicode.IsSpace(next) && t.cursor > 0 && unicode.IsSpace(t.runes[t.cursor-1]) {
		join = false
	}
	wipeStates(t.redo)
	t.redo = nil
	if !join {
		t.undo = append(t.undo, t.snapshot())
		size := 0
		for i := len(t.undo) - 1; i >= 0; i-- {
			size += len(t.undo[i].runes)
			if i < len(t.undo)-1 && (size > lineUndoRunes || len(t.undo)-i > lineUndoSteps) {
				wipeStates(t.undo[:i+1])
				t.undo = slices.Delete(t.undo, 0, i+1)
				break
			}
		}
	}
	t.group = group
}

// step takes the newest state from from, keeps the present one in to and reports whether there was one.
func (t *textLine) step(from, to *[]lineState) bool {
	n := len(*from)
	if t.secret || n == 0 {
		return false
	}
	s := (*from)[n-1]
	*from = (*from)[:n-1]
	*to = append(*to, t.snapshot())
	t.runes, t.cursor, t.anchor, t.marked, t.group = s.runes, s.cursor, s.anchor, s.marked, groupNone
	return true
}

// replace puts add in place of the selection, or at the cursor, and overwrites add.
func (t *textLine) replace(add []rune, group editorGroup) bool {
	if len(add) == 0 {
		return false
	}
	from, to, selected := t.selection()
	before := group
	if selected {
		before = groupNone
	}
	t.record(before, add[0])
	if selected {
		t.cut(from, to)
	}
	t.marked = false
	t.put(add)
	t.group, t.groupAt = group, t.cursor
	return true
}

// deleteRange is cut as a step of the history.
func (t *textLine) deleteRange(from, to int, group editorGroup) bool {
	if from >= to {
		return false
	}
	t.record(group, 0)
	t.cut(from, to)
	t.marked, t.groupAt = false, t.cursor
	return true
}
