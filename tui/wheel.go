package tui

import "slices"

// wheelView is the part of a row of places in sight, such as the rows of a list. The wheel and the scroll bar
// move it without the mark: once free it stays where they put it until a key or a click moves the mark.
type wheelView struct {
	offset int
	free   bool
}

// place sets and returns the first place in sight of total with room for shown: want while the view follows the
// mark, else where the wheel left it.
func (v *wheelView) place(total, shown, want int) int {
	if v.free {
		want = v.offset
	}
	v.offset = max(min(want, total-shown), 0)
	return v.offset
}

// to makes at the first place in sight, as far as the ends allow. Without a change the view stays as it was.
func (v *wheelView) to(at, total, shown int) {
	if at = max(min(at, total-shown), 0); shown > 0 && at != v.offset {
		v.offset, v.free = at, true
	}
}

func (v *wheelView) wheel(total, shown, steps int) { v.to(v.offset+steps*WheelTextLines, total, shown) }

// can reports whether wheel would move the view.
func (v *wheelView) can(total, shown, steps int) bool {
	moved := *v
	moved.wheel(total, shown, steps)
	return moved.offset != v.offset
}

// follow lets the view follow the mark again.
func (v *wheelView) follow() { v.free = false }

// hides reports whether place i was left out of sight.
func (v *wheelView) hides(i, shown int) bool { return v.free && (i < v.offset || i >= v.offset+shown) }

// reveal makes the view follow the mark again where it hides place i, and reports whether it did: a key that
// acts on the marked place only brings it into sight then.
func (v *wheelView) reveal(i, shown int) bool {
	if !v.hides(i, shown) {
		return false
	}
	v.free = false
	return true
}

// entryFree reports whether the standard action id, or its second way, acts on no marked entry.
func (k *Keymap) entryFree(id ActionID) bool {
	return slices.Contains([]ActionID{ActionNew, ActionReload, ActionFilter, ActionSearch, ActionQuit, ActionUpdate}, k.firstWay(id))
}

// actsOnEntry reports whether id is an action a part leaves to the application that may act on the marked entry.
func (k *Keymap) actsOnEntry(id ActionID) bool {
	i, ok := k.index[id]
	return ok && (k.actions[i].Level == LevelLetter || k.actions[i].Level == LevelCtrl) && !k.entryFree(id)
}
