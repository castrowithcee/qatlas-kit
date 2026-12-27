package tui

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// ContextMenuKeys are the actions of the key table a context menu reads. All are required.
type ContextMenuKeys struct {
	// Up and Down move the mark and stop at the ends.
	Up, Down ActionID
	// Enter runs the marked action.
	Enter ActionID
	// Back closes the menu, as a click beside it does.
	Back ActionID
}

// ContextMenuSpec is the context menu of one element.
type ContextMenuSpec struct {
	// X and Y are the cell of the pointer, as MouseResult names it.
	X, Y int
	Keys ContextMenuKeys
	// Actions are what can be done with the element now, in the order shown, each with its short name as Label. The
	// menu leaves out an action without a key that acts in its view of the key table. The menu is a shortcut: each
	// action stands in the action overview of the page too. Hint.GroupStart sets a line before an action.
	Actions []Hint
	// Acts is asked before an action runs: it marks the element again, which may have moved while the menu was open,
	// and reports whether the action still acts on it. False closes the menu and runs nothing. Required.
	Acts func(ActionID) bool
}

// menuRowRef starts the target item of a row of a context menu, followed by its action.
const menuRowRef = "\x00M"

// contextMenuMinInner is the narrowest text of a context menu before it gives way to View.
const contextMenuMinInner = 8

// menuRow is one action of a context menu with its finished texts.
type menuRow struct {
	hint Hint
	key  string
	name string
	// parted is set where a line stands before the row in the flat look, never before the first one.
	parted bool
}

// ContextMenu is the open context menu of one element: a small window at the pointer with the key and the name of
// each action, in the flat look of Keymap.SetLook the icon and the name with the key at the right, over the screen as a Modal. It holds the mark and the scroll position.
type ContextMenu struct {
	spec   ContextMenuSpec
	keys   *Keymap
	text   Translator
	rows   []menuRow
	cursor int
	offset int
	// shown is how many rows the last drawing had room for.
	shown int
}

