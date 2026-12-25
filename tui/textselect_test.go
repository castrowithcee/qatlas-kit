package tui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// deskKey is the key press of a key name with ctrl or shift modifiers.
func deskKey(name string) tea.KeyPressMsg {
	var mod tea.KeyMod
	if rest, ok := strings.CutPrefix(name, "ctrl+"); ok {
		name, mod = rest, tea.ModCtrl
	}
	if rest, ok := strings.CutPrefix(name, "shift+"); ok {
		name, mod = rest, mod|tea.ModShift
	}
	msg := lineKey(name)
	msg.Mod |= mod
	return msg
}

// selectedIn is the line with its selection in brackets and its cursor as "|" where nothing is selected.
func selectedIn(t *textLine) string {
	r := t.runes
	if from, to, ok := t.selection(); ok {
		return string(r[:from]) + "[" + string(r[from:to]) + "]" + string(r[to:])
	}
	return string(r[:t.cursor]) + "|" + string(r[t.cursor:])
}

func TestDesktopKeysOfALine(t *testing.T) {
	const text = "ab 日本 cd"
	for name, c := range map[string]struct {
		keys, want, copied string
	}{
		"shift+left":              {"shift+left shift+left", "ab 日本 [cd]", ""},
		"shift+right":             {"home shift+right shift+right", "[ab] 日本 cd", ""},
		"shift+home":              {"left shift+home", "[ab 日本 c]d", ""},
		"shift+end":               {"home right shift+end", "a[b 日本 cd]", ""},
		"words":                   {"ctrl+shift+left ctrl+shift+left", "ab [日本 cd]", ""},
		"back over the anchor":    {"left shift+left shift+right shift+right", "ab 日本 c[d]", ""},
		"left collapses":          {"left shift+left shift+left left", "ab 日本| cd", ""},
		"right collapses":         {"shift+home right", "ab 日本 cd|", ""},
		"home drops":              {"shift+left home", "|ab 日本 cd", ""},
		"select all":              {"left ctrl+a", "[ab 日本 cd]", ""},
		"type replaces":           {"ctrl+a x", "x|", ""},
		"backspace removes":       {"shift+left shift+left backspace", "ab 日本 |", ""},
		"delete removes":          {"ctrl+a delete", "|", ""},
		"word deletion removes":   {"left shift+left ctrl+w", "ab 日本 |d", ""},
		"to end removes":          {"home shift+right ctrl+k", "|b 日本 cd", ""},
		"copy keeps":              {"shift+left shift+left ctrl+c ctrl+c", "ab 日本 [cd]", "cd"},
		"cut":                     {"shift+left shift+left ctrl+x", "ab 日本 |", "cd"},
		"copy and paste":          {"ctrl+a ctrl+c end ctrl+v", "ab 日本 cdab 日本 cd|", "ab 日本 cd"},
		"paste replaces":          {"shift+left shift+left ctrl+c ctrl+a ctrl+v", "cd|", "cd"},
		"undo typing by word":     {"x y space z ctrl+z", "ab 日本 cdxy |", ""},
		"undo all typing":         {"x y space z ctrl+z ctrl+z", "ab 日本 cd|", ""},
		"redo":                    {"x y ctrl+z ctrl+y", "ab 日本 cdxy|", ""},
		"undo deletion":           {"ctrl+u ctrl+z", "ab 日本 cd|", ""},
		"undo cut":                {"ctrl+a ctrl+x ctrl+z", "[ab 日本 cd]", "ab 日本 cd"},
		"undo replacement":        {"ctrl+a x ctrl+z", "[ab 日本 cd]", ""},
		"backspaces join":         {"backspace backspace ctrl+z", "ab 日本 cd|", ""},
		"a move ends the step":    {"backspace left right backspace ctrl+z", "ab 日本 c|", ""},
		"a new change ends redo":  {"x ctrl+z y ctrl+y", "ab 日本 cdy|", ""},
		"ctrl+y after a deletion": {"ctrl+u ctrl+y", "|", ""},
	} {
		keys, err := NewKeymap(sampleActions(), CharsetUnicode)
		if err != nil {
			t.Fatal(err)
		}
		line := newTextLine(text)
		for _, k := range strings.Fields(c.keys) {
			msg := deskKey(k)
			switch {
			case k == "space":
				msg = tea.KeyPressMsg{Code: ' ', Text: " "}
			case len(k) == 1:
				msg = tea.KeyPressMsg{Code: rune(k[0]), Text: k}
			}
			line.edit(msg, false, keys)
		}
		if got := selectedIn(&line); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
		if got := keys.Copied(); got != c.copied {
			t.Errorf("%s: copied %q, want %q", name, got, c.copied)
		}
		if got, ok := keys.TakeCopy(); got != c.copied || ok != (c.copied != "") {
			t.Errorf("%s: TakeCopy gives %q, %v", name, got, ok)
		}
	}
}

