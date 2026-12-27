package snippetmanage

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetsource"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// activate runs a control by keyboard or by mouse.
var ways = map[string]func(t *testing.T, p *Panel, id string){
	"keyboard": func(t *testing.T, p *Panel, id string) { focusOn(t, p, id); keyed(p, "enter") },
	"mouse":    clickOn,
}

func TestActions(t *testing.T) {
	for name, activate := range ways {
		t.Run(name, func(t *testing.T) {
			changed := 0
			f := &fake{overview: sample()}
			p := newTest(t, f, i18n.English, Spec{Changed: func() { changed++ }})
			run(p, p.Start())

			activate(t, p, "sync:mine")
			called(t, f, "sync mine")
			has(t, p, "Synced.")
			activate(t, p, "switch:team")
			called(t, f, "enable team off")
			activate(t, p, "switch:extra")
			called(t, f, "enable extra on")
			activate(t, p, "sync:team")
			called(t, f, "sync team")

			activate(t, p, "disconnect:mine")
			called(t, f, "impact mine")
			has(t, p, "Disconnect the repository?", "stay on this device")
			keyed(p, "enter") // enter cancels
			called(t, f)
			activate(t, p, "disconnect:mine")
			keyed(p, "y")
			called(t, f, "impact mine", "disconnect mine")

			activate(t, p, "remove:team")
			keyed(p, "n")
			called(t, f, "impact team")
			activate(t, p, "remove:team")
			keyed(p, "y")
			called(t, f, "impact team", "remove team ")

			activate(t, p, "token:example.com")
			has(t, p, "Remove the token for example.com?")
			keyed(p, "y")
			called(t, f, "token example.com")
			if changed != 6 {
				t.Errorf("changed %d times", changed)
			}
		})
	}
}

// What was never sent takes a consent of its own.
func TestRemoveUnsent(t *testing.T) {
	f := &fake{overview: sample(), impact: snippetsource.Impact{Count: 3, Unsent: true, Detail: "2 commits", HasDeployKey: true, TokenHost: "example.com"}}
	p := started(t, f)
	clickOn(t, p, "remove:team")
	has(t, p, "were not sent", "deploy key is deleted", "token for example.com stays")
	keyed(p, "y")
	has(t, p, "Delete the changes that were not sent?")
	keyed(p, "enter")
	called(t, f, "impact team")
	clickOn(t, p, "remove:team")
	keyed(p, "y", "y")
	called(t, f, "impact team", "remove team discard")
}

func TestConnectForm(t *testing.T) {
	over := sample()
	over.Own.Address, over.Own.State = "", snippetsource.StateLocal
	over.Own.Actions = []snippetsource.Action{snippetsource.ActionConnect}
	for name, activate := range ways {
		t.Run(name, func(t *testing.T) {
			f := &fake{overview: over}
			p := started(t, f)
			has(t, p, "Only on this device")
			activate(t, p, "connect")
			if p.Input() != tui.InputText {
				t.Fatal("no text field")
			}
			typeIn(p, "git@example.com:you/snippets.git")
			keyed(p, "enter") // enter never sends
			called(t, f)
			keyed(p, "ctrl+s")
			called(t, f, "check  git@example.com:you/snippets.git", "connect git@example.com:you/snippets.git")
			has(t, p, "Connected.")
		})
	}
}

func TestAddForm(t *testing.T) {
	f := &fake{overview: sample()}
	p := started(t, f)
	clickOn(t, p, "add")
	typeIn(p, "https://example.com/you/Tools.git")
	if name, _ := p.form.values(); name != "Tools" {
		t.Errorf("suggested %q", name)
	}
	keyed(p, "tab", "backspace")
	typeIn(p, "z")
	keyed(p, "shift+tab")
	typeIn(p, "x")
	if name, _ := p.form.values(); name != "Toolz" {
		t.Errorf("the typed name became %q", name)
	}

	// A double address is a hint: sending again goes on.
	f.input.SameAddress = "team"
	keyed(p, "ctrl+s")
	has(t, p, "Team has this address already")
	keyed(p, "ctrl+s")
	if p.form != nil || f.calls[len(f.calls)-1] != "add Toolz https://example.com/you/Tools.gitx" {
		t.Errorf("calls %q", f.calls)
	}
}

