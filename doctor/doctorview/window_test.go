package doctorview

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// questionStack is the question of the marked repair over a screen of width by height cells, drawn by a stack.
type questionStack struct {
	t       *testing.T
	view    *View
	fake    *fake
	stack   *tui.WindowStack
	keys    *tui.Keymap
	text    tui.Translator
	width   int
	height  int
	screen  string
	targets []tui.Target
	quits   int
	cancels int
	screens []string
}

func newQuestionStack(t *testing.T, width, height int) *questionStack {
	t.Helper()
	v, f := newView(t, i18n.English)
	q := &questionStack{t: t, view: v, fake: f, keys: v.keys, text: v.text, width: width, height: height}
	stack, err := tui.NewWindowStack(tui.WindowStackSpec{ForceQuit: tui.ActionForceQuit, Back: tui.ActionBack, Help: tui.ActionHelp,
		OnForceQuit: func() tea.Cmd { q.quits++; return nil }, NewHelp: q.help,
		Overview: tui.ActionOverviewKeys{Up: actUp, Down: actDown, Enter: actEnter, Search: tui.ActionSearch, Back: tui.ActionBack,
			Overview: tui.ActionActions}}, q.keys, q.text)
	if err != nil {
		t.Fatal(err)
	}
	q.stack = stack
	selectID(t, v, "service")
	v.OpenQuestion(stack, q.cancel)
	if stack.Active() {
		t.Fatal("a window without a question")
	}
	v.Update(press("F"))
	v.OpenQuestion(stack, q.cancel)
	q.draw()
	return q
}

func (q *questionStack) cancel() tea.Cmd { q.cancels++; return nil }

func (q *questionStack) help(screens ...string) *tui.Help {
	q.screens = screens
	h, err := tui.NewHelp(tui.HelpSpec{Pages: HelpPages(), Keys: tui.HelpKeys{Left: actLeft, Right: actRight, Up: actUp, Down: actDown,
		PageUp: actPageUp, PageDown: actPageDown, Back: tui.ActionBack, Help: tui.ActionHelp}}, q.keys, q.text)
	if err != nil {
		q.t.Fatal(err)
	}
	if !h.OpenScreen(screens...) {
		q.t.Errorf("no page for the screens %q", screens)
	}
	return h
}

func (q *questionStack) draw() {
	q.screen, q.targets = q.stack.Draw(looks(q.t)["plain"], tui.NewFrame(q.keys, q.text), tui.FrameSpec{Width: q.width, Height: q.height,
		Product: "example", Workspace: "findings", Input: tui.InputNavigation})
}

func (q *questionStack) send(msg tea.Msg) tea.Cmd {
	q.t.Helper()
	cmd, handled := q.stack.Update(msg, tui.NewMouseMap(q.targets, true, nil))
	if !handled {
		q.t.Errorf("%v reached the page behind", msg)
	}
	q.draw()
	return cmd
}

// click clicks the first target of the action.
func (q *questionStack) click(id tui.ActionID) tea.Cmd {
	q.t.Helper()
	i := slices.IndexFunc(q.targets, func(tg tui.Target) bool { return tg.Action == id })
	if i < 0 {
		q.t.Fatalf("no target of %q in\n%s", id, q.screen)
	}
	return q.send(clickAt(q.targets[i].Rect.X, q.targets[i].Rect.Y))
}

