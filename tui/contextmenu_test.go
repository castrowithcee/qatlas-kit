package tui

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// menuApp is an application with a list on its page whose entries have a context menu. It reads the mouse as the
// package documentation says and logs each action with the entry it ran on.
type menuApp struct {
	*windowApp
	at     time.Time
	sel    TextSelection
	list   *List
	hints  []Hint
	off    bool
	noText bool // reads the mouse without a TextSelection
}

func newMenuApp(t *testing.T, width, height int, ids ...string) *menuApp {
	t.Helper()
	a := &menuApp{windowApp: newWindowApp(t, width, height), at: time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC),
		hints: []Hint{{Action: "enter", Label: TextKeyOpen}, {Action: ActionEdit, Label: TextKeyEdit}, {Action: ActionDelete, Label: TextKeyDelete}}}
	a.clicks = &Clicks{Now: func() time.Time { return a.at }}
	a.list = a.menuList(nil, ids...)
	a.redraw()
	return a
}

func (a *menuApp) menuList(edit func(*ListSpec), ids ...string) *List {
	a.t.Helper()
	spec := ListSpec{Columns: []Column{{Title: "w.name"}}, Keys: windowListKeys(), Search: SearchNone, Empty: "w.empty", Menu: true}
	if edit != nil {
		edit(&spec)
	}
	l, err := NewList(spec, a.keys, a.text)
	if err != nil {
		a.t.Fatal(err)
	}
	fill(a.t, l, ids...)
	return l
}

func fill(t *testing.T, l *List, ids ...string) {
	t.Helper()
	var items []ListItem
	for _, id := range ids {
		items = append(items, ListItem{ID: ItemID(id), Cells: []string{id}})
	}
	if err := l.SetItems(items); err != nil {
		t.Fatal(err)
	}
}

func (a *menuApp) redraw() {
	room := a.frame.Workspace(looks(a.t)["noneascii"], a.spec)
	body, page := a.list.View(looks(a.t)["noneascii"], room.Width, room.Height)
	a.spec.Workspace = body
	view, targets := a.stack.Draw(looks(a.t)["noneascii"], a.frame, a.spec)
	if !a.stack.Active() {
		targets = append(targets, OffsetTargets(page, room.X, room.Y)...)
	}
	a.view, a.mouse = view, NewMouseMap(targets, !a.off, a.clicks)
}

// run is what a key of the page runs: delete asks first, everything else acts on the marked entry at once.
func (a *menuApp) run(act ActionID) tea.Cmd {
	row, _ := a.list.Selected()
	if act == ActionDelete {
		a.stack.Open(a.newDialog(nil), func(answer ActionID) (tea.Cmd, bool) {
			a.log = append(a.log, fmt.Sprint("delete ", row, " ", answer))
			return nil, true
		})
		return nil
	}
	a.log = append(a.log, fmt.Sprint(act, " ", row))
	return nil
}

func (a *menuApp) menu(r MouseResult) {
	a.t.Helper()
	acts := func(id ActionID) bool {
		_, ok := a.list.MenuEntry(r)
		return ok && slices.ContainsFunc(a.hints, func(h Hint) bool { return h.Action == id })
	}
	a.list.MenuEntry(r)
	if err := a.stack.OpenContextMenu(ContextMenuSpec{X: r.X, Y: r.Y, Keys: menuKeys(), Actions: a.hints, Acts: acts}, a.keys, a.run); err != nil {
		a.t.Fatal(err)
	}
}

func menuKeys() ContextMenuKeys {
	return ContextMenuKeys{Up: "up", Down: "down", Enter: "enter", Back: ActionBack}
}

func (a *menuApp) send(msgs ...tea.Msg) {
	for _, msg := range msgs {
		a.handle(msg)
		a.redraw()
	}
}

func (a *menuApp) handle(msg tea.Msg) {
	mouse, ok := msg.(tea.MouseMsg)
	if ok && !a.noText {
		a.sel.Mouse(a.mouse, mouse)
		if _, press := msg.(tea.MouseClickMsg); press && a.sel.Holds() {
			return
		}
		if click, ok := a.sel.Replay(); ok {
			mouse, msg = click, click
		}
	}
	if _, taken := a.stack.Update(msg, a.mouse); taken {
		return
	}
	if !ok {
		if act, ok := a.keys.Match(msg.(tea.KeyPressMsg), InputNavigation); ok {
			a.run(act)
		}
		return
	}
	r := a.mouse.Handle(mouse)
	if r.Menu {
		a.menu(r)
		return
	}
	if open, _ := a.list.Click(r); open != "" {
		a.run("enter")
	}
}

