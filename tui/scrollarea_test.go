package tui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func newScrollArea(t *testing.T) *ScrollArea {
	t.Helper()
	keys, err := NewKeymap(sampleActions(), CharsetUnicode)
	if err != nil {
		t.Fatal(err)
	}
	a, err := NewScrollArea(ScrollAreaSpec{Keys: ScrollAreaKeys{Up: "up", Down: "down", PageUp: "pageup",
		PageDown: "pagedown", First: "first", Last: "last"}}, keys)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func areaRows(n int) []string {
	rows := make([]string, n)
	for i := range rows {
		rows[i] = fmt.Sprintf("row %d", i)
	}
	return rows
}

// areaText is the drawn rows without escape sequences and trailing blanks.
func areaText(view string) []string {
	rows := strings.Split(ansi.Strip(view), "\n")
	for i := range rows {
		rows[i] = strings.TrimRight(rows[i], " ")
	}
	return rows
}

func TestScrollAreaRejectsBadKeys(t *testing.T) {
	keys, err := NewKeymap(sampleActions(), CharsetUnicode)
	if err != nil {
		t.Fatal(err)
	}
	for name, k := range map[string]ScrollAreaKeys{
		"none": {}, "no down": {Up: "up"}, "unknown": {Up: "up", Down: "nothing"}, "twice": {Up: "up", Down: "up"},
	} {
		if _, err := NewScrollArea(ScrollAreaSpec{Keys: k}, keys); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := NewScrollArea(ScrollAreaSpec{Keys: ScrollAreaKeys{Up: "up", Down: "down"}}, nil); err == nil {
		t.Error("no key table accepted")
	}
}

func TestScrollAreaKeysAndWheel(t *testing.T) {
	a := newScrollArea(t)
	st := looks(t)["noneascii"]
	if a.Act("down") || a.Act("last") {
		t.Error("an area never drawn scrolls")
	}
	draw := func() []string {
		view, _ := a.View(st, areaRows(20), nil, 12, 5)
		return areaText(view)
	}
	draw()
	if a.Update(tea.KeyPressMsg{Code: tea.KeyUp}) {
		t.Error("up at the top is taken")
	}
	for _, step := range []struct {
		key  rune
		want int
	}{{tea.KeyDown, 1}, {tea.KeyPgDown, 5}, {tea.KeyEnd, 15}, {tea.KeyPgUp, 11}, {tea.KeyUp, 10}, {tea.KeyHome, 0}} {
		if !a.Update(tea.KeyPressMsg{Code: step.key}) || a.Offset() != step.want {
			t.Errorf("key %q: at %d, want %d", tea.KeyPressMsg{Code: step.key}, a.Offset(), step.want)
		}
		if rows := draw(); !strings.HasPrefix(rows[0], fmt.Sprintf("row %d ", step.want)) {
			t.Errorf("key %q: the first row is %q", tea.KeyPressMsg{Code: step.key}, rows[0])
		}
	}
	a.Act("last")
	if a.Update(tea.KeyPressMsg{Code: tea.KeyDown}) {
		t.Error("down at the end is taken")
	}
	a.Wheel(-1)
	if a.Offset() != 15-WheelTextLines {
		t.Errorf("wheel: at %d", a.Offset())
	}
	a.Wheel(100)
	if a.Offset() != 15 {
		t.Errorf("wheel past the end: at %d", a.Offset())
	}
}

func TestScrollAreaBarAtStartMiddleAndEnd(t *testing.T) {
	a := newScrollArea(t)
	for at, want := range map[int]string{0: "##|||", 7: "||##|", 1000: "|||##"} {
		a.SetOffset(at)
		view, targets := a.View(looks(t)["noneascii"], areaRows(15), nil, 12, 5)
		bar := ""
		for _, row := range strings.Split(ansi.Strip(view), "\n") {
			bar += row[len(row)-1:]
		}
		if bar != want {
			t.Errorf("at %d: the bar is %q, want %q", at, bar, want)
		}
		if a.Offset() != min(at, 10) || !slices.ContainsFunc(targets, func(x Target) bool { return x.bar.part != nil }) {
			t.Errorf("at %d: offset %d, targets %+v", at, a.Offset(), targets)
		}
	}
}

func TestScrollAreaContentThatFitsShrinksAndIsLong(t *testing.T) {
	a := newScrollArea(t)
	st := looks(t)["noneascii"]
	noBar := func(name string, n int) {
		t.Helper()
		view, targets := a.View(st, areaRows(n), nil, 12, 5)
		if strings.ContainsAny(view, "|#") || slices.ContainsFunc(targets, func(x Target) bool { return x.bar.part != nil }) {
			t.Errorf("%s: a bar in\n%s", name, view)
		}
		if a.Offset() != 0 {
			t.Errorf("%s: at %d", name, a.Offset())
		}
	}
	noBar("fits exactly", 5)
	a.View(st, areaRows(100000), nil, 12, 5)
	a.Act("last")
	if view, _ := a.View(st, areaRows(100000), nil, 12, 5); a.Offset() != 99995 || !strings.HasPrefix(areaText(view)[4], "row 99999 ") {
		t.Errorf("very long: at %d\n%s", a.Offset(), view)
	}
	a.View(st, areaRows(8), nil, 12, 5)
	if a.Offset() != 3 {
		t.Errorf("shorter content: at %d", a.Offset())
	}
	noBar("shorter than the area", 2)
	noBar("empty", 0)
}

func TestScrollAreaShowAndSetOffset(t *testing.T) {
	st := looks(t)["noneascii"]
	a := newScrollArea(t)
	a.Show(12)
	a.View(st, areaRows(20), nil, 12, 5)
	if a.Offset() != 8 {
		t.Errorf("show before the first drawing: at %d", a.Offset())
	}
	for _, tt := range []struct{ line, rows, want int }{
		{10, 20, 8}, {3, 20, 3}, {99, 20, 15}, {-4, 20, 0}, {30, 40, 26}, {35, 9, 4},
	} {
		a.Show(tt.line)
		a.View(st, areaRows(tt.rows), nil, 12, 5)
		if a.Offset() != tt.want {
			t.Errorf("show %d of %d: at %d, want %d", tt.line, tt.rows, a.Offset(), tt.want)
		}
	}
	a.SetOffset(-3)
	if a.Offset() != 0 {
		t.Errorf("negative offset: %d", a.Offset())
	}
	b := newScrollArea(t)
	b.SetOffset(50)
	b.View(st, areaRows(20), nil, 0, 0)
	b.View(st, areaRows(20), nil, 12, 5)
	if b.Offset() != 15 {
		t.Errorf("set before the first drawing: at %d", b.Offset())
	}
}

func TestScrollAreaCutsTargetsToTheView(t *testing.T) {
	a := newScrollArea(t)
	a.SetOffset(5)
	at := func(x, y, w, h int, item string) Target {
		return Target{Rect: Rect{X: x, Y: y, Width: w, Height: h}, Zone: ZoneRows, Item: item}
	}
	_, got := a.View(looks(t)["noneascii"], areaRows(20), []Target{
		at(0, 4, 3, 1, "above"), at(0, 3, 3, 3, "top"), at(2, 5, 4, 1, "first"), at(8, 9, 10, 1, "wide"),
		at(0, 8, 3, 5, "bottom"), at(0, 10, 3, 1, "below"), at(11, 6, 3, 1, "bar column"), at(20, 6, 3, 1, "right"),
		at(-2, 6, 4, 1, "left"), at(0, 6, 0, 1, "narrow"), at(0, 6, 1, 0, "flat"),
	}, 12, 5)
	var items []Target
	for _, x := range got {
		if x.Item != "" && x.bar.part == nil {
			items = append(items, x)
		}
	}
	want := []Target{at(0, 0, 3, 1, "top"), at(2, 0, 4, 1, "first"), at(8, 4, 3, 1, "wide"),
		at(0, 3, 3, 2, "bottom"), at(0, 1, 2, 1, "left")}
	if len(items) != len(want) {
		t.Fatalf("targets %+v", items)
	}
	for i := range want {
		if items[i].Item != want[i].Item || items[i].Rect != want[i].Rect {
			t.Errorf("target %q at %+v, want %q at %+v", items[i].Item, items[i].Rect, want[i].Item, want[i].Rect)
		}
	}
}

// Text the application draws with a part of the kit stays selectable where its first rows are out of sight.
func TestScrollAreaSelectionOfACutText(t *testing.T) {
	c, err := NewCollapsible(Section{ID: "s", Title: "Title", Lines: []string{"alpha", "bravo", "charlie", "delta"}})
	if err != nil {
		t.Fatal(err)
	}
	st := looks(t)["noneascii"]
	a := newScrollArea(t)
	a.SetOffset(2)
	lines, targets := c.Rows(st, a.ContentWidth(20), false)
	_, targets = a.View(st, lines, targets, 20, 2)
	m := NewMouseMap(targets, true, slowClicks())
	var s TextSelection
	s.Mouse(m, click(4, 0))
	s.Mouse(m, tea.MouseMotionMsg{X: 8, Y: 0, Button: tea.MouseLeft})
	if text, ok := s.Mouse(m, tea.MouseReleaseMsg{X: 8, Y: 0, Button: tea.MouseLeft}); !ok || text != "bravo" {
		t.Errorf("selected %q, %v", text, ok)
	}
	bar := Target{}
	for _, x := range targets {
		if x.bar.part != nil {
			bar = x
		}
	}
	s.Mouse(m, click(bar.Rect.X, 1))
	if s.Holds() {
		t.Error("a selection starts on the bar")
	}
}

func TestScrollAreaBarClickAndDrag(t *testing.T) {
	a := newScrollArea(t)
	st := looks(t)["noneascii"]
	// A target of the application over the whole width must not take the bar's cell.
	rows := []Target{{Rect: Rect{Width: 30, Height: 100}, Zone: ZoneRows, Item: "all"}}
	s := newBarScreen(t, func() (string, []Target) { return a.View(st, areaRows(100), rows, 20, 10) })
	bar, _ := s.bar()
	if r := s.press(bar.Rect.X, 9); r.Item != scrollRef || a.Offset() != 90 {
		t.Errorf("a press at the end of the track: %+v, at %d", r, a.Offset())
	}
	s.move(0, 0)
	if a.Offset() != 0 {
		t.Errorf("dragged to the top: at %d", a.Offset())
	}
	s.move(0, 30)
	s.release(0, 30)
	if a.Offset() != 90 {
		t.Errorf("dragged below: at %d", a.Offset())
	}
	s.enabled = false
	s.show()
	s.press(bar.Rect.X, 0)
	if a.Offset() != 90 || !strings.HasSuffix(s.rows[9], "#") {
		t.Errorf("without the mouse: at %d, %q", a.Offset(), s.rows[9])
	}
}

func TestScrollAreaKeepsTheWidth(t *testing.T) {
	a := newScrollArea(t)
	st := looks(t)["dark"]
	long := []string{st.Render(StyleTitle, strings.Repeat("x", 40)), "界界界界界界", "a\nb", ""}
	for _, width := range []int{0, 1, 2, 10, 11} {
		short, _ := a.View(st, long, nil, width, 6)
		scrolled, _ := a.View(st, append(slices.Clone(long), areaRows(20)...), nil, width, 6)
		inner := a.ContentWidth(width)
		for i, row := range strings.Split(short, "\n")[:4] {
			with := strings.Split(scrolled, "\n")[i]
			if lipgloss.Width(row) != width || lipgloss.Width(with) != width {
				t.Fatalf("width %d, row %d: %q and %q", width, i, row, with)
			}
			if got, want := ansi.Strip(ansi.Cut(with, 0, inner)), ansi.Strip(ansi.Cut(row, 0, inner)); got != want {
				t.Errorf("width %d, row %d: %q with a bar, %q without", width, i, got, want)
			}
		}
	}
}
