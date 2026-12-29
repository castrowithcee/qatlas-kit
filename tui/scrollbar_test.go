package tui

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// barScreen is a screen that draws one part anew after every mouse event, as an application does.
type barScreen struct {
	t       *testing.T
	draw    func() (string, []Target)
	clicks  *Clicks
	mouse   *MouseMap
	rows    []string
	enabled bool
}

// slowClicks has a clock on which no two clicks are a quick pair.
func slowClicks() *Clicks {
	at := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	return &Clicks{Now: func() time.Time { at = at.Add(time.Minute); return at }}
}

func newBarScreen(t *testing.T, draw func() (string, []Target)) *barScreen {
	t.Helper()
	s := &barScreen{t: t, draw: draw, clicks: slowClicks(), enabled: true}
	s.show()
	return s
}

func (s *barScreen) show() {
	view, targets := s.draw()
	s.rows = strings.Split(ansi.Strip(view), "\n")
	s.mouse = NewMouseMap(targets, s.enabled, s.clicks)
}

// bar is the target of the only scroll bar; ok is false without one.
func (s *barScreen) bar() (Target, bool) {
	s.t.Helper()
	var bars []Target
	for _, tg := range s.mouse.targets {
		if tg.bar.part != nil {
			bars = append(bars, tg)
		}
	}
	if len(bars) > 1 {
		s.t.Fatalf("%d scroll bars", len(bars))
	}
	if len(bars) == 0 {
		return Target{}, false
	}
	return bars[0], true
}

// thumb is where the thumb stands on the screen, from its first row to its last.
func (s *barScreen) thumb() (from, to int) {
	s.t.Helper()
	b, ok := s.bar()
	if !ok {
		s.t.Fatalf("no scroll bar in\n%s", strings.Join(s.rows, "\n"))
	}
	top, size := b.bar.thumb(b.Rect.Height)
	return b.Rect.Y + top, b.Rect.Y + top + size - 1
}

// column is the bar as it is drawn, one character a row.
func (s *barScreen) column() string {
	s.t.Helper()
	b, ok := s.bar()
	if !ok {
		return ""
	}
	var out strings.Builder
	for y := range b.Rect.Height {
		out.WriteString(ansi.Cut(s.rows[b.Rect.Y+y], b.Rect.X, b.Rect.X+1))
	}
	return out.String()
}

func (s *barScreen) send(msg tea.MouseMsg) MouseResult {
	r := s.mouse.Handle(msg)
	s.show()
	return r
}

func (s *barScreen) press(x, y int) MouseResult { return s.send(click(x, y)) }

func (s *barScreen) move(x, y int) {
	s.t.Helper()
	if r := s.send(tea.MouseMotionMsg{X: x, Y: y, Button: tea.MouseLeft}); r != (MouseResult{}) {
		s.t.Errorf("a motion reports %+v", r)
	}
}

func (s *barScreen) release(x, y int) {
	s.t.Helper()
	if r := s.send(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft}); r != (MouseResult{}) {
		s.t.Errorf("a release reports %+v", r)
	}
}

func longList(t *testing.T, n int, edit func(*ListSpec)) *List {
	t.Helper()
	l, _ := newSampleList(t, looks(t)["noneascii"], i18n.English, edit)
	if err := l.SetItems(manyItems(n)); err != nil {
		t.Fatal(err)
	}
	return l
}

func manyItems(n int) []ListItem {
	var items []ListItem
	for i := range n {
		id := fmt.Sprintf("plant%03d", i)
		items = append(items, ListItem{ID: ItemID(id), Cells: []string{id, "resting", "1", strings.Repeat("a rather long note ", 5)}, Group: "herbs"})
	}
	return items
}

func markOf(l *List) ItemID { id, _ := l.Selected(); return id }

