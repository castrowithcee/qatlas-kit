package tui

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

const formatSample = "# The *garden* book\n\nA **bold** word and a [guide](docs/a.md) in it.\nSecond line.\n\n- roses\n- [ ] weed\n\n" +
	"| Plant | Height |\n|---|---|\n| **Rose** | 120 |\n\n```go\nfunc a() {\n\n}\n```\n\nEnd"

// formatted is a formatted editor of text with the cursor at its end, drawn in w by h cells and the status row.
func formatted(t testing.TB, spec EditorSpec, text string, w, h int) *Editor {
	t.Helper()
	e := formattedAt(t, spec, "|", w, h+1)
	if err := e.Load(text); err != nil {
		t.Fatal(err)
	}
	e.split()
	e.m.move(len(text), false)
	e.View(formatLook(), w, h+1)
	return e
}

func (e *Editor) clickAt(t testing.TB, m *MouseMap, x, y int, mod tea.KeyMod) {
	t.Helper()
	if !e.Mouse(m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft, Mod: mod}) || !e.Mouse(m, tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft}) {
		t.Fatalf("a click on %d, %d is not taken", x, y)
	}
}

func (e *Editor) mouseMap(t testing.TB, w, h int, clicks *Clicks) *MouseMap {
	_, targets := e.View(formatLook(), w, h+1)
	return NewMouseMap(targets, true, clicks)
}

func TestEditorShowsTheBlockOfTheCursorAsSource(t *testing.T) {
	e := formatted(t, EditorSpec{Wrap: true}, formatSample, 60, 24)
	e.m.move(0, false)
	want := strings.Join([]string{"# The *garden* book", "", "A bold word and a guide (docs/a.md) in it. Second line.", "", "• roses", "[ ] weed", "",
		"Plant │ Height", strings.Repeat("━", 6) + "┿" + strings.Repeat("━", 7), "Rose  │ 120", "", "  go", "│ func a() {", "│", "│ }", "", "End"}, "\n")
	if got := e.shows(t, 60, 24); got != want {
		t.Errorf("at the start it shows\n%s\nwant\n%s", got, want)
	}
	for _, tt := range []struct{ at, source, formatted string }{
		{"word", "A **bold** word and a [guide](docs/a.md) in it.\nSecond line.\n", "The garden book"},
		{"weed", "- [ ] weed\n", "• roses\n"},
		{"Rose", "| Plant | Height |\n|---|---|\n| **Rose** | 120 |\n", "[ ] weed\n"},
		{"}\n", "```go\nfunc a() {\n\n}\n```\n", "Rose  │ 120\n"},
	} {
		e.m.move(strings.Index(formatSample, tt.at), false)
		if got := e.shows(t, 60, 24); !strings.Contains(got, tt.source) || !strings.Contains(got, tt.formatted) {
			t.Errorf("at %q it shows\n%s", tt.at, got)
		}
	}
	// A selection shows the source of every block it touches, and copies it.
	from, to := strings.Index(formatSample, "Second"), strings.Index(formatSample, "Height")
	e.m.choose(from, to)
	got := e.shows(t, 60, 24)
	if !strings.Contains(got, formatSample[strings.Index(formatSample, "A **"):strings.Index(formatSample, "\n\n```")]) || !strings.Contains(got, "│ func") {
		t.Errorf("a selection shows\n%s", got)
	}
	if text := e.press(t, "ctrl+c").Text; text != formatSample[from:to] {
		t.Errorf("it copies %q", text)
	}
}