func (a *menuApp) wait(d time.Duration) { a.at = a.at.Add(d) }

// rowOf is the cell of an entry of the drawn list.
func (a *menuApp) rowOf(id string) (x, y int) {
	a.t.Helper()
	for _, tg := range a.mouse.targets {
		if tg.Item == id {
			return tg.Rect.X + 4, tg.Rect.Y
		}
	}
	a.t.Fatalf("no row %q in\n%s", id, ansi.Strip(a.view))
	return 0, 0
}

func (a *menuApp) open() *ContextMenu {
	c, _ := a.stack.Top().(*ContextMenu)
	return c
}

func pressed(button tea.MouseButton, mod tea.KeyMod, x, y int) tea.MouseClickMsg {
	return tea.MouseClickMsg{X: x, Y: y, Button: button, Mod: mod}
}

func release(x, y int) tea.MouseReleaseMsg {
	return tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft}
}

func motion(x, y int) tea.MouseMotionMsg {
	return tea.MouseMotionMsg{X: x, Y: y, Button: tea.MouseLeft}
}

func TestEveryWayToTheMenuOfTheEntryUnderThePointer(t *testing.T) {
	plain := func(button tea.MouseButton, mod tea.KeyMod) func(*menuApp, int, int) {
		return func(a *menuApp, x, y int) { a.send(pressed(button, mod, x, y)) }
	}
	held := func(d time.Duration, between ...tea.Msg) func(*menuApp, int, int) {
		return func(a *menuApp, x, y int) {
			a.send(click(x, y))
			a.wait(d)
			a.send(between...)
			a.send(release(x, y))
		}
	}
	for _, tt := range []struct {
		name string
		set  func(*menuApp)
		do   func(*menuApp, int, int)
		want bool
	}{
		{"right", nil, plain(tea.MouseRight, 0), true},
		{"alt", nil, plain(tea.MouseLeft, tea.ModAlt), true},
		{"held just long enough", nil, held(500 * time.Millisecond), true},
		{"held but moved off the cell", nil, held(time.Second, motion(0, 0)), false},
		{"a short press", nil, held(499 * time.Millisecond), false},
		{"right switched off", func(a *menuApp) { a.clicks.NoRightClick = true }, plain(tea.MouseRight, 0), false},
		{"alt with right switched off", func(a *menuApp) { a.clicks.NoRightClick = true }, plain(tea.MouseLeft, tea.ModAlt), true},
		{"held with right switched off", func(a *menuApp) { a.clicks.NoRightClick = true }, held(time.Second), true},
		{"ctrl where the application takes it", func(a *menuApp) { a.clicks.MenuCtrl = true }, plain(tea.MouseLeft, tea.ModCtrl), true},
		{"alt where the application takes ctrl", func(a *menuApp) { a.clicks.MenuCtrl = true }, plain(tea.MouseLeft, tea.ModAlt), false},
		{"ctrl", nil, plain(tea.MouseLeft, tea.ModCtrl), false},
		{"shift", nil, plain(tea.MouseLeft, tea.ModShift), false},
		{"shift and right", nil, plain(tea.MouseRight, tea.ModShift), false},
		{"middle", nil, plain(tea.MouseMiddle, 0), false},
		{"right with the mouse off", func(a *menuApp) { a.off = true }, plain(tea.MouseRight, 0), false},
		{"alt with the mouse off", func(a *menuApp) { a.off = true }, plain(tea.MouseLeft, tea.ModAlt), false},
		{"held with the mouse off", func(a *menuApp) { a.off = true }, held(time.Second), false},
	} {
		for _, noText := range []bool{false, true} {
			a := newMenuApp(t, 80, 24, "basil", "mint", "oak")
			a.noText = noText
			if tt.set != nil {
				tt.set(a)
				a.redraw()
			}
			x, y := a.rowOf("mint")
			tt.do(a, x, y)
			if got := a.open() != nil; got != tt.want {
				t.Errorf("%s, no selection %v: menu %v", tt.name, noText, got)
			}
			if tt.want && selected(t, a.list) != "mint" {
				t.Errorf("%s, no selection %v: %q is marked", tt.name, noText, selected(t, a.list))
			}
			if len(a.log) > 0 {
				t.Errorf("%s, no selection %v: ran %v", tt.name, noText, a.log)
			}
		}
	}
}

