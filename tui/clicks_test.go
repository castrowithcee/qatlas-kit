package tui

import (
	"slices"
	"strconv"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// clicking is a screen whose clock stands still until the test moves it.
type clicking struct {
	clicks *Clicks
	at     time.Time
	mouse  *MouseMap
}

func newClicking() *clicking {
	c := &clicking{at: time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)}
	c.clicks = &Clicks{Now: func() time.Time { return c.at }}
	return c
}

func (c *clicking) show(targets ...Target) { c.mouse = NewMouseMap(targets, true, c.clicks) }

func (c *clicking) wait(d time.Duration) { c.at = c.at.Add(d) }

func (c *clicking) click(x, y int) MouseResult { return c.mouse.Handle(click(x, y)) }

// rowAt is the target of the element item on a row of its own.
func rowAt(targets []Target, item string) (x, y int, ok bool) {
	i := slices.IndexFunc(targets, func(t Target) bool { return t.Item == item })
	if i < 0 {
		return 0, 0, false
	}
	return targets[i].Rect.X + 10, targets[i].Rect.Y, true
}

func TestADoubleClickIsTwoClicksCloseInTimeAndPlace(t *testing.T) {
	block := Target{Rect: Rect{Width: 20, Height: 10}, Item: "a"}
	for _, tt := range []struct {
		name   string
		within time.Duration
		gap    time.Duration
		x, y   int
		want   bool
	}{
		{"at once", 0, 0, 5, 5, true},
		{"just in time", 0, 500 * time.Millisecond, 5, 5, true},
		{"just too late", 0, 501 * time.Millisecond, 5, 5, false},
		{"one cell away", 0, 100 * time.Millisecond, 4, 6, true},
		{"two columns away", 0, 100 * time.Millisecond, 7, 5, false},
		{"two rows away", 0, 100 * time.Millisecond, 5, 3, false},
		{"in the time of the application", 200 * time.Millisecond, 200 * time.Millisecond, 5, 5, true},
		{"beyond the time of the application", 200 * time.Millisecond, 201 * time.Millisecond, 5, 5, false},
		{"a clock set back", 0, -time.Second, 5, 5, false},
	} {
		c := newClicking()
		c.clicks.Within = tt.within
		c.show(block)
		if r := c.click(5, 5); r.Double || !r.Handled || r.Item != "a" {
			t.Errorf("%s: the first click reports %+v", tt.name, r)
		}
		c.wait(tt.gap)
		c.show(block)
		if r := c.click(tt.x, tt.y); r.Double != tt.want || !r.Handled || r.Item != "a" {
			t.Errorf("%s: the second click reports %+v", tt.name, r)
		}
	}
}

func TestOnlyTwoClicksInARowOnOneTargetAreADoubleClick(t *testing.T) {
	c := newClicking()
	c.show(Target{Rect: Rect{Width: 20, Height: 1}, Item: "a"}, Target{Rect: Rect{Y: 1, Width: 20, Height: 1}, Item: "b"},
		Target{Rect: Rect{Y: 2, Width: 20, Height: 5}, Zone: ZoneRows})
	double := func(name string, x, y int, item string, want bool) {
		t.Helper()
		if r := c.click(x, y); r.Double != want || r.Item != item {
			t.Errorf("%s: %+v", name, r)
		}
	}
	double("first", 3, 0, "a", false)
	double("the row below", 3, 1, "b", false)
	double("back", 3, 0, "a", false)
	double("again", 3, 0, "a", true)
	double("third", 3, 0, "a", false)
	double("fourth", 3, 0, "a", true)
	c.mouse.Handle(tea.MouseClickMsg{X: 3, Y: 0, Button: tea.MouseLeft})
	c.mouse.Handle(tea.MouseClickMsg{X: 3, Y: 0, Button: tea.MouseRight})
	double("after another button", 3, 0, "a", false)
	if r := c.mouse.Hit(3, 0); r != (MouseResult{Item: "a", Handled: true}) {
		t.Errorf("a look at the target reports %+v", r)
	}
	double("after a look at the target", 3, 0, "a", true)

	var off *MouseMap
	if r := off.Hit(3, 0); r != (MouseResult{}) {
		t.Errorf("a nil map hits %+v", r)
	}
	if r := NewMouseMap([]Target{{Rect: Rect{Width: 9, Height: 9}, Item: "a"}}, false, c.clicks).Hit(3, 0); r != (MouseResult{}) {
		t.Errorf("a map switched off hits %+v", r)
	}
	plain := NewMouseMap([]Target{{Rect: Rect{Width: 9, Height: 9}, Item: "a"}}, true, nil)
	if first, second := plain.Handle(click(1, 1)), plain.Handle(click(1, 1)); first.Double || second.Double || !second.Handled {
		t.Errorf("without Clicks: %+v, %+v", first, second)
	}
}