// NewContextMenu checks spec and returns the menu with the action of the enter key marked, else the first. keys is the
// view of the page or window the actions act in. It rejects a missing key or Acts, a key that names no action of keys
// or that two keys share, and an action without a label, that the key table does not hold, that is listed twice, a
// second way beside its first included, or that moves in the menu or closes it.
func NewContextMenu(spec ContextMenuSpec, keys *Keymap, text Translator) (*ContextMenu, error) {
	if keys == nil || text == nil {
		return nil, errors.New("the context menu needs a key table and a translator")
	}
	k := spec.Keys
	errs := checkKeys("context menu", keys, []namedKey{{"up", k.Up, true}, {"down", k.Down, true},
		{"enter", k.Enter, true}, {"back", k.Back, true}})
	if spec.Acts == nil {
		errs = append(errs, errors.New("context menu: Acts is missing"))
	}
	c := &ContextMenu{spec: spec, keys: keys, text: text}
	own := []ActionID{keys.firstWay(k.Up), keys.firstWay(k.Down), keys.firstWay(k.Back)}
	seen := map[ActionID]bool{}
	parted := false
	for i, h := range spec.Actions {
		parted = parted || h.GroupStart
		first := keys.firstWay(h.Action)
		switch {
		case !keys.named(h.Action):
			errs = append(errs, fmt.Errorf("context menu: action %d: %q is no action of the key table", i, h.Action))
		case h.Label == "":
			errs = append(errs, fmt.Errorf("context menu: action %d has no label", i))
		case slices.Contains(own, first):
			errs = append(errs, fmt.Errorf("context menu: action %d: %q is a key of the menu", i, h.Action))
		case seen[first]:
			errs = append(errs, fmt.Errorf("context menu: action %d: %q is listed twice", i, h.Action))
		}
		seen[first] = true
		if way, ok := keys.wayUnder(first, InputNavigation); ok {
			c.rows = append(c.rows, menuRow{hint: h, key: Escape(keys.Label(way)), name: Escape(text.Lookup(h.Label)),
				parted: parted && len(c.rows) > 0})
			parted = false
		}
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	c.cursor = max(c.row(k.Enter), 0)
	return c, nil
}

// row is the place of the action id or of what it is a second way of, -1 for none.
func (c *ContextMenu) row(id ActionID) int {
	first := c.keys.firstWay(id)
	return slices.IndexFunc(c.rows, func(r menuRow) bool { return c.keys.firstWay(r.hint.Action) == first })
}

// Actions are the listed actions in their order. WindowStack.OpenContextMenu opens no menu without any, and an
// application that draws the menu itself does the same.
func (c *ContextMenu) Actions() []ActionID {
	var ids []ActionID
	for _, r := range c.rows {
		ids = append(ids, r.hint.Action)
	}
	return ids
}

// Update handles a key press. act is what the application does after it has closed the menu: it runs the listed
// action, by enter on its row or by its own key, or nothing for Keys.Back. handled is false for a key the menu does
// not read, which the application drops.
func (c *ContextMenu) Update(msg tea.KeyPressMsg) (act ActionID, handled bool) {
	if id, ok := c.keys.Match(msg, InputNavigation); ok {
		return c.act(id)
	}
	return "", false
}

func (c *ContextMenu) act(id ActionID) (ActionID, bool) {
	k := c.spec.Keys
	switch c.keys.firstWay(id) {
	case c.keys.firstWay(k.Up):
		c.cursor = max(c.cursor-1, 0)
	case c.keys.firstWay(k.Down):
		c.cursor = min(c.cursor+1, max(len(c.rows)-1, 0))
	case c.keys.firstWay(k.Back):
		return k.Back, true
	case c.keys.firstWay(k.Enter):
		return c.choose(c.cursor)
	default:
		return c.choose(c.row(id))
	}
	return "", true
}

func (c *ContextMenu) choose(i int) (ActionID, bool) {
	if i < 0 || i >= len(c.rows) {
		return "", false
	}
	id := c.rows[i].hint.Action
	if !c.spec.Acts(id) {
		return c.spec.Keys.Back, true
	}
	return id, true
}

// Click handles a click on a target the menu drew: one on a row chooses its action, one on a key of the key line acts
// as the key, and one beside the menu, also of the right button, closes it.
func (c *ContextMenu) Click(r MouseResult) (act ActionID, handled bool) {
	if r.Zone == ZoneOutside && (r.Handled || r.Menu) {
		return c.spec.Keys.Back, true
	}
	if !r.Handled {
		return "", false
	}
	if id, ok := strings.CutPrefix(r.Item, menuRowRef); ok {
		return c.choose(c.row(ActionID(id)))
	}
	if r.Action == "" {
		return "", false
	}
	return c.act(r.Action)
}

// Wheel moves the mark by the notches of the wheel and stops at the ends.
func (c *ContextMenu) Wheel(steps int) { c.cursor = WheelStep(c.cursor, len(c.rows), steps) }

// lines is what the menu shows from top to bottom: the index of a row, or -1 for the line between two groups.
func (c *ContextMenu) lines() []int {
	lines := make([]int, 0, len(c.rows))
	for i, r := range c.rows {
		if r.parted && c.keys.flat() {
			lines = append(lines, -1)
		}
		lines = append(lines, i)
	}
	return lines
}

// scrollTo makes the line at the first one shown; the mark keeps its place on the screen, or takes the next row
// past a line between two groups.
func (c *ContextMenu) scrollTo(at int) {
	lines := c.lines()
	if len(lines) == 0 {
		return
	}
	at = max(min(at, len(lines)-c.shown), 0)
	step := 1
	if at < c.offset {
		step = -1
	}
	pos := WheelStep(slices.Index(lines, c.cursor), len(lines), at-c.offset)
	for lines[pos] < 0 {
		pos += step // a line stands between two rows, so there is one on either side
	}
	c.cursor, c.offset = lines[pos], at
}

// Hints are the listed actions and the keys of the menu, for FrameSpec.Footer below View; the menu over the screen shows
// its keys itself.
func (c *ContextMenu) Hints() []Hint {
	var out []Hint
	for _, r := range c.rows {
		out = append(out, r.hint)
	}
	k := c.spec.Keys
	if c.row(k.Enter) < 0 {
		out = append(out, Hint{Action: k.Enter, Label: TextActionsRun})
	}
	return append(out, Hint{Action: k.Back, Label: TextHelpClose, Kind: HintAlways},
		Hint{Action: k.Up, Label: TextKeyUp, Kind: HintNavigation}, Hint{Action: k.Down, Label: TextKeyDown, Kind: HintNavigation})
}

// icons are the icons before the names and the width of their column, 0 where no row has one to show.
func (c *ContextMenu) icons(styles Styles) (each []string, column int) {
	each = make([]string, len(c.rows))
	for i, r := range c.rows {
		each[i] = styles.actionIcon(c.keys, r.hint.Action)
		column = max(column, lipgloss.Width(each[i]))
	}
	return each, column
}

// inner is the width of the widest row with the room of the mark.
func (c *ContextMenu) inner(styles Styles) int {
	key, name := 0, 0
	for _, r := range c.rows {
		key, name = max(key, lipgloss.Width(r.key)), max(name, lipgloss.Width(r.name))
	}
	gap := 1
	if c.keys.flat() {
		gap = 2
		if _, column := c.icons(styles); column > 0 {
			name += column + 1
		}
	}
	return max(key+gap+name+2, contextMenuMinInner)
}

// body is the rows in width by room cells, the marked one among them, with the last column for the scroll bar.
func (c *ContextMenu) body(styles Styles, width, room int) ([]string, []Target) {
	barAt := width - 1
	width = max(width-1, 1)
	all := c.lines()
	view := min(len(all), room)
	c.shown = view
	at := max(slices.Index(all, c.cursor), 0)
	c.offset = max(min(c.offset, at, len(all)-view), at-view+1, 0)
	flat, keyWidth := c.keys.flat(), 0
	for _, r := range c.rows {
		keyWidth = max(keyWidth, lipgloss.Width(r.key))
	}
	icons, column := c.icons(styles)
	var lines []string
	var targets []Target
	for _, i := range all[c.offset : c.offset+view] {
		if i < 0 {
			lines = append(lines, styles.Render(StyleBorder, strings.Repeat(styles.Glyph(GlyphRule), width)))
			continue
		}
		r := c.rows[i]
		targets = append(targets, Target{Rect: Rect{Y: len(lines), Width: width, Height: 1}, Item: menuRowRef + string(r.hint.Action)})
		text := styles.Render(StyleFooterKey, Pad(r.key, keyWidth)) + " " + r.name
		if flat {
			name := r.name
			if column > 0 {
				name = Pad(icons[i], column) + " " + name
			}
			// The key ends where the text of the row does; a narrow menu cuts the name, never the key.
			left := max(width-2-lipgloss.Width(r.key), 0)
			text = Pad(styles.Truncate(name, max(left-1, 0)), left) + styles.Render(StyleHint, r.key)
		}
		lines = append(lines, styles.Row(text, width, i == c.cursor))
	}
	return styles.scrollBar(lines, targets, scrollbar{part: c, at: c.offset, shown: view, total: len(all)}, barAt, 0, view, "")
}

// Overlay draws the menu with styles over screen, the drawn screen of width by height cells, which keeps its colours:
// below the pointer and to its right, above it or to its left where room ends there, and always whole within room,
// the part of the screen it may cover. Where the actions do not fit they scroll beside a scroll bar. Each row is
// a target and so is the screen around the menu. ok is false where room holds no row; the application then draws View
// in the workspace and Hints in the action bar.
func (c *ContextMenu) Overlay(styles Styles, screen string, width, height int, room Rect) (view string, targets []Target, ok bool) {
	inner := min(c.inner(styles), room.Width-4)
	if inner < contextMenuMinInner || room.Height < 3 {
		return "", nil, false
	}
	lines, ts := c.body(styles, inner+1, room.Height-2)
	box := styles.PanelWith(PanelSpec{Lines: lines, Width: inner + 4, Height: len(lines) + 2, Focused: true, flush: true})
	frame := Rect{X: c.spec.X, Y: c.spec.Y + 1, Width: inner + 4, Height: len(box)}
	if frame.X+frame.Width > room.X+room.Width {
		frame.X = c.spec.X - frame.Width + 1
	}
	if frame.Y+frame.Height > room.Y+room.Height {
		frame.Y = c.spec.Y - frame.Height
	}
	frame.X = max(min(frame.X, room.X+room.Width-frame.Width), room.X)
	frame.Y = max(min(frame.Y, room.Y+room.Height-frame.Height), room.Y)
	all := withOutside(true, c, OffsetTargets(ts, frame.X+2, frame.Y+1), width, height, frame)
	for i := range all {
		if all[i].Zone == ZoneOutside {
			all[i].Action, all[i].Menu = c.spec.Keys.Back, true // the place that takes a click for the back key
		}
	}
	keep := func(text string) string { return text }
	return overlayOn(screen, box, width, height, frame.Y, frame.X, keep, keep), all, true
}

// View draws the menu with styles as the content of a workspace of width by height cells, for a terminal too small to
// draw it over the screen; the keys stand in the action bar.
func (c *ContextMenu) View(styles Styles, width, height int) (string, []Target) {
	width, height = max(width, 0), max(height, 0)
	if width == 0 || height == 0 {
		return finishPage(nil, nil, width, height)
	}
	lines, targets := c.body(styles, width, height)
	return finishPage(lines, targets, width, height)
}
