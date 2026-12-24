package tui

import "slices"

// formWindow is the part of a scrolling form the last drawing showed, in lines of all its blocks: the lines from
// top to end, where each block starts in above followed by where the last one ends, and the lines from lo to hi that
// stand between the fields that take input before and after the focused one. It is the zero value where the form does
// not scroll.
type formWindow struct {
	above            []int
	height, top, end int
	lo, hi           int
	// tail says that no field that takes input ends the form.
	tail bool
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
	end := top + w.height
	if at := w.above[w.block(end)]; at > top {
		return at
	}
	return min(end, w.above[len(w.above)-1])
}

// last is the line a window that shows the end of the form starts on.
func (w formWindow) last() int {
	n := len(w.above) - 1
	total := w.above[n]
	if total-w.above[n-1] > w.height {
		return total - w.height
	}
	i, _ := slices.BinarySearch(w.above, total-w.height)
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
		case to-from <= w.height:
			at, _ := slices.BinarySearch(w.above, to-w.height)
			top = w.above[at]
		case w.top < from:
			top = from
		default:
			top = min(w.top+w.height, to-w.height)
		}
	} else {
		i := w.block(w.top - 1)
		top = w.above[i]
		if w.above[i+1]-top > w.height {
			top = max(top, w.top-w.height)
		}
	}
	f.away, f.scroll = true, top
	w.top, w.end = top, w.bottom(top)
	return true
}

// readOnlyStops are the places the scroll bar leads to that show a part no field with the focus is sure to show.
func (f *Form) readOnlyStops(blocks []formBlock) []formStop {
	w := f.seen
	var stops []formStop
	for i, b := range blocks {
		if b.field >= 0 && f.takes(b.field) {
			continue
		}
		from, to := w.above[i], w.above[i+1]
		for at := from; ; at += w.height {
			stops = append(stops, formStop{-1, min(at, max(to-w.height, from), w.last())})
			if at+w.height >= to {
				break
			}
		}
	}
	return stops
}
