package tui

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

func editorKeySet() EditorKeys {
	return EditorKeys{Undo: ActionEditorUndo, Redo: ActionEditorRedo, Copy: ActionEditorCopy, Cut: ActionEditorCut,
		SelectAll: ActionEditorSelectAll, Indent: "next", Outdent: "prev", Wrap: ActionEditorWrap,
		Numbers: ActionEditorNumbers, Save: "save", Find: ActionEditorFind, Back: "back", NextMatch: ActionEditorNextMatch,
		PrevMatch: ActionEditorPrevMatch, MatchCase: ActionEditorMatchCase, Regexp: ActionEditorRegexp,
		InSelection: ActionEditorInSelection, Replace: ActionEditorReplace, ReplaceAll: ActionEditorReplaceAll}
}

func editorParts(t testing.TB, lang i18n.Lang) (*Keymap, Translator) {
	t.Helper()
	keys, err := NewKeymap(append(sampleActions(), EditorActions()...), CharsetUnicode)
	if err != nil {
		t.Fatal(err)
	}
	text, err := NewTranslator(lang, nil, keys)
	if err != nil {
		t.Fatal(err)
	}
	return keys, text
}

func newEditorIn(t testing.TB, lang i18n.Lang, spec EditorSpec, text string) *Editor {
	t.Helper()
	keys, tr := editorParts(t, lang)
	spec.Keys = editorKeySet()
	e, err := NewEditor(spec, keys, tr)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Load(text); err != nil {
		t.Fatal(err)
	}
	return e
}

func newEditor(t testing.TB, spec EditorSpec, text string) *Editor {
	t.Helper()
	return newEditorIn(t, i18n.English, spec, text)
}

// editKey is the key press of a name with any modifiers, or of a character that types itself.
func editKey(name string) tea.KeyPressMsg {
	codes := map[string]rune{"left": tea.KeyLeft, "right": tea.KeyRight, "up": tea.KeyUp, "down": tea.KeyDown,
		"home": tea.KeyHome, "end": tea.KeyEnd, "pgup": tea.KeyPgUp, "pgdown": tea.KeyPgDown, "backspace": tea.KeyBackspace,
		"delete": tea.KeyDelete, "enter": tea.KeyEnter, "tab": tea.KeyTab, "esc": tea.KeyEscape, "f9": tea.KeyF9}
	var mod tea.KeyMod
	for _, m := range []struct {
		name string
		mod  tea.KeyMod
	}{{"ctrl+", tea.ModCtrl}, {"alt+", tea.ModAlt}, {"shift+", tea.ModShift}} {
		if rest, ok := strings.CutPrefix(name, m.name); ok {
			name, mod = rest, mod|m.mod
		}
	}
	if code, ok := codes[name]; ok {
		return tea.KeyPressMsg{Code: code, Mod: mod}
	}
	r, _ := utf8.DecodeRuneInString(name)
	msg := tea.KeyPressMsg{Code: r, Mod: mod}
	if mod == 0 {
		msg.Text = name
	}
	return msg
}

// keys presses the named keys, separated by spaces, and returns the last result.
func (e *Editor) press(t testing.TB, names string) (res EditorResult) {
	t.Helper()
	for _, name := range strings.Fields(names) {
		var handled bool
		if res, handled = e.Update(editKey(name)); !handled {
			t.Fatalf("%s is not taken", name)
		}
	}
	return res
}

// marked is the text with "|" at the cursor and "^" at the other end of a selection.
func (e *Editor) marked() string {
	s, sel := e.m.text.String(), e.m.sel
	if sel.anchor == sel.head {
		return s[:sel.head] + "|" + s[sel.head:]
	}
	if sel.anchor < sel.head {
		return s[:sel.anchor] + "^" + s[sel.anchor:sel.head] + "|" + s[sel.head:]
	}
	return s[:sel.head] + "|" + s[sel.head:sel.anchor] + "^" + s[sel.anchor:]
}

// editorAt is an editor with the text and the cursor and selection of marked.
func editorAt(t testing.TB, spec EditorSpec, marked string) *Editor {
	t.Helper()
	text := strings.NewReplacer("|", "", "^", "").Replace(marked)
	e := newEditor(t, spec, text)
	head, anchor := strings.IndexByte(marked, '|'), strings.IndexByte(marked, '^')
	switch {
	case anchor < 0:
		anchor = head
	case anchor < head:
		head--
	default:
		anchor--
	}
	e.m.choose(anchor, head)
	return e
}

