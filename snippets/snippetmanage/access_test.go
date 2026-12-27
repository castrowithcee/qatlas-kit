package snippetmanage

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetsource"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetsync"
	"github.com/castrowithcee/qatlas-kit/tui"
)

const publicKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIinventedinventedinventedinventedinve example"

func noAccess() *snippetsource.Problem {
	return &snippetsource.Problem{Kind: snippetsource.ProblemNoAccess, Step: snippetsource.StepGiveAccess, Host: "example.com",
		Ways: []snippetsource.Way{snippetsource.WayToken, snippetsource.WayDeployKey}}
}

func hostKey(changed bool) *snippetsource.Problem {
	p := &snippetsource.Problem{Kind: snippetsource.ProblemUnknownHostKey, Step: snippetsource.StepAcceptHostKey,
		HostKey: &snippetsync.HostKey{Address: "git@example.com:you/snippets.git", Host: "example.com", Type: "ssh-ed25519",
			Fingerprint: "SHA256:inventedinventedinventedinventedinventedabc", Changed: changed}}
	if changed {
		p.Kind, p.Step = snippetsource.ProblemChangedHostKey, snippetsource.StepInspectHostKey
	}
	return p
}

// failed is an overview with a source that failed with problem, as after a restart.
func failed(problem *snippetsource.Problem, actions ...snippetsource.Action) snippetsource.Overview {
	o := sample()
	o.Others[0].State, o.Others[0].Problem = snippetsource.StateFailed, problem
	o.Others[0].Actions = append([]snippetsource.Action{snippetsource.ActionDisable, snippetsource.ActionSync}, actions...)
	o.TokenHosts = nil
	return o
}

// attempted is a panel whose add stopped with problem.
func attempted(t *testing.T, f *fake, problem *snippetsource.Problem) *Panel {
	t.Helper()
	p := started(t, f)
	f.attempt = &snippetsource.Attempt{Name: "tools", Outcome: snippetsource.NeedsAccess, Problem: problem}
	clickOn(t, p, "add")
	typeIn(p, "https://example.com/tools")
	keyed(p, "ctrl+s")
	f.attempt, f.calls = nil, nil
	return p
}

func pasteToken(t *testing.T, p *Panel, token string) {
	t.Helper()
	if p.token == nil || !p.Paste(token) {
		t.Fatal("no field for the token")
	}
}

func TestTokenWay(t *testing.T) {
	for how, open := range map[string]func(t *testing.T, p *Panel){
		"mouse":    func(t *testing.T, p *Panel) { clickOn(t, p, "token") },
		"keyboard": func(t *testing.T, p *Panel) { focusOn(t, p, "token"); keyed(p, "enter") },
	} {
		t.Run(how, func(t *testing.T) {
			f := &fake{overview: sample()}
			p := attempted(t, f, noAccess())
			open(t, p)
			pasteToken(t, p, "  invented-value \n")
			if how == "mouse" {
				clickButton(t, p, tui.ActionSave)
			} else {
				keyed(p, "ctrl+s")
			}
			called(t, f, "settoken example.com ", "resume tools")
			if !slices.Equal(f.tokens, []string{"invented-value"}) || p.token != nil || p.flow != nil {
				t.Errorf("tokens %q, form %v, flow %v", f.tokens, p.token, p.flow)
			}
		})
	}
}

func TestTokenRefused(t *testing.T) {
	f := &fake{overview: sample()}
	p := attempted(t, f, noAccess())
	clickOn(t, p, "token")
	keyed(p, "ctrl+s")
	if p.token == nil || len(f.calls) != 0 {
		t.Fatal("an empty token was sent", f.calls)
	}
	out, _ := p.View(styles(t, "plain"), 80, 40)
	if !strings.Contains(out, "No token was entered.") {
		t.Error(out)
	}
	pasteToken(t, p, "invented-value")
	keyed(p, "enter") // goes to the next field, never saves
	if len(f.calls) != 0 {
		t.Fatal("enter saved", f.calls)
	}
	f.err = &snippetsource.Problem{Kind: snippetsource.ProblemTokenStore, Step: snippetsource.StepUnlockStore}
	keyed(p, "ctrl+s")
	called(t, f, "settoken example.com ")
	has(t, p, "store of the tokens", "Enter the token again.")
	clickOn(t, p, "token")
	if v := p.token.form.Values()[FieldToken].Text; v != "" {
		t.Error("the field kept the token")
	}
	// Leaving the form, such as to take the other way, empties the field.
	pasteToken(t, p, "invented-value")
	form := p.token.form
	keyed(p, "esc")
	if p.token != nil || form.Values()[FieldToken].Text != "" {
		t.Error("the field kept the token after leaving")
	}
	clickOn(t, p, "token")
	pasteToken(t, p, "invented-value")
	form = p.token.form
	p.Close()
	if form.Values()[FieldToken].Text != "" {
		t.Error("the field kept the token after closing")
	}
}