func TestThumbSizeAndPlace(t *testing.T) {
	for _, tt := range []struct {
		name                     string
		at, shown, total, height int
		top, size                int
	}{
		{"start", 0, 10, 40, 10, 0, 3},
		{"just off the start", 1, 10, 40, 10, 1, 3},
		{"middle", 15, 10, 40, 10, 4, 3},
		{"just before the end", 29, 10, 40, 10, 6, 3},
		{"end", 30, 10, 40, 10, 7, 3},
		{"one row too many at the start", 0, 10, 11, 10, 0, 9},
		{"one row too many at the end", 1, 10, 11, 10, 1, 9},
		{"very long, start", 0, 10, 1000000, 10, 0, 1},
		{"very long, second row", 1, 10, 1000000, 10, 1, 1},
		{"very long, last but one", 999989, 10, 1000000, 10, 8, 1},
		{"very long, end", 999990, 10, 1000000, 10, 9, 1},
		{"beyond the end", 99, 10, 40, 10, 7, 3},
		{"two rows at the start", 0, 2, 9, 2, 0, 1},
		{"two rows in the middle", 3, 2, 9, 2, 0, 1},
		{"two rows at the end", 7, 2, 9, 2, 1, 1},
		{"one row", 4, 1, 9, 1, 0, 1},
		{"all in sight", 0, 10, 10, 10, 0, 10},
	} {
		top, size := scrollbar{at: tt.at, shown: tt.shown, total: tt.total}.thumb(tt.height)
		if top != tt.top || size != tt.size {
			t.Errorf("%s: thumb at %d of %d rows, want %d of %d", tt.name, top, size, tt.top, tt.size)
		}
	}
}

// Wherever the thumb is put, the content that belongs there draws it at the same place.
func TestThumbStandsWhereItIsPut(t *testing.T) {
	for height := 1; height <= 30; height++ {
		for _, total := range []int{height + 1, height + 2, 2*height + 1, 7*height + 3, 100000} {
			b := scrollbar{shown: height, total: total}
			_, size := b.thumb(height)
			for top := range height - size + 1 {
				b.at = b.place(top, height)
				if got, _ := b.thumb(height); got != top {
					t.Fatalf("height %d, total %d: put at %d, drawn at %d", height, total, top, got)
				}
			}
			if b.at = b.place(height-size, height); height > 1 && b.at != b.last() {
				t.Errorf("height %d, total %d: the end of the track is place %d of %d", height, total, b.at, b.last())
			}
			if height > 1 && (b.place(-5, height) != 0 || b.place(height+5, height) != b.last()) {
				t.Errorf("height %d, total %d: a thumb beyond the track does not stop", height, total)
			}
		}
	}
}

func TestScrollBarReadsWithoutColour(t *testing.T) {
	for name, st := range looks(t) {
		s := newBarScreen(t, func() (string, []Target) { return longList(t, 20, nil).View(st, 60, 12) })
		want := "▐▐▐▐▐▕▕▕▕▕"
		if st.Charset() != CharsetUnicode {
			want = "#####|||||"
		}
		if got := s.column(); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
		// Where there are colours or attributes, the thumb is lighter than the track.
		cells := []string{"", ""}
		st.drawBars(cells, []Target{(scrollbar{part: &List{}, shown: 1, total: 2}).target(Rect{Width: 1, Height: 2}, "")})
		if st.Profile() != ProfileNone && strings.Replace(cells[0], want[:len(want)/10], want[len(want)-len(want)/10:], 1) == cells[1] {
			t.Errorf("%s: the thumb looks like the track: %q", name, cells)
		}
	}
}

func TestListShowsTheBarOnlyWhereRowsDoNotFit(t *testing.T) {
	st := looks(t)["noneascii"]
	for _, n := range []int{0, 1, 5, 9, 10, 11, 40} {
		for h := 1; h <= 16; h++ {
			for _, w := range []int{1, 2, 3, 5, 20, 60} {
				l := longList(t, n, nil)
				view, targets := l.View(st, w, h)
				rows := strings.Split(view, "\n")
				if len(rows) != h {
					t.Fatalf("%d entries in %dx%d: %d rows", n, w, h, len(rows))
				}
				for _, r := range rows {
					if lipgloss.Width(r) != w {
						t.Fatalf("%d entries in %dx%d: a row of %d cells: %q", n, w, h, lipgloss.Width(r), r)
					}
				}
				bar := slices.ContainsFunc(targets, func(tg Target) bool { return tg.bar.part != nil })
				if want := len(l.drawn.rows) < n && w > 1; bar != want {
					t.Errorf("%d entries in %dx%d, %d in sight: bar %v", n, w, h, len(l.drawn.rows), bar)
				}
			}
		}
	}
}