func TestTheSecondClickNeverHitsWhatTheFirstBroughtUp(t *testing.T) {
	button := func(id ActionID) Target { return Target{Rect: Rect{X: 2, Y: 2, Width: 10, Height: 1}, Action: id} }
	c := newClicking()
	c.show(button("open"))
	c.click(4, 2)
	c.show(button("delete"))
	for range 2 {
		c.wait(200 * time.Millisecond)
		if r := c.click(5, 2); r != (MouseResult{}) {
			t.Errorf("a quick click on a new button reports %+v", r)
		}
	}
	c.wait(200 * time.Millisecond)
	if r := c.click(5, 2); r.Action != "delete" || r.Double {
		t.Errorf("a later click reports %+v", r)
	}

	// One button clicked twice is two clicks, also where the screen changed around it.
	c.wait(time.Second)
	c.show(button("more"))
	c.click(4, 2)
	c.show(button("more"), Target{Rect: Rect{X: 2, Y: 3, Width: 10, Height: 1}, Action: "new"})
	if r := c.click(4, 2); r.Action != "more" {
		t.Errorf("the second click on the button reports %+v", r)
	}
	// What stood beside it before is no news either, and what is new beside it is.
	c.wait(time.Second)
	c.click(4, 2)
	if r := c.click(4, 3); r.Action != "new" {
		t.Errorf("a click on the neighbour reports %+v", r)
	}
	// A free area that covers what was there takes no click.
	c.show(Target{Rect: Rect{Width: 30, Height: 9}, Zone: ZoneRows})
	if r := c.click(4, 3); r != (MouseResult{}) {
		t.Errorf("a quick click on a new area reports %+v", r)
	}
}

// A drag of a tab, a selection and the cursor of an editor start with a press too.
func TestAPartTakesNoPressThatWasMeantForTheScreenBefore(t *testing.T) {
	e := newEditor(t, EditorSpec{}, "alpha\nbeta")
	_, editor := e.View(looks(t)["noneascii"], 40, 6)
	l := filledList(t, nil)
	_, rows := l.View(Styles{}, 60, 10)
	c := newClicking()
	press := func(targets []Target) {
		c.wait(time.Second)
		c.show(Target{Rect: Rect{Width: 60, Height: 10}, Action: "open"})
		c.click(3, 2)
		c.show(targets...)
	}
	press(editor)
	if e.Mouse(c.mouse, click(3, 2)) {
		t.Error("the editor took the second click")
	}
	press(rows)
	var sel TextSelection
	if sel.Mouse(c.mouse, click(3, 2)); sel.Holds() {
		t.Error("the selection held the second click")
	}
	c.wait(time.Second)
	if !e.Mouse(NewMouseMap(editor, true, c.clicks), click(3, 2)) {
		t.Error("the editor takes no later click")
	}
	if sel.Mouse(c.mouse, click(3, 2)); !sel.Holds() {
		t.Error("the selection holds no later click")
	}
}

// list draws l and clicks the row of item.
func (c *clicking) list(t *testing.T, l *List, item string) (ItemID, bool) {
	t.Helper()
	_, targets := l.View(Styles{}, 60, 12)
	c.show(targets...)
	x, y, ok := rowAt(targets, item)
	if !ok {
		t.Fatalf("no target for %q", item)
	}
	return l.Click(c.click(x, y))
}

func TestAListOpensAtADoubleClickOnly(t *testing.T) {
	for _, focused := range []bool{true, false} {
		c := newClicking()
		l := filledList(t, nil)
		l.SetFocused(focused)
		for range 3 {
			if open, handled := c.list(t, l, "mint"); open != "" || !handled || selected(t, l) != "mint" {
				t.Fatalf("focused %v: a single click opens %q, marks %q", focused, open, selected(t, l))
			}
			l.SetFocused(true) // as the application does after the click
			c.wait(501 * time.Millisecond)
		}
		l.SetFocused(focused)
		c.list(t, l, "oak")
		l.SetFocused(true)
		if open, _ := c.list(t, l, "mint"); open != "" || selected(t, l) != "mint" {
			t.Errorf("focused %v: clicks on two rows open %q", focused, open)
		}
		c.wait(500 * time.Millisecond)
		if open, handled := c.list(t, l, "mint"); open != "mint" || !handled {
			t.Errorf("focused %v: the double click opens %q", focused, open)
		}
	}
}