func TestTheQuestionOnAWindowStack(t *testing.T) {
	f4, f9 := tea.KeyPressMsg{Code: tea.KeyF4}, tea.KeyPressMsg{Code: tea.KeyF9}
	for name, size := range map[string][2]int{"wide": {100, 30}, "smallest": {34, 10}} {
		for _, tt := range []struct {
			name    string
			do      func(q *questionStack) tea.Cmd
			open    bool
			repairs bool
		}{
			{"confirm key", func(q *questionStack) tea.Cmd { return q.send(press("y")) }, false, true},
			{"confirm click", func(q *questionStack) tea.Cmd { return q.click(actYes) }, false, true},
			{"confirm row", func(q *questionStack) tea.Cmd { q.send(f4); q.send(press("down")); return q.send(press("enter")) }, false, true},
			{"cancel key", func(q *questionStack) tea.Cmd { return q.send(press("n")) }, false, false},
			{"cancel click", func(q *questionStack) tea.Cmd { return q.click(actNo) }, false, false},
			{"back key", func(q *questionStack) tea.Cmd { return q.send(press("esc")) }, false, false},
			{"cancelled by the view", func(q *questionStack) tea.Cmd { cmd, _ := q.view.Act(actNo); return cmd }, false, false},
			{"enter", func(q *questionStack) tea.Cmd { return q.send(press("enter")) }, true, false},
			{"click beside", func(q *questionStack) tea.Cmd { return q.send(clickAt(0, 0)) }, true, false},
			{"paste", func(q *questionStack) tea.Cmd { return q.send(tea.PasteMsg{Content: "y"}) }, true, false},
			{"wheel", func(q *questionStack) tea.Cmd {
				return q.send(tea.MouseWheelMsg{X: q.width / 2, Y: q.height / 2, Button: tea.MouseWheelDown})
			}, true, false},
			{"help and back", func(q *questionStack) tea.Cmd { q.send(f9); return q.send(press("esc")) }, true, false},
			{"overview and back", func(q *questionStack) tea.Cmd { q.send(f4); return q.send(f4) }, true, false},
			{"force quit", func(q *questionStack) tea.Cmd { return q.send(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}) }, true, false},
		} {
			t.Run(name+"/"+tt.name, func(t *testing.T) {
				q := newQuestionStack(t, size[0], size[1])
				if !strings.Contains(q.screen, "example.service") {
					t.Fatalf("no question in\n%s", q.screen)
				}
				cmd := tt.do(q)
				if q.stack.Active() != tt.open || q.view.Confirming() != tt.open {
					t.Errorf("window open %v, question open %v, want %v", q.stack.Active(), q.view.Confirming(), tt.open)
				}
				if (cmd != nil) != tt.repairs {
					t.Fatalf("a command: %v, want %v", cmd != nil, tt.repairs)
				}
				if tt.repairs {
					run(t, q.view, cmd)
				}
				if got := len(q.fake.fixed) == 1 && q.fake.fixed[0].ID == "service"; got != tt.repairs {
					t.Errorf("repaired %v", q.fake.fixed)
				}
				if want := !tt.open && !tt.repairs && tt.name != "cancelled by the view"; (q.cancels == 1) != want {
					t.Errorf("cancelled %d times, want %v", q.cancels, want)
				}
				if want := strings.HasPrefix(tt.name, "force"); (q.quits == 1) != want {
					t.Errorf("force quit reported %d times", q.quits)
				}
			})
		}
	}
}

// A question left on a stack the application dropped opens on the next one, and an answer there is not lost.
func TestTheQuestionMovesToAnotherStack(t *testing.T) {
	q := newQuestionStack(t, 100, 30)
	q.view.OpenQuestion(q.stack, nil) // once more changes nothing
	q.send(press("esc"))
	if q.stack.Active() {
		t.Fatal("the question stood on the stack twice")
	}
	q.view.Update(press("F"))
	q.view.OpenQuestion(q.stack, nil)
	old := q.stack
	q.stack = newQuestionStack(t, 100, 30).stack
	q.stack.Update(press("esc"), nil)
	q.view.OpenQuestion(q.stack, nil)
	if cmd := q.send(press("y")); cmd == nil || q.stack.Active() {
		t.Error("the confirmed repair did not start")
	}
	if cmd, _ := old.Update(press("y"), nil); cmd != nil || old.Active() {
		t.Error("the window left behind answers again")
	}
}