// hasBar reports whether one of targets is a scroll bar.
func hasBar(targets []Target) bool {
	return slices.ContainsFunc(targets, func(tg Target) bool { return tg.bar.part != nil })
}

// barIn is the last scroll bar of targets.
func barIn(t *testing.T, targets []Target) scrollbar {
	t.Helper()
	for _, tg := range slices.Backward(targets) {
		if tg.bar.part != nil {
			return tg.bar
		}
	}
	t.Fatal("no scroll bar")
	return scrollbar{}
}

// sameText compares rows but for the last column, where the bar stands.
func sameText(t *testing.T, what string, got, want []string) {
	t.Helper()
	for i := range min(len(got), len(want)) {
		if g, w := ansi.Cut(got[i], 0, 29), ansi.Cut(want[i], 0, 29); g != w {
			t.Errorf("%s: row %d is %q, was %q", what, i, g, w)
		}
	}
}

// The bar comes with a new entry, a lower window, the end of a filter and an opened group, and the text beside it
// stays where it was.
func TestListTextStaysWhereTheBarComesAndGoes(t *testing.T) {
	st := looks(t)["noneascii"]
	draw := func(l *List, height int, bar bool) []string {
		t.Helper()
		view, targets := l.View(st, 30, height)
		if hasBar(targets) != bar {
			t.Fatalf("bar %v in\n%s", !bar, view)
		}
		return strings.Split(view, "\n")
	}
	l := longList(t, 10, nil)
	fits := draw(l, 12, false)
	sameText(t, "one row lower", draw(l, 11, true), fits[:11])
	if err := l.SetItems(manyItems(11)); err != nil {
		t.Fatal(err)
	}
	sameText(t, "one entry more", draw(l, 12, true), fits)
	l.SetFilter("plant00")
	sameText(t, "filtered", draw(l, 13, false)[1:], fits[:2])
	l.SetFilter("")

	l.SetGrouped(true)
	open := draw(l, 12, true)
	keysTo(l, "home", "left")
	sameText(t, "folded", draw(l, 12, false)[:2], open[:2])
}

// The same for a text that wraps: a line exactly as wide as the room, and one that wraps.
func TestTextStaysWhereTheBarComesAndGoes(t *testing.T) {
	st := looks(t)["noneascii"]
	for _, wrap := range []bool{false, true} {
		v := newText(t, TextViewSpec{Wrap: wrap}, i18n.English)
		draw := func(height int, bar bool) []string {
			t.Helper()
			view, targets := v.View(st, 30, height)
			if hasBar(targets) != bar {
				t.Fatalf("wrap %v: bar %v in\n%s", wrap, !bar, view)
			}
			rows := strings.Split(view, "\n")
			return rows[:len(rows)-1] // without the status row
		}
		text := strings.Repeat("x", 27) + "\n" + strings.Repeat("y", 28) + "\nshort"
		rows := 3
		if wrap {
			rows = 4
		}
		v.SetText(text, nil)
		fits := draw(rows+1, false)
		sameText(t, "one row lower", draw(rows, true), fits[:rows-1])
		v.SetText(text+"\nmore", nil)
		sameText(t, "one line more", draw(rows+1, true), fits)
	}
}

