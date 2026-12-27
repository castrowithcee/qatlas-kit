package snippetmanage

import (
	"context"
	"flag"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetsource"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetsync"
	"github.com/castrowithcee/qatlas-kit/tui"
)

var update = flag.Bool("update", false, "rewrite the golden files")

func checkGolden(t *testing.T, name, got string) {
	t.Helper()
	golden := filepath.Join("testdata", name)
	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(golden, []byte(got), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("view differs from %s:\ngot:\n%s\nwant:\n%s", golden, got, want)
	}
}

// fake is a manager that keeps what it was asked and answers as the test says.
type fake struct {
	overview snippetsource.Overview
	calls    []string
	input    snippetsource.Input
	impact   snippetsource.Impact
	attempt  *snippetsource.Attempt
	err      error
	// block, where set, is what Connect waits for, beside the end of its context.
	block   chan struct{}
	entered chan struct{}
	// public is the deploy key, tokens what SetToken got, accepted what AcceptHostKey got.
	public   string
	tokens   []string
	accepted []snippetsync.HostKey
}

func (f *fake) SetToken(ctx context.Context, host, user string, token []byte) error {
	f.call("settoken", host, user)
	f.tokens = append(f.tokens, string(token))
	clear(token)
	if f.block != nil {
		close(f.entered)
		<-ctx.Done()
		f.call("cancelled", host)
	}
	return f.err
}

func (f *fake) DeployKey(_ context.Context, name string) (string, error) {
	f.call("deploykey", name)
	return f.public, f.err
}

func (f *fake) AcceptHostKey(_ context.Context, name string, key snippetsync.HostKey) error {
	f.call("accept", name)
	f.accepted = append(f.accepted, key)
	return f.err
}

func (f *fake) call(parts ...string) { f.calls = append(f.calls, strings.Join(parts, " ")) }

func (f *fake) Overview(context.Context) (snippetsource.Overview, error) { return f.overview, nil }

func (f *fake) CheckInput(name, address string) (snippetsource.Input, error) {
	f.call("check", name, address)
	return f.input, nil
}

func (f *fake) result(a *snippetsource.Attempt) *snippetsource.Attempt {
	if f.attempt != nil {
		return f.attempt
	}
	a.Outcome = snippetsource.Connected
	return a
}

func (f *fake) Connect(ctx context.Context, address string) *snippetsource.Attempt {
	f.call("connect", address)
	if f.block != nil {
		close(f.entered)
		select {
		case <-ctx.Done():
			f.call("cancelled", address)
		case <-f.block:
		}
	}
	return f.result(&snippetsource.Attempt{Name: "mine", Address: address, Own: true})
}

func (f *fake) Add(_ context.Context, name, address string) *snippetsource.Attempt {
	f.call("add", name, address)
	return f.result(&snippetsource.Attempt{Name: name, Address: address})
}

func (f *fake) Resume(_ context.Context, a *snippetsource.Attempt) *snippetsource.Attempt {
	f.call("resume", a.Name)
	return f.result(&snippetsource.Attempt{Name: a.Name, Address: a.Address, Own: a.Own})
}

func (f *fake) Abandon(_ context.Context, a *snippetsource.Attempt) error {
	f.call("abandon", a.Name)
	return f.err
}

func (f *fake) Sync(_ context.Context, name string) error { f.call("sync", name); return f.err }

func (f *fake) Disconnect(_ context.Context, name string) error {
	f.call("disconnect", name)
	return f.err
}

func (f *fake) Remove(_ context.Context, name string, discard bool) error {
	f.call("remove", name, map[bool]string{true: "discard"}[discard])
	return f.err
}

func (f *fake) RemoveToken(_ context.Context, host string) error {
	f.call("token", host)
	return f.err
}

func (f *fake) SetEnabled(_ context.Context, name string, on bool) (*snippetsource.Attempt, error) {
	f.call("enable", name, map[bool]string{true: "on", false: "off"}[on])
	return f.attempt, f.err
}

func (f *fake) Impact(_ context.Context, name string) (snippetsource.Impact, error) {
	f.call("impact", name)
	i := f.impact
	i.Name = name
	return i, nil
}