func editorRows(t testing.TB, e *Editor, st Styles, w, h int) []string {
	t.Helper()
	out, _ := e.View(st, w, h)
	return strings.Split(out, "\n")
}

func TestEditorActionsFitATable(t *testing.T) {
	keys, _ := editorParts(t, i18n.English)
	for _, a := range EditorActions() {
		if _, ok := keys.KeyLabel(a.ID); !ok || a.Explain == "" {
			t.Errorf("%s is not in the table or has no sentence", a.ID)
		}
	}
	if _, err := NewKeymap(append(append(StandardActions(), EditorActions()...), append(LogViewActions(), TextViewActions()...)...), CharsetUnicode); err != nil {
		t.Errorf("the actions of the kit collide: %v", err)
	}
	if err := CheckCatalogs(ModuleCatalog()); err != nil {
		t.Error(err)
	}
}

func TestNewEditorRejectsWhatCannotWork(t *testing.T) {
	keys, text := editorParts(t, i18n.English)
	for name, tt := range map[string]struct {
		edit func(*EditorSpec)
		want string
	}{
		"negative limit":  {func(s *EditorSpec) { s.MaxBytes = -1 }, "the limit is"},
		"limit too large": {func(s *EditorSpec) { s.MaxBytes = EditorMaxBytes + 1 }, "the limit is"},
		"tab width":       {func(s *EditorSpec) { s.TabWidth = EditorMaxTabWidth + 1 }, "tab width"},
		"negative tab":    {func(s *EditorSpec) { s.TabWidth = -1 }, "tab width"},
		"indent":          {func(s *EditorSpec) { s.Indent = " x" }, "tabs and spaces"},
		"unknown action":  {func(s *EditorSpec) { s.Keys.Wrap = "fold" }, "no action of the key table"},
		"missing key":     {func(s *EditorSpec) { s.Keys.Indent = "" }, "indent key is missing"},
		"shared action":   {func(s *EditorSpec) { s.Keys.Cut = s.Keys.Copy }, "also the copy key"},
	} {
		spec := EditorSpec{Keys: editorKeySet()}
		tt.edit(&spec)
		if _, err := NewEditor(spec, keys, text); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: %v, want %q", name, err, tt.want)
		}
	}
	spec := EditorSpec{Keys: editorKeySet()}
	spec.Keys.Save = ""
	if _, err := NewEditor(spec, keys, text); err != nil {
		t.Errorf("without a save key: %v", err)
	}
	if _, err := NewEditor(spec, nil, text); err == nil {
		t.Error("a missing key table is taken")
	}
}