func TestPressOnTheTrackJumpsAndTheThumbFollowsThePointer(t *testing.T) {
	st := looks(t)["noneascii"]
	l := longList(t, 100, nil)
	keysTo(l, "down", "down")
	s := newBarScreen(t, func() (string, []Target) { return l.View(st, 60, 22) })
	b, _ := s.bar()
	x, first, last := b.Rect.X, b.Rect.Y, b.Rect.Y+b.Rect.Height-1
	if from, to := s.thumb(); x != 59 || b.Rect.Height != 20 || from != first || to != first+3 {
		t.Fatalf("bar %+v, thumb %d-%d", b.Rect, from, to)
	}
	// A press on the thumb moves nothing, and the release neither.
	s.press(x, first+1)
	s.release(x, first+1)
	if l.offset != 0 || markOf(l) != "plant002" {
		t.Fatalf("a press on the thumb scrolled to %d, mark %s", l.offset, markOf(l))
	}
	// A press on the track brings the thumb under the pointer, and the marked row keeps its line.
	if r := s.press(x, first+10); !r.Handled || r.Zone != ZoneRows || r.Action != "" {
		t.Errorf("the press reports %+v", r)
	}
	if from, to := s.thumb(); from != first+8 || to != first+11 || l.offset != 40 || markOf(l) != "plant042" {
		t.Errorf("thumb %d-%d, first row %d, mark %s", from, to, l.offset, markOf(l))
	}
	// The thumb stays under the pointer at the same cell of it, also where the pointer leaves the bar sideways.
	for i, y := range []int{first + 11, first + 15, first + 6, first + 5} {
		s.move(x-10*i, y)
		if from, _ := s.thumb(); from != y-2 {
			t.Errorf("pointer at %d, thumb from %d", y, from)
		}
	}
	// Beyond the ends it stops, and comes back to the pointer.
	s.move(x, last+30)
	if _, to := s.thumb(); to != last || l.offset != 80 || markOf(l) != "plant082" {
		t.Errorf("beyond the end: thumb to %d, first row %d, mark %s", to, l.offset, markOf(l))
	}
	s.move(200, -5)
	if from, _ := s.thumb(); from != first || l.offset != 0 || markOf(l) != "plant002" {
		t.Errorf("beyond the start: thumb from %d, first row %d, mark %s", from, l.offset, markOf(l))
	}
	s.move(x, first+9)
	if from, _ := s.thumb(); from != first+7 {
		t.Errorf("back on the track: thumb from %d", from)
	}
	// The release anywhere ends it.
	s.release(0, first+9)
	at := l.offset
	s.move(x, last)
	if l.offset != at {
		t.Errorf("the thumb follows after the release: %d", l.offset)
	}
	// The first and the last cell of the track are the ends.
	s.press(x, last)
	s.release(x, last)
	if l.offset != 80 {
		t.Errorf("a press on the last cell shows from %d", l.offset)
	}
	s.press(x, first)
	s.release(x, first)
	if l.offset != 0 {
		t.Errorf("a press on the first cell shows from %d", l.offset)
	}
}

func TestADragEndsWithItsBar(t *testing.T) {
	st := looks(t)["noneascii"]
	l := longList(t, 100, nil)
	s := newBarScreen(t, func() (string, []Target) { return l.View(st, 60, 22) })
	b, _ := s.bar()
	x, y := b.Rect.X, b.Rect.Y
	s.press(x, y)
	s.move(x, y+5)
	if l.offset == 0 {
		t.Fatal("the drag does not scroll")
	}
	// The list gets shorter under the button and long again.
	l.SetFilter("plant001")
	s.show()
	l.SetFilter("")
	s.show()
	at := l.offset
	s.move(x, y+9)
	if l.offset != at {
		t.Error("the drag outlives its bar")
	}
	s.press(x, y)
	s.enabled = false
	s.show()
	s.enabled = true
	s.show()
	s.move(x, y+9)
	if l.offset != 0 {
		t.Error("the drag outlives a mouse switched off")
	}
	// The press of another button ends it too.
	s.press(x, y)
	s.send(tea.MouseClickMsg{X: 3, Y: y, Button: tea.MouseRight})
	s.move(x, y+9)
	if l.offset != 0 {
		t.Error("the drag outlives another button")
	}
	// While rows come in, it goes on with the bar as it is now.
	s.press(x, y)
	if err := l.SetItems(manyItems(500)); err != nil {
		t.Fatal(err)
	}
	s.show()
	s.move(x, y+100)
	if l.offset != 480 {
		t.Errorf("with more rows the end shows from %d", l.offset)
	}
}