// sample is an overview with a connected own collection, a source of each kind and a token.
func sample() snippetsource.Overview {
	on := []snippetsource.Action{snippetsource.ActionDisable, snippetsource.ActionSync, snippetsource.ActionRemove}
	return snippetsource.Overview{
		Own: snippetsource.Source{Name: "mine", Title: "mine", Own: true, Listed: true, Enabled: true, Count: 12,
			Folder: "/home/example/snippets/mine", Address: "git@example.com:you/snippets.git", State: snippetsource.StateUpToDate,
			Actions: []snippetsource.Action{snippetsource.ActionSync, snippetsource.ActionDisconnect}},
		Others: []snippetsource.Source{
			{Name: "team", Title: "Team", Listed: true, Enabled: true, Count: 1, Address: "https://example.com/team/snippets.git",
				Access: "write", State: snippetsource.StatePending, Actions: on},
			{Name: "extra", Title: "Extra", Provided: true, Address: "https://example.org/extra.git",
				State: snippetsource.StateLocal, Actions: []snippetsource.Action{snippetsource.ActionEnable}},
		},
		TokenHosts: []string{"example.com"},
	}
}

const (
	actUp       tui.ActionID = "up"
	actDown     tui.ActionID = "down"
	actPageUp   tui.ActionID = "page.up"
	actPageDown tui.ActionID = "page.down"
	actFirst    tui.ActionID = "first"
	actLast     tui.ActionID = "last"
	actLeft     tui.ActionID = "left"
	actRight    tui.ActionID = "right"
	actEnter    tui.ActionID = "enter"
	actToggle   tui.ActionID = "toggle"
	actYes      tui.ActionID = "answer.yes"
	actNo       tui.ActionID = "answer.no"
	actNext     tui.ActionID = "next"
	actPrev     tui.ActionID = "prev"
)

func keys() Keys {
	return Keys{Form: tui.FormKeys{Up: actUp, Down: actDown, Next: actNext, Prev: actPrev, PageUp: actPageUp,
		PageDown: actPageDown, Left: actLeft, Right: actRight, First: actFirst, Last: actLast, Enter: actEnter,
		Toggle: actToggle, Save: tui.ActionSave, Back: tui.ActionBack}, Confirm: actYes, Cancel: actNo}
}

func keymap(t *testing.T) *tui.Keymap {
	t.Helper()
	act := func(id tui.ActionID, level tui.KeyLevel, help tui.TextID, key string) tui.Action {
		return tui.Action{ID: id, Level: level, DefaultKeys: []string{key}, Help: help}
	}
	k, err := tui.NewKeymap(append(tui.StandardActions(),
		act(actUp, tui.LevelMove, tui.TextKeyUp, "up"), act(actDown, tui.LevelMove, tui.TextKeyDown, "down"),
		act(actPageUp, tui.LevelMove, tui.TextKeyPageUp, "pgup"), act(actPageDown, tui.LevelMove, tui.TextKeyPageDown, "pgdown"),
		act(actFirst, tui.LevelMove, tui.TextKeyFirst, "home"), act(actLast, tui.LevelMove, tui.TextKeyLast, "end"),
		act(actLeft, tui.LevelMove, tui.TextKeyLeft, "left"), act(actRight, tui.LevelMove, tui.TextKeyRight, "right"),
		act(actEnter, tui.LevelMove, tui.TextKeyEnter, "enter"), act(actToggle, tui.LevelMove, tui.TextKeyToggle, "space"),
		act(actNext, tui.LevelMove, tui.TextKeyNext, "tab"), act(actPrev, tui.LevelMove, tui.TextKeyPrevious, "shift+tab"),
		act(actYes, tui.LevelConfirm, tui.TextKeyYes, "y"), act(actNo, tui.LevelConfirm, tui.TextKeyNo, "n"),
	), tui.CharsetUnicode)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func press(name string) tea.KeyPressMsg {
	switch name {
	case "shift+tab":
		return tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}
	case "ctrl+s":
		return tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl}
	}
	named := map[string]rune{"esc": tea.KeyEscape, "enter": tea.KeyEnter, "up": tea.KeyUp, "down": tea.KeyDown,
		"tab": tea.KeyTab, "space": tea.KeySpace, "backspace": tea.KeyBackspace}
	if code, ok := named[name]; ok {
		return tea.KeyPressMsg{Code: code}
	}
	return tea.KeyPressMsg{Code: []rune(name)[0], Text: name}
}

var allLooks = []struct {
	name    string
	profile tui.ColorProfile
	charset tui.CharsetMode
}{{"plain", tui.ProfileNone, tui.CharsetASCII}, {"dark", tui.ProfileTrueColor, tui.CharsetUnicode}}