func TestFormProblems(t *testing.T) {
	f := &fake{overview: sample(), input: snippetsource.Input{
		Address: &snippetsource.Problem{Kind: snippetsource.ProblemAddress, Step: snippetsource.StepFixAddress},
		Name:    &snippetsource.Problem{Kind: snippetsource.ProblemNameTaken, Step: snippetsource.StepOtherName}}}
	p := started(t, f)
	clickOn(t, p, "add")
	keyed(p, "ctrl+s")
	has(t, p, "This name cannot be used.")
	typeIn(p, "nonsense")
	keyed(p, "ctrl+s")
	has(t, p, "This address cannot be used.", "Correct the address.", "A source has this name already.")
	keyed(p, "esc")
	if p.form != nil {
		t.Error("the form stays")
	}
	if act, _ := p.Update(press("esc")); act != tui.ActionBack {
		t.Errorf("back gave %q", act)
	}
}

func TestStates(t *testing.T) {
	for want, change := range map[string]func(s *snippetsource.Source){
		"Only on this device.":             func(s *snippetsource.Source) { s.State = snippetsource.StateLocal },
		"Connected, not transferred yet.":  func(s *snippetsource.Source) { s.State = snippetsource.StateNew },
		"Up to date.":                      func(s *snippetsource.Source) { s.State = snippetsource.StateUpToDate },
		"Changes wait to be sent.":         func(s *snippetsource.Source) { s.State = snippetsource.StatePending },
		"Off.":                             func(s *snippetsource.Source) { s.Enabled = false },
		"read only":                        func(s *snippetsource.Source) { s.Access = "read" },
		"Another action runs for this sou": func(s *snippetsource.Source) { s.Busy, s.Actions = true, nil },
		"The server cannot be reached. Try again. dial failed": func(s *snippetsource.Source) {
			s.State = snippetsource.StateFailed
			s.Problem = &snippetsource.Problem{Kind: snippetsource.ProblemUnreachable, Step: snippetsource.StepRetry, Detail: "dial failed"}
		},
	} {
		over := sample()
		change(&over.Others[0])
		over.Others, over.TokenHosts = over.Others[:1], nil
		over.Own.State = snippetsource.StateLocal
		p := started(t, &fake{overview: over})
		got := strings.Join(strings.Fields(view(t, p)), " ")
		_, others, _ := strings.Cut(got, "More snippets")
		if !strings.Contains(others, want) {
			t.Errorf("%q is missing:\n%s", want, got)
		}
	}
}

// Texts of others never reach the terminal as control characters, and a long detail is cut.
func TestForeignText(t *testing.T) {
	over := sample()
	evil := "x\x1b]0;owned\a\x1b[2J\r"
	over.Others[0].Title, over.Others[0].Address, over.TokenHosts = evil, evil, []string{evil}
	over.Own.Folder = evil
	over.Own.Problem = &snippetsource.Problem{Kind: snippetsource.ProblemOther, Step: snippetsource.StepReadDetail,
		Detail: evil + strings.Repeat("\nmore", 40)}
	f := &fake{overview: over, impact: snippetsource.Impact{Folder: evil, Unsent: true, Detail: evil, TokenHost: evil},
		err: &snippetsource.Problem{Kind: snippetsource.ProblemOther, Step: snippetsource.StepReadDetail, Detail: evil}}
	p := started(t, f)
	check := func() {
		t.Helper()
		out := view(t, p)
		if strings.ContainsAny(out, "\x1b\a\r") {
			t.Errorf("control characters in %q", out)
		}
	}
	check()
	if n := strings.Count(view(t, p), "more"); n > 5 {
		t.Errorf("%d lines of a detail", n)
	}
	clickOn(t, p, "sync:team")
	check()
	clickOn(t, p, "remove:team")
	check()
}

// A connection that waits for access shows why, and goes on or is given up.
func TestBlocked(t *testing.T) {
	problem := &snippetsource.Problem{Kind: snippetsource.ProblemNoAccess, Step: snippetsource.StepGiveAccess,
		Ways: []snippetsource.Way{snippetsource.WayToken}}
	blocked := func() *snippetsource.Attempt {
		return &snippetsource.Attempt{Name: "tools", Outcome: snippetsource.NeedsAccess, Problem: problem}
	}
	for how, open := range map[string]func(t *testing.T, p *Panel){
		"add": func(t *testing.T, p *Panel) {
			clickOn(t, p, "add")
			typeIn(p, "https://example.com/tools")
			keyed(p, "ctrl+s")
		},
		"enable": func(t *testing.T, p *Panel) { clickOn(t, p, "switch:extra") },
		"sync":   func(t *testing.T, p *Panel) { clickOn(t, p, "sync:team") },
	} {
		t.Run(how, func(t *testing.T) {
			f := &fake{overview: sample()}
			p := started(t, f)
			f.attempt = blocked()
			if how == "sync" {
				f.err = problem
			}
			open(t, p)
			has(t, p, "may not open the repository", "token or a deploy key")
			f.calls = nil
			clickOn(t, p, "retry")
			if how == "sync" {
				called(t, f, "sync team")
				clickOn(t, p, "later")
			} else {
				called(t, f, "resume tools")
				has(t, p, "may not open")
				clickOn(t, p, "giveup")
				called(t, f, "abandon tools")
			}
			if p.flow != nil {
				t.Error("the flow stays")
			}
		})
	}
	f := &fake{overview: sample()}
	p := started(t, f)
	f.err = &snippetsource.Problem{Kind: snippetsource.ProblemUnknownHostKey, Step: snippetsource.StepAcceptHostKey}
	clickOn(t, p, "sync:team")
	has(t, p, "is not known yet", "Try again")
}