func TestALongPressStaysOnItsCellAndItsEntry(t *testing.T) {
	for _, noText := range []bool{false, true} {
		for _, tt := range []struct {
			name string
			do   func(a *menuApp, x, y int)
			want string
		}{
			{"moved away and back", func(a *menuApp, x, y int) { a.send(motion(x+1, y), motion(x, y), release(x, y)) }, ""},
			{"moved right of the text and back", func(a *menuApp, x, y int) { a.send(motion(x+30, y), motion(x, y), release(x, y)) }, ""},
			{"reported on the same cell", func(a *menuApp, x, y int) { a.send(motion(x, y), release(x, y)) }, "mint"},
			{"let go elsewhere", func(a *menuApp, x, y int) { a.send(release(x, y+1)) }, ""},
			{"the entry moved", func(a *menuApp, x, y int) {
				fill(a.t, a.list, "ash", "basil", "mint", "oak")
				a.redraw()
				a.send(release(x, y))
			}, "mint"},
			{"the entry is gone", func(a *menuApp, x, y int) {
				fill(a.t, a.list, "basil", "oak", "yew")
				a.redraw()
				a.send(release(x, y))
			}, ""},
			{"another button came between", func(a *menuApp, x, y int) { a.send(pressed(tea.MouseMiddle, 0, x, y), release(x, y)) }, ""},
		} {
			a := newMenuApp(t, 80, 24, "basil", "mint", "oak")
			a.noText = noText
			x, y := a.rowOf("mint")
			a.send(click(x, y))
			a.wait(time.Second)
			tt.do(a, x, y)
			if got := a.open() != nil; got != (tt.want != "") || got && string(selected(t, a.list)) != tt.want {
				t.Errorf("%s, no selection %v: menu %v on %q", tt.name, noText, got, selected(t, a.list))
			}
			if len(a.log) > 0 {
				t.Errorf("%s: ran %v", tt.name, a.log)
			}
		}
	}
	// The second click of two opens the entry at once, so holding it asks for nothing more.
	a := newMenuApp(t, 80, 24, "basil", "mint")
	a.noText = true
	x, y := a.rowOf("mint")
	a.send(click(x, y), release(x, y), click(x, y))
	a.wait(time.Second)
	a.send(release(x, y))
	if a.open() != nil || !slices.Equal(a.log, []string{"enter mint"}) {
		t.Errorf("a held double click: menu %v, ran %v", a.open() != nil, a.log)
	}
}

func TestAnActionOfTheMenuRunsAsItsKey(t *testing.T) {
	rows := func(a *menuApp) []Target {
		return slices.DeleteFunc(slices.Clone(a.mouse.targets), func(tg Target) bool { return !strings.HasPrefix(tg.Item, menuRowRef) })
	}
	ways := map[string]func(a *menuApp, i int, key string){
		"click": func(a *menuApp, i int, _ string) {
			r := rows(a)[i].Rect
			a.send(click(r.X+1, r.Y), release(r.X+1, r.Y))
		},
		"enter": func(a *menuApp, i int, _ string) {
			for range i {
				a.send(keyOf("down"))
			}
			a.send(press("enter"))
		},
		"key": func(a *menuApp, _ int, key string) { a.send(windowKey(key)) },
		"overview": func(a *menuApp, i int, _ string) {
			id := a.hints[i].Action
			a.send(windowKey("k"))
			for range slices.Index(rowActions(a.overview()), id) {
				a.send(keyOf("down"))
			}
			a.send(press("enter"))
		},
	}
	for name, way := range ways {
		for i, tt := range []struct{ key, want string }{{"enter", "enter mint"}, {"e", "edit mint"}, {"d", "delete mint yes"}} {
			finish := func(a *menuApp) {
				if _, asks := a.stack.Top().(*Dialog); asks != (tt.key == "d") {
					t.Errorf("%s of %q: %T is open", name, tt.key, a.stack.Top())
				}
				if len(a.log) > 0 && tt.key == "d" {
					t.Errorf("%s: deleted without an answer", name)
				}
				if tt.key == "d" {
					a.send(windowKey("y"))
				}
				if a.stack.Active() || !slices.Equal(a.log, []string{tt.want}) {
					t.Errorf("%s of %q: %T is open, ran %v", name, tt.key, a.stack.Top(), a.log)
				}
			}
			byKey := newMenuApp(t, 80, 24, "basil", "mint", "oak")
			byKey.list.Select("mint")
			byKey.send(windowKey(tt.key))
			finish(byKey)

			a := newMenuApp(t, 80, 24, "basil", "mint", "oak")
			x, y := a.rowOf("mint")
			a.send(pressed(tea.MouseRight, 0, x, y))
			// The list is read again below the menu, and the mark is elsewhere.
			fill(t, a.list, "ash", "oak", "mint", "basil")
			a.list.Select("ash")
			a.redraw()
			way(a, i, tt.key)
			finish(a)
		}
	}
}