func TestEditorSwitchKeepsItsState(t *testing.T) {
	keys, err := NewKeymap(slices.Concat(sampleActions(), EditorActions(), EditorFormatActions()), CharsetUnicode)
	if err != nil {
		t.Fatal(err)
	}
	text, err := NewTranslator(i18n.English, nil, keys)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := keys.KeyLabel(ActionEditorFormatted); !ok {
		t.Error("the action has no key")
	}
	spec := EditorSpec{Keys: editorKeySet(), MaxFormatBytes: MarkdownMaxBytes + 1}
	spec.Keys.Formatted = ActionEditorFormatted
	if _, err := NewEditor(spec, keys, text); err == nil || !strings.Contains(err.Error(), "formatted display") {
		t.Errorf("a limit too large: %v", err)
	}
	spec.MaxFormatBytes = 0
	e, err := NewEditor(spec, keys, text)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Load(formatSample); err != nil || e.Formatted() || e.Recolor() != nil {
		t.Fatalf("it starts formatted: %v, %v", err, e.Formatted())
	}
	source := e.shows(t, 60, 24)
	e.press(t, "down down x shift+right shift+right")
	state := func() string { return fmt.Sprintln(e.marked(), e.Modified()) }
	before := state()
	e.press(t, "alt+m")
	if !e.Formatted() || state() != before || e.shows(t, 60, 24) == source {
		t.Errorf("switched on it is %v at %q, before at %q", e.Formatted(), state(), before)
	}
	cmd := e.Recolor()
	if cmd == nil {
		t.Fatal("the text is not split")
	}
	if cmd != nil && (e.Recolor() != nil || !e.Handle(cmd()) || e.Recolor() != nil) {
		t.Error("a second command runs, or the first one is not taken")
	}
	if got := e.shows(t, 60, 24); !strings.Contains(got, "xA **bold**") || !strings.Contains(got, "• roses") {
		t.Errorf("formatted it shows\n%s", got)
	}
	// Undo and redo go across the switch.
	e.press(t, "right y ctrl+z ctrl+z")
	if e.m.text.String() != formatSample || e.Modified() {
		t.Errorf("undo leads to %q, modified %v", e.m.text.String(), e.Modified())
	}
	if e.press(t, "alt+m ctrl+y"); e.Formatted() || !strings.Contains(e.shows(t, 60, 24), "xA **bold** word") {
		t.Errorf("switched off it shows\n%s", e.shows(t, 60, 24))
	}
	_, targets := e.View(formatLook(), 240, 10)
	i := slices.IndexFunc(targets, func(t Target) bool { return t.Action == ActionEditorFormatted })
	if i < 0 {
		t.Fatal("the switch has no button")
	}
	if _, handled := e.Click(MouseResult{Action: targets[i].Action, Handled: true}); !handled || !e.Formatted() {
		t.Error("its button does nothing")
	}
}

func TestEditorClickIntoAFormattedBlock(t *testing.T) {
	for _, brk := range []string{"\n", "\r\n"} {
		text := strings.ReplaceAll(formatSample, "\n", brk)
		for _, tt := range []struct {
			shown  string // the click is on its first character
			dx     int
			source string // where the cursor has to be
		}{
			{"garden", 2, "rden* book"},
			{"book", 30, brk + brk + "A **"},
			{"bold", 0, "bold** word"},
			{"bold", 4, " word"},
			{"guide", 1, "uide](docs"},
			{"docs/a.md", 3, "](docs/a.md) in"},
			{"Second", 0, "Second line"},
			{"line.", 40, brk + brk + "- roses"},
			{"• roses", 0, "- roses"},
			{"roses", 3, "es" + brk + "- ["},
			{"[ ] weed", 1, "[ ] weed"},
			{"weed", 4, brk + brk + "| Plant"},
			{"Plant", 1, "lant |"},
			{"Rose", 2, "se** | 120"},
			{"120", 1, "20 |"},
			{"120", 20, " |" + brk + brk + "```"},
			{"func", 5, "a() {"},
			{"func", 40, brk + brk + "}"},
			{"}", 0, "}" + brk + "```"},
			{"│ func", 0, "func a() {"},
			{"━", 3, "# The"},
			{"  go", 2, "go" + brk + "func"},
		} {
			e := formatted(t, EditorSpec{Wrap: true}, text, 70, 20)
			m := e.mouseMap(t, 70, 20, nil)
			rows := strings.Split(e.shows(t, 70, 20), "\n")
			y := slices.IndexFunc(rows, func(r string) bool { return strings.Contains(r, tt.shown) })
			if y < 0 {
				t.Fatalf("%q is not shown", tt.shown)
			}
			x := min(len([]rune(rows[y][:strings.Index(rows[y], tt.shown)]))+tt.dx, 68)
			e.clickAt(t, m, x, y, 0)
			if want := strings.Index(text, tt.source); e.m.sel.head != want || e.Selected() {
				t.Errorf("a click on %q and %d cells goes to %q, want %q", tt.shown, tt.dx, text[e.m.sel.head:], text[want:])
			}
			if _, targets := e.View(formatLook(), 70, 21); slices.ContainsFunc(targets, func(t Target) bool { return strings.HasPrefix(t.Item, markdownLinkRef) }) {
				t.Error("a link opens")
			}
			if e.m.text.String() != text || e.Modified() {
				t.Error("a click changes the text")
			}
		}
	}
}