// Cancel and close while the token is stored leave a named state, and the late reply changes nothing.
func TestCancelWhileStoring(t *testing.T) {
	for _, how := range []string{"cancel", "back", "close"} {
		t.Run(how, func(t *testing.T) {
			f := &fake{overview: sample()}
			p := attempted(t, f, noAccess())
			f.block, f.entered = make(chan struct{}), make(chan struct{})
			clickOn(t, p, "token")
			pasteToken(t, p, "invented-value")
			p.ticking = false // so that the next command is a batch with the job first
			p.Update(press("ctrl+s"))
			batch := p.TakeCmd()
			cmd := batch().(tea.BatchMsg)[0] // beside the tick
			out := make(chan tea.Msg, 1)
			go func() { out <- cmd() }()
			<-f.entered
			has(t, p, "Storing the token…")
			switch how {
			case "cancel":
				clickOn(t, p, "cancel")
				if p.flow == nil {
					t.Fatal("the flow is gone")
				}
			case "back":
				keyed(p, "esc")
				has(t, p, "Cancelled.")
			case "close":
				p.Close()
			}
			msg := <-out
			next, _ := p.Handle(msg)
			run(p, next)
			if how == "close" && (p.flow != nil || p.notice != nil) || len(p.jobs) != 0 {
				t.Errorf("flow %v, jobs %v", p.flow, p.jobs)
			}
		})
	}
}

func TestDeployKeyWay(t *testing.T) {
	for how, choose := range map[string]func(t *testing.T, p *Panel, id string){
		"mouse":    clickOn,
		"keyboard": func(t *testing.T, p *Panel, id string) { focusOn(t, p, id); keyed(p, "enter") },
	} {
		t.Run(how, func(t *testing.T) {
			f := &fake{overview: sample(), public: publicKey}
			p := attempted(t, f, noAccess())
			choose(t, p, "deploykey")
			has(t, p, "deploy key", "Check again")
			if got := strings.Join(strings.Fields(view(t, p)), ""); !strings.Contains(got, strings.ReplaceAll(publicKey, " ", "")) {
				t.Error("the key is not complete", view(t, p))
			}
			p.Update(press("shift+tab")) // only to have a press that starts nothing
			focusOn(t, p, "copy")
			p.Update(press("enter"))
			if cmd := p.TakeCmd(); cmd == nil || p.keys.Copied() != publicKey {
				t.Error("nothing was copied", p.keys.Copied())
			}
			f.calls = nil
			choose(t, p, "retry")
			called(t, f, "resume tools")
		})
	}
	// Writing needs a key with write access, also on a further source.
	problem := noAccess()
	problem.Kind, problem.Step = snippetsource.ProblemReadOnly, snippetsource.StepAllowWriting
	f := &fake{overview: sample(), public: publicKey}
	p := attempted(t, f, problem)
	clickOn(t, p, "deploykey")
	has(t, p, "with write access")
}

func TestAccessFromTheRow(t *testing.T) {
	f := &fake{overview: failed(noAccess(), snippetsource.ActionSetToken, snippetsource.ActionDeployKey), public: publicKey}
	p := started(t, f)
	if got := ids(p); !slices.Contains(got, "access:team") || slices.Contains(got, "key:team") {
		t.Fatal(got)
	}
	clickOn(t, p, "access:team")
	clickOn(t, p, "token")
	pasteToken(t, p, "invented-value")
	keyed(p, "ctrl+s")
	called(t, f, "settoken example.com ", "sync team")

	// Without a problem an existing key is shown again.
	f.overview = failed(nil, snippetsource.ActionDeployKey)
	p = started(t, f)
	focusOn(t, p, "key:team")
	keyed(p, "enter")
	called(t, f, "deploykey team")
	has(t, p, "deploy key", "Copy key")
	if strings.Contains(view(t, p), "Token") {
		t.Error("a token is offered", view(t, p))
	}
	keyed(p, "esc")
	if p.flow != nil {
		t.Error("back does not leave the key")
	}
}

func TestStoredAccessThatFails(t *testing.T) {
	o := failed(noAccess(), snippetsource.ActionSetToken, snippetsource.ActionDeployKey)
	o.TokenHosts, o.Others[0].HasDeployKey = []string{"example.com"}, true
	p := started(t, &fake{overview: o})
	clickOn(t, p, "access:team")
	has(t, p, "A token for example.com is stored", "A deploy key lies on this device")
}