func TestTheMenuRunsNothingThatNoLongerActs(t *testing.T) {
	for name, change := range map[string]func(*menuApp){
		"gone":     func(a *menuApp) { fill(a.t, a.list, "basil", "oak") },
		"no edit":  func(a *menuApp) { a.hints = a.hints[:1] },
		"no entry": func(a *menuApp) { fill(a.t, a.list) },
	} {
		a := newMenuApp(t, 80, 24, "basil", "mint", "oak")
		x, y := a.rowOf("mint")
		a.send(pressed(tea.MouseRight, 0, x, y))
		change(a)
		a.redraw()
		a.send(windowKey("e"))
		if a.stack.Active() || len(a.log) > 0 {
			t.Errorf("%s: %T is open, ran %v", name, a.stack.Top(), a.log)
		}
	}
}

// What opens or closes the menu does nothing else, also as a hasty second click.
func TestAClickBesideTheMenuOnlyClosesIt(t *testing.T) {
	for name, press := range map[string]tea.MouseClickMsg{"left": {Button: tea.MouseLeft}, "right": {Button: tea.MouseRight},
		"alt": {Button: tea.MouseLeft, Mod: tea.ModAlt}} {
		a := newMenuApp(t, 80, 24, "basil", "mint", "oak")
		x, y := a.rowOf("basil")
		a.send(pressed(tea.MouseRight, 0, x, y), pressed(tea.MouseRight, 0, x, y))
		if a.open() == nil {
			t.Fatalf("%s: a hasty second click closes the menu", name)
		}
		a.wait(time.Second)
		frame := menuFrame(t, a.view)
		a.send(click(frame.X, frame.Y))
		if a.open() == nil {
			t.Errorf("%s: a click on the frame closes the menu", name)
		}
		x -= 4 // left of the menu, which starts below the pointer
		press.X, press.Y = x, y+1
		a.wait(time.Second)
		a.send(press)
		if a.stack.Active() || selected(t, a.list) != "basil" || len(a.log) > 0 {
			t.Errorf("%s: %T is open, %q marked, ran %v", name, a.stack.Top(), selected(t, a.list), a.log)
		}
		a.send(release(x, y+1), press, release(x, y+1))
		if a.stack.Active() || selected(t, a.list) != "basil" {
			t.Errorf("%s: the hasty click after it opens %T, marks %q", name, a.stack.Top(), selected(t, a.list))
		}
	}
	a := newMenuApp(t, 80, 24, "basil", "mint")
	x, y := a.rowOf("basil")
	a.send(pressed(tea.MouseLeft, tea.ModAlt, x, y))
	a.clicks.NoRightClick = true
	a.wait(time.Second)
	if a.send(pressed(tea.MouseRight, 0, 0, 23)); a.open() == nil {
		t.Error("a right click that is switched off closes the menu")
	}
	if a.send(press("esc")); a.stack.Active() || len(a.log) > 0 {
		t.Errorf("esc leaves %T, ran %v", a.stack.Top(), a.log)
	}
}

func TestAnEntryWithoutActionsOpensNoMenu(t *testing.T) {
	for name, hints := range map[string][]Hint{"none": nil, "none with a key here": {{Action: "elsewhere", Label: TextKeyOpen}}} {
		a := newMenuApp(t, 80, 24, "basil", "mint")
		a.hints = hints
		if hints != nil {
			keys, err := NewKeymap(append(windowActions(), Action{ID: "elsewhere", Level: LevelLetter, DefaultKeys: []string{"z"}, Help: "w.water", Pages: []string{"other"}}), CharsetUnicode)
			if err != nil {
				t.Fatal(err)
			}
			a.keys = keys
		}
		x, y := a.rowOf("mint")
		a.send(pressed(tea.MouseRight, 0, x, y))
		if a.stack.Active() || selected(t, a.list) != "mint" {
			t.Errorf("%s: %T is open, %q marked", name, a.stack.Top(), selected(t, a.list))
		}
	}
}