func TestTheBarOnlyActsWithTheMouseOn(t *testing.T) {
	st := looks(t)["noneascii"]
	l := longList(t, 100, nil)
	s := newBarScreen(t, func() (string, []Target) { return l.View(st, 60, 22) })
	drawn := s.column()
	s.enabled = false
	s.show()
	if s.column() != drawn || !strings.Contains(drawn, "#") {
		t.Errorf("without the mouse the bar is %q", s.column())
	}
	b, _ := s.bar()
	if r := s.press(b.Rect.X, b.Rect.Y+15); r != (MouseResult{}) || l.offset != 0 {
		t.Errorf("a press reports %+v and shows from %d", r, l.offset)
	}
	s.move(b.Rect.X, b.Rect.Y+18)
	if l.offset != 0 {
		t.Error("a drag scrolls")
	}
	// Without Clicks nothing remembers the press, so a click jumps and a drag does nothing.
	s.enabled, s.clicks = true, nil
	s.show()
	s.press(b.Rect.X, b.Rect.Y+10)
	at := l.offset
	s.move(b.Rect.X, b.Rect.Y+18)
	if at == 0 || l.offset != at {
		t.Errorf("without Clicks: %d, then %d", at, l.offset)
	}
	// A look at the target is no press.
	s.mouse.Hit(b.Rect.X, b.Rect.Y+1)
	if l.offset != at {
		t.Error("a look scrolls")
	}
}

func TestTheBarIsNoTextAndNoRow(t *testing.T) {
	st := looks(t)["noneascii"]
	l := longList(t, 100, func(s *ListSpec) { s.ClickOpens = true })
	s := newBarScreen(t, func() (string, []Target) { return l.View(st, 60, 22) })
	b, _ := s.bar()
	var sel TextSelection
	if text, ok := drag(&sel, s.mouse, b.Rect.X, b.Rect.Y+5, 3, b.Rect.Y+9); ok || sel.Holds() || sel.Active() {
		t.Errorf("a selection starts on the bar: %q", text)
	}
	for range 2 {
		if open, _ := l.Click(s.press(b.Rect.X, b.Rect.Y+5)); open != "" {
			t.Errorf("a click on the bar opens %q", open)
		}
	}
	if r := s.send(tea.MouseWheelMsg{X: b.Rect.X, Y: b.Rect.Y + 5, Button: tea.MouseWheelDown}); r.Zone != ZoneRows || r.WheelSteps != 1 {
		t.Errorf("the wheel over the bar reports %+v", r)
	}
}

func TestListModalPutsTheBarIntoItsFrame(t *testing.T) {
	st := looks(t)["noneascii"]
	l := newModalList(t, st, 40, nil)
	fits := newModalList(t, st, 5, nil)
	overlay := func(l *List) func() (string, []Target) {
		return func() (string, []Target) {
			view, targets, ok := l.Overlay(st, sampleScreen(100, 24), 100, 24, Rect{Width: 100, Height: 24})
			if !ok {
				t.Fatal("no room")
			}
			return view, targets
		}
	}
	if _, ok := newBarScreen(t, overlay(fits)).bar(); ok {
		t.Error("a modal whose rows fit has a bar")
	}
	s := newBarScreen(t, overlay(l))
	b, ok := s.bar()
	if !ok || strings.Trim(s.column(), "#|") != "" || !strings.HasPrefix(s.column(), "#") {
		t.Fatalf("bar %q", s.column())
	}
	if frame := ansi.Cut(s.rows[b.Rect.Y], b.Rect.X+1, b.Rect.X+2); frame != "|" {
		t.Errorf("right of the bar stands %q", frame)
	}
	s.press(b.Rect.X, b.Rect.Y)
	s.move(0, 99)
	if l.offset != len(l.rows)-l.page || !strings.HasSuffix(s.column(), "#") {
		t.Errorf("dragged to %d, bar %q", l.offset, s.column())
	}
}