func TestEditorKeys(t *testing.T) {
	for _, tt := range []struct{ text, keys, want string }{
		{"|", "a b", "ab|"},
		{"a|b", "left", "|ab"},
		{"|one two", "ctrl+right ctrl+right", "one two|"},
		{"one two|", "alt+b", "one |two"},
		{"on|e", "home", "|one"},
		{"on|e", "ctrl+e", "one|"},
		{"a\nb|\nc", "ctrl+home", "|a\nb\nc"},
		{"a\nb|\nc", "ctrl+end", "a\nb\nc|"},
		{"a|b", "shift+right", "a^b|"},
		{"ab|", "shift+left shift+left", "|ab^"},
		{"a|b", "shift+home", "|a^b"},
		{"a|b", "shift+end", "a^b|"},
		{"one |two", "ctrl+shift+left", "|one ^two"},
		{"one| two", "ctrl+shift+right", "one^ two|"},
		{"a\nb|\nc", "ctrl+shift+home", "|a\nb^\nc"},
		{"a\nb|\nc", "ctrl+shift+end", "a\nb^\nc|"},
		{"a^bc|d", "left", "a|bcd"},
		{"a|bc^d", "right", "abc|d"},
		{"abc|\nde\nfghi", "down down", "abc\nde\nfgh|i"},
		{"abc\nde\nfgh|i", "up up", "abc|\nde\nfghi"},
		{"漢字x|\nabcdefg", "down", "漢字x\nabcde|fg"},
		{"a|b", "up", "|ab"},
		{"a|b", "down", "ab|"},
		{"a|b\nc", "shift+down", "a^b\nc|"},
		{"a\nb|", "shift+up", "a|\nb^"},
		{"ab|c", "backspace", "a|c"},
		{"a|bc", "delete", "a|c"},
		{"one two|", "ctrl+w", "one |"},
		{"|one two", "alt+d", "| two"},
		{"a\nb c|d", "ctrl+u", "a\n|d"},
		{"a b|c d\ne", "ctrl+k", "a b|\ne"},
		{"a^bc|d", "backspace", "a|d"},
		{"a^bc|d", "x", "ax|d"},
		{"  a|b", "enter", "  a\n  |b"},
		{"\t |ab", "enter", "\t \n\t |ab"},
		{" | ab", "enter", " \n | ab"},
		{"a|b\r\nc\r\n", "enter", "a\r\n|b\r\nc\r\n"},
		{"a|b", "tab", "a\t|b"},
		{"a\n^b\n\nc|\nd", "tab", "a\n\t^b\n\n\tc|\nd"},
		{"a^b\n|c", "tab", "\ta^b\n|c"},
		{"\ta|b", "shift+tab", "a|b"},
		{"|  a", "shift+tab", "|a"},
		{"|a", "shift+tab", "|a"},
		{"^\ta\r\n      b\r\nc|", "shift+tab", "^a\r\n  b\r\nc|"},
		{"a|b\nc", "alt+a", "^ab\nc|"},
		{"a|", "b alt+z", "a|"},
		{"a|", "b ctrl+z", "a|"},
		{"a|", "b ctrl+z ctrl+y", "ab|"},
		{"a^b|c", "ctrl+x", "a|c"},
		{"a\u0301|b", "backspace", "|b"},
	} {
		e := editorAt(t, EditorSpec{}, tt.text)
		e.press(t, tt.keys)
		if got := e.marked(); got != tt.want {
			t.Errorf("%q, %s: %q, want %q", tt.text, tt.keys, got, tt.want)
		}
	}
	e := editorAt(t, EditorSpec{Indent: "  "}, "a|b")
	if e.press(t, "tab"); e.marked() != "a  |b" {
		t.Errorf("an indent of two spaces: %q", e.marked())
	}
	e = editorAt(t, EditorSpec{Indent: "  "}, "      a|b")
	if e.press(t, "shift+tab"); e.marked() != "    a|b" {
		t.Errorf("an outdent of two spaces: %q", e.marked())
	}
	for _, name := range []string{"esc", "ctrl+enter", "ctrl+c", "f9", "ctrl+pgup", "alt+shift+left"} {
		if _, handled := e.Update(editKey(name)); handled {
			t.Errorf("%s does not reach the application", name)
		}
	}
}

func TestEditorReports(t *testing.T) {
	e := editorAt(t, EditorSpec{}, "one\r\n^two\tx\xff\r\n|three")
	if res := e.press(t, "alt+c"); !res.Copy || res.Text != "two\tx\xff\r\n" || res.Changed {
		t.Errorf("copy gives %+v", res)
	}
	if res := e.press(t, "ctrl+x"); !res.Copy || res.Text != "two\tx\xff\r\n" || !res.Changed || !e.Modified() {
		t.Errorf("cut gives %+v", res)
	}
	for _, key := range []string{"alt+c", "ctrl+x", "left", "alt+w", "alt+r", "ctrl+y"} {
		if res := e.press(t, key); res != (EditorResult{}) {
			t.Errorf("%s without an effect gives %+v", key, res)
		}
	}
	if res := e.press(t, "a"); !res.Changed {
		t.Error("typing is not reported")
	}
	if line, column := e.Position(); line != 1 || column != 5 {
		t.Errorf("position %d:%d", line, column)
	}
	if res := e.press(t, "ctrl+s"); !res.Save || res.Changed {
		t.Errorf("save gives %+v", res)
	}
	text, revision := e.Snapshot()
	e.press(t, "b")
	e.MarkSaved(revision)
	if text != "one\r"+"\n"+"three" && !strings.Contains(text, "a") || !e.Modified() {
		t.Errorf("saved %q, modified %v", text, e.Modified())
	}
	if e.press(t, "ctrl+z"); e.Modified() {
		t.Error("undo does not lead back to the saved text")
	}
	if res, handled := e.Paste("x\ry"); !handled || !res.Changed || !strings.Contains(e.m.text.String(), "x\r\ny") {
		t.Errorf("paste gives %+v and %q", res, e.m.text)
	}
}