func TestBoxesAndGroupRowsTakeEveryClick(t *testing.T) {
	c := newClicking()
	l := tickList(t, nil)
	for i := range 4 {
		for _, item := range []string{tickRef + "oak", tickRef + groupRef + "herbs"} {
			_, targets := l.View(Styles{}, 60, 14)
			c.show(targets...)
			at := targets[slices.IndexFunc(targets, func(t Target) bool { return t.Item == item })].Rect
			before := ticks(l)
			for range 2 {
				if open, _ := l.Click(c.click(at.X+1, at.Y)); open != "" {
					t.Errorf("a box opens %q", open)
				}
			}
			if ticks(l) != before {
				t.Errorf("round %d: two quick clicks on %q leave %q, not %q", i, item, ticks(l), before)
			}
		}
		before := shownRows(l)
		if c.list(t, l, groupRef+"trees"); shownRows(l) == before {
			t.Error("a click on a group row does not fold it")
		}
		if c.list(t, l, groupRef+"trees"); shownRows(l) != before {
			t.Error("the second quick click does not unfold the group")
		}
	}
}

// The entry counts and not its place: the one clicked first opens wherever it stands now, and the one that took its
// place never does.
func TestADoubleClickStaysOnItsEntryWhenTheListChanges(t *testing.T) {
	plants := samplePlants()
	ids := func(names ...string) []ListItem {
		var out []ListItem
		for _, n := range names {
			out = append(out, plants[slices.IndexFunc(plants, func(i ListItem) bool { return i.ID == ItemID(n) })])
		}
		return out
	}
	for _, tt := range []struct {
		name  string
		items []ListItem
		dy    int
		open  ItemID
		mark  ItemID
	}{
		{"the same entries", ids("basil", "mint", "oak"), 0, "mint", "mint"},
		{"moved down, clicked where it was", ids("thyme", "basil", "mint", "oak"), 0, "mint", "mint"},
		{"moved down, clicked where it is", ids("thyme", "basil", "mint", "oak"), 1, "mint", "mint"},
		{"gone", ids("basil", "oak", "thyme"), 0, "", "oak"},
	} {
		c := newClicking()
		l := filledList(t, nil)
		_ = l.SetItems(ids("basil", "mint", "oak"))
		c.list(t, l, "mint")
		x, y, _ := rowAt(c.mouse.targets, "mint")
		if err := l.SetItems(tt.items); err != nil {
			t.Fatal(err)
		}
		_, targets := l.View(Styles{}, 60, 12)
		c.show(targets...)
		if open, _ := l.Click(c.click(x, y+tt.dy)); open != tt.open || selected(t, l) != tt.mark {
			t.Errorf("%s: opens %q, marks %q", tt.name, open, selected(t, l))
		}
	}

	// Another list with an entry of the same name is another screen.
	c := newClicking()
	c.list(t, filledList(t, func(s *ListSpec) { s.ClickOpens = true }), "mint")
	next := filledList(t, nil)
	if open, handled := c.list(t, next, "mint"); open != "" || handled || selected(t, next) != "basil" {
		t.Errorf("the second click opens %q in the next list and marks %q", open, selected(t, next))
	}
}

// event gives an event to the selection and the list as an application does.
func (c *clicking) event(s *TextSelection, l *List, msg tea.MouseMsg) (open ItemID, copied string) {
	text, ok := s.Mouse(c.mouse, msg)
	if ok {
		return "", text
	}
	if _, press := msg.(tea.MouseClickMsg); press && s.Holds() {
		return "", ""
	}
	if held, ok := s.Replay(); ok {
		msg = held
	}
	open, _ = l.Click(c.mouse.Handle(msg))
	return open, ""
}