func TestTheBarOfAWindowActsAloneAndEndsWithIt(t *testing.T) {
	a := newWindowApp(t, 100, 24)
	a.clicks = slowClicks()
	open := func() *List {
		l := newModalList(t, looks(t)["noneascii"], 40, func(s *ListSpec) {
			s.Search, s.Keys.Search = SearchNone, ""
			s.Keys.Back, s.Buttons = ActionBack, nil
		})
		return l
	}
	below, top := open(), open()
	// The lists read the keys of their own table; here only the mouse counts.
	a.stack.OpenList(below, func(ItemID, ActionID) (tea.Cmd, bool) { return nil, true })
	a.draw()
	bar, ok := a.mouse.barOf(below)
	if !ok {
		t.Fatal("the window has no bar")
	}
	x, y := bar.Rect.X, bar.Rect.Y
	a.send(click(x, y), tea.MouseMotionMsg{X: 2, Y: y + 3, Button: tea.MouseLeft})
	at := below.offset
	if at == 0 {
		t.Fatal("a drag in a window does not scroll")
	}
	// A second window over the first takes the drag from it.
	w := a.stack.OpenList(top, func(ItemID, ActionID) (tea.Cmd, bool) { return nil, true })
	a.draw()
	a.send(tea.MouseMotionMsg{X: x, Y: y + 6, Button: tea.MouseLeft})
	if below.offset != at || top.offset != 0 {
		t.Errorf("under a window the drag goes on: %d, %d", below.offset, top.offset)
	}
	a.send(click(x, y), tea.MouseMotionMsg{X: x, Y: y + 6, Button: tea.MouseLeft}, tea.MouseReleaseMsg{X: x, Y: y + 6, Button: tea.MouseLeft})
	if below.offset != at || top.offset == 0 {
		t.Errorf("the top window does not take the drag: %d, %d", below.offset, top.offset)
	}
	w.Close()
	a.draw()
	a.send(tea.MouseMotionMsg{X: x, Y: y, Button: tea.MouseLeft})
	if below.offset != at || a.behind != 0 {
		t.Errorf("after the window: %d, %d events behind", below.offset, a.behind)
	}
}

func TestFileBrowserBarLeavesTheMarkUnchosen(t *testing.T) {
	var names []string
	for i := range 40 {
		names = append(names, fmt.Sprintf("bed%02d", i))
	}
	b, load := reloading(t, names...)
	if _, err := b.SetEntries(load, named(slices.Delete(slices.Clone(names), 1, 2)...)); err != nil {
		t.Fatal(err)
	}
	if _, gone := b.Vanished(); !gone {
		t.Fatal("no entry vanished")
	}
	st := looks(t)["noneascii"]
	s := newBarScreen(t, func() (string, []Target) { return b.View(st, 60, 20) })
	tg, _ := s.bar()
	s.press(tg.Rect.X, tg.Rect.Y+tg.Rect.Height-1)
	if _, gone := b.Vanished(); !gone || b.list.offset == 0 {
		t.Errorf("vanished %v, first row %d", gone, b.list.offset)
	}
}

func TestValueListBarScrollsAndKeepsTheListOpen(t *testing.T) {
	st := looks(t)["noneascii"]
	b, _ := longBar(t, i18n.English, pagedKeys())
	keysTo2(b, "enter")
	s := newBarScreen(t, func() (string, []Target) { return b.ValueList(st, 60, 24) })
	tg, ok := s.bar()
	if !ok || s.column() != "|||###||" {
		t.Fatalf("bar %q in\n%s", s.column(), strings.Join(s.rows, "\n"))
	}
	if _, handled := b.Click(s.press(tg.Rect.X, tg.Rect.Y)); !handled || !b.Open() || b.values.offset != 0 || b.Value("city") != "v15" {
		t.Errorf("a click on the bar: open %v, first value %d, value %q", b.Open(), b.values.offset, b.Value("city"))
	}
	if id := b.fields[0].Options[b.choice].ID; id != "v15" {
		t.Errorf("the bar moved the cursor to %s", id)
	}
	s.move(0, 50)
	if id := b.fields[0].Options[b.choice].ID; b.values.offset != 13 || id != "v15" || s.column() != "|||||###" {
		t.Errorf("at the end: first value %d, cursor %s, bar %q", b.values.offset, id, s.column())
	}
	// A search with few matches needs no bar, and the panel keeps its width.
	width := lipgloss.Width(s.rows[0])
	typeBar(b, "value 05")
	s.show()
	if _, ok := s.bar(); ok || lipgloss.Width(s.rows[0]) != width {
		t.Errorf("one match:\n%s", strings.Join(s.rows, "\n"))
	}
	s.move(0, 2)
	b.scrollTo(3)
	if id := b.fields[0].Options[b.choice].ID; id != "v05" {
		t.Errorf("the cursor left the match for %s", id)
	}
	b.Blur()
	b.scrollTo(3)
}

