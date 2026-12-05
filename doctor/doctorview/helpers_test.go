package doctorview

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/doctor"
	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// The actions of the example key table beside the standard ones.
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
	actYes      tui.ActionID = "answer.yes"
	actNo       tui.ActionID = "answer.no"
)

func exampleActions() []tui.Action {
	act := func(id tui.ActionID, level tui.KeyLevel, help tui.TextID, key string) tui.Action {
		return tui.Action{ID: id, Level: level, DefaultKeys: []string{key}, Help: help}
	}
	table := append(tui.StandardActions(),
		act(actUp, tui.LevelMove, tui.TextKeyUp, "up"),
		act(actDown, tui.LevelMove, tui.TextKeyDown, "down"),
		act(actPageUp, tui.LevelMove, tui.TextKeyPageUp, "pgup"),
		act(actPageDown, tui.LevelMove, tui.TextKeyPageDown, "pgdown"),
		act(actFirst, tui.LevelMove, tui.TextKeyFirst, "home"),
		act(actLast, tui.LevelMove, tui.TextKeyLast, "end"),
		act(actLeft, tui.LevelMove, tui.TextKeyLeft, "left"),
		act(actRight, tui.LevelMove, tui.TextKeyRight, "right"),
		act(actEnter, tui.LevelMove, tui.TextKeyEnter, "enter"),
		act(actYes, tui.LevelConfirm, tui.TextKeyYes, "y"),
		act(actNo, tui.LevelConfirm, tui.TextKeyNo, "n"),
	)
	return append(table, Actions()...)
}

func exampleKeys() Keys {
	return Keys{
		List: tui.ListKeys{Up: actUp, Down: actDown, PageUp: actPageUp, PageDown: actPageDown, First: actFirst,
			Last: actLast, Left: actLeft, Right: actRight, Enter: actEnter, Search: tui.ActionSearch, Back: tui.ActionBack},
		Recheck: tui.ActionReload, Repair: ActionRepair, Confirm: actYes, Cancel: actNo,
	}
}

// checkKeys are the keys of a view without an executor.
func checkKeys() Keys {
	k := exampleKeys()
	k.Repair, k.Confirm, k.Cancel = "", "", ""
	return k
}