func TestSelectedTextNeitherOpensNorHindersADoubleClick(t *testing.T) {
	c := newClicking()
	l := filledList(t, nil)
	_, targets := l.View(Styles{}, 60, 12)
	c.show(targets...)
	x, y, _ := rowAt(targets, "mint")
	var s TextSelection
	press := func(toX int) (ItemID, string) {
		if open, _ := c.event(&s, l, click(x, y)); open != "" {
			t.Errorf("the press alone opens %q", open)
		}
		if toX != x {
			c.event(&s, l, tea.MouseMotionMsg{X: toX, Y: y, Button: tea.MouseLeft})
		}
		return c.event(&s, l, tea.MouseReleaseMsg{X: toX, Y: y, Button: tea.MouseLeft})
	}
	if open, _ := press(x); open != "" || selected(t, l) != "mint" {
		t.Errorf("a click opens %q", open)
	}
	if open, text := press(x + 8); open != "" || text == "" {
		t.Errorf("a drag on the marked row opens %q and selects %q", open, text)
	}
	c.wait(time.Second)
	press(x)
	if open, _ := press(x); open != "mint" {
		t.Errorf("a double click on selected text opens %q", open)
	}
}

func TestAKeyFieldStartsAtADoubleClick(t *testing.T) {
	for _, h := range []int{40, 12} { // with room for every field, and scrolling with the focus
		c := newClicking()
		f := newSampleForm(t, i18n.English, nil)
		f.Focus("soil")
		var x, y int
		at := func(place bool) MouseResult {
			_, targets := f.View(looks(t)["noneascii"], 100, h)
			c.show(targets...)
			if place {
				i := slices.IndexFunc(targets, func(t Target) bool { return t.Item == formFieldRef+"key" })
				if i < 0 {
					t.Fatalf("height %d: no key field", h)
				}
				x, y = targets[i].Rect.X+targets[i].Rect.Width/2, targets[i].Rect.Y
			}
			return c.click(x, y)
		}
		for range 2 {
			if f.Click(at(true)); f.Capturing() || f.Focused() != "key" {
				t.Fatalf("height %d: a single click captures %v, focus %s", h, f.Capturing(), f.Focused())
			}
			c.wait(time.Second)
		}
		f.Focus("soil")
		f.Click(at(true))
		if f.Click(at(false)); !f.Capturing() {
			t.Errorf("height %d: the double click takes no key", h)
		}
	}
}

// Two windows can show the same answer at the same place.
func TestADoubleClickAnswersOneWindowOnly(t *testing.T) {
	a := newWindowApp(t, 100, 30)
	c := newClicking()
	a.clicks = c.clicks
	a.stack.Open(a.newDialog(nil), func(act ActionID) (tea.Cmd, bool) {
		a.log = append(a.log, "first "+string(act))
		a.stack.Open(a.newDialog(nil), a.answer("second"))
		return nil, true
	})
	a.draw()
	a.clickOn("yes")
	a.clickOn("yes")
	a.wantLog(t, "first yes")
	c.wait(time.Second)
	a.clickOn("yes")
	a.wantLog(t, "first yes", "second yes")
	if a.stack.Active() {
		t.Error("the second question stays")
	}
	a.stack.Open(a.newDialog(nil), a.answer("third"))
	a.draw()
	c.wait(time.Second)
	a.send(click(1, 28)) // beside the frame
	a.send(click(1, 28))
	a.wantLog(t, "first yes", "second yes", "third no")
	if a.behind != 1 || a.mouse.Handle(click(1, 28)).Handled {
		t.Error("the second click beside the window reached the page")
	}
}

func TestTheFooterNamesOpenWhileAnEntryIsMarked(t *testing.T) {
	label := func(l *List) TextID {
		t.Helper()
		hints := l.Hints()
		i := slices.IndexFunc(hints, func(h Hint) bool { return h.Action == "enter" })
		if i < 0 {
			t.Fatal("no hint for enter")
		}
		return hints[i].Label
	}
	l := filledList(t, nil)
	if got := label(l); got != TextKeyOpen {
		t.Errorf("on an entry: %q", got)
	}
	if open, _ := l.Act("enter"); open != "basil" {
		t.Errorf("enter opens %q", open)
	}
	l.Act("search")
	if got := label(l); got != TextKeyChoose {
		t.Errorf("while a filter is typed, which enter keeps: %q", got)
	}
	l.Act("enter")
	l.SetGrouped(true)
	l.Act("first")
	if _, group := l.SelectedGroup(); !group || label(l) != TextKeyChoose {
		t.Errorf("on a group row %v: %q", group, label(l))
	}
	if got := label(filledListOf(t)); got != TextKeyChoose {
		t.Errorf("in an empty list: %q", got)
	}
}

func filledListOf(t *testing.T, items ...ListItem) *List {
	t.Helper()
	l := filledList(t, nil)
	if err := l.SetItems(items); err != nil {
		t.Fatal(err)
	}
	return l
}