func TestEditorLimitIsReported(t *testing.T) {
	e := newEditor(t, EditorSpec{MaxBytes: 4}, "abcd")
	if err := e.Load("abcde"); !errors.Is(err, ErrEditorTooLarge) {
		t.Errorf("load: %v", err)
	}
	for name, do := range map[string]func() (EditorResult, bool){
		"key":    func() (EditorResult, bool) { return e.Update(editKey("x")) },
		"enter":  func() (EditorResult, bool) { return e.Update(editKey("enter")) },
		"paste":  func() (EditorResult, bool) { return e.Paste("xy") },
		"indent": func() (EditorResult, bool) { return e.Act("next") },
	} {
		res, handled := do()
		if !handled || !errors.Is(res.Err, ErrEditorTooLarge) || res.Changed || e.Modified() || e.marked() != "|abcd" {
			t.Errorf("%s over the limit: %+v, %q", name, res, e.marked())
		}
	}
}

func TestEditorReadOnly(t *testing.T) {
	e := editorAt(t, EditorSpec{}, "o^ne| two")
	e.press(t, "x")
	e.SetReadOnly(true)
	if e.Input() != InputNavigation || !e.ReadOnly() {
		t.Error("a read-only editor types")
	}
	want := e.m.text.String()
	for _, name := range []string{"a", "enter", "backspace", "delete", "ctrl+w", "tab", "shift+tab", "ctrl+x", "ctrl+z", "alt+z", "ctrl+y"} {
		if res, handled := e.Update(editKey(name)); handled || res != (EditorResult{}) {
			t.Errorf("%s is taken: %+v", name, res)
		}
	}
	if _, handled := e.Paste("a"); handled {
		t.Error("a paste is taken")
	}
	if e.m.text.String() != want {
		t.Errorf("the text is %q", e.m.text)
	}
	if res := e.press(t, "ctrl+home shift+right alt+c"); res.Text != "o" {
		t.Errorf("copy gives %+v", res)
	}
	rows := editorRows(t, e, looks(t)["noneascii"], 110, 3)
	if status := rows[2]; !strings.Contains(status, "read-only") || strings.Contains(status, "undo") || strings.Contains(status, "cut") {
		t.Errorf("status row %q", status)
	}
}

// cursorCell is the cell of the cursor on a screen drawn with colours.
func cursorCell(rows []string, st Styles) (x, y int, ok bool) {
	open := newEditorPainter(st).open[editorCursor]
	for y, r := range rows {
		if i := strings.Index(r, open); i >= 0 {
			return ansi.StringWidth(r[:i]), y, true
		}
	}
	return 0, 0, false
}

// Every row has the width asked for and holds no raw control character, whatever the text, and a click on any
// cell puts the cursor on the character drawn there.
func TestEditorClickHitsWhatIsDrawn(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 8))
	all := looks(t)
	for round := range 150 {
		e := newEditor(t, EditorSpec{Wrap: round%2 == 0, Numbers: round%3 == 0, TabWidth: 1 + rng.IntN(8)}, randomText(rng, 10+rng.IntN(400)))
		w, h := 16+rng.IntN(60), 4+rng.IntN(12)
		for range 25 {
			name := []string{"dark", "mono", "plain16", "noneascii"}[rng.IntN(4)]
			st := all[name]
			e.m.move(rng.IntN(e.m.text.size+1), rng.IntN(3) == 0)
			e.follow = true
			out, targets := e.View(st, w, h)
			for i, r := range strings.Split(out, "\n") {
				plain := ansi.Strip(r)
				if got := ansi.StringWidth(r); got != w {
					t.Fatalf("%s: row %d has %d cells, want %d: %q", name, i, got, w, plain)
				}
				if strings.ContainsFunc(plain, func(c rune) bool { return !unicode.IsPrint(c) || c == utf8.RuneError }) {
					t.Fatalf("%s: row %d holds a raw character: %q", name, i, plain)
				}
			}
			if name == "noneascii" {
				if !strings.Contains(out, "|") {
					t.Fatalf("no cursor without attributes:\n%s", out)
				}
				continue
			}
			if _, _, ok := cursorCell(strings.Split(out, "\n"), st); !ok {
				t.Fatalf("%s: the cursor does not show:\n%q", name, out)
			}
			m := NewMouseMap(OffsetTargets(targets, 3, 2), true, nil)
			x, y := rng.IntN(w-1), rng.IntN(h-1) // the last column is for the scroll bar
			shown := func() int {
				if l := e.layout(e.step(e.topRow(), y)); len(l.units) > 0 {
					return l.units[0].off
				}
				return -1
			}
			before := shown()
			if !e.Mouse(m, tea.MouseClickMsg{X: 3 + x, Y: 2 + y, Button: tea.MouseLeft}) {
				t.Fatalf("a click on cell %d, %d of the text is not taken", x, y)
			}
			out, _ = e.View(st, w, h)
			rows := strings.Split(out, "\n")
			cx, cy, ok := cursorCell(rows, st)
			if !ok {
				t.Fatalf("%s: no cursor after a click:\n%q", name, out)
			}
			if shown() != before {
				continue // the click was on a mark that the line goes on, and the view moved to what it hides
			}
			head := e.m.sel.head
			r, cells := e.rowAt(head), 1
			e.units(head, r.end, func(u editorUnit) bool { cells = u.cells; return false })
			switch {
			case cy > y, cy < y && e.m.sel.head != e.m.text.size:
				t.Fatalf("%s: a click on row %d goes to row %d:\n%s", name, y, cy, ansi.Strip(out))
			case cy == y && x >= e.num && x < cx, cy == y && x >= cx+cells && e.m.text.next(head) < r.end:
				t.Fatalf("%s: a click on %d, %d goes to %d and %d cells:\n%s", name, x, y, cx, cells, ansi.Strip(out))
			}
		}
	}
}

