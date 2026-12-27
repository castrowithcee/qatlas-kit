package snippetmanage

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetsource"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// The goldens fix the overview, the forms, the questions and the states of a connection byte for byte, in English and
// German, wide and narrow, with and without colour. Run with -update to rewrite them.
func TestGoldenPanel(t *testing.T) {
	problem := &snippetsource.Problem{Kind: snippetsource.ProblemNoAccess, Step: snippetsource.StepGiveAccess,
		Detail: "git: authentication failed", Ways: []snippetsource.Way{snippetsource.WayToken}}
	local := func() snippetsource.Overview {
		o := sample()
		o.Own.Address, o.Own.Count, o.Own.State = "", 0, snippetsource.StateLocal
		o.Own.Actions = []snippetsource.Action{snippetsource.ActionConnect}
		o.Others[0].State, o.Others[0].Problem = snippetsource.StateFailed, problem
		o.TokenHosts = nil
		return o
	}
	for _, tt := range []struct {
		name, look    string
		lang          i18n.Lang
		width, height int
		over          func() snippetsource.Overview
		do            func(p *Panel)
	}{
		{"overview.golden", "plain", i18n.English, 80, 30, sample, nil},
		{"overview.de.golden", "plain", i18n.German, 80, 30, sample, nil},
		{"overview.dark.golden", "dark", i18n.English, 80, 30, sample, nil},
		{"overview.narrow.golden", "plain", i18n.English, 32, 60, sample, nil},
		{"overview.local.golden", "plain", i18n.English, 70, 30, local, nil},
		{"overview.local.de.golden", "plain", i18n.German, 70, 30, local, nil},
		{"add.golden", "plain", i18n.English, 70, 22, sample, func(p *Panel) { p.openForm(false) }},
		{"connect.de.golden", "plain", i18n.German, 70, 18, sample, func(p *Panel) { p.openForm(true) }},
		{"connect.narrow.golden", "plain", i18n.English, 32, 22, sample, func(p *Panel) { p.openForm(true) }},
		{"running.golden", "plain", i18n.English, 60, 30, sample, func(p *Panel) { p.sync("team") }},
		{"connecting.golden", "plain", i18n.English, 60, 8, sample, func(p *Panel) {
			p.connecting(p.start("mine", "mine", jobConnect, nil))
		}},
		{"blocked.golden", "dark", i18n.English, 60, 12, sample, func(p *Panel) {
			p.connected(&job{key: "tools", name: "tools", kind: jobAdd},
				&snippetsource.Attempt{Name: "tools", Outcome: snippetsource.NeedsAccess, Problem: problem})
		}},
		{"remove.golden", "plain", i18n.English, 70, 20, sample, func(p *Panel) {
			p.impacted(&job{key: "team", then: jobRemove}, result{impact: snippetsource.Impact{Name: "team", Count: 4,
				Folder: "/home/example/snippets/team", Unsent: true, Detail: "2 changes were not sent", HasDeployKey: true,
				TokenHost: "example.com"}})
		}},
		{"token.golden", "plain", i18n.English, 70, 20, sample, blockedOn(noAccess(), "token")},
		{"token.narrow.golden", "plain", i18n.German, 32, 26, sample, blockedOn(noAccess(), "token")},
		{"access.de.golden", "plain", i18n.German, 70, 20, sample, blockedOn(noAccess(), "")},
		{"access.narrow.golden", "plain", i18n.English, 32, 30, sample, blockedOn(noAccess(), "")},
		{"deploykey.golden", "plain", i18n.English, 70, 20, sample, blockedOn(noAccess(), "deploykey")},
		{"deploykey.narrow.golden", "plain", i18n.German, 32, 34, sample, blockedOn(noAccess(), "deploykey")},
		{"deploykey.dark.golden", "dark", i18n.English, 70, 20, sample, blockedOn(noAccess(), "deploykey")},
		{"hostkey.golden", "plain", i18n.English, 70, 20, sample, blockedOn(hostKey(false), "")},
		{"hostkey.de.golden", "plain", i18n.German, 70, 20, sample, blockedOn(hostKey(false), "")},
		{"hostkey.narrow.golden", "plain", i18n.English, 32, 30, sample, blockedOn(hostKey(false), "")},
		{"hostkey.changed.golden", "plain", i18n.German, 70, 20, sample, blockedOn(hostKey(true), "")},
		{"overview.access.golden", "plain", i18n.English, 80, 34, func() snippetsource.Overview {
			return failed(noAccess(), snippetsource.ActionSetToken, snippetsource.ActionDeployKey)
		}, nil},
		{"overview.hostkey.de.golden", "plain", i18n.German, 80, 36, func() snippetsource.Overview {
			return failed(hostKey(false), snippetsource.ActionAcceptHostKey)
		}, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := newTest(t, &fake{overview: tt.over(), public: publicKey}, tt.lang, Spec{})
			run(p, p.Start())
			if tt.do != nil {
				tt.do(p)
			}
			out, _ := p.View(styles(t, tt.look), tt.width, tt.height)
			// A question shows its answers in its window.
			if p.ask != nil {
				var ok bool
				if out, _, ok = p.Overlay(styles(t, tt.look), "", tt.width, tt.height, tui.Rect{Width: tt.width, Height: tt.height}); !ok {
					t.Fatal("the question does not fit")
				}
			}
			checkGolden(t, tt.name, out+"\n")
		})
	}
}

// The window over a screen keeps the screen around it.
func TestGoldenWindow(t *testing.T) {
	for _, tt := range []struct {
		name, look string
		lang       i18n.Lang
	}{{"window.golden", "plain", i18n.English}, {"window.de.golden", "plain", i18n.German}, {"window.dark.golden", "dark", i18n.English}} {
		t.Run(tt.name, func(t *testing.T) {
			p := newTest(t, &fake{overview: sample()}, tt.lang, Spec{})
			run(p, p.Start())
			const width, height = 80, 24
			rows := make([]string, height)
			for i := range rows {
				rows[i] = tui.Pad("  background", width)
			}
			out, _, ok := p.Overlay(styles(t, tt.look), strings.Join(rows, "\n"), width, height, tui.Rect{Width: width, Height: height})
			if !ok {
				t.Fatal("the window does not fit")
			}
			checkGolden(t, tt.name, out+"\n")
		})
	}
}

// blockedOn shows a connection that stopped with problem, after the press of the control with id, if it has one.
func blockedOn(problem *snippetsource.Problem, id string) func(p *Panel) {
	return func(p *Panel) {
		p.connected(&job{key: "team", name: "team", kind: jobAdd},
			&snippetsource.Attempt{Name: "team", Outcome: snippetsource.NeedsAccess, Problem: problem})
		if id != "" {
			p.press(id)
			run(p, p.TakeCmd())
		}
	}
}