func TestTextViewShowsTheBarOnlyWhereTheTextDoesNotFit(t *testing.T) {
	st := looks(t)["noneascii"]
	for _, wrap := range []bool{false, true} {
		for _, n := range []int{0, 1, 5, 6, 40} {
			for h := 1; h <= 8; h++ {
				for _, w := range []int{1, 2, 3, 7, 30} {
					v := newText(t, TextViewSpec{Wrap: wrap, Numbers: true}, i18n.English)
					v.SetText(textNumbered(n), nil)
					view, targets := v.View(st, w, h)
					for _, r := range strings.Split(view, "\n") {
						if lipgloss.Width(r) != w {
							t.Fatalf("wrap %v, %d lines in %dx%d: a row of %d cells", wrap, n, w, h, lipgloss.Width(r))
						}
					}
					bar := slices.ContainsFunc(targets, func(tg Target) bool { return tg.bar.part != nil })
					fits := n <= v.body
					if wrap {
						rows := 0
						for _, ln := range v.lines {
							cells, _ := v.bodyCells(ln)
							rows += len(wrapRanges(runesOf(cells), v.geometry().text))
						}
						fits = rows <= v.body
					}
					if bar == fits && w > 1 || bar && w == 1 {
						t.Errorf("wrap %v, %d lines in %dx%d: bar %v", wrap, n, w, h, bar)
					}
				}
			}
		}
	}
}

// One wrapped line higher than the view scrolls by its rows to its end, by key, wheel and bar.
func TestTextViewScrollsThroughALineHigherThanItself(t *testing.T) {
	st := looks(t)["noneascii"]
	v := newText(t, TextViewSpec{Wrap: true, Numbers: true}, i18n.English)
	var text strings.Builder
	for i := range 100 {
		fmt.Fprintf(&text, "part%03d ", i)
	}
	v.SetText(text.String(), nil)
	s := newBarScreen(t, func() (string, []Target) { return v.View(st, 13, 11) })
	key := func(names ...string) {
		for _, n := range names {
			v.Act(ActionID(n))
		}
		s.show()
	}
	if !strings.HasPrefix(s.rows[0], "  part000 ") {
		t.Fatalf("starts with %q", s.rows[0])
	}
	total := v.rowsAbove(1)
	if total <= 11 || !strings.HasPrefix(s.column(), "#") {
		t.Fatalf("%d rows, bar %q", total, s.column())
	}
	v.Wheel(1)
	s.show()
	if v.topRow() != WheelTextLines {
		t.Errorf("a notch shows from row %d", v.topRow())
	}
	key("up", "down", "down", "pagedown")
	if v.topRow() != WheelTextLines+1+9 {
		t.Errorf("the keys show from row %d", v.topRow())
	}
	b, _ := s.bar()
	s.press(b.Rect.X, b.Rect.Height-1)
	if v.topRow() != total-10 || !strings.Contains(s.rows[9], "099") || !strings.HasSuffix(s.column(), "#") {
		t.Errorf("the end of the bar shows from row %d of %d:\n%s", v.topRow(), total, strings.Join(s.rows, "\n"))
	}
	s.move(b.Rect.X, 0)
	s.release(b.Rect.X, 0)
	if v.topRow() != 0 {
		t.Errorf("the start of the bar shows from row %d", v.topRow())
	}
	// A selection on a row in the middle of the line takes the characters that stand there.
	v.scrollTo(20)
	s.show()
	want := strings.TrimSpace(s.rows[0][2:12])
	var sel TextSelection
	if got, ok := drag(&sel, s.mouse, 0, 0, 11, 0); !ok || strings.TrimSpace(got) != want {
		t.Errorf("selected %q, the row is %q", got, want)
	}
	// Without wrapping there is one row, and with it again the view still draws.
	key(string(ActionLogWrap))
	if _, ok := s.bar(); ok || v.topRow() != 0 {
		t.Errorf("one clipped line: bar %v, row %d", ok, v.topRow())
	}
}