func keymap(t *testing.T, charset tui.CharsetMode) *tui.Keymap {
	t.Helper()
	k, err := tui.NewKeymap(exampleActions(), charset)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func translator(t *testing.T, lang i18n.Lang, keys *tui.Keymap) tui.Translator {
	t.Helper()
	text, err := tui.NewTranslator(lang, Catalog(), keys)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

// looks are the styles the tests draw with: without colour in ASCII, and a dark theme in Unicode.
func looks(t *testing.T) map[string]tui.Styles {
	t.Helper()
	set, err := tui.NewThemeSet([]tui.Theme{tui.DarkTheme("example dark")})
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]tui.Styles{}
	for name, l := range map[string]struct {
		profile tui.ColorProfile
		charset tui.CharsetMode
	}{"plain": {tui.ProfileNone, tui.CharsetASCII}, "dark": {tui.ProfileTrueColor, tui.CharsetUnicode}} {
		st, known := set.Resolve("example dark", l.profile, l.charset, nil)
		if !known {
			t.Fatal("the example theme is unknown")
		}
		out[name] = st
	}
	return out
}

// press is the key press a terminal reports for a key name of the example table.
func press(name string) tea.KeyPressMsg {
	named := map[string]rune{"esc": tea.KeyEscape, "enter": tea.KeyEnter, "up": tea.KeyUp, "down": tea.KeyDown}
	if code, ok := named[name]; ok {
		return tea.KeyPressMsg{Code: code}
	}
	return tea.KeyPressMsg{Code: []rune(name)[0], Text: name}
}

// typeText presses every character of s.
func typeText(v *View, s string) {
	for _, r := range s {
		v.Update(press(string(r)))
	}
}

// fake is a doctor of invented findings: Check reports the state of each check, Repair records what it was
// handed and turns the finding ok, or fails.
type fake struct {
	checks    []string
	state     map[string][]doctor.Finding
	calls     [][]string
	fixed     []doctor.Finding
	fixErr    error
	ranRepair bool
}

func newFake() *fake {
	f := &fake{state: map[string][]doctor.Finding{}}
	add := func(check, area string, findings ...doctor.Finding) {
		for i := range findings {
			findings[i].Check, findings[i].Area = check, area
			if findings[i].ID == "" {
				findings[i].ID = check
			}
		}
		f.checks = append(f.checks, check)
		f.state[check] = findings
	}
	add("clock", "system", doctor.Finding{Severity: doctor.SeverityOK, Subject: "system clock"})
	add("disk-space", "storage", doctor.Finding{Severity: doctor.SeverityWarning, Subject: "/srv/example",
		Cause: "The volume is 91 % full.", NextStep: "Remove old backups."})
	add("service", "services", doctor.Finding{Severity: doctor.SeverityError, Subject: "example.service",
		Cause: "The service is stopped.", NextStep: "Start the service.",
		Repair: &doctor.Repair{Summary: "Start the example service.", Display: []string{"systemctl start example.service"},
			NeedsRoot: true, Run: f.forbidden}})
	add("config", "files", doctor.Finding{Severity: doctor.SeverityError, Subject: "/etc/example/app.conf",
		Cause: "The file is world-readable.", NextStep: "Restrict its mode.",
		Repair: &doctor.Repair{Summary: "Restrict the mode of the file.", Display: []string{"chmod 0600 /etc/example/app.conf"},
			Run: f.forbidden}})
	add("backup", "storage", doctor.Finding{Severity: doctor.SeverityUnchecked, Subject: "nightly backup",
		Reason: "The check needs the service, which reports an error."})
	add("version", "system", doctor.Finding{Severity: doctor.SeverityInfo, Subject: "example 1.2.3",
		Cause: "A newer version is out."})
	return f
}

// forbidden stands for Repair.Run: the view must never call it.
func (f *fake) forbidden(context.Context) error {
	f.ranRepair = true
	return errors.New("the view called Repair.Run")
}

func (f *fake) check(_ context.Context, ids ...string) (doctor.Report, error) {
	f.calls = append(f.calls, slices.Clone(ids))
	var r doctor.Report
	for _, c := range f.checks {
		if len(ids) == 0 || slices.Contains(ids, c) {
			r.Findings = append(r.Findings, f.state[c]...)
		}
	}
	return r, nil
}

func (f *fake) repair(_ context.Context, finding doctor.Finding) error {
	f.fixed = append(f.fixed, finding)
	if f.fixErr != nil {
		return f.fixErr
	}
	f.state[finding.Check] = []doctor.Finding{{ID: finding.ID, Check: finding.Check, Area: finding.Area,
		Severity: doctor.SeverityOK, Subject: finding.Subject}}
	return nil
}

// newView is a view over a fake, with the first run done.
func newView(t *testing.T, lang i18n.Lang) (*View, *fake) {
	t.Helper()
	f := newFake()
	keys := keymap(t, tui.CharsetASCII)
	v, err := New(Spec{Keys: exampleKeys(), Check: f.check, Repair: f.repair}, keys, translator(t, lang, keys))
	if err != nil {
		t.Fatal(err)
	}
	run(t, v, v.Run())
	return v, f
}

// run runs cmd as the runtime would and hands its message back to the view.
func run(t *testing.T, v *View, cmd tea.Cmd) {
	t.Helper()
	if cmd == nil {
		t.Fatal("no command")
	}
	if !v.Handle(cmd()) {
		t.Fatal("the view did not take the message of its own command")
	}
}

// shownIDs are the IDs of the findings in the order of the list.
func shownIDs(v *View) []string {
	var out []string
	for _, id := range v.list.Shown() {
		out = append(out, v.shown[v.byID[id]].ID)
	}
	return out
}

// selectID marks the finding with the given ID.
func selectID(t *testing.T, v *View, id string) {
	t.Helper()
	for item, i := range v.byID {
		if v.shown[i].ID == id && v.list.Select(item) {
			return
		}
	}
	t.Fatalf("no finding %q", id)
}

func plain(t *testing.T, v *View, width, height int) string {
	t.Helper()
	out, _ := v.View(looks(t)["plain"], width, height)
	return out
}

func contains(t *testing.T, out string, words ...string) {
	t.Helper()
	for _, w := range words {
		if !strings.Contains(out, w) {
			t.Errorf("%q missing in\n%s", w, out)
		}
	}
}

// clickAt is a press of the left button at x, y.
func clickAt(x, y int) tea.MouseClickMsg { return tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft} }