func TestARightClickInAWindowConcernsThatWindowOnly(t *testing.T) {
	a := newMenuApp(t, 80, 24, "basil", "mint")
	l := a.menuList(nil, "fern", "ivy")
	w := a.stack.OpenList(l, func(row ItemID, act ActionID) (tea.Cmd, bool) {
		a.log = append(a.log, fmt.Sprint("window ", row, " ", act))
		return nil, act == "enter"
	})
	a.redraw()
	x, y := a.rowOf("ivy")
	if a.send(pressed(tea.MouseRight, 0, x, y)); a.open() != nil {
		t.Fatal("a window that names no menu opens one")
	}
	w.OnMenu(func(r MouseResult) tea.Cmd {
		err := a.stack.OpenContextMenu(ContextMenuSpec{X: r.X, Y: r.Y, Keys: menuKeys(), Actions: []Hint{{Action: "enter", Label: TextKeyOpen}},
			Acts: func(ActionID) bool { _, ok := l.MenuEntry(r); return ok }}, a.keys, w.Act)
		if _, ok := l.MenuEntry(r); !ok || err != nil {
			t.Errorf("no entry for %+v (%v)", r, err)
		}
		return nil
	})
	if a.send(pressed(tea.MouseRight, 0, 1, 23)); a.open() != nil || selected(t, a.list) != "basil" {
		t.Fatal("a right click beside the window opens a menu")
	}
	a.wait(time.Second)
	a.send(pressed(tea.MouseRight, 0, x, y))
	if a.open() == nil || selected(t, l) != "ivy" {
		t.Fatalf("%T is open, %q marked", a.stack.Top(), selected(t, l))
	}
	if a.send(press("esc")); a.stack.Top() != any(l) {
		t.Fatalf("closing the menu leaves %T", a.stack.Top())
	}
	a.wait(time.Second)
	a.send(click(x, y))
	a.wait(HoldTime)
	if a.send(release(x, y)); a.open() == nil {
		t.Fatal("a long press in the window opens no menu")
	}
	a.send(press("esc"))
	a.wait(time.Second)
	a.send(pressed(tea.MouseRight, 0, x, y), press("enter"))
	if a.stack.Active() || !slices.Equal(a.log, []string{"window ivy enter"}) || a.behind > 0 {
		t.Errorf("%T is open, ran %v", a.stack.Top(), a.log)
	}
	if w.Act("enter"); len(a.log) != 1 {
		t.Error("an action ran in a closed window")
	}

	// A menu goes with its window.
	w = a.stack.OpenList(a.menuList(nil, "fern"), func(ItemID, ActionID) (tea.Cmd, bool) { return nil, true })
	a.menu(MouseResult{Menu: true, X: 3, Y: 3, Item: "mint"})
	if w.Close(); a.stack.Active() {
		t.Errorf("%T outlives its window", a.stack.Top())
	}
}

func sampleMenu(t *testing.T, x, y, n int) *ContextMenu {
	t.Helper()
	a := newWindowApp(t, 80, 24)
	var hints []Hint
	for _, act := range a.keys.Actions() {
		if act.Level == LevelLetter && len(act.Pages) == 0 && len(hints) < n {
			hints = append(hints, Hint{Action: act.ID, Label: act.Help})
		}
	}
	c, err := NewContextMenu(ContextMenuSpec{X: x, Y: y, Keys: menuKeys(), Actions: hints, Acts: func(ActionID) bool { return true }}, a.keys, a.text)
	if err != nil || len(c.rows) != n {
		t.Fatalf("%d rows: %v", len(c.rows), err)
	}
	return c
}