func TestEditorClickLeftOfAFormattedText(t *testing.T) {
	text := "> one\n>\n> two words that wrap\n\n- item that wraps\n\nend"
	e := formatted(t, EditorSpec{Wrap: true}, text, 14, 14)
	for _, tt := range []struct{ shown, source string }{
		{"▌ two", "two words"}, {"▌ that", "that wrap\n"}, {"• item", "- item"}, {"  wraps", "wraps\n"},
	} {
		e.m.move(len(text), false)
		m := e.mouseMap(t, 14, 14, nil)
		rows := strings.Split(e.shows(t, 14, 14), "\n")
		y := slices.IndexFunc(rows, func(r string) bool { return strings.HasPrefix(r, tt.shown) })
		if y < 0 {
			t.Fatalf("%q is not shown in\n%s", tt.shown, strings.Join(rows, "\n"))
		}
		if e.clickAt(t, m, 0, y, 0); e.m.sel.head != strings.Index(text, tt.source) {
			t.Errorf("a click before %q goes to %q", tt.shown, text[e.m.sel.head:])
		}
	}
}

func TestEditorSelectsAcrossFormattedBlocks(t *testing.T) {
	e := formatted(t, EditorSpec{Wrap: true}, formatSample, 70, 24)
	st := formatLook()
	place := func(shown string) (m *MouseMap, x, y int) {
		t.Helper()
		m = e.mouseMap(t, 70, 24, nil)
		for y, r := range strings.Split(e.shows(t, 70, 24), "\n") {
			if i := strings.Index(r, shown); i >= 0 {
				return m, len([]rune(r[:i])), y
			}
		}
		t.Fatalf("%q is not shown", shown)
		return nil, 0, 0
	}
	m, x, y := place("word")
	e.Mouse(m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	m, x, y = place("weed")
	e.Mouse(m, tea.MouseMotionMsg{X: x, Y: y, Button: tea.MouseLeft})
	e.View(st, 70, 25)
	e.Mouse(m, tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
	from := strings.Index(formatSample, "word")
	if got, want := e.m.selected(), formatSample[from:strings.Index(formatSample, "weed")]; got != want {
		t.Errorf("a drag selects %q, want %q", got, want)
	}
	m, x, y = place("120")
	e.clickAt(t, m, x, y, tea.ModShift)
	if got, want := e.m.selected(), formatSample[from:strings.Index(formatSample, "120")]; got != want {
		t.Errorf("shift and a click select %q, want %q", got, want)
	}
	// Typing takes the place of all of it, and undo brings it back.
	e.press(t, "x")
	if e.split(); e.shows(t, 70, 24) == "" || !strings.Contains(e.m.text.String(), "A **bold** x120 |") {
		t.Errorf("typing leads to %q", e.m.text.String())
	}
	if e.press(t, "ctrl+z"); e.m.text.String() != formatSample || e.Modified() {
		t.Errorf("undo leads to %q", e.m.text.String())
	}
}

// The first click of a double click puts the source where the formatted character was.
func TestEditorDoubleClickKeepsTheCursor(t *testing.T) {
	now := time.Unix(0, 0)
	clicks := &Clicks{Now: func() time.Time { return now }}
	e := formatted(t, EditorSpec{Wrap: true}, formatSample, 70, 20)
	press := func() {
		m := e.mouseMap(t, 70, 20, clicks)
		e.clickAt(t, m, 7, 3, 0)
		m.Handle(tea.MouseClickMsg{X: 7, Y: 3, Button: tea.MouseLeft})
	}
	press()
	want := strings.Index(formatSample, "word")
	if e.m.sel.head != want {
		t.Fatalf("a click goes to %q", formatSample[e.m.sel.head:])
	}
	if press(); e.m.sel.head != want || e.Selected() {
		t.Errorf("a double click goes to %q", formatSample[e.m.sel.head:])
	}
	now = now.Add(time.Second)
	if press(); e.m.sel.head != strings.Index(formatSample, "d** word") {
		t.Errorf("a later click goes to %q", formatSample[e.m.sel.head:])
	}
}

// The row the cursor goes to stays where it was on the screen, but for the ends of the text.
func TestEditorFormattedKeepsTheScreen(t *testing.T) {
	rng := rand.New(rand.NewPCG(4, 58))
	const w, h = 40, 16
	kept := 0
	for range 40 {
		e := formatted(t, EditorSpec{Wrap: true}, randomMarkdown(rng, 80), w, h)
		e.m.move(e.m.text.size/2, false)
		e.follow = true
		m := e.mouseMap(t, w, h, nil)
		for range 60 {
			y := e.screenRow(e.rowAt(e.m.sel.head))
			if y < 0 {
				t.Fatal("the cursor does not show")
			}
			name := []string{"down", "up", "click", "split", "switch"}[rng.IntN(5)]
			switch name {
			case "down":
				y++
				e.press(t, name)
			case "up":
				y--
				e.press(t, name)
			case "click":
				y = rng.IntN(h)
				e.clickAt(t, m, rng.IntN(w-1), y, 0)
			case "split":
				e.format.dirty, e.format.dirtyTo = true, 0
				e.format.dirtyFrom = 0
				e.split()
			case "switch":
				e.SetFormatted(!e.Formatted())
			}
			m = e.mouseMap(t, w, h, nil)
			if e.topRow() == e.rowOfLine(0, true) || slices.Contains(e.page(), e.lastRow()) || y < 0 || y >= h {
				continue
			}
			kept++
			if got := e.screenRow(e.rowAt(e.m.sel.head)); got != y {
				t.Fatalf("after %s the cursor is in row %d, want %d, of\n%s\nin %q", name, got, y, e.shows(t, w, h), e.marked())
			}
		}
	}
	if kept < 300 {
		t.Errorf("only %d moves were looked at", kept)
	}
}

// Until a command is done the edited blocks show their source and the others stay as they are, and nothing is missing.
func TestEditorFormattedBetweenItsCommands(t *testing.T) {
	text := "Alpha **one**\n\nBeta **two**\n\nGamma **three**\n"
	e := newEditor(t, EditorSpec{Formatted: true}, text)
	if got := e.shows(t, 60, 8); got != strings.TrimRight(text, "\n") {
		t.Errorf("before the first command it shows\n%s", got)
	}
	st := formatLook()
	if out, _ := e.View(st, 200, 9); !strings.Contains(out, "formatting…") {
		t.Error("the status row does not say so")
	}
	cmd := e.Recolor()
	e.m.move(strings.Index(text, "Beta"), false)
	e.press(t, "x")
	if e.Recolor() != nil {
		t.Error("a second command runs")
	}
	// The result of the whole text counts but for what was typed meanwhile.
	e.Handle(cmd())
	e.press(t, "ctrl+end")
	if got := e.shows(t, 60, 8); got != "Alpha one\n\nxBeta **two**\n\nGamma three" {
		t.Errorf("after a late result it shows\n%s", got)
	}
	cmd = e.Recolor()
	if e.Handle(cmd()); e.shows(t, 60, 8) != "Alpha one\n\nxBeta two\n\nGamma three" || e.Recolor() != nil {
		t.Errorf("after the next one it shows\n%s", e.shows(t, 60, 8))
	}
	// A fence takes in all behind it, which stays formatted until then.
	e.m.move(0, false)
	e.press(t, "` ` ` enter")
	if got := e.shows(t, 60, 8); got != "```\nAlpha **one**\n\nxBeta two\n\nGamma three" {
		t.Errorf("behind an open fence it shows\n%s", got)
	}
	e.split()
	if got := e.shows(t, 60, 8); got != "```\nAlpha **one**\n\nxBeta **two**\n\nGamma **three**" {
		t.Errorf("behind a fence it shows\n%s", got)
	}
	// Another text drops the result of the one before.
	e.press(t, "x")
	cmd = e.Recolor()
	if err := e.Load("New **text**\n"); err != nil {
		t.Fatal(err)
	}
	e.press(t, "ctrl+end")
	if e.Handle(cmd()); e.shows(t, 60, 8) != "New **text**" {
		t.Errorf("the old result shows\n%s", e.shows(t, 60, 8))
	}
	if e.split(); e.shows(t, 60, 8) != "New text" {
		t.Errorf("the new text shows\n%s", e.shows(t, 60, 8))
	}
}

func TestEditorFormattedAtItsLimit(t *testing.T) {
	text := "A **b**\n\nc"
	e := formatted(t, EditorSpec{MaxFormatBytes: len(text)}, text, 100, 4)
	if got := e.shows(t, 100, 4); got != "A b\n\nc" {
		t.Errorf("at the limit it shows\n%s", got)
	}
	e.press(t, "d")
	if got := e.shows(t, 100, 4); got != "A **b**\n\ncd" || e.Recolor() != nil {
		t.Errorf("over the limit it shows\n%s", got)
	}
	if out, _ := e.View(formatLook(), 200, 5); !strings.Contains(out, "too large to format, shown as text") {
		t.Error("the status row does not say so")
	}
	e.press(t, "backspace")
	if e.split(); e.shows(t, 100, 4) != "A b\n\nc" {
		t.Errorf("below it again it shows\n%s", e.shows(t, 100, 4))
	}
}

func TestEditorFormattedScrolls(t *testing.T) {
	text := strings.Repeat("## Bed\n\nSome **moss** and more moss, so that it takes some rows of the view.\n\n- a\n- b\n\n", 40)
	e := formatted(t, EditorSpec{Wrap: true}, text, 40, 12)
	e.m.move(0, false)
	e.press(t, "down")
	e.shows(t, 40, 12)
	first := e.shows(t, 40, 12)
	e.Wheel(5)
	if got := e.shows(t, 40, 12); got == first || e.m.sel.head != strings.Index(text, "\n")+1 {
		t.Errorf("the wheel moves the cursor to %d and shows\n%s", e.m.sel.head, got)
	}
	// Another width keeps the text on top.
	e.topAt = markdownPlace{}
	top := e.rowStart(e.topRow())
	if e.shows(t, 25, 12); e.rowStart(e.topRow()) != top {
		t.Errorf("in another width the view starts at %d, before at %d", e.rowStart(e.topRow()), top)
	}
	e.scrollTo(len(text) / 2)
	if at := e.rowStart(e.topRow()); at < len(text)/2-80 || at > len(text)/2+80 {
		t.Errorf("the middle of the bar leads to %d of %d", at, len(text))
	}
	e.scrollTo(len(text))
	if e.shows(t, 40, 12); !slices.Contains(e.page(), e.lastRow()) {
		t.Error("the end of the bar does not lead to the end")
	}
	if e.scrollTo(0); e.topRow() != e.rowOfLine(0, true) {
		t.Error("the start of the bar does not lead to the start")
	}
	// A page leads on until the end, also past blocks taller than it.
	for last := -1; e.m.sel.head < len(text); last = e.m.sel.head {
		if e.press(t, "pgdown"); e.m.sel.head <= last {
			t.Fatalf("a page stops at %d of %d", last, len(text))
		}
		e.shows(t, 40, 12)
	}
	for last := len(text) + 1; e.m.sel.head > 0; last = e.m.sel.head {
		if e.press(t, "pgup"); e.m.sel.head >= last {
			t.Fatalf("a page back stops at %d", last)
		}
		e.shows(t, 40, 12)
	}
}

func TestEditorFormattedShowsMatches(t *testing.T) {
	e := formatted(t, EditorSpec{}, "A **rose** and [rose](rose.md)\n\nend", 60, 6)
	e.press(t, "alt+s r o s e")
	st := formatLook()
	out, _ := e.View(st, 60, 10)
	row, _, _ := strings.Cut(out, "\n")
	if n := strings.Count(row, st.Render(StyleActive, "rose")); n != 2 {
		t.Errorf("%d matches show in %q", n, row)
	}
	e.press(t, "enter")
	if got := e.shows(t, 60, 9); !strings.Contains(got, "A **rose** and [rose](rose.md)") || e.m.selected() != "rose" {
		t.Errorf("a jump to %q shows\n%s", e.m.selected(), got)
	}
}

// What a key press costs depends on the rows in sight, not on the size of the text.
func TestEditorFormattedCostsTheSameInALargeText(t *testing.T) {
	st := formatLook()
	for name, text := range formatBenchTexts() {
		cost := func(size int) float64 {
			e := newEditor(t, EditorSpec{Wrap: true, Formatted: true}, text(size))
			e.split()
			e.m.move(e.m.text.size/2, false)
			e.View(st, 80, 30)
			return testing.AllocsPerRun(50, func() {
				e.Update(editKey("w"))
				e.format.window(e.m.text)
				e.View(st, 80, 30)
			})
		}
		if small, large := cost(50_000), cost(500_000); large > 1.3*small+50 {
			t.Errorf("%s: a key press takes %.0f allocations, in a tenth of the text %.0f", name, large, small)
		}
	}
}

func TestGoldenEditorFormatted(t *testing.T) {
	highlight := func(name, text string) [][]TextSpan {
		if name != "block.go" {
			t.Errorf("a code block is named %q", name)
		}
		return [][]TextSpan{{{Start: 0, End: 4, Role: TextRoleKeyword}}}
	}
	for _, c := range []struct {
		name string
		act  func(*Editor)
	}{
		{"start", func(e *Editor) { e.press(t, "ctrl+home") }},
		{"list", func(e *Editor) { e.m.move(strings.Index(formatSample, "weed"), false) }},
		{"table", func(e *Editor) { e.m.move(strings.Index(formatSample, "Rose"), false) }},
		{"selection", func(e *Editor) { e.m.choose(strings.Index(formatSample, "word"), strings.Index(formatSample, "roses")) }},
		{"search", func(e *Editor) { e.press(t, "ctrl+home alt+s r o") }},
	} {
		for _, vr := range []struct {
			name, look string
			lang       i18n.Lang
			w          int
		}{
			{"narrow", "noneascii", i18n.English, 34}, {"wide", "noneascii", i18n.English, 100}, {"narrow.dark", "dark", i18n.English, 34},
			{"wide.dark", "dark", i18n.German, 100}, {"wide.light", "light256", i18n.English, 100},
		} {
			name := fmt.Sprintf("editorformatted.%s.%s.golden", c.name, vr.name)
			t.Run(name, func(t *testing.T) {
				e := newEditorIn(t, vr.lang, EditorSpec{Wrap: true, Numbers: true, Formatted: true, HighlightCode: highlight}, formatSample)
				e.split()
				e.View(looks(t)[vr.look], vr.w, 26)
				c.act(e)
				out, _ := e.View(looks(t)[vr.look], vr.w, 26)
				checkGolden(t, name, out+"\n")
			})
		}
	}
}