// connecting starts a connection that waits, and returns the message it ends with.
func connecting(t *testing.T) (*fake, *Panel, chan tea.Msg) {
	t.Helper()
	over := sample()
	over.Own.Address, over.Own.Actions = "", []snippetsource.Action{snippetsource.ActionConnect}
	f := &fake{overview: over, block: make(chan struct{}), entered: make(chan struct{})}
	p := started(t, f)
	clickOn(t, p, "connect")
	typeIn(p, "git@example.com:you/snippets.git")
	p.Update(press("ctrl+s"))
	// The check runs and answers with the connection, which starts beside its tick.
	check := p.TakeCmd()().(tea.BatchMsg)[0] // beside the tick
	job, _ := p.Handle(check())
	out := make(chan tea.Msg, 1)
	go func() { out <- job() }()
	<-f.entered
	return f, p, out
}

func TestCancelConnect(t *testing.T) {
	for how, cancel := range map[string]func(t *testing.T, p *Panel){
		"button": func(t *testing.T, p *Panel) { clickOn(t, p, "cancel") },
		"back":   func(t *testing.T, p *Panel) { keyed(p, "esc") },
	} {
		t.Run(how, func(t *testing.T) {
			f, p, out := connecting(t)
			has(t, p, "Connecting…", "Cancel")
			cancel(t, p)
			has(t, p, "Cancelled.")
			msg := <-out
			next, _ := p.Handle(msg)
			run(p, next)
			if p.flow != nil || len(p.jobs) != 0 || f.calls[len(f.calls)-1] != "cancelled git@example.com:you/snippets.git" {
				t.Errorf("flow %v, jobs %v, calls %q", p.flow, p.jobs, f.calls)
			}
		})
	}
}

// Closing cancels and does not wait, and the late reply changes nothing on the screen.
func TestCloseWhileRunning(t *testing.T) {
	f, p, out := connecting(t)
	changed := 0
	p.spec.Changed = func() { changed++ }
	p.Close()
	msg := <-out
	if cmd, handled := p.Handle(msg); !handled || cmd != nil || p.notice != nil || p.flow != nil || changed != 1 {
		t.Errorf("handled %v, cmd %v, changed %d", handled, cmd != nil, changed)
	}
	if f.calls[len(f.calls)-1] != "cancelled git@example.com:you/snippets.git" {
		t.Errorf("calls %q", f.calls)
	}
}

// A reply that a newer call replaced is dropped.
func TestStaleReply(t *testing.T) {
	f := &fake{overview: sample()}
	p := started(t, f)
	p.Update(press("enter")) // sync of the own collection
	old := p.TakeCmd()
	p.act(tui.ActionBack)
	p.Close()
	run(p, p.Start())
	clickOn(t, p, "sync:mine")
	p.notice = nil
	f.err = &snippetsource.Problem{Kind: snippetsource.ProblemOther, Step: snippetsource.StepReadDetail, Detail: "late"}
	run(p, old)
	if p.notice != nil {
		t.Errorf("notice %q", p.notice.msg.Text)
	}
	seq := p.loadSeq
	p.load()
	first := p.TakeCmd()
	p.load()
	f.overview.Own.Count = 99
	run(p, p.TakeCmd())
	f.overview.Own.Count = 1
	run(p, first)
	if p.overview.Own.Count != 99 || p.loadSeq != seq+2 {
		t.Errorf("count %d", p.overview.Own.Count)
	}
}

// A running action blocks neither the other sources nor the way around.
func TestRunningDoesNotBlock(t *testing.T) {
	f := &fake{overview: sample()}
	p := started(t, f)
	focusOn(t, p, "sync:mine")
	p.Update(press("enter"))
	held := p.TakeCmd()
	has(t, p, "Syncing…")
	if ids(p); p.focus != "cancel:mine" {
		t.Errorf("focus %q left its place", p.focus)
	}
	clickOn(t, p, "sync:team")
	called(t, f, "sync team")
	clickOn(t, p, "cancel:mine")
	has(t, p, "Cancelled.")
	run(p, held)
}