func TestEditorMouse(t *testing.T) {
	st := looks(t)["dark"]
	e := newEditor(t, EditorSpec{Numbers: true}, "alpha\n漢字 beta\n\tgamma\n"+strings.Repeat("row\n", 30))
	var m *MouseMap
	draw := func() []string {
		out, targets := e.View(st, 40, 6)
		m = NewMouseMap(targets, true, nil)
		return strings.Split(ansi.Strip(out), "\n")
	}
	draw()
	var sel TextSelection
	// send hands an event to both, as an application does, and fails where the selection of the screen takes it.
	send := func(msg tea.MouseMsg) bool {
		t.Helper()
		if text, copied := sel.Mouse(m, msg); copied || sel.Holds() || sel.Active() {
			t.Errorf("the selection of the screen takes %v: %q", msg, text)
		}
		return e.Mouse(m, msg)
	}
	click := func(x, y int, mod tea.KeyMod) {
		t.Helper()
		if !send(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft, Mod: mod}) || !send(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft}) {
			t.Errorf("a click on %d, %d is not taken", x, y)
		}
	}
	// The numbers take three cells.
	for _, tt := range []struct{ x, y, line, column int }{
		{3, 0, 1, 1}, {5, 0, 1, 3}, {30, 0, 1, 6}, {0, 0, 1, 1}, {4, 1, 2, 1}, {5, 1, 2, 2}, {7, 1, 2, 3}, {6, 2, 3, 1}, {7, 2, 3, 2},
	} {
		click(tt.x, tt.y, 0)
		if line, column := e.Position(); line != tt.line || column != tt.column {
			t.Errorf("a click on %d, %d goes to %d:%d, want %d:%d", tt.x, tt.y, line, column, tt.line, tt.column)
		}
	}
	click(4, 0, 0)
	click(5, 1, tea.ModShift)
	if got := e.press(t, "alt+c").Text; got != "lpha\n漢" {
		t.Errorf("shift and a click select %q", got)
	}
	// A drag selects, and below the text it scrolls.
	send(tea.MouseClickMsg{X: 3, Y: 4, Button: tea.MouseLeft})
	send(tea.MouseMotionMsg{X: 5, Y: 4, Button: tea.MouseLeft})
	if got := e.press(t, "alt+c").Text; got != "ro" {
		t.Errorf("a drag selects %q", got)
	}
	for i := range 4 {
		send(tea.MouseMotionMsg{X: 4 + i%2, Y: 9, Button: tea.MouseLeft})
		draw()
	}
	if line, _ := e.Position(); line != 17 || e.topLine == 0 {
		t.Errorf("a drag below the text leads to line %d, the view starts at %d", line, e.topLine+1)
	}
	for i := range 20 {
		send(tea.MouseMotionMsg{X: 4 + i%2, Y: -1, Button: tea.MouseLeft})
		draw()
	}
	if line, _ := e.Position(); line != 1 || e.topLine != 0 {
		t.Errorf("a drag above the text leads to line %d", line)
	}
	send(tea.MouseReleaseMsg{X: 4, Y: 9, Button: tea.MouseLeft})
	if send(tea.MouseMotionMsg{X: 8, Y: 3}) {
		t.Error("motion without a button selects")
	}
	// The wheel scrolls without the cursor and stops at the end.
	e.Wheel(2)
	if rows := draw(); e.topLine != 6 || !strings.HasPrefix(rows[0], " 7 row") {
		t.Errorf("two notches lead to %q", rows[0])
	}
	e.Wheel(50)
	if rows := draw(); e.topLine != 29 || strings.TrimSpace(strings.TrimRight(rows[4], "▐")) != "34" {
		t.Errorf("the wheel ends at %q with %q below", rows[0], rows[4])
	}
	e.press(t, "shift+right")
	if draw(); e.topLine != 0 {
		t.Error("a key does not bring the cursor into view")
	}
	// Another part on top, the right button, a switched-off map and another editor keep the click.
	_, targets := e.View(st, 40, 6)
	over := NewMouseMap(append(targets, Target{Rect: Rect{Width: 40, Height: 6}, Action: "save"}), true, nil)
	if e.Mouse(over, tea.MouseClickMsg{X: 4, Y: 1, Button: tea.MouseLeft}) || e.Mouse(NewMouseMap(targets, false, nil), tea.MouseClickMsg{X: 4, Y: 1, Button: tea.MouseLeft}) ||
		e.Mouse(m, tea.MouseClickMsg{X: 4, Y: 1, Button: tea.MouseRight}) || newEditor(t, EditorSpec{}, "").Mouse(m, tea.MouseClickMsg{X: 4, Y: 1, Button: tea.MouseLeft}) {
		t.Error("a click that is not the editor's is taken")
	}
}

