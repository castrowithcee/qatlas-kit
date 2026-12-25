package doctorview

import (
	"context"
	"errors"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/archtest"
	"github.com/castrowithcee/qatlas-kit/doctor"
	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// The findings stand by severity, error before warning before unchecked before info before ok, and within
// one severity in the order of the report.
func TestFindingsStandBySeverity(t *testing.T) {
	v, _ := newView(t, i18n.English)
	want := []string{"service", "config", "disk-space", "backup", "version", "clock"}
	if got := shownIDs(v); !slices.Equal(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
	if id, ok := v.list.Selected(); !ok || v.shown[v.byID[id]].ID != "service" {
		t.Errorf("the first error is not marked: %q", id)
	}
}

// An unknown severity stands first under its own name, never as a known one.
func TestUnknownSeverityStandsFirst(t *testing.T) {
	f := newFake()
	f.state["clock"][0].Severity = "odd"
	keys := keymap(t, tui.CharsetASCII)
	v, err := New(Spec{Keys: exampleKeys(), Check: f.check, Repair: f.repair}, keys, translator(t, i18n.English, keys))
	if err != nil {
		t.Fatal(err)
	}
	run(t, v, v.Run())
	if got := shownIDs(v); got[0] != "clock" {
		t.Errorf("order = %v", got)
	}
	contains(t, plain(t, v, 100, 20), "? odd")
}

// The filter reads the area, the severity in the language of the view and in English, and the subject.
func TestFilterByAreaAndSeverity(t *testing.T) {
	for _, tt := range []struct {
		lang  i18n.Lang
		query string
		want  []string
	}{
		{i18n.English, "storage", []string{"disk-space", "backup"}},
		{i18n.English, "error", []string{"service", "config"}},
		{i18n.German, "fehler", []string{"service", "config"}},
		{i18n.German, "warning", []string{"disk-space"}},
		{i18n.English, "app.conf", []string{"config"}},
	} {
		v, _ := newView(t, tt.lang)
		v.Update(press("/"))
		typeText(v, tt.query)
		if got := shownIDs(v); !slices.Equal(got, tt.want) {
			t.Errorf("%s %q: %v, want %v", tt.lang, tt.query, got, tt.want)
		}
	}
}

// A filter without a match names the way out, and back clears it before it leaves the view.
func TestFilterWithoutMatch(t *testing.T) {
	v, _ := newView(t, i18n.English)
	v.Update(press("/"))
	typeText(v, "nothing like it")
	v.Update(press("enter"))
	contains(t, plain(t, v, 100, 20), "esc")
	if _, handled := v.Update(press("esc")); !handled || len(v.list.Shown()) != 6 {
		t.Error("back does not clear the filter")
	}
	if _, handled := v.Update(press("esc")); handled {
		t.Error("back without a filter is not left to the application")
	}
}

// The summary counts every severity.
func TestSummaryCountsEachSeverity(t *testing.T) {
	v, _ := newView(t, i18n.English)
	first := strings.SplitN(plain(t, v, 100, 20), "\n", 2)[0]
	for _, part := range []string{"x error 2", "! warning 1", "? unchecked 1", "i info 1", "+ ok 1"} {
		if !strings.Contains(first, part) {
			t.Errorf("summary %q lacks %q", first, part)
		}
	}
}

// Before the first run the list says how to start it; while it runs the line says so; a run without finding
// says how to run again.
func TestEmptyStates(t *testing.T) {
	f := newFake()
	keys := keymap(t, tui.CharsetASCII)
	v, err := New(Spec{Keys: checkKeys(), Check: f.check}, keys, translator(t, i18n.English, keys))
	if err != nil {
		t.Fatal(err)
	}
	contains(t, plain(t, v, 80, 10), "No check has run yet. Press R to run the checks.")
	cmd := v.Run()
	contains(t, plain(t, v, 80, 10), "Running the checks", "The checks are running.")
	if v.Run() != nil {
		t.Error("a second run starts while one is under way")
	}
	f.checks = nil
	run(t, v, cmd)
	contains(t, plain(t, v, 80, 10), "No check reported a finding. Press R to run the checks again.")
}

// The details show cause, next step and the plan of the repair with its steps and root; an unchecked finding
// its reason.
func TestDetailShowsCauseNextStepAndPlan(t *testing.T) {
	v, _ := newView(t, i18n.English)
	contains(t, plain(t, v, 100, 30), "Cause: The service is stopped.", "Next step: Start the service.",
		"Repair: Start the example service.", "- systemctl start example.service", "The repair needs root.")
	selectID(t, v, "config")
	contains(t, plain(t, v, 100, 30), "chmod 0600 /etc/example/app.conf", "The repair needs no root.")
	selectID(t, v, "backup")
	contains(t, plain(t, v, 100, 30), "Not checked because: The check needs the service")
}

// Cancel, back, enter, a stray key and a click beside the question run nothing; only confirm does, and then
// the check of the finding runs again and the list shows its new state.
func TestRepairRunsOnlyAfterConfirmation(t *testing.T) {
	v, f := newView(t, i18n.English)
	st := looks(t)["plain"]
	ways := map[string]func(){
		"cancel": func() { v.Update(press("n")) },
		"back":   func() { v.Update(press("esc")) },
		"enter":  func() { v.Update(press("enter")) },
		"stray":  func() { v.Update(press("R")) },
		"beside": func() { v.Click(tui.MouseResult{Zone: tui.ZoneOutside, Handled: true}) },
		"nothing": func() {
			v.Click(tui.MouseResult{})
		},
	}
	for name, way := range ways {
		if cmd, _ := v.Update(press("F")); cmd != nil || !v.Confirming() {
			t.Fatalf("%s: the repair key does not ask", name)
		}
		screen, _ := v.View(st, 100, 30)
		_, targets, ok := v.ModalOverlay(st, screen, 100, 30, tui.Rect{Width: 100, Height: 30})
		if !ok {
			t.Fatalf("%s: the question does not fit", name)
		}
		for _, tg := range targets {
			if tg.Zone == tui.ZoneOutside {
				t.Errorf("%s: the question has a target outside its frame", name)
			}
		}
		way()
		if len(f.fixed) != 0 {
			t.Fatalf("%s ran the repair", name)
		}
		if name != "cancel" && name != "back" {
			if !v.Confirming() {
				t.Errorf("%s closed the question", name)
			}
			v.Update(press("n"))
		}
		if v.Confirming() {
			t.Errorf("%s: the question stays open", name)
		}
	}
	if cmd, _ := v.Act(actYes); cmd != nil {
		t.Error("confirm without a question starts something")
	}
	f.calls = nil
	v.Update(press("F"))
	cmd, handled := v.Update(press("y"))
	if !handled || cmd == nil || v.Confirming() || !v.Busy() {
		t.Fatalf("confirm: cmd %v handled %v confirming %v", cmd != nil, handled, v.Confirming())
	}
	if len(f.fixed) != 0 {
		t.Fatal("the repair ran in Update")
	}
	contains(t, plain(t, v, 100, 30), "Repairing example.service")
	run(t, v, cmd)
	if len(f.fixed) != 1 || f.fixed[0].ID != "service" {
		t.Fatalf("executor got %+v", f.fixed)
	}
	if !slices.EqualFunc(f.calls, [][]string{{"service"}}, slices.Equal) {
		t.Errorf("checks after the repair: %v", f.calls)
	}
	if f.ranRepair {
		t.Error("the view called Repair.Run")
	}
	want := []string{"config", "disk-space", "backup", "version", "clock", "service"}
	if got := shownIDs(v); !slices.Equal(got, want) {
		t.Errorf("order after the repair = %v, want %v", got, want)
	}
	contains(t, plain(t, v, 100, 30), "The repair of example.service ran. The check now reports ok.", "x error 1", "+ ok 2")
}

// The question names the finding, says what follows and lists the plan, with no default and red only on the
// confirming answer.
func TestQuestionShowsThePlan(t *testing.T) {
	v, _ := newView(t, i18n.English)
	v.Update(press("F"))
	st := looks(t)["plain"]
	screen, _ := v.View(st, 100, 30)
	out, _, ok := v.ModalOverlay(st, screen, 100, 30, tui.Rect{Width: 100, Height: 30})
	if !ok {
		t.Fatal("the question does not fit")
	}
	contains(t, out, "Repair example.service?", "These changes are made with root rights",
		"Start the example service.", "- systemctl start example.service", "[!y Repair ]", "[ n Cancel ]")
	if strings.Contains(out, "enter") {
		t.Errorf("the question has a default:\n%s", out)
	}
}

// A failing executor shows its error, and the check runs again anyway; a panic is an error too.
func TestFailingRepairShowsItsError(t *testing.T) {
	for _, tt := range []struct {
		name string
		fail func(*fake)
		want string
	}{
		{"error", func(f *fake) { f.fixErr = errors.New("permission denied") }, "failed: permission denied."},
		{"panic", func(f *fake) { f.fixErr = nil }, "failed: panic: lost."},
	} {
		v, f := newView(t, i18n.English)
		tt.fail(f)
		if tt.name == "panic" {
			v.spec.Repair = func(context.Context, doctor.Finding) error { panic("lost") }
		}
		f.calls = nil
		v.Update(press("F"))
		cmd, _ := v.Update(press("y"))
		run(t, v, cmd)
		out := plain(t, v, 100, 30)
		contains(t, out, "The repair of example.service "+tt.want, "The check now reports error.")
		if v.msg == nil || v.msg.Kind != tui.MessageError {
			t.Errorf("%s: message %+v", tt.name, v.msg)
		}
		if len(f.calls) != 1 {
			t.Errorf("%s: the check did not run again: %v", tt.name, f.calls)
		}
	}
}

// A check function that fails shows its error and keeps the findings shown.
func TestFailingCheckShowsItsError(t *testing.T) {
	v, _ := newView(t, i18n.English)
	v.spec.Check = func(context.Context, ...string) (doctor.Report, error) {
		return doctor.Report{}, errors.New("no access")
	}
	run(t, v, v.Run())
	contains(t, plain(t, v, 100, 30), "The checks could not run: no access")
	if len(v.list.Shown()) != 6 {
		t.Error("the findings are gone")
	}
	v.spec.Check = func(context.Context, ...string) (doctor.Report, error) { panic("broken") }
	run(t, v, v.Run())
	contains(t, plain(t, v, 100, 30), "The checks could not run: panic: broken")
}

// Recheck runs every check again in a command; the message of an earlier run or another view changes nothing.
func TestRecheckRunsEveryCheck(t *testing.T) {
	v, f := newView(t, i18n.English)
	f.calls = nil
	cmd, handled := v.Update(press("R"))
	if !handled || cmd == nil || len(f.calls) != 0 {
		t.Fatal("recheck does not return its command")
	}
	stale := cmd()
	again := v.Run()
	if again != nil {
		t.Fatal("a run starts while one is under way")
	}
	other, _ := newView(t, i18n.English)
	if other.Handle(stale) {
		t.Error("another view takes the message")
	}
	if v.Handle("unrelated") {
		t.Error("the view takes a foreign message")
	}
	v.Handle(stale)
	if v.Busy() || !slices.EqualFunc(f.calls, [][]string{nil}, slices.Equal) {
		t.Errorf("busy %v calls %v", v.Busy(), f.calls)
	}
	old := cmd()
	run(t, v, v.Run())
	f.state["clock"][0].Severity = doctor.SeverityError
	if !v.Handle(old) || shownIDs(v)[0] == "clock" {
		t.Error("an earlier message changed the list")
	}
}

// Without an executor there is no repair: no key, no button, no column.
func TestWithoutExecutorNoRepair(t *testing.T) {
	f := newFake()
	keys := keymap(t, tui.CharsetASCII)
	v, err := New(Spec{Keys: checkKeys(), Check: f.check}, keys, translator(t, i18n.English, keys))
	if err != nil {
		t.Fatal(err)
	}
	run(t, v, v.Run())
	if cmd, _ := v.Update(press("F")); cmd != nil || v.Confirming() {
		t.Error("the repair key acts")
	}
	for _, b := range v.BarActions() {
		if b.Action == ActionRepair {
			t.Error("the bar has a repair")
		}
	}
	if out := plain(t, v, 100, 20); strings.Contains(out, "REPAIR") || strings.Contains(out, "available") {
		t.Errorf("the list has a repair column:\n%s", out)
	}
}

// A finding without repair says so instead of asking; the bar offers repair only where it acts.
func TestRepairOnlyWhereAvailable(t *testing.T) {
	v, _ := newView(t, i18n.English)
	if got := v.BarActions(); len(got) != 2 || got[0].Action != ActionRepair || got[1].Action != tui.ActionReload {
		t.Errorf("bar = %+v", got)
	}
	selectID(t, v, "disk-space")
	if got := v.BarActions(); len(got) != 1 || got[0].Action != tui.ActionReload {
		t.Errorf("bar = %+v", got)
	}
	v.Update(press("F"))
	if v.Confirming() {
		t.Fatal("a finding without repair asks")
	}
	contains(t, plain(t, v, 100, 30), "/srv/example has no repair.")
	v.Run()
	if len(v.BarActions()) != 0 || slices.ContainsFunc(v.Hints(), func(h tui.Hint) bool { return h.Action == tui.ActionReload }) {
		t.Error("the actions stand while a run is under way")
	}
}

// A click on each button of the bar, the footer and the question does what its key does.
func TestClicksDoWhatTheKeysDo(t *testing.T) {
	st := looks(t)["plain"]
	clickAction := func(t *testing.T, v *View, action tui.ActionID) bool {
		t.Helper()
		keys := keymap(t, tui.CharsetASCII)
		frame := tui.NewFrame(keys, translator(t, i18n.English, keys))
		spec := tui.FrameSpec{Width: 120, Height: 30, Product: "example", Input: tui.InputNavigation, Bar: v.BarActions(), Footer: v.Hints()}
		ws := frame.Workspace(spec)
		spec.Workspace, _ = v.View(st, ws.Width, ws.Height)
		_, targets := frame.Render(st, spec)
		for _, tg := range targets {
			if tg.Action == action {
				r := tui.NewMouseMap(targets, true, nil).Handle(clickAt(tg.Rect.X, tg.Rect.Y))
				cmd, handled := v.Click(r)
				if r.Action != action || !handled {
					t.Errorf("click on %s: %+v handled %v", action, r, handled)
				}
				if cmd != nil {
					run(t, v, cmd)
				}
				return true
			}
		}
		return false
	}
	// Repair: the key and the click both ask.
	byKey, _ := newView(t, i18n.English)
	byKey.Update(press("F"))
	byClick, _ := newView(t, i18n.English)
	if !clickAction(t, byClick, ActionRepair) {
		t.Fatal("no target for repair")
	}
	if byKey.Confirming() != byClick.Confirming() || !byClick.Confirming() {
		t.Error("the click on repair does not ask as the key does")
	}
	// The answers: a click on each button acts as its key.
	for _, answer := range []struct {
		action tui.ActionID
		key    string
		runs   bool
	}{{actNo, "n", false}, {actYes, "y", true}} {
		v, f := newView(t, i18n.English)
		v.Update(press("F"))
		screen, _ := v.View(st, 100, 30)
		_, targets, _ := v.ModalOverlay(st, screen, 100, 30, tui.Rect{Width: 100, Height: 30})
		var cmd = func() bool {
			for _, tg := range targets {
				if tg.Action == answer.action {
					c, _ := v.Click(tui.NewMouseMap(targets, true, nil).Handle(clickAt(tg.Rect.X, tg.Rect.Y)))
					if c != nil {
						run(t, v, c)
					}
					return true
				}
			}
			return false
		}()
		if !cmd {
			t.Fatalf("no button for %s", answer.action)
		}
		if v.Confirming() || (len(f.fixed) == 1) != answer.runs {
			t.Errorf("click on %s: confirming %v fixed %d", answer.action, v.Confirming(), len(f.fixed))
		}
	}
	// Recheck: the click returns the command of a run, as the key does.
	v, f := newView(t, i18n.English)
	f.calls = nil
	if !clickAction(t, v, tui.ActionReload) || !slices.EqualFunc(f.calls, [][]string{nil}, slices.Equal) {
		t.Errorf("the click on check again ran %v", f.calls)
	}
	// A click on a row marks it, as the keys do.
	v, _ = newView(t, i18n.English)
	_, targets := v.View(st, 100, 30)
	for _, tg := range targets {
		if tg.Item == strconv.Quote("config") {
			v.Click(tui.NewMouseMap(targets, true, nil).Handle(clickAt(tg.Rect.X+3, tg.Rect.Y)))
		}
	}
	byKeys, _ := newView(t, i18n.English)
	byKeys.Update(press("down"))
	a, _ := v.Selected()
	b, _ := byKeys.Selected()
	if a.ID != b.ID || a.ID != "config" {
		t.Errorf("click marks %q, key marks %q", a.ID, b.ID)
	}
}

// Control characters of a finding, its repair and an error never reach the terminal.
func TestControlCharactersAreMasked(t *testing.T) {
	hostile := "a\x1b[2J\x1b]8;;x\x07b\rc\u009bd‮e\nf"
	f := newFake()
	f.state["service"][0].Subject = hostile
	f.state["service"][0].Area = hostile
	f.state["service"][0].Cause = hostile
	f.state["service"][0].NextStep = hostile
	f.state["service"][0].Repair.Summary = hostile
	f.state["service"][0].Repair.Display = []string{hostile}
	f.state["backup"][0].Reason = hostile
	f.fixErr = errors.New(hostile)
	keys := keymap(t, tui.CharsetASCII)
	v, err := New(Spec{Keys: exampleKeys(), Check: f.check, Repair: f.repair}, keys, translator(t, i18n.English, keys))
	if err != nil {
		t.Fatal(err)
	}
	run(t, v, v.Run())
	st := looks(t)["plain"]
	check := func(name, out string) {
		t.Helper()
		if strings.ContainsAny(out, "\x1b\x07\r\u009b‮") {
			t.Errorf("%s passes a control character: %q", name, out)
		}
		if !strings.Contains(out, `\x1b[2J`) {
			t.Errorf("%s does not show the escaped text:\n%s", name, out)
		}
	}
	out := plain(t, v, 120, 40)
	check("view", out)
	if strings.Count(out, "\n") != 39 {
		t.Errorf("a line break of a finding starts a line: %d lines", strings.Count(out, "\n")+1)
	}
	v.Update(press("F"))
	dialog, _ := v.ModalView(st, 120, 40)
	check("question", dialog)
	cmd, _ := v.Update(press("y"))
	check("repairing", plain(t, v, 120, 40))
	run(t, v, cmd)
	check("result", plain(t, v, 120, 40))
	selectID(t, v, "backup")
	check("reason", plain(t, v, 120, 40))
}

// The entry of the command line opens the view by name, with its action and without a key.
func TestCommandOpensTheView(t *testing.T) {
	keys := keymap(t, tui.CharsetASCII)
	text := translator(t, i18n.English, keys)
	line, err := tui.NewCommandLine(tui.CommandLineSpec{Commands: []tui.Command{Command()},
		Keys: tui.CommandLineKeys{Up: actUp, Down: actDown, Next: actRight, Prev: actLeft, Enter: actEnter, Back: tui.ActionBack}}, keys, text)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range "doctor" {
		line.Update(press(string(r)))
	}
	cmd, done := line.Update(press("enter"))
	if !done || cmd.Action != ActionOpen {
		t.Errorf("command = %+v done %v", cmd, done)
	}
	out, _ := line.View(looks(t)["plain"], 80, 6)
	contains(t, ansi.Strip(out), "doctor", "Show the findings of the checks and repair them")
}

// The default key of the repair is free in a table with the standard actions.
func TestActionsKeepTheStandardKeysFree(t *testing.T) {
	if _, err := tui.NewKeymap(append(tui.StandardActions(), Actions()...), tui.CharsetASCII); err != nil {
		t.Error(err)
	}
}

// New refuses what cannot work.
func TestNewRefusesBrokenSpecs(t *testing.T) {
	keys := keymap(t, tui.CharsetASCII)
	text := translator(t, i18n.English, keys)
	bare, err := tui.NewTranslator(i18n.English, nil, keys)
	if err != nil {
		t.Fatal(err)
	}
	f := newFake()
	good := Spec{Keys: exampleKeys(), Check: f.check, Repair: f.repair}
	for name, tt := range map[string]struct {
		spec Spec
		text tui.Translator
	}{
		"no check":          {func() Spec { s := good; s.Check = nil; return s }(), text},
		"no catalog":        {good, bare},
		"no recheck":        {func() Spec { s := good; s.Keys.Recheck = ""; return s }(), text},
		"unknown key":       {func() Spec { s := good; s.Keys.Recheck = "nowhere"; return s }(), text},
		"shared key":        {func() Spec { s := good; s.Keys.Repair = actEnter; return s }(), text},
		"answers twice":     {func() Spec { s := good; s.Keys.Cancel = actYes; return s }(), text},
		"executor no keys":  {func() Spec { s := good; s.Keys.Confirm = ""; return s }(), text},
		"keys no executor":  {func() Spec { s := good; s.Repair = nil; return s }(), text},
		"list without keys": {func() Spec { s := good; s.Keys.List.Up = ""; return s }(), text},
	} {
		if _, err := New(tt.spec, keys, tt.text); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := New(good, nil, text); err == nil {
		t.Error("accepted without a key table")
	}
}

// Every text exists in English and German, and every text ID constant has a text.
func TestCatalogIsComplete(t *testing.T) {
	root, err := archtest.ModuleRoot(".")
	if err != nil {
		t.Fatal(err)
	}
	if err := archtest.CheckCatalog(os.DirFS(root), "doctor/doctorview", Catalog()); err != nil {
		t.Error(err)
	}
}

// The view asks the key table for its actions and never names a key; the default key of Actions is data.
func TestKeyNamesStayInTheKeyTable(t *testing.T) {
	var names []string
	for _, a := range exampleActions() {
		names = append(names, a.DefaultKeys...)
	}
	root, err := archtest.ModuleRoot(".")
	if err != nil {
		t.Fatal(err)
	}
	archtest.Check(t, os.DirFS(root), []archtest.Rule{{
		Name:  "key literals",
		Files: archtest.Files{Under: []string{"doctor/doctorview"}},
		Check: archtest.ForbidKeyLiterals(names, "String"),
		Hint:  "ask the Keymap for the action instead of naming its key",
	}}, nil)
}

func TestHarmlessRepairRunsWithoutAQuestion(t *testing.T) {
	v, f := newView(t, i18n.English)
	f.state["config"][0].Repair.Harmless = true
	run(t, v, v.Run())
	selectID(t, v, "config")
	cmd, handled := v.Act(ActionRepair)
	if !handled || v.Confirming() {
		t.Fatalf("handled %v, confirming %v", handled, v.Confirming())
	}
	run(t, v, cmd)
	if len(f.fixed) != 1 || f.fixed[0].ID != "config" || f.ranRepair {
		t.Errorf("repaired %+v", f.fixed)
	}
}
