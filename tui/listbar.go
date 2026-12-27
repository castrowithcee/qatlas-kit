package tui

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// SetMatch lets match say which entries show, in place of what the typed filter finds in them, for an application that
// searches by rules of its own. The filter is still typed into the list and Query is its text, so the application calls
// SetMatch again once that or anything else match depends on has changed. A group none of whose entries shows has no
// row then, and where no entry shows and no filter is typed, the sentence of the empty list stands there. nil restores
// the filter of the list.
func (l *List) SetMatch(match func(ItemID) bool) {
	prev := l.mark()
	l.match = match
	l.rebuild(prev)
	// While a filter is typed a group row neither folds nor opens, so enter would do nothing there.
	if _, entry := l.Selected(); !entry && (!l.reselect(prev) || len(l.query.runes) > 0) {
		l.cursor = l.firstEntry()
	}
}

// SetBar puts bar between the search line and the note, in View and in Overlay, and lets the list hand it its keys and
// clicks; nil takes it away. The Next and Prev keys of the bar lead to it and out of it, as do its Back, Up and Down
// keys where no list of values is open. A character typed on a field goes into the filter of a list that filters as
// typed, and taking a value from the open list of values leads back to the rows. After Update, Act, Click and Paste the
// application reads the values with FilterBar.Value and narrows the list, such as with SetMatch. Where the height is
// short the bar gives way after the note and takes no keys. It rejects a bar that has a List in its spec, which the
// application draws above that list, and one whose Next or Prev key is a key of the list.
func (l *List) SetBar(bar *FilterBar) error {
	if bar != nil {
		k := l.spec.Keys
		for _, id := range []ActionID{bar.nav.Next, bar.nav.Prev} {
			if slices.Contains([]ActionID{k.Up, k.Down, k.PageUp, k.PageDown, k.First, k.Last, k.Left, k.Right, k.Enter, k.Search, k.Back, k.Toggle}, id) {
				return fmt.Errorf("filter bar key %q is also a key of the list", id)
			}
		}
		if bar.list != nil {
			return errors.New("the filter bar stands above a list of its own")
		}
	}
	l.bar, l.barHidden = bar, false
	return nil
}

// Unfolded reports whether the list of values of a field of the bar of SetBar is open; see FilterBar.Unfolded.
func (l *List) Unfolded() bool { return l.bar != nil && l.bar.Unfolded() }

func (l *List) onBar() bool { return l.bar != nil && l.bar.Focused() }

// barHeight is the rows the bar takes, 0 without one.
func (l *List) barHeight() int {
	if l.bar == nil {
		return 0
	}
	return l.bar.Height()
}

// barRows is the least number of entry rows the modal keeps, so an open list of values has room over them.
func (l *List) barRows() int {
	n := 0
	if l.bar != nil {
		for _, f := range l.bar.fields {
			n = max(n, min(len(f.Options), maxValueRows)+l.bar.Height())
		}
	}
	return n
}

// focusBar leads to the bar for its Next and Prev key.
func (l *List) focusBar(id ActionID) bool {
	if l.bar == nil || l.barHidden || id == "" || id != l.bar.nav.Next && id != l.bar.nav.Prev {
		return false
	}
	l.searching = false
	l.bar.Focus(id == l.bar.nav.Prev)
	return true
}

// barKey hands a key to the bar. done is false for a key the list reads itself.
func (l *List) barKey(msg tea.KeyPressMsg) (done bool) {
	b := l.bar
	switch {
	case b == nil || l.barHidden:
		return false
	case !b.Focused():
		for _, id := range []ActionID{b.nav.Next, b.nav.Prev} {
			if l.keys.Is(msg, id, l.Input()) {
				return l.focusBar(id)
			}
		}
		return false
	case !b.Open() && l.spec.Search == SearchAsTyped && isTyped(msg):
		b.Blur()
		return false
	}
	was := b.Open()
	_, handled := b.Update(msg)
	return l.leaveBar(was, handled, func(id ActionID) bool {
		return l.keys.Is(msg, id, InputNavigation)
	})
}

func isTyped(msg tea.KeyPressMsg) bool { return msg.Text != "" && msg.Mod&^tea.ModShift == 0 }

// barAct is barKey for the action of a click on a key of the key line.
func (l *List) barAct(id ActionID) (done bool) {
	if !l.onBar() {
		return l.focusBar(id)
	}
	was := l.bar.Open()
	is := func(want ActionID) bool { return want == id }
	_, handled := l.bar.act(is)
	return l.leaveBar(was, handled, is)
}

// leaveBar gives the focus back to the rows where the bar is done with it, and reports whether the key is used up.
func (l *List) leaveBar(wasOpen, handled bool, is func(ActionID) bool) bool {
	b := l.bar
	if handled {
		if wasOpen && !b.Open() && is(b.nav.Enter) {
			b.Blur()
		}
		return true
	}
	b.Blur()
	return slices.ContainsFunc([]ActionID{b.nav.Next, b.nav.Prev, b.nav.Back, b.nav.Up, b.nav.Down}, is)
}

// barClick hands a click to the bar. done is false for a click the list reads itself.
func (l *List) barClick(r MouseResult) (done bool) {
	b := l.bar
	switch {
	case b == nil:
		return false
	case !b.Open() && r.Zone != ZoneFilters:
		if r.Item != "" {
			b.Blur()
		}
		return false
	}
	was := b.Open()
	b.Click(r)
	if was && !b.Open() {
		b.Blur()
	}
	return true
}

// barHints are the keys of the bar while it has the focus.
func (l *List) barHints() []Hint {
	b := l.bar
	n := b.nav
	switch {
	case b.modal:
		return b.Hints()
	case b.open:
		return []Hint{{Action: n.Enter, Label: TextKeyChoose}, {Action: n.Back, Label: TextKeyBack},
			{Action: n.Up, Label: TextKeyUp, Kind: HintNavigation}, {Action: n.Down, Label: TextKeyDown, Kind: HintNavigation}}
	}
	hints := []Hint{{Action: n.Enter, Label: TextKeyChoose}, {Action: n.Back, Label: TextKeyBack}}
	if !b.compact {
		hints = append(hints, Hint{Action: n.Left, Label: TextKeyLeft, Kind: HintNavigation}, Hint{Action: n.Right, Label: TextKeyRight, Kind: HintNavigation})
	}
	return hints
}

// drawBarList draws the open list of values under its field, or the filter modal, over the rows from top on.
func (l *List) drawBarList(out []string, targets []Target, top int, styles Styles, width int) ([]string, []Target) {
	b, room := l.bar, len(out)-top
	if b.modal {
		view, ts := b.ModalView(styles, width, room)
		targets = slices.DeleteFunc(targets, func(t Target) bool { return t.Rect.Y >= top })
		return append(out[:top:top], strings.Split(view, "\n")...), append(targets, OffsetTargets(ts, 0, top)...)
	}
	view, ts := b.ValueList(styles, width, room)
	if view == "" {
		b.open = false
		return out, targets
	}
	box, x := strings.Split(view, "\n"), 0
	for _, t := range targets {
		if t.Item == fieldRef+string(b.fields[b.focus].ID) {
			x = min(t.Rect.X, width-ansi.StringWidth(box[0]))
		}
	}
	same := func(text string) string { return text }
	drawn := overlayOn(strings.Join(out, "\n"), box, width, len(out), top, x, same, same)
	return strings.Split(drawn, "\n"), append(targets, OffsetTargets(ts, x, top)...)
}