func TestAClickOnOpenInTheFooterOpensTheMarkedEntry(t *testing.T) {
	a := newWindowApp(t, 100, 30)
	l, err := NewList(ListSpec{Columns: []Column{{Title: "w.name"}}, Keys: windowListKeys(), Search: SearchNone, Empty: "w.empty"}, a.keys, a.text)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetItems([]ListItem{{ID: "a", Cells: []string{"a"}}, {ID: "b", Cells: []string{"b"}}}); err != nil {
		t.Fatal(err)
	}
	a.stack.OpenList(l, func(row ItemID, act ActionID) (tea.Cmd, bool) {
		a.log = append(a.log, string(row)+" "+string(act))
		return nil, true
	})
	a.draw()
	a.press("down")
	a.clickOn("enter")
	a.wantLog(t, "b enter")
}

func TestAnOverlayListOpensAtADoubleClick(t *testing.T) {
	a := newWindowApp(t, 100, 30)
	c := newClicking()
	a.clicks = c.clicks
	l, err := NewList(ListSpec{Columns: []Column{{Title: "w.name"}}, Keys: windowListKeys(), Search: SearchNone, Empty: "w.empty"}, a.keys, a.text)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetItems([]ListItem{{ID: "a", Cells: []string{"a"}}, {ID: "b", Cells: []string{"b"}}}); err != nil {
		t.Fatal(err)
	}
	a.stack.OpenList(l, func(row ItemID, act ActionID) (tea.Cmd, bool) {
		a.log = append(a.log, string(row)+" "+string(act))
		return nil, true
	})
	a.draw()
	x, y, ok := rowAt(a.mouse.targets, "b")
	if !ok {
		t.Fatal("no row b")
	}
	a.send(click(x, y))
	c.wait(501 * time.Millisecond)
	a.send(click(x, y))
	if len(a.log) != 0 || selected(t, l) != "b" {
		t.Fatalf("single clicks answer %q and mark %q", a.log, selected(t, l))
	}
	a.send(click(x, y))
	a.wantLog(t, "b enter")
}

func TestAFileBrowserOpensAtADoubleClick(t *testing.T) {
	b := loaded(t, i18n.English, []string{"garden"}, mixedEntries())
	c := newClicking()
	hit := func(item string, dx int) FileResult {
		t.Helper()
		_, targets := b.View(looks(t)["noneascii"], 100, 14)
		c.show(targets...)
		i := slices.IndexFunc(targets, func(t Target) bool { return t.Item == item })
		if i < 0 {
			t.Fatalf("no target for %q", item)
		}
		res, handled := b.Click(c.click(targets[i].Rect.X+dx, targets[i].Rect.Y))
		if !handled {
			t.Errorf("a click on %q does nothing", item)
		}
		return res
	}
	for range 3 {
		if res := hit(string(entryID("notes.txt")), 10); res != (FileResult{}) {
			t.Errorf("a single click on a file gives %+v", res)
		}
		c.wait(501 * time.Millisecond)
	}
	hit(string(entryID("notes.txt")), 10)
	if res := hit(string(entryID("notes.txt")), 10); res.Action == nil || res.Action.Action != "enter" || res.Action.Entry.Name != "notes.txt" {
		t.Errorf("a double click on a file gives %+v", res)
	}

	c.wait(time.Second)
	if res := hit(string(entryID("compost")), 10); res != (FileResult{}) {
		t.Errorf("a single click on a folder gives %+v", res)
	}
	if res := hit(string(entryID("compost")), 10); res.Load == nil || !slices.Equal(res.Load.Dir, []string{"garden", "compost"}) {
		t.Errorf("a double click on a folder gives %+v", res)
	}

	// Two quick clicks on a column title sort twice.
	c.wait(time.Second)
	b = optionBrowser(t, i18n.English, nil)
	if ok, err := b.SetEntries(*b.Load(nil).Load, optionEntries()); !ok || err != nil {
		t.Fatalf("SetEntries = %v, %v", ok, err)
	}
	name := fileHeadRef + strconv.Itoa(int(FileSortName))
	before := fileRows(b)
	hit(name, 1)
	once := fileRows(b)
	if hit(name, 1); slices.Equal(before, once) || !slices.Equal(before, fileRows(b)) {
		t.Errorf("the title sorts %q, %q, %q", before, once, fileRows(b))
	}
}