func TestEditorButtonsWorkByClick(t *testing.T) {
	st := looks(t)["noneascii"]
	e := editorAt(t, EditorSpec{}, "o^ne| two")
	e.press(t, "a ctrl+z")
	k := e.spec.Keys
	for _, id := range []ActionID{k.Wrap, k.Numbers, k.Copy, k.Indent, k.Outdent, k.Save, k.Cut, k.Undo, k.Redo, k.SelectAll} {
		out, targets := e.View(st, 260, 4)
		i := slices.IndexFunc(targets, func(t Target) bool { return t.Action == id })
		if i < 0 {
			t.Errorf("no button for %s in %q", id, out)
			continue
		}
		res := NewMouseMap(targets, true, nil).Handle(tea.MouseClickMsg{X: targets[i].Rect.X, Y: targets[i].Rect.Y, Button: tea.MouseLeft})
		if _, handled := e.Click(res); !handled {
			t.Errorf("a click on the button of %s is not taken", id)
		}
	}
	if !e.Wrapping() || !e.LineNumbers() || e.m.text.String() != "o two" || e.m.selected() != "o two" {
		t.Errorf("the buttons lead to %q", e.marked())
	}
	for _, h := range e.Hints() {
		if _, handled := e.Act(h.Action); !handled {
			t.Errorf("the hint of %s does nothing", h.Action)
		}
	}
}

func TestEditorStatusRowFitsEveryWidth(t *testing.T) {
	for look, st := range looks(t) {
		e := editorAt(t, EditorSpec{Numbers: true}, "o^ne| two")
		e.press(t, "x")
		for w := 0; w <= 160; w++ {
			for _, h := range []int{0, 1, 2, 5} {
				out, targets := e.View(st, w, h)
				for _, r := range strings.Split(out, "\n") {
					if h > 0 && ansi.StringWidth(r) != w {
						t.Fatalf("%s, %d by %d: a row of %d cells", look, w, h, ansi.StringWidth(r))
					}
				}
				for _, target := range targets {
					if r := target.Rect; r.X+r.Width > w || r.Y+r.Height > h {
						t.Fatalf("%s, %d by %d: target %+v", look, w, h, r)
					}
				}
			}
		}
	}
}

func TestEditorShowsStateWithoutColour(t *testing.T) {
	st := looks(t)["noneascii"]
	e := editorAt(t, EditorSpec{}, "one ^two| three")
	rows := editorRows(t, e, st, 60, 3)
	if !strings.HasPrefix(rows[0], "one [two| three ") || strings.Contains(rows[2], "*") {
		t.Errorf("drawn %q and %q", rows[0], rows[2])
	}
	e.press(t, "left x")
	if rows = editorRows(t, e, st, 60, 3); !strings.HasPrefix(rows[0], "one x|two three ") || !strings.Contains(rows[2], "* ") {
		t.Errorf("drawn %q and %q", rows[0], rows[2])
	}
	e.SetFocused(false)
	if rows = editorRows(t, e, st, 60, 3); strings.Contains(rows[0], "|") {
		t.Errorf("a cursor without the focus: %q", rows[0])
	}
}