func TestHostKey(t *testing.T) {
	for how, choose := range map[string]func(t *testing.T, p *Panel, id string){
		"mouse":    clickOn,
		"keyboard": func(t *testing.T, p *Panel, id string) { focusOn(t, p, id); keyed(p, "enter") },
	} {
		t.Run(how, func(t *testing.T) {
			f := &fake{overview: failed(hostKey(false), snippetsource.ActionAcceptHostKey)}
			p := started(t, f)
			choose(t, p, "hostkey:team")
			has(t, p, "Server: example.com", "Key type: ssh-ed25519", "SHA256:inventedinventedinventedinventedinventedabc")
			if p.focus == "trust" {
				t.Error("enter trusts by default")
			}
			keyed(p, "enter") // try again, not trust
			called(t, f, "sync team")
			clickOn(t, p, "hostkey:team")
			choose(t, p, "later") // declined
			if p.flow != nil || len(f.accepted) != 0 {
				t.Error("declining trusted", f.accepted)
			}
			choose(t, p, "hostkey:team")
			choose(t, p, "trust")
			called(t, f, "accept team", "sync team")
			if !slices.Equal(f.accepted, []snippetsync.HostKey{*hostKey(false).HostKey}) {
				t.Error(f.accepted)
			}
		})
	}
	// A connection that stopped goes on by itself.
	f := &fake{overview: sample()}
	p := attempted(t, f, hostKey(false))
	clickOn(t, p, "trust")
	called(t, f, "accept tools", "resume tools")

	// A changed key warns and offers no consent.
	f = &fake{overview: sample()}
	p = attempted(t, f, hostKey(true))
	has(t, p, "changed", "tools of ssh")
	if slices.Contains(ids(p), "trust") {
		t.Error(ids(p))
	}
	// A key that changed meanwhile is refused and shown as such.
	f = &fake{overview: sample()}
	p = attempted(t, f, hostKey(false))
	f.err = hostKey(true)
	clickOn(t, p, "trust")
	has(t, p, "changed")
	if slices.Contains(ids(p), "trust") {
		t.Error(ids(p))
	}

	// The server shows another unknown key by now, so that is the one to look at.
	p = attempted(t, f, hostKey(false))
	other := hostKey(false)
	other.HostKey.Fingerprint = "SHA256:meanwhile"
	f.err = other
	clickOn(t, p, "trust")
	has(t, p, "SHA256:meanwhile")
	if p.focus != "retry" {
		t.Errorf("the focus is on %q", p.focus)
	}
}

// No screen, message or formatted value of the panel holds the token.
func TestPanelNeverShowsTheToken(t *testing.T) {
	token := "invented+" + strings.Repeat("Q4", 8)
	for _, lang := range []i18n.Lang{i18n.English, i18n.German} {
		f := &fake{overview: sample()}
		p := newTest(t, f, lang, Spec{})
		run(p, p.Start())
		f.attempt = &snippetsource.Attempt{Name: "team", Outcome: snippetsource.NeedsAccess, Problem: noAccess()}
		p.connected(&job{key: "team", name: "team", kind: jobAdd}, f.attempt)
		check := func(when string, extra ...any) {
			t.Helper()
			screen, _ := p.View(styles(t, "plain"), 100, 200)
			over, _, _ := p.Overlay(styles(t, "dark"), "", 100, 60, tui.Rect{Width: 100, Height: 60})
			values := append([]any{screen, over, p, *p, p.flow, p.token, p.jobs, p.notice}, extra...)
			for _, v := range values {
				if strings.Contains(fmt.Sprintf("%v %+v %#v", v, v, v), token) {
					t.Errorf("%s: the token is in %T", when, v)
				}
			}
		}
		clickOn(t, p, "token")
		pasteToken(t, p, token+"\n")
		check("typed", *p.token, p.token.form.Hints())
		f.err = &snippetsource.Problem{Kind: snippetsource.ProblemOther, Step: snippetsource.StepReadDetail}
		p.ticking = false // so that the next command is a batch with the job first
		p.Update(press("ctrl+s"))
		batch := p.TakeCmd()
		cmd := batch().(tea.BatchMsg)[0] // beside the tick
		check("sent")
		msg := cmd()
		check("replied", msg)
		next, _ := p.Handle(msg)
		run(p, next)
		check("refused")
		clickOn(t, p, "token")
		pasteToken(t, p, token)
		p.Close()
		check("closed")
	}
}