func TestTheMenuStandsAtThePointerAndWholeInTheScreen(t *testing.T) {
	const width, height = 60, 20
	st := looks(t)["noneascii"]
	for _, tt := range []struct {
		name        string
		x, y        int
		left, above bool
	}{
		{"middle", 20, 8, false, false}, {"top left", 0, 0, false, false}, {"top right", 59, 0, true, false},
		{"bottom left", 0, 19, false, true}, {"bottom right", 59, 19, true, true},
		{"left edge", 0, 8, false, false}, {"right edge", 59, 8, true, false}, {"bottom edge", 20, 19, false, true},
	} {
		c := sampleMenu(t, tt.x, tt.y, 4)
		view, targets, ok := c.Overlay(st, sampleScreen(width, height), width, height, Rect{Width: width, Height: height})
		if !ok {
			t.Fatalf("%s: no menu", tt.name)
		}
		f := menuFrame(t, view)
		want := Rect{X: tt.x, Y: tt.y + 1, Width: f.Width, Height: 6}
		if tt.left {
			want.X = tt.x - f.Width + 1
		}
		if tt.above {
			want.Y = tt.y - 6
		}
		if f != want {
			t.Errorf("%s: the menu is at %+v, want %+v", tt.name, f, want)
		}
		m := NewMouseMap(targets, true, nil)
		for y, row := range plainRows(view) {
			if ansi.StringWidth(row) != width {
				t.Errorf("%s: row %d is %d cells wide", tt.name, y, ansi.StringWidth(row))
			}
			for x := range width {
				if outside := m.Hit(x, y).Zone == ZoneOutside; outside == f.has(x, y) {
					t.Fatalf("%s: cell %d,%d outside %v", tt.name, x, y, outside)
				}
			}
		}
		if !strings.Contains(view, "\x1b[31mbasil") {
			t.Errorf("%s: the screen lost its colours", tt.name)
		}
	}
}

// menuFrame is the box of a menu in a view, drawn with rounded corners or the double ones of ASCII.
func menuFrame(t *testing.T, view string) Rect {
	t.Helper()
	rows := plainRows(view)
	edges := func(from int) (y, left, right int) {
		for y := from; y < len(rows); y++ {
			row := []rune(rows[y])
			corner := func(r rune) bool { return strings.ContainsRune("╭╮╰╯#", r) }
			if left := slices.IndexFunc(row, corner); left >= 0 {
				right := left + 1 + slices.IndexFunc(row[left+1:], corner)
				return y, left, right
			}
		}
		t.Fatalf("no frame in\n%s", strings.Join(rows, "\n"))
		return 0, 0, 0
	}
	top, left, right := edges(0)
	bottom, _, _ := edges(top + 1)
	return Rect{X: left, Y: top, Width: right - left + 1, Height: bottom - top + 1}
}

func TestAMenuTooHighForTheScreenScrolls(t *testing.T) {
	for _, height := range []int{3, 4, 7} {
		c := sampleMenu(t, 5, 1, 9)
		seen := map[string]bool{}
		scrolled := false
		draw := func() []Target {
			view, targets, ok := c.Overlay(looks(t)["noneascii"], sampleScreen(40, height), 40, height, Rect{Width: 40, Height: height})
			if !ok || len(plainRows(view)) != height {
				t.Fatalf("height %d: drawn %v\n%s", height, ok, view)
			}
			marked := false
			for _, tg := range targets {
				if strings.HasPrefix(tg.Item, menuRowRef) {
					seen[tg.Item] = true
					marked = marked || tg.Item == menuRowRef+string(c.rows[c.cursor].hint.Action)
				}
			}
			if !marked && !scrolled {
				t.Fatalf("height %d: the marked row %d does not show", height, c.cursor)
			}
			if !hasBar(targets) {
				t.Errorf("height %d: no scroll bar in\n%s", height, ansi.Strip(view))
			}
			return targets
		}
		for range 10 {
			draw()
			c.Update(keyOf("down"))
		}
		if len(seen) != 9 || c.cursor != 8 {
			t.Errorf("height %d: %d of 9 rows seen, mark on %d", height, len(seen), c.cursor)
		}
		c.Wheel(-20)
		scrolled = true
		if targets := draw(); c.cursor != 8 || !slices.ContainsFunc(targets, func(tg Target) bool { return tg.Item == menuRowRef+string(c.rows[0].hint.Action) }) {
			t.Errorf("height %d: the wheel moved the mark to row %d", height, c.cursor)
		}
	}
	// Where not even that fits, the actions stand in the workspace and in the footer.
	c := sampleMenu(t, 1, 1, 2)
	if _, _, ok := c.Overlay(Styles{}, sampleScreen(40, 2), 40, 2, Rect{Width: 40, Height: 2}); ok {
		t.Error("a menu without a row")
	}
	if _, targets := c.View(Styles{}, 40, 1); len(targets) != 2 || !hasBar(targets) || c.Hints()[1].Action != c.rows[1].hint.Action {
		t.Errorf("the workspace gives %+v", targets)
	}
}