func TestEditorEscapes(t *testing.T) {
	e := newEditor(t, EditorSpec{TabWidth: 2}, "a\x1b[31m\x00\x7f\u0085\u202eb\xff\r|\tc\t\u0301d 👩\u200d💻\u00a0")
	e.SetFocused(false)
	want := `a\x1b[31m\x00\x7f\u0085\u202eb\xff\r|  c  \u0301d 👩\u200d💻\u00a0`
	for look, st := range looks(t) {
		row := editorRows(t, e, st, 100, 3)[0]
		if got := strings.TrimRight(ansi.Strip(row), " "); got != want {
			t.Errorf("%s: %q, want %q", look, got, want)
		}
	}
}

// The view of a line without wrapping moves to the side with the cursor, and the lines beside it along.
func TestEditorScrollsToTheSide(t *testing.T) {
	st := looks(t)["noneascii"]
	line := strings.Repeat("0123456789", 10)
	e := newEditor(t, EditorSpec{}, line+"\n"+line+"\nshort")
	e.press(t, "end")
	rows := editorRows(t, e, st, 30, 5)
	if !strings.HasPrefix(rows[0], "~") || !strings.Contains(rows[0], "789|") || !strings.HasPrefix(rows[1], "~") || rows[2][0] != '~' {
		t.Errorf("at the end of the line:\n%s", strings.Join(rows, "\n"))
	}
	e.press(t, "down")
	if next := editorRows(t, e, st, 30, 5); !strings.Contains(next[1], "789|") || next[1][:20] != rows[0][:20] {
		t.Errorf("a line below:\n%s", strings.Join(next, "\n"))
	}
	e.press(t, "home")
	if rows = editorRows(t, e, st, 30, 5); !strings.HasPrefix(rows[1], "|0123") || !strings.HasPrefix(rows[0], "0123") {
		t.Errorf("back at the start:\n%s", strings.Join(rows, "\n"))
	}
}

func TestEditorWraps(t *testing.T) {
	st := looks(t)["noneascii"]
	e := newEditor(t, EditorSpec{Wrap: true, Numbers: true}, strings.Repeat("abcdefghij", 5)+"\nnext")
	rows := editorRows(t, e, st, 24, 6)
	// Two cells for the numbers, two for the cursor and the end of a selection, one for the scroll bar.
	if want := "1 |abcdefghijabcdefghi"; !strings.HasPrefix(rows[0], want) || !strings.HasPrefix(rows[1], "  jabc") || !strings.HasPrefix(rows[3], "2 next") {
		t.Errorf("wrapped:\n%s", strings.Join(rows, "\n"))
	}
	e.press(t, "right right down down")
	if _, column := e.Position(); column != 41 {
		t.Errorf("down by two rows leads to column %d", column)
	}
	if e.press(t, "down"); e.m.sel.head != 53 {
		t.Errorf("down leads to %d, want the next line", e.m.sel.head)
	}
}

// The rows of a wrapped line are the same from both ends, across the blocks of a long line too.
func TestEditorRowsForwardAndBack(t *testing.T) {
	rng := rand.New(rand.NewPCG(9, 10))
	texts := []string{randomText(rng, 3000), strings.Repeat("漢x", 3*editorBlockBytes/4), strings.Repeat("a", 2*editorBlockBytes), strings.Repeat("\u0301", 10000), "",
		strings.Repeat("some words, ", 2000), randomWords(rng, 9000), strings.Repeat(" ", 2*editorBlockBytes+100)}
	for i, text := range texts {
		for _, wrap := range []bool{true, false} {
			e := newEditor(t, EditorSpec{Wrap: wrap}, text)
			e.room = 30
			var down, up []editorRow
			for r := e.rowAt(0); ; {
				down = append(down, r)
				next := e.step(r, 1)
				if next == r {
					break
				}
				if next.start < r.end || next.start > r.end+2 {
					t.Fatalf("text %d: row %v after %v", i, next, r)
				}
				r = next
			}
			if last := down[len(down)-1]; last.end != len(text) {
				t.Fatalf("text %d: the last row ends at %d of %d", i, last.end, len(text))
			}
			for r := e.rowAt(len(text)); ; {
				up = append(up, r)
				next := e.step(r, -1)
				if next == r {
					break
				}
				r = next
			}
			slices.Reverse(up)
			if !slices.Equal(down, up) {
				t.Errorf("text %d, wrap %v: %d rows down, %d up", i, wrap, len(down), len(up))
			}
		}
	}
}