func TestDesktopKeysWithoutSelectionOrHistory(t *testing.T) {
	line := newTextLine("abc")
	for _, k := range []string{"ctrl+c", "ctrl+x", "ctrl+z", "ctrl+y"} {
		if handled, changed := line.edit(deskKey(k), false, nil); handled || changed || line.String() != "abc" {
			t.Errorf("%s: handled %v changed %v", k, handled, changed)
		}
	}
	if handled, changed := line.edit(deskKey("ctrl+v"), false, nil); !handled || changed {
		t.Errorf("ctrl+v with nothing copied: handled %v changed %v", handled, changed)
	}
}

func TestHistoryIsBoundedAndCleared(t *testing.T) {
	line := newTextLine("")
	for range 3 * lineUndoSteps {
		line.insert("x")
	}
	if len(line.undo) != lineUndoSteps {
		t.Errorf("%d steps", len(line.undo))
	}
	line.insert(strings.Repeat("y", 2*lineUndoRunes))
	line.insert("z")
	if len(line.undo) != 1 {
		t.Errorf("a long text keeps %d steps", len(line.undo))
	}
	line.edit(deskKey("ctrl+z"), false, nil)
	line.insert("a")
	kept := []rune{}
	states := append(slices.Clone(line.undo), line.redo...)
	line.clear()
	for _, s := range states {
		kept = append(kept, s.runes...)
	}
	if len(states) == 0 || !zeroed(kept) || line.undo != nil || line.redo != nil {
		t.Error("clear leaves the history")
	}
}

func TestMaskedLineCopiesAndKeepsNothing(t *testing.T) {
	keys, err := NewKeymap(sampleActions(), CharsetUnicode)
	if err != nil {
		t.Fatal(err)
	}
	line := newTextLine("example secret")
	line.secret = true
	line.insert(" one")
	for _, k := range []string{"ctrl+a", "ctrl+c", "ctrl+x", "ctrl+z", "ctrl+y"} {
		handled, changed := line.edit(deskKey(k), true, keys)
		if k != "ctrl+a" && (handled || changed) {
			t.Errorf("%s: handled %v changed %v", k, handled, changed)
		}
	}
	line.edit(deskKey("backspace"), true, keys)
	if _, ok := keys.TakeCopy(); ok || keys.Copied() != "" || line.undo != nil || line.redo != nil {
		t.Errorf("a masked line gave or kept its text: %q", keys.Copied())
	}
	line.insert("typed")
	line.selectWord(2)
	if from, to, ok := line.selection(); !ok || from != 0 || to != len(line.runes) {
		t.Errorf("a double click selects %d to %d", from, to)
	}

	// Masking a plain line forgets its history; revealed again it has none of the masked text.
	line = newTextLine("")
	line.insert("visible")
	kept := line.undo
	line.insert(" more")
	kept = line.undo
	line.edit(deskKey("end"), true, keys)
	for _, s := range kept {
		if !zeroed(s.runes) {
			t.Error("masking left the history")
		}
	}
	line.insert(" hidden")
	if line.undo != nil {
		t.Error("a masked line kept a state")
	}
	line.edit(deskKey("ctrl+z"), false, keys)
	if line.String() != "visible more hidden" {
		t.Errorf("undo of a revealed line gives %q", line.String())
	}
}