func TestInWindowStack(t *testing.T) {
	f := &fake{overview: sample()}
	p := started(t, f)
	k := p.keys
	s, err := tui.NewWindowStack(tui.WindowStackSpec{ForceQuit: tui.ActionForceQuit, OnForceQuit: func() tea.Cmd { return nil },
		Back: tui.ActionBack}, k, p.text)
	if err != nil {
		t.Fatal(err)
	}
	run(p, p.Open(s))
	st := styles(t, "plain")
	frame := func() []tui.Target {
		_, targets, ok := p.Overlay(st, "", 80, 40, tui.Rect{Width: 80, Height: 40})
		if !ok {
			t.Fatal("no window")
		}
		return targets
	}
	frame()
	s.Update(press("enter"), nil)
	run(p, p.TakeCmd())
	called(t, f, "sync mine")
	s.Update(press("esc"), nil)
	if s.Active() || !p.closed {
		t.Error("back does not close")
	}
	run(p, p.Open(s))
	if len(frame()) == 0 {
		t.Error("no targets")
	}
}

// Every kind and step of snippetsource has a text in both languages.
func TestEveryProblemHasTexts(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "../snippetsource/problem.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	ast.Inspect(file, func(n ast.Node) bool {
		spec, ok := n.(*ast.ValueSpec)
		if !ok {
			return true
		}
		kind, ok := spec.Type.(*ast.Ident)
		if !ok || kind.Name != "Kind" && kind.Name != "Step" {
			return true
		}
		value, err := strconv.Unquote(spec.Values[0].(*ast.BasicLit).Value)
		if err != nil {
			t.Fatal(err)
		}
		id := kindText(snippetsource.Kind(value))
		if kind.Name == "Step" {
			id = stepText(snippetsource.Step(value))
		}
		found++
		for _, lang := range []i18n.Lang{i18n.English, i18n.German} {
			if Catalog()[lang][id] == "" {
				t.Errorf("%s has no text %s", lang, id)
			}
		}
		return true
	})
	if found < 50 {
		t.Fatalf("only %d constants found", found)
	}
	for id := range Catalog()[i18n.English] {
		if Catalog()[i18n.German][id] == "" {
			t.Errorf("no German text %s", id)
		}
	}
}

// Every answer and every button of a form takes the mouse.
func TestMouseInWindows(t *testing.T) {
	f := &fake{overview: sample()}
	p := started(t, f)
	for _, id := range []string{"disconnect:mine", "remove:team", "token:example.com"} {
		f.calls = nil
		clickOn(t, p, id)
		clickButton(t, p, actNo)
		if p.ask != nil {
			t.Fatalf("%s: cancel does not close", id)
		}
		clickOn(t, p, id)
		clickButton(t, p, actYes)
		if p.ask != nil || len(f.calls) == 0 {
			t.Fatalf("%s: calls %q", id, f.calls)
		}
	}
	f.calls = nil
	clickOn(t, p, "add")
	clickButton(t, p, tui.ActionBack)
	if p.form != nil {
		t.Fatal("cancel does not close the form")
	}
	clickOn(t, p, "add")
	typeIn(p, "https://example.com/tools")
	clickButton(t, p, tui.ActionSave)
	called(t, f, "check tools https://example.com/tools", "add tools https://example.com/tools")
}

// Two questions that are read at the same time keep their own meaning.
func TestQuestionsBesideEachOther(t *testing.T) {
	f := &fake{overview: sample()}
	p := started(t, f)
	p.press("remove:team")
	first := p.TakeCmd()
	p.press("disconnect:mine")
	second := p.TakeCmd()
	run(p, first)
	run(p, second) // dropped, as a question is open
	p.Update(press("y"))
	run(p, p.TakeCmd())
	called(t, f, "impact team", "impact mine", "remove team ")
}

func TestUpAtTheTopIsLeftToTheApplication(t *testing.T) {
	p := started(t, &fake{overview: sample()})
	if _, handled := p.Update(press("up")); handled {
		t.Error("up at the first control is taken")
	}
	p.Update(press("down"))
	if _, handled := p.Update(press("up")); !handled {
		t.Error("up at the second control is not taken")
	}
	if _, handled := p.Update(press("shift+tab")); !handled {
		t.Error("shift+tab at the first control is not taken")
	}
}