func TestGoldenEditor(t *testing.T) {
	const config = "# service settings\nname: demo\nport: 8080\nenabled: true\n\tnotes: \"a rather long note that does not fit into a narrow view and has to be wrapped or clipped\"\ntitle: 漢字 \x1b[31m\r\n"
	spans := [][]TextSpan{
		{mark(config, 0, "# service settings", TextRoleComment, false)},
		{mark(config, 1, "name", TextRoleKey, false), mark(config, 1, "demo", TextRoleString, false)},
		{mark(config, 2, "port", TextRoleKey, false), mark(config, 2, "8080", TextRoleNumber, false)},
		{mark(config, 3, "enabled", TextRoleKey, false), mark(config, 3, "true", TextRoleKeyword, false)},
		{mark(config, 4, "notes", TextRoleKey, false)},
	}
	cases := []struct {
		name  string
		build func(*Editor)
	}{
		{"code", func(e *Editor) { e.press(t, "down down end 9") }},
		{"selection", func(e *Editor) { e.press(t, "down right right shift+down shift+down") }},
		{"wrap", func(e *Editor) { e.press(t, "alt+w ctrl+end") }},
		{"side", func(e *Editor) { e.press(t, "down down down down end") }},
		{"readonly", func(e *Editor) { e.SetReadOnly(true) }},
	}
	for _, c := range cases {
		for _, vr := range []struct {
			name, look string
			lang       i18n.Lang
			w, h       int
		}{
			{"narrow", "noneascii", i18n.English, 40, 10},
			{"wide", "noneascii", i18n.English, 120, 10},
			{"wide.dark", "dark", i18n.English, 120, 10},
			{"wide.de", "noneascii", i18n.German, 120, 10},
		} {
			name := fmt.Sprintf("editor.%s.%s.golden", c.name, vr.name)
			t.Run(name, func(t *testing.T) {
				e := newEditorIn(t, vr.lang, EditorSpec{Numbers: true, Highlight: func(string) [][]TextSpan { return spans }}, config)
				if cmd := e.Recolor(); cmd == nil || !e.Handle(cmd()) {
					t.Fatal("no colours")
				}
				e.View(looks(t)[vr.look], vr.w, vr.h)
				c.build(e)
				out, _ := e.View(looks(t)[vr.look], vr.w, vr.h)
				checkGolden(t, name, out+"\n")
			})
		}
	}
}

// The letters that skip the segmentation are drawn as it would draw them.
func TestWideLettersAreAlone(t *testing.T) {
	for r := rune(0x3000); r <= 0xd7ff; r++ {
		if !wideAlone(r) {
			continue
		}
		for _, next := range []string{"", "a", "\t", "漢", "한", "か", "ア", string(r)} {
			s := string(r) + next
			if n, w := clusterLen(s), ansi.StringWidth(string(r)); n != 3 || w != 2 || !unicode.IsPrint(r) {
				t.Fatalf("%q: the first character has %d bytes and %d cells", s, n, w)
			}
		}
	}
}

// At every width a click reaches every button: those that do not fit follow the sign that counts them.
func TestEditorReachesEveryButtonByClick(t *testing.T) {
	for _, width := range []int{32, 40, 60, 80, 120, 240} {
		e := newEditor(t, EditorSpec{Keys: EditorKeys{Save: "save"}}, "some text")
		e.Act(e.spec.Keys.SelectAll)
		want, got := len(e.buttons()), map[ActionID]bool{}
		for range want + 1 {
			_, targets := e.View(looks(t)["dark"], width, 6)
			more := Target{}
			for _, tg := range targets {
				if tg.Action != "" {
					got[tg.Action] = true
				}
				if tg.Item == editorMoreButtons {
					more = tg
				}
			}
			if more.Item == "" {
				break
			}
			if _, ok := e.Click(clickOn(t, targets, more.Rect.X, more.Rect.Y)); !ok {
				t.Fatal("the sign takes no click")
			}
		}
		if len(got) != want {
			t.Errorf("%d columns: %d of %d buttons: %v", width, len(got), want, got)
		}
	}
}