func TestMouseInAFormField(t *testing.T) {
	f := newSampleForm(t, i18n.English, nil)
	f.fields[f.index("name")].line.reset("one 日本 three")
	f.Focus("name")
	clicks := &Clicks{}
	var m *MouseMap
	var at Rect
	draw := func() {
		_, targets := f.View(looks(t)["dark"], 60, 12)
		m = NewMouseMap(targets, true, clicks)
		for _, tg := range targets {
			if tg.line == &f.fields[f.focus].line.textLine {
				at = tg.Rect
			}
		}
	}
	send := func(msg tea.MouseMsg) {
		f.Click(m.Handle(msg))
		draw()
	}
	line := func() string { return selectedIn(&f.fields[f.focus].line.textLine) }
	draw()
	left := func(x int) tea.Mouse { return tea.Mouse{X: at.X + x, Y: at.Y, Button: tea.MouseLeft} }

	send(tea.MouseClickMsg(left(2)))
	send(tea.MouseReleaseMsg(left(2)))
	if got := line(); got != "on|e 日本 three" {
		t.Errorf("click: %q", got)
	}
	// 日本 takes four cells from column 4.
	clicks.last = lastClick{}
	send(tea.MouseClickMsg(left(6)))
	send(tea.MouseMotionMsg(left(10)))
	send(tea.MouseReleaseMsg(left(10)))
	if got := line(); got != "one 日[本 t]hree" {
		t.Errorf("drag: %q", got)
	}
	f.Update(tea.KeyPressMsg{Code: 'X', Text: "X"})
	if got := line(); got != "one 日X|hree" {
		t.Errorf("typing over the selection: %q", got)
	}
	draw()
	clicks.last = lastClick{}
	send(tea.MouseClickMsg(left(1)))
	send(tea.MouseReleaseMsg(left(1)))
	send(tea.MouseClickMsg(left(1)))
	send(tea.MouseReleaseMsg(left(1)))
	if got := line(); got != "[one] 日Xhree" {
		t.Errorf("double click: %q", got)
	}
	var sel TextSelection
	sel.Mouse(m, tea.MouseClickMsg(left(1)))
	if sel.Holds() {
		t.Error("a press in a field starts a selection of the screen")
	}

	f.Focus("token")
	f.Paste("example secret")
	draw()
	clicks.last = lastClick{}
	send(tea.MouseClickMsg(left(1)))
	send(tea.MouseReleaseMsg(left(1)))
	send(tea.MouseClickMsg(left(1)))
	send(tea.MouseReleaseMsg(left(1)))
	if got := line(); got != "[example secret]" {
		t.Errorf("double click in a masked field: %q", got)
	}
	f.Update(deskKey("ctrl+c"))
	f.Update(deskKey("ctrl+x"))
	f.Update(deskKey("ctrl+z"))
	if got := line(); got != "[example secret]" || f.table.Copied() != "" || f.fields[f.focus].line.undo != nil {
		t.Errorf("a masked field gave something away: %q %q", got, f.table.Copied())
	}
}

func TestSelectionIsDrawnOverAFieldThatScrolls(t *testing.T) {
	line := newTextLine("abcdefghij")
	line.edit(deskKey("shift+left"), false, nil)
	line.edit(deskKey("shift+left"), false, nil)
	st := looks(t)["dark"]
	view := line.view(5, st, true, "")
	if got := ansi.Strip(view); got != "efghi" || !strings.Contains(view, st.Render(StyleActiveRow, "i")) {
		t.Errorf("view %q", view)
	}
	// Left of the field the drag reaches the character before the first shown, which scrolls.
	if got := line.posAt(-1); got != line.offset-1 {
		t.Errorf("posAt(-1) = %d with offset %d", got, line.offset)
	}
}