func TestNewContextMenuRejectsWhatCannotWork(t *testing.T) {
	a := newWindowApp(t, 80, 24)
	acts := func(ActionID) bool { return true }
	edit := Hint{Action: ActionEdit, Label: TextKeyEdit}
	for _, tt := range []struct {
		name string
		spec ContextMenuSpec
		want string
	}{
		{"no acts", ContextMenuSpec{Keys: menuKeys(), Actions: []Hint{edit}}, "Acts is missing"},
		{"no keys", ContextMenuSpec{Actions: []Hint{edit}, Acts: acts}, "the up key is missing"},
		{"unknown", ContextMenuSpec{Keys: menuKeys(), Actions: []Hint{{Action: "none", Label: TextKeyEdit}}, Acts: acts}, "no action of the key table"},
		{"no label", ContextMenuSpec{Keys: menuKeys(), Actions: []Hint{{Action: ActionEdit}}, Acts: acts}, "no label"},
		{"twice", ContextMenuSpec{Keys: menuKeys(), Actions: []Hint{edit, edit}, Acts: acts}, "listed twice"},
		{"second way", ContextMenuSpec{Keys: menuKeys(), Actions: []Hint{{Action: ActionHelp, Label: TextKeyHelp}, {Action: ActionHelpF9, Label: TextKeyHelp}}, Acts: acts}, "listed twice"},
		{"its own key", ContextMenuSpec{Keys: menuKeys(), Actions: []Hint{{Action: ActionBack, Label: TextKeyBack}}, Acts: acts}, "a key of the menu"},
	} {
		if _, err := NewContextMenu(tt.spec, a.keys, a.text); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: %v", tt.name, err)
		}
	}
	if err := a.stack.OpenContextMenu(ContextMenuSpec{Keys: menuKeys(), Acts: acts}, a.keys, nil); err == nil {
		t.Error("a menu that runs nothing is opened")
	}
}

// menuTargets are the targets of l by item with whether they have a menu and take a long press.
func menuTargets(targets []Target) map[string][2]bool {
	out := map[string][2]bool{}
	for _, tg := range targets {
		if tg.Item != "" {
			out[tg.Item] = [2]bool{tg.Menu, tg.MenuHold}
		}
	}
	return out
}

func TestOnlyEntriesOfAListHaveAMenu(t *testing.T) {
	both, menu, none := [2]bool{true, true}, [2]bool{true, false}, [2]bool{}
	l := tickList(t, func(s *ListSpec) { s.Menu, s.AllRow = true, true })
	_, targets := l.View(Styles{}, 60, 14)
	for item, want := range map[string][2]bool{"mint": both, tickRef + "mint": menu, groupRef + "herbs": none, tickRef + groupRef + "herbs": none, allRef: none} {
		if got, ok := menuTargets(targets)[item]; !ok || got != want {
			t.Errorf("%q: %v, want %v", item, got, want)
		}
	}
	// A box names its entry too, and asking for the menu ticks nothing.
	m := NewMouseMap(targets, true, nil)
	box := targets[slices.IndexFunc(targets, func(tg Target) bool { return tg.Item == tickRef+"mint" })].Rect
	if id, ok := l.MenuEntry(m.Handle(pressed(tea.MouseRight, 0, box.X, box.Y))); id != "mint" || !ok || ticks(l) != "" || selected(t, l) != "mint" {
		t.Errorf("the box gives %q, %v and ticks %q", id, ok, ticks(l))
	}
	for _, r := range []MouseResult{{}, {Item: "mint", Handled: true}, {Item: "gone", Menu: true}, {Item: groupRef + "herbs", Menu: true}} {
		if id, ok := l.MenuEntry(r); ok {
			t.Errorf("%+v names %q", r, id)
		}
	}
	_, targets = filledList(t, func(s *ListSpec) { s.Menu, s.ClickOpens = true, true }).View(Styles{}, 60, 14)
	if got := menuTargets(targets)["mint"]; got != menu {
		t.Errorf("a list that opens at a click: %v", got)
	}

	// Without the option no element has one: the right button does nothing, and alt is a click as before.
	l = filledList(t, nil)
	_, targets = l.View(Styles{}, 60, 14)
	m = NewMouseMap(targets, true, &Clicks{})
	x, y, _ := rowAt(targets, "mint")
	if r := m.Handle(pressed(tea.MouseRight, 0, x, y)); r != (MouseResult{}) {
		t.Errorf("a right click reports %+v", r)
	}
	if r := m.Handle(pressed(tea.MouseLeft, tea.ModAlt, x, y)); !r.Handled || r.Menu || r.Item != "mint" {
		t.Errorf("alt and a click report %+v", r)
	}
	if id, ok := l.MenuEntry(MouseResult{Item: "mint", Menu: true}); ok {
		t.Errorf("it names %q", id)
	}
}

