package tui

import (
	"math"
	"slices"
)

// formWindow is the part of a scrolling form the last drawing showed, in lines of all its blocks: the lines from
// top to end, where each block starts in above followed by where the last one ends, and the lines from lo to hi that
// stand between the fields that take input before and after the focused one. It is the zero value where the form does
// not scroll.
type formWindow struct {
	above            []int
	height, top, end int
	// whole is the height that whole blocks may take: that of the window and the blank row below the last of them.
	whole  int
	lo, hi int
	// row is the line of the value of the focused field, -1 where the section shown does not hold it.
	row int
}

// maxTop is the last line the wheel may start the window on.
func (w formWindow) maxTop() int {
	if w.above == nil {
		return 0
	}
	return max(w.above[len(w.above)-1]-w.whole, 0)
}

// wheelTop is the line steps notches of the wheel lead to. It never goes back from a window that shows the end.
func (w formWindow) wheelTop(steps int) int {
	to := w.top + steps*WheelTextLines
	if steps > 0 {
		return max(min(to, w.maxTop()), w.top)
	}
	return max(to, 0)
}

// cut is the first line after a window that the wheel starts on line top: it cuts fields at both ends.
func (w formWindow) cut(top int) int {
	if total := w.above[len(w.above)-1]; top < w.maxTop() {
		return min(top+w.height, total)
	} else {
		return total
	}
}

// block is the block that holds line y.
func (w formWindow) block(y int) int {
	i, found := slices.BinarySearch(w.above, y)
	if !found {
		i--
	}
	return i
}

// bottom is the first line after a window from line top on: whole blocks, and a part only of one that is taller
// than the window.
func (w formWindow) bottom(top int) int {
	if at := w.above[w.block(top+w.whole)]; at > top {
		return at
	}
	return min(top+w.height, w.above[len(w.above)-1])
}

// last is the line a window that shows the end of the form starts on.
func (w formWindow) last() int {
	n := len(w.above) - 1
	total := w.above[n]
	if total-w.above[n-1] > w.whole {
		return total - w.height
	}
	i, _ := slices.BinarySearch(w.above, total-w.whole)
	return w.above[i]
}

// scrollHidden scrolls one field in direction by where lines between the focused field and the next one that takes
// input are out of sight, and reports whether it did. The focus stays.
func (f *Form) scrollHidden(by int) bool {
	w := &f.seen
	if w.above == nil || f.focus < 0 || f.onButton() || by > 0 && w.end >= w.hi || by < 0 && w.top <= w.lo {
		return false
	}
	var top int
	if by > 0 {
		i := w.block(w.end)
		switch from, to := w.above[i], w.above[i+1]; {
		case to-from <= w.whole:
			at, _ := slices.BinarySearch(w.above, to-w.whole)
			top = w.above[at]
		case w.top < from:
			top = from
		default:
			top = min(w.top+w.height, to-w.height)
		}
	} else {
		i := w.block(w.top - 1)
		top = w.above[i]
		if w.above[i+1]-top > w.whole {
			top = max(top, w.top-w.height)
		}
	}
	f.away, f.wheeled, f.scroll = true, false, top
	w.top, w.end = top, w.bottom(top)
	return true
}

// shownSection is the section on screen: the one of the focus, or the one shown instead.
func (f *Form) shownSection() SectionID {
	if f.peek != "" {
		return f.peek
	}
	return f.fields[f.focus].Section
}

func (f *Form) sectionAt(id SectionID) int {
	return slices.IndexFunc(f.sections, func(s FormSection) bool { return s.ID == id })
}

// peekAt shows the section id from line at of the form on, from its start where at is negative.
func (f *Form) peekAt(id SectionID, at int) {
	f.peek, f.away, f.wheeled, f.scroll, f.seen = id, true, false, at, formWindow{}
}

// unpeek shows the section of the focus again.
func (f *Form) unpeek() {
	if f.peek != "" {
		f.peek, f.away, f.seen = "", false, formWindow{}
	}
}

// move is step for up and down: where only one section shows, the open ones without a field that takes
// input are shown on the way, before the focus moves past them.
func (f *Form) move(by int) bool {
	if !f.single || len(f.sections) < 2 || f.shown != nil {
		return f.step(by)
	}
	home := f.sectionAt(f.fields[f.focus].Section)
	if f.peek == "" {
		for i := f.focus + by; i >= 0 && i < len(f.fields); i += by {
			if f.takes(i) && f.fields[i].Section == f.fields[f.focus].Section {
				return f.step(by)
			}
		}
	}
	// Upwards a section is entered at its end.
	at := -1
	if by < 0 {
		at = math.MaxInt
	}
	for i := f.sectionAt(f.shownSection()) + by; i >= 0 && i < len(f.sections); i += by {
		id := f.sections[i].ID
		if i == home {
			f.unpeek()
			return true
		}
		if f.closed(id) {
			continue
		}
		takes := -1
		for j := range f.fields {
			if f.fields[j].Section == id && f.takes(j) && (takes < 0 || by < 0) {
				takes = j
			}
		}
		switch {
		case takes < 0:
			f.peekAt(id, at)
		case (i-home)*by < 0:
			// The way back from a section shown beyond one with fields leads to the focus.
			f.unpeek()
		default:
			f.setFocus(takes)
		}
		return true
	}
	return false
}