func styles(t *testing.T, look string) tui.Styles {
	t.Helper()
	set, err := tui.NewThemeSet([]tui.Theme{tui.DarkTheme("example dark")})
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range allLooks {
		if l.name == look {
			st, ok := set.Resolve("example dark", l.profile, l.charset, nil)
			if !ok {
				t.Fatal("the example theme is unknown")
			}
			return st
		}
	}
	t.Fatal("unknown look")
	return tui.Styles{}
}

func newTest(t *testing.T, m manager, lang i18n.Lang, spec Spec) *Panel {
	t.Helper()
	k := keymap(t)
	text, err := tui.NewTranslator(lang, Catalog(), k)
	if err != nil {
		t.Fatal(err)
	}
	spec.Keys = keys()
	p, err := newPanel(spec, m, k, text)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// started is a loaded panel on m.
func started(t *testing.T, m manager) *Panel {
	t.Helper()
	p := newTest(t, m, i18n.English, Spec{})
	run(p, p.Start())
	return p
}

// run runs cmd and what follows from its messages, without the ticks of the spinner.
func run(p *Panel, cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	switch msg := cmd().(type) {
	case tea.BatchMsg:
		for _, c := range msg {
			run(p, c)
		}
	case tickMsg:
	default:
		next, _ := p.Handle(msg)
		run(p, next)
	}
}

// keyed presses the keys and runs what they start.
func keyed(p *Panel, names ...string) {
	for _, n := range names {
		p.Update(press(n))
		run(p, p.TakeCmd())
	}
}

func typeIn(p *Panel, text string) {
	for _, r := range text {
		keyed(p, string(r))
	}
}

// ids are the controls of the page.
func ids(p *Panel) []string {
	p.build()
	var out []string
	for _, c := range p.controls {
		out = append(out, c.id)
	}
	return out
}

// focusOn walks by keyboard to the control.
func focusOn(t *testing.T, p *Panel, id string) {
	t.Helper()
	for range len(ids(p)) {
		keyed(p, "up")
	}
	for range len(ids(p)) {
		if p.focus == id {
			return
		}
		keyed(p, "tab")
	}
	if p.focus != id {
		t.Fatalf("no control %q among %q", id, ids(p))
	}
}

// clickOn draws the panel, clicks the control where it stands and runs what that starts.
func clickOn(t *testing.T, p *Panel, id string) {
	t.Helper()
	_, targets := p.View(styles(t, "plain"), 80, 200)
	i := slices.IndexFunc(targets, func(tg tui.Target) bool { return tg.Item == controlRef+id })
	if i < 0 {
		t.Fatalf("no target for %q among %q", id, ids(p))
	}
	mouse := tui.NewMouseMap(targets, true, nil)
	r := mouse.Handle(tea.MouseClickMsg{X: targets[i].Rect.X, Y: targets[i].Rect.Y, Button: tea.MouseLeft})
	p.Click(r)
	run(p, p.TakeCmd())
}

func view(t *testing.T, p *Panel) string {
	t.Helper()
	out, _ := p.View(styles(t, "plain"), 80, 200)
	return out
}

func has(t *testing.T, p *Panel, parts ...string) {
	t.Helper()
	got := strings.Join(strings.Fields(view(t, p)), " ")
	for _, part := range parts {
		if !strings.Contains(got, part) {
			t.Errorf("%q is missing:\n%s", part, view(t, p))
		}
	}
}

func called(t *testing.T, f *fake, want ...string) {
	t.Helper()
	if !slices.Equal(f.calls, want) {
		t.Errorf("calls %q, want %q", f.calls, want)
	}
	f.calls = nil
}

// clickButton clicks the button of a form or a question in the window.
func clickButton(t *testing.T, p *Panel, action tui.ActionID) {
	t.Helper()
	_, targets, ok := p.Overlay(styles(t, "plain"), "", 80, 40, tui.Rect{Width: 80, Height: 40})
	i := slices.IndexFunc(targets, func(tg tui.Target) bool { return tg.Action == action && tg.Rect.Width > 3 })
	if i < 0 {
		i = slices.IndexFunc(targets, func(tg tui.Target) bool { return tg.Action == action })
	}
	if !ok || i < 0 {
		t.Fatalf("no button for %q", action)
	}
	r := targets[i].Rect
	p.Click(tui.NewMouseMap(targets, true, nil).Handle(tea.MouseClickMsg{X: r.X, Y: r.Y, Button: tea.MouseLeft}))
	run(p, p.TakeCmd())
}
