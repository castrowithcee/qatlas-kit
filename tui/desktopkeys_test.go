package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestEditorDesktopKeys(t *testing.T) {
	e := newEditor(t, EditorSpec{}, "one two")
	keys := e.keys
	if res, handled := e.Update(editKey("ctrl+c")); handled {
		t.Fatalf("ctrl+c without a selection was taken: %+v", res)
	}
	e.press(t, "ctrl+a")
	for range 2 {
		if res := e.press(t, "ctrl+c"); !res.Copy || res.Text != "one two" || !e.Selected() {
			t.Fatalf("ctrl+c: %+v, selected %v", res, e.Selected())
		}
	}
	if res := e.press(t, "ctrl+x"); !res.Copy || !res.Changed || keys.Copied() != "one two" {
		t.Fatalf("ctrl+x: %+v, kept %q", res, keys.Copied())
	}
	res := e.press(t, "ctrl+v")
	if !res.Paste || res.Text != "one two" || res.Changed {
		t.Fatalf("ctrl+v: %+v", res)
	}
	e.Paste(res.Text)
	for _, step := range []struct{ key, want string }{{"ctrl+z", ""}, {"ctrl+y", "one two"}, {"alt+z", ""}} {
		e.press(t, step.key)
		if got, _ := e.Snapshot(); got != step.want {
			t.Fatalf("%s: %q, want %q", step.key, got, step.want)
		}
	}
	// What the terminal pastes arrives as before.
	e.Paste("typed by the terminal")
	if got, _ := e.Snapshot(); got != "typed by the terminal" {
		t.Fatalf("paste: %q", got)
	}
	e.SetReadOnly(true)
	if _, handled := e.Update(editKey("ctrl+v")); handled {
		t.Error("a read-only editor asked for a text")
	}
}

func TestCtrlCQuitsOnlyOutsideTextAndSelections(t *testing.T) {
	keys, _ := editorParts(t, "en")
	ctrlC := editKey("ctrl+c")
	for focus, want := range map[InputFocus]bool{InputText: false, InputNavigation: true, InputKeyCapture: true, InputNativeTerminal: false} {
		if got := keys.Is(ctrlC, ActionForceQuit, focus); got != want {
			t.Errorf("focus %d: quits %v, want %v", focus, got, want)
		}
	}
	// The table lists the editor's actions, yet the key alone asks to quit.
	if id, _ := keys.Match(ctrlC, InputNavigation); id != ActionForceQuit {
		t.Errorf("matched %q", id)
	}
	if id, ok := keys.Match(ctrlC, InputText); ok {
		t.Errorf("matched %q where text is typed", id)
	}
}

func TestMouseSelectionKeepsItsTextForCtrlC(t *testing.T) {
	sel := TextSelection{}
	if _, ok := sel.CopyKey(editKey("ctrl+c")); ok {
		t.Fatal("copied without a selection")
	}
	v := &selDoc{}
	sel.part, sel.text = v, "picked"
	for range 2 {
		if text, ok := sel.CopyKey(editKey("ctrl+c")); !ok || text != "picked" || !sel.Active() {
			t.Fatalf("copy: %q %v", text, ok)
		}
	}
	if _, ok := sel.CopyKey(tea.KeyPressMsg{Code: 'c', Text: "c"}); ok {
		t.Error("c copied")
	}
}

type editorWindow struct {
	Modal
	e *Editor
}

func (w editorWindow) Input() InputFocus { return w.e.Input() }
func (w editorWindow) Selected() bool    { return w.e.Selected() }
func (w editorWindow) Update(msg tea.KeyPressMsg) (ActionID, bool) {
	_, handled := w.e.Update(msg)
	return "", handled
}

func TestCtrlCOverAReadOnlyEditorInAWindow(t *testing.T) {
	a := newWindowApp(t, 80, 24)
	keys, text := editorParts(t, "en")
	e, err := NewEditor(EditorSpec{Keys: editorKeySet()}, keys, text)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Load("one"); err != nil {
		t.Fatal(err)
	}
	e.SetReadOnly(true)
	stack, err := NewWindowStack(a.stackSpec(), a.keys, a.text)
	if err != nil {
		t.Fatal(err)
	}
	stack.Open(editorWindow{e: e}, nil)
	press := func(name string) { stack.Update(editKey(name), a.mouse) }
	press("ctrl+c")
	if a.quits != 1 {
		t.Fatalf("without a selection: reported %d times", a.quits)
	}
	press("ctrl+a")
	press("ctrl+c")
	press("ctrl+c")
	if a.quits != 1 || keys.Copied() != "one" {
		t.Fatalf("with a selection: reported %d times, kept %q", a.quits, keys.Copied())
	}
}
