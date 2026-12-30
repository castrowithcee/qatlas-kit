package tui

import (
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

const boxSample = "Intro\n\n- [ ] weed\n- [x] water\n\n> - [X] quoted\n\n1. [ ] first\n2. [ ] second\n\n- top\n  - [ ] nested\n\nEnd"

// cellOf is the screen cell of the first character of shown, dx cells further on.
func (e *Editor) cellOf(t testing.TB, w, h int, shown string, dx int) (int, int) {
	t.Helper()
	for y, r := range strings.Split(e.shows(t, w, h), "\n") {
		if i := strings.Index(r, shown); i >= 0 {
			return len([]rune(r[:i])) + dx, y
		}
	}
	t.Fatalf("%q is not shown in\n%s", shown, e.shows(t, w, h))
	return 0, 0
}

// tickAt clicks the cell of shown, dx cells further on.
func (e *Editor) tickAt(t testing.TB, w, h int, shown string, dx int) {
	t.Helper()
	x, y := e.cellOf(t, w, h, shown, dx)
	e.clickAt(t, e.mouseMap(t, w, h, nil), x, y, 0)
}

func TestEditorTicksABox(t *testing.T) {
	for _, brk := range []string{"\n", "\r\n"} {
		text := strings.ReplaceAll(boxSample, "\n", brk)
		for _, tt := range []struct {
			shown, from, to string
		}{
			{"[ ] weed", "[ ] weed", "[x] weed"},
			{"[x] water", "[x] water", "[ ] water"},
			{"[x] quoted", "[X] quoted", "[ ] quoted"},
			{"[ ] first", "[ ] first", "[x] first"},
			{"[ ] second", "[ ] second", "[x] second"},
			{"[ ] nested", "[ ] nested", "[x] nested"},
		} {
			for dx := range 3 {
				e := formatted(t, EditorSpec{Wrap: true}, text, 50, 8)
				e.m.choose(0, 3)
				e.follow = false
				e.scrollTo(strings.Index(text, "- [ ] weed"))
				if tt.shown == "[ ] nested" {
					e.scrollTo(len(text))
				}
				shown, sel, top := e.shows(t, 50, 8), e.marked(), e.topRow()
				e.tickAt(t, 50, 8, tt.shown, dx)
				want := strings.Replace(text, tt.from, tt.to, 1)
				if got := e.m.text.String(); got != want {
					t.Fatalf("%q at %d leads to %q", tt.shown, dx, got)
				}
				after := e.shows(t, 50, 8)
				if e.marked() != strings.Replace(sel, tt.from, tt.to, 1) || e.topRow() != top || !e.Modified() ||
					after == shown || strings.Contains(after, "- [") || strings.Count(after, "\n") != strings.Count(shown, "\n") {
					t.Errorf("%q: state %q, shows\n%s", tt.shown, e.marked(), after)
				}
				if e.reformat() != nil {
					t.Error("a box asks for a new split")
				}
				e.checkBlocks(t)
				if e.press(t, "ctrl+z"); e.m.text.String() != text || e.Modified() || e.m.sel.head != 3 {
					t.Errorf("undo leads to %q", e.marked())
				}
				e.split()
				e.checkBlocks(t)
			}
		}
	}
}

func TestEditorBoxClicksThatDoNotTick(t *testing.T) {
	start := func() *Editor { return formatted(t, EditorSpec{Wrap: true}, boxSample, 50, 30) }
	// The number and the blank beside the box are no box.
	for _, dx := range []int{0, 1, 2, 6} {
		e := start()
		if e.tickAt(t, 50, 30, "1. [ ] first", dx); e.m.text.String() != boxSample {
			t.Errorf("a click %d cells into the marker changes the text", dx)
		}
	}
	e := start()
	e.SetReadOnly(true)
	if e.tickAt(t, 50, 30, "[ ] weed", 1); e.m.text.String() != boxSample {
		t.Error("a read-only editor ticks")
	}
	// Shift and a click select up to the box.
	e = start()
	e.m.move(0, false)
	x, y := e.cellOf(t, 50, 30, "[ ] weed", 1)
	e.clickAt(t, e.mouseMap(t, 50, 30, nil), x, y, tea.ModShift)
	if e.m.text.String() != boxSample || !e.Selected() {
		t.Errorf("shift and a click lead to %q", e.marked())
	}
	// A drag that starts on a box selects from there.
	e = start()
	m := e.mouseMap(t, 50, 30, nil)
	x, y = e.cellOf(t, 50, 30, "[ ] weed", 1)
	ex, ey := e.cellOf(t, 50, 30, "End", 3)
	e.Mouse(m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	e.Mouse(m, tea.MouseMotionMsg{X: ex, Y: ey, Button: tea.MouseLeft})
	e.View(formatLook(), 50, 31)
	e.Mouse(m, tea.MouseReleaseMsg{X: ex, Y: ey, Button: tea.MouseLeft})
	if e.m.text.String() != boxSample || !strings.HasPrefix(e.m.selected(), "[ ] weed\n") {
		t.Errorf("a drag selects %q", e.m.selected())
	}
	// The source of a block takes the cursor.
	e = start()
	e.m.move(strings.Index(boxSample, "weed"), false)
	if e.tickAt(t, 50, 30, "- [ ] weed", 3); e.m.text.String() != boxSample || e.m.sel.head != strings.Index(boxSample, " ] weed") {
		t.Errorf("a click on source leads to %q", e.marked())
	}
}

// The second click of a double click does not take back the first one.
func TestEditorDoubleClickTicksOnce(t *testing.T) {
	now := time.Unix(0, 0)
	clicks := &Clicks{Now: func() time.Time { return now }}
	e := formatted(t, EditorSpec{Wrap: true}, boxSample, 50, 30)
	x, y := e.cellOf(t, 50, 30, "[ ] weed", 1)
	press := func() {
		e.clickAt(t, e.mouseMap(t, 50, 30, clicks), x, y, 0)
		e.mouseMap(t, 50, 30, clicks).Handle(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	}
	press()
	press()
	if got, want := e.m.text.String(), strings.Replace(boxSample, "[ ] weed", "[x] weed", 1); got != want || e.Selected() {
		t.Errorf("a double click leads to %q", got)
	}
	now = now.Add(time.Second)
	if press(); e.m.text.String() != boxSample {
		t.Errorf("a later click leads to %q", e.m.text.String())
	}
}

func TestEditorTicksWhileASplitRuns(t *testing.T) {
	text := "[r]: x\n\n- [ ] weed\n\nend"
	e := formatted(t, EditorSpec{}, text, 40, 8)
	e.press(t, "!")
	cmd := e.Recolor() // of the whole text, for the definition
	e.tickAt(t, 40, 8, "[ ] weed", 1)
	e.Handle(cmd())
	if got := e.shows(t, 40, 8); !strings.Contains(got, "[x] weed") || strings.Contains(got, "- [x]") {
		t.Errorf("a late split shows\n%s", got)
	}
	e.split()
	e.checkBlocks(t)
}

func TestEditorFormattedReplaces(t *testing.T) {
	text := "# rose\r\n\r\nA **rose** and a rose.\r\n\r\n- rose\r\n\r\nrose"
	for _, tt := range []struct{ name, keys, want string }{
		{"one", "alt+s r o s e tab i r i s enter alt+x", "# iris\r\n\r\nA **rose**"},
		{"all", "alt+s r o s e tab i r i s alt+y", "# iris\r\n\r\nA **iris** and a iris.\r\n\r\n- iris\r\n\r\niris"},
	} {
		e := formatted(t, EditorSpec{Wrap: true}, text, 60, 12)
		e.m.move(0, false)
		e.press(t, tt.keys)
		if !strings.HasPrefix(e.m.text.String(), tt.want) {
			t.Errorf("%s leads to %q", tt.name, e.m.text.String())
		}
		e.split()
		e.shows(t, 60, 12)
		e.checkBlocks(t)
		e.press(t, "esc")
		for e.m.applied > 0 {
			e.press(t, "ctrl+z")
		}
		if e.split(); e.m.text.String() != text || e.Modified() {
			t.Errorf("%s: undo leads to %q", tt.name, e.m.text.String())
		}
		e.checkBlocks(t)
	}
	// Only the selection, which shows its source, is replaced in.
	e := formatted(t, EditorSpec{Wrap: true}, text, 60, 12)
	e.m.choose(strings.Index(text, "A **"), strings.Index(text, "- rose")+6)
	e.press(t, "alt+s r o s e tab i r i s alt+v alt+y")
	if want := "# rose\r\n\r\nA **iris** and a iris.\r\n\r\n- iris\r\n\r\nrose"; e.m.text.String() != want {
		t.Errorf("in the selection leads to %q", e.m.text.String())
	}
	e.split()
	e.checkBlocks(t)
}

func TestEditorFormattedEdits(t *testing.T) {
	text := "One\r\n\r\n- two\r\n\r\nThree"
	e := formatted(t, EditorSpec{Wrap: true, Lists: true}, text, 40, 12)
	e.m.move(len("One"), false)
	if _, handled := e.Paste("\n\n## New\n\n- [ ] a\n\nmore"); !handled {
		t.Fatal("the paste is not taken")
	}
	want := "One\r\n\r\n## New\r\n\r\n- [ ] a\r\n\r\nmore\r\n\r\n- two\r\n\r\nThree"
	if e.split(); e.m.text.String() != want {
		t.Fatalf("a paste leads to %q", e.m.text.String())
	}
	e.checkBlocks(t)
	if got := e.shows(t, 40, 12); !strings.Contains(got, "[ ] a") || !strings.Contains(got, "• two") {
		t.Errorf("it shows\n%s", got)
	}
	if e.press(t, "ctrl+z"); e.m.text.String() != text || e.Modified() {
		t.Errorf("undo leads to %q", e.m.text.String())
	}
	e.split()
	e.checkBlocks(t)
	// Enter continues the list, and the old blocks stay formatted.
	e.m.move(strings.Index(text, "two")+3, false)
	e.press(t, "enter x")
	if e.split(); e.m.text.String() != "One\r\n\r\n- two\r\n- x\r\n\r\nThree" {
		t.Errorf("enter leads to %q", e.m.text.String())
	}
	e.checkBlocks(t)
	e.m.choose(0, strings.Index(e.m.text.String(), "- two"))
	if res := e.press(t, "ctrl+x"); res.Text != "One\r\n\r\n" {
		t.Errorf("cut takes %q", res.Text)
	}
	if e.split(); e.m.text.String() != "- two\r\n- x\r\n\r\nThree" || !slices.Contains(strings.Split(e.shows(t, 40, 12), "\n"), "Three") {
		t.Errorf("cut leads to %q\n%s", e.m.text.String(), e.shows(t, 40, 12))
	}
	e.checkBlocks(t)
}