func TestTheMenuOfAFileBrowserNamesTheEntry(t *testing.T) {
	b := optionLoaded(t, func(s *FileBrowserSpec) { s.Menu = true })
	answerWith(t, b, nil, named("alpha", "beta", "gamma"))
	at := func(item string) MouseResult {
		t.Helper()
		_, targets := b.View(Styles{}, 90, 16)
		for _, tg := range targets {
			if tg.Item == item {
				return NewMouseMap(targets, true, nil).Handle(pressed(tea.MouseRight, 0, tg.Rect.X, tg.Rect.Y))
			}
		}
		t.Fatalf("no target %q", item)
		return MouseResult{}
	}
	r := at(string(entryID("beta")))
	if e, ok := b.MenuEntry(r); !ok || e.Name != "beta" {
		t.Fatalf("%+v names %+v, %v", r, e, ok)
	}
	if e, ok := b.Selected(); !ok || e.Name != "beta" {
		t.Errorf("%+v is marked", e)
	}
	// The folder is read again: the same request finds the entry at its new place, and no other once it is gone.
	answerWith(t, b, nil, named("aaa", "alpha", "beta", "gamma"))
	markName(t, b, "gamma")
	if e, ok := b.MenuEntry(r); !ok || e.Name != "beta" {
		t.Errorf("after a reload it names %+v, %v", e, ok)
	}
	answerWith(t, b, nil, named("alpha", "gamma"))
	if e, ok := b.MenuEntry(r); ok {
		t.Errorf("the entry is gone, it names %+v", e)
	}
	_, targets := b.View(Styles{}, 90, 16)
	if got := menuTargets(targets)[string(entryID("alpha"))]; got != [2]bool{true, true} {
		t.Errorf("the row has %v", got)
	}
	b.hits = true
	_, targets = b.View(Styles{}, 90, 16)
	if got := menuTargets(targets)[string(entryID("alpha"))]; got != [2]bool{} {
		t.Errorf("a match has %v", got)
	}
}

// Any target can have a menu; without the hold a long press is a click.
func TestATargetOfTheApplicationHasAMenu(t *testing.T) {
	for _, hold := range []bool{true, false} {
		c := newClicking()
		c.show(Target{Rect: Rect{Width: 20, Height: 3}, Item: "card", Menu: true, MenuHold: hold})
		if r := c.click(4, 1); r != (MouseResult{Item: "card", Handled: true}) {
			t.Errorf("a click reports %+v", r)
		}
		c.wait(HoldTime)
		want := MouseResult{}
		if hold {
			want = MouseResult{Item: "card", Menu: true, X: 4, Y: 1}
		}
		if r := c.mouse.Handle(release(4, 1)); r != want {
			t.Errorf("hold %v: the release reports %+v", hold, r)
		}
		c.wait(time.Second)
		if r := c.mouse.Handle(pressed(tea.MouseRight, 0, 4, 1)); r != (MouseResult{Item: "card", Menu: true, X: 4, Y: 1}) {
			t.Errorf("a right click reports %+v", r)
		}
	}
}

func TestGoldenContextMenu(t *testing.T) {
	for _, look := range []string{"noneascii", "dark"} {
		for _, tt := range []struct {
			name         string
			x, y, height int
		}{{"open", 6, 3, 14}, {"corner", 38, 9, 10}, {"scrolls", 6, 3, 6}} {
			c := sampleMenu(t, tt.x, tt.y, 5)
			c.Update(keyOf("down"))
			view, _, ok := c.Overlay(looks(t)[look], sampleScreen(40, tt.height), 40, tt.height, Rect{Width: 40, Height: tt.height})
			if !ok {
				t.Fatal("no menu")
			}
			checkGolden(t, "contextmenu."+tt.name+"."+look+".golden", view+"\n")
		}
	}
}
