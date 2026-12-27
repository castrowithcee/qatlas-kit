package tui

import (
	"errors"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// ScrollAreaKeys are the actions of the key table a ScrollArea reads.
type ScrollAreaKeys struct {
	// Up and Down scroll one line.
	Up, Down ActionID
	// PageUp, PageDown, First and Last, where the table has them, scroll a page and jump to the ends.
	PageUp, PageDown, First, Last ActionID
}

// ScrollAreaSpec describes a ScrollArea.
type ScrollAreaSpec struct {
	Keys ScrollAreaKeys
}

// ScrollArea scrolls rows the application draws itself, with their click targets, and holds nothing but the
// position in them.
type ScrollArea struct {
	spec ScrollAreaSpec
	keys *Keymap
	// scroll is the first shown row and what the last drawing found; its page is 0 before the first one.
	scroll textScroll
	// show is the row the next drawing brings into sight, where wanted is set.
	show   int
	wanted bool
}

// NewScrollArea checks spec and returns an area at its first row. It rejects a missing key of Up or Down, a key
// that names no action of keys, and a key that two of them share.
func NewScrollArea(spec ScrollAreaSpec, keys *Keymap) (*ScrollArea, error) {
	if keys == nil {
		return nil, errors.New("the scroll area needs a key table")
	}
	k := spec.Keys
	if err := errors.Join(checkKeys("scroll area", keys, []namedKey{
		{"up", k.Up, true}, {"down", k.Down, true}, {"page up", k.PageUp, false}, {"page down", k.PageDown, false},
		{"first", k.First, false}, {"last", k.Last, false},
	})...); err != nil {
		return nil, err
	}
	return &ScrollArea{spec: spec, keys: keys}, nil
}

// ContentWidth is the width the rows of an area width cells wide may have. The last cell is for the scroll bar,
// with and without one.
func (a *ScrollArea) ContentWidth(width int) int { return max(width-1, min(width, 1), 0) }

// Offset is the index of the first shown row. A request of SetOffset or Show counts once View drew it.
func (a *ScrollArea) Offset() int { return a.scroll.offset }

// SetOffset makes the row at the first shown one; the next View stops it at both ends.
func (a *ScrollArea) SetOffset(at int) { a.scroll.offset, a.wanted = max(at, 0), false }

// Show has the next View bring the row line into sight, moving as little as it can, such as for a focus of the
// application. A later move replaces the request.
func (a *ScrollArea) Show(line int) { a.show, a.wanted = line, true }

// scrollTo moves within the rows of the last drawing, for the keys, the wheel and the scroll bar.
func (a *ScrollArea) scrollTo(at int) {
	if a.scroll.page == 0 {
		return
	}
	a.wanted = false
	a.scroll.scrollTo(at)
}

// Update handles a key and reports whether it was one of the area. Up at the top and Down at the end are not,
// so the application can move its focus on.
func (a *ScrollArea) Update(msg tea.KeyPressMsg) bool {
	k := a.spec.Keys
	for _, id := range []ActionID{k.Up, k.Down, k.PageUp, k.PageDown, k.First, k.Last} {
		if id != "" && a.keys.Is(msg, id, InputNavigation) {
			return a.Act(id)
		}
	}
	return false
}

// Act runs one of the actions of the area as its key does. Before the first View there is nothing to scroll.
func (a *ScrollArea) Act(id ActionID) bool {
	k := a.spec.Keys
	if id == "" || a.scroll.page == 0 {
		return false
	}
	before := a.scroll.offset
	switch id {
	case k.Up:
		a.scrollTo(before - 1)
		return a.scroll.offset != before
	case k.Down:
		a.scrollTo(before + 1)
		return a.scroll.offset != before
	case k.PageUp:
		a.scrollTo(before - a.scroll.step())
	case k.PageDown:
		a.scrollTo(before + a.scroll.step())
	case k.First:
		a.scrollTo(0)
	case k.Last:
		a.scrollTo(a.scroll.last)
	default:
		return false
	}
	return true
}

// Wheel scrolls by the notches of the wheel, WheelTextLines a notch.
func (a *ScrollArea) Wheel(steps int) { a.scrollTo(a.scroll.offset + steps*WheelTextLines) }

// View draws the rows from the position on in width by height cells, with the last column for the scroll bar
// where they do not all fit. Each of lines is one row of styled text in which the application has escaped the
// data, as for FrameSpec.Workspace; what is wider than ContentWidth is cut. targets count from the first cell of
// the first row. Those out of sight are dropped and those partly in sight cut to it; the returned ones count from
// the top left of the area, beside one of the area itself and one of the scroll bar. Drawing changes nothing but
// the position, which it keeps within the rows.
func (a *ScrollArea) View(styles Styles, lines []string, targets []Target, width, height int) (string, []Target) {
	width, height = max(width, 0), max(height, 0)
	if width == 0 || height == 0 {
		return finishPage(nil, nil, width, height)
	}
	if a.wanted && len(lines) > 0 {
		line := max(min(a.show, len(lines)-1), 0)
		a.scroll.offset = max(min(a.scroll.offset, line), line-height+1)
	}
	a.wanted = false
	start, end := a.scroll.window(len(lines), height)
	inner := a.ContentWidth(width)
	rows := make([]string, 0, height)
	for _, line := range lines[start:end] {
		rows = append(rows, Clip(strings.ReplaceAll(line, "\n", " "), inner))
	}
	out := []Target{{Rect: Rect{Width: width, Height: height}, Zone: ZoneRows}}
	for _, t := range targets {
		if t, ok := cutTarget(t, start, inner, height); ok {
			out = append(out, t)
		}
	}
	bar := scrollbar{part: a, at: start, shown: height, total: len(lines)}
	rows, out = styles.scrollBar(rows, out, bar, width-1, 0, height, ZoneRows)
	return finishPage(rows, out, width, height)
}

// cutTarget moves t up by start rows and cuts it to width by height cells; ok is false where nothing is left.
func cutTarget(t Target, start, width, height int) (Target, bool) {
	r := t.Rect
	r.Y -= start
	x, y := max(r.X, 0), max(r.Y, 0)
	w, h := min(r.X+r.Width, width)-x, min(r.Y+r.Height, height)-y
	if w <= 0 || h <= 0 {
		return Target{}, false
	}
	// The rows of a text and of a bar count from the top of their target.
	if above := y - r.Y; above > 0 {
		t.editor = nil
		if t.selection != nil {
			t.selection = cutSelection{t.selection, above}
		}
	}
	if t.bar.part != nil && h != r.Height {
		return Target{}, false
	}
	t.Rect = Rect{X: x, Y: y, Width: w, Height: h}
	return t, true
}

// cutSelection is the text of a target whose first rows are out of sight.
type cutSelection struct {
	selectable
	above int
}

func (c cutSelection) selectPos(x, y int) (textPos, bool) {
	return c.selectable.selectPos(x, y+c.above)
}
