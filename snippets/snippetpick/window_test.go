package snippetpick

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// The picker and the form open as windows of a stack: the stack gives them their input, a paste and their
// answer, and closes them on the answer.
func TestPickerAndFormAsWindowsOfAStack(t *testing.T) {
	keys := keymap(t, tui.CharsetASCII)
	text := translator(t, i18n.English, keys)
	stack, err := tui.NewWindowStack(tui.WindowStackSpec{ForceQuit: tui.ActionForceQuit, Back: tui.ActionBack,
		OnForceQuit: func() tea.Cmd { return nil }}, keys, text)
	if err != nil {
		t.Fatal(err)
	}
	var targets []tui.Target
	send := func(msg tea.Msg) {
		t.Helper()
		if _, handled := stack.Update(msg, tui.NewMouseMap(targets, true, nil)); !handled {
			t.Fatalf("%v reached the page behind", msg)
		}
		_, targets = stack.Draw(looks(t)["plain"], tui.NewFrame(keys, text), tui.FrameSpec{Width: 80, Height: 24,
			Product: "example", Workspace: "page", Input: tui.InputNavigation})
	}

	p := newPicker(t, sampleSpec(t), i18n.English)
	var answers []tui.ActionID
	stack.Open(p, func(id tui.ActionID) (tea.Cmd, bool) { answers = append(answers, id); return nil, true })
	send(tea.PasteMsg{Content: "copy"})
	send(press("enter"))
	if stack.Top() == nil || p.stage != stageValues {
		t.Fatalf("stage %d", p.stage)
	}
	send(tea.PasteMsg{Content: "out"})
	send(press("enter"))
	if stack.Active() || len(answers) != 1 || answers[0] != actEnter {
		t.Fatalf("active %v, answers %v", stack.Active(), answers)
	}
	if r, ok := p.Result(); !ok || r.Line != `cp 'a.log' 'b.txt' 'dir/c.tmp' 'out'` {
		t.Errorf("result %+v", r)
	}

	// Escape cancels with the back action.
	p = newPicker(t, sampleSpec(t), i18n.English)
	answers = nil
	stack.Open(p, func(id tui.ActionID) (tea.Cmd, bool) { answers = append(answers, id); return nil, true })
	send(press("esc"))
	if stack.Active() || len(answers) != 1 || answers[0] != tui.ActionBack || p.Done() {
		t.Errorf("active %v, answers %v", stack.Active(), answers)
	}

	list := mine(t)
	f := open(t, list, "", func(s *SaveSpec) { s.Command = "ls" })
	answers = nil
	stack.Open(f, func(id tui.ActionID) (tea.Cmd, bool) { answers = append(answers, id); return nil, true })
	send(tea.PasteMsg{Content: "listing"})
	send(press("ctrl+s"))
	if stack.Active() || len(answers) != 1 || answers[0] != tui.ActionSave {
		t.Fatalf("active %v, answers %v", stack.Active(), answers)
	}
	if s, ok := f.Saved(); !ok || s.Name != "listing" {
		t.Errorf("saved %+v %v", s, ok)
	}
}