// The rows counted without drawing are those drawn, whatever the characters, the marks and the masks.
func TestTextViewCountsTheRowsItDraws(t *testing.T) {
	st := looks(t)["dark"]
	text := strings.Join([]string{"", "plain", strings.Repeat("a", 60), strings.Repeat("gr\u00fc\u00df ", 9), strings.Repeat("\u82b1", 21),
		"tab\tand \x1b[31m control", "e\u0301" + strings.Repeat("e\u0301", 20), "secret " + strings.Repeat("s", 40), "bad \xff\xfe bytes",
		strings.Repeat("c", 200)}, "\n")
	spans := make([][]TextSpan, 8)
	spans[7] = []TextSpan{{Start: 7, End: 47, Masked: true}}
	v := newText(t, TextViewSpec{Wrap: true, MaxLineRunes: 70}, i18n.English)
	v.SetText(text, spans)
	for _, revealed := range []bool{false, true, false} {
		v.SetRevealed(revealed)
		for w := 1; w <= 40; w++ {
			v.View(st, w, 5)
			for i, ln := range v.lines {
				want := len(v.rows(ln, i, v.geometry(), st))
				if got := v.rowsAbove(i+1) - v.rowsAbove(i); got != want {
					t.Errorf("width %d, line %d: %d rows counted, %d drawn", w, i, got, want)
				}
			}
		}
	}
}

func TestTextViewCountsRowsOnceForAWidth(t *testing.T) {
	st := looks(t)["noneascii"]
	v := newText(t, TextViewSpec{Wrap: true}, i18n.English)
	v.SetText(textNumbered(1000), nil)
	v.View(st, 30, 10)
	counted := &v.above[0]
	v.Wheel(5)
	v.View(st, 30, 20)
	if &v.above[0] != counted {
		t.Error("a drawing at the same width counts again")
	}
	v.View(st, 9, 20)
	if v.rowsAbove(1000) != 2000 || &v.above[0] == counted {
		t.Errorf("another width keeps the count: %d rows", v.rowsAbove(1000))
	}
}

func TestTextViewBarByMouse(t *testing.T) {
	st := looks(t)["noneascii"]
	v := newText(t, TextViewSpec{}, i18n.English)
	v.SetText(textNumbered(100), nil)
	s := newBarScreen(t, func() (string, []Target) { return v.View(st, 40, 21) })
	b, _ := s.bar()
	s.press(b.Rect.X, 10)
	if from, to := s.thumb(); from > 10 || to < 10 || v.top != 40 {
		t.Errorf("thumb %d-%d, first line %d", from, to, v.top)
	}
	s.move(0, 90)
	if v.top != 80 || !strings.Contains(s.rows[19], "row 100") || !strings.HasSuffix(s.column(), "#") {
		t.Errorf("at the end from line %d:\n%s", v.top, strings.Join(s.rows, "\n"))
	}
	s.release(0, -3)
	if v.top != 0 {
		t.Errorf("released above: first line %d", v.top)
	}
	var sel TextSelection
	if _, ok := drag(&sel, s.mouse, b.Rect.X, 3, 2, 6); ok {
		t.Error("a selection starts on the bar")
	}
	v.scrollTo(1000)
	if v.top != 80 {
		t.Errorf("beyond the end: first line %d", v.top)
	}
}
