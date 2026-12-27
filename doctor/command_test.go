package doctor

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"
)

const secret = "s3cr3t-token"

// terminal fakes a person at a terminal who answers every question with answer (nil means yes) and returns
// the questions asked. Without it the tests run without a terminal.
func terminal(t *testing.T, answer error) *[]string {
	t.Helper()
	oldTerminal, oldConfirm := atTerminal, confirm
	t.Cleanup(func() { atTerminal, confirm = oldTerminal, oldConfirm })
	var asked []string
	atTerminal = func() bool { return true }
	confirm = func(_ *cobracli.Gate, req cobracli.Request) error {
		asked = append(asked, req.Question)
		return answer
	}
	return &asked
}

func declinedAnswer() error {
	return &cli.Failure{Code: output.CodeConfirmationDeclined, Usage: true, Message: "confirmation was declined"}
}

type env struct {
	prog  *cobracli.Program
	safe  map[string]bool // findings whose repair is harmless
	runs  map[string]int  // repair runs by finding ID
	fixed map[string]bool
	hooks []Applied
}

// newEnv builds a program with the command "doctor" over four repairable findings: disk (repairs fine),
// unit (error, needs root), fail (repair fails with a secret) and boom (repair panics).
func newEnv(t *testing.T, root bool, opts CommandOptions, red *redact.Redactor) *env {
	t.Helper()
	e := &env{runs: map[string]int{}, fixed: map[string]bool{}, safe: map[string]bool{}}
	reg := New(Options{IsRoot: func() bool { return root }, Redactor: red})
	add := func(id string, sev Severity, needsRoot bool, run func() error) {
		must(t, reg, Check{ID: id, Title: id, Area: "core", Run: func(context.Context) ([]Finding, error) {
			if e.fixed[id] {
				return nil, nil
			}
			return []Finding{{Severity: sev, Subject: id, Cause: "bad " + secret + "\x1b[31m",
				Repair: &Repair{Summary: "fix " + id, Display: []string{"tool fix " + id + " --key " + secret + "\x1b[0m"},
					NeedsRoot: needsRoot, Harmless: e.safe[id], Run: func(context.Context) error {
						e.runs[id]++
						if err := run(); err != nil {
							return err
						}
						e.fixed[id] = true
						return nil
					}}}}, nil
		}})
	}
	add("disk", SeverityWarning, false, func() error { return nil })
	add("unit", SeverityError, true, func() error { return nil })
	add("fail", SeverityWarning, false, func() error { return errors.New("denied " + secret) })
	add("boom", SeverityWarning, false, func() error { panic("kaboom " + secret) })
	if opts.Applied == nil {
		opts.Applied = func(_ context.Context, a Applied) error { e.hooks = append(e.hooks, a); return nil }
	}
	e.prog = e.build(t, reg, opts)
	return e
}

func (e *env) build(t *testing.T, reg *Registry, opts CommandOptions) *cobracli.Program {
	t.Helper()
	root := &cobra.Command{Use: "tool", Short: "A tool"}
	prog, err := cobracli.New(root, cobracli.Options{Version: "1.0.0", Redactor: reg.opts.Redactor})
	if err != nil {
		t.Fatal(err)
	}
	c := &cobra.Command{Use: "doctor [finding...]", Short: "Check the host"}
	if err := Attach(c, prog, reg, opts); err != nil {
		t.Fatal(err)
	}
	root.AddCommand(c)
	return prog
}

func (e *env) run(args ...string) (int, string, string) {
	var out, errw strings.Builder
	code := e.prog.Execute(append([]string{"doctor"}, args...), &out, &errw)
	return code, out.String(), errw.String()
}

func (e *env) total() int {
	n := 0
	for _, c := range e.runs {
		n += c
	}
	return n
}

func TestCheckOnlyTableAndJSON(t *testing.T) {
	e := newEnv(t, true, CommandOptions{}, nil)
	code, out, errw := e.run()
	if code != DefaultErrorExit || !strings.Contains(out, "SEVERITY") || errw != "" || e.total() != 0 {
		t.Fatalf("exit %d, stdout %q, stderr %q, runs %v", code, out, errw, e.runs)
	}
	code, out, _ = e.run("--output", "json")
	var rows []map[string]any
	if err := json.Unmarshal([]byte(out), &rows); err != nil || len(rows) != 4 || rows[1]["severity"] != "error" || code != DefaultErrorExit {
		t.Fatalf("exit %d: %v: %s", code, err, out)
	}
	if rows[0]["next_step"] != nil {
		t.Errorf("empty next_step is %v, want null", rows[0]["next_step"])
	}
}

func TestAtTerminalYesShowsReportPlanAndNewReport(t *testing.T) {
	asked := terminal(t, nil)
	e := newEnv(t, true, CommandOptions{}, nil)
	code, out, errw := e.run()
	if code != 0 || e.total() != 4 || len(*asked) != 1 || !strings.Contains((*asked)[0], "4 repair(s)") {
		t.Fatalf("exit %d, runs %v, asked %q", code, e.runs, *asked)
	}
	if strings.Count(out, "SEVERITY") != 2 {
		t.Errorf("want the report before and after:\n%s", out)
	}
	for _, want := range []string{"Repair plan (4)", "disk: fix disk", "tool fix unit", "needs root: yes", "disk: repair ran and the check now reports ok"} {
		if !strings.Contains(errw, want) {
			t.Errorf("stderr lacks %q:\n%s", want, errw)
		}
	}
}

func TestAtTerminalNoAndAbortChangeNothing(t *testing.T) {
	asked := terminal(t, declinedAnswer())
	e := newEnv(t, true, CommandOptions{}, nil)
	code, out, errw := e.run()
	if code != DefaultErrorExit || e.total() != 0 || len(*asked) != 1 || strings.Count(out, "SEVERITY") != 1 ||
		!strings.Contains(errw, "declined") {
		t.Fatalf("exit %d, runs %v: %s %s", code, e.runs, out, errw)
	}
	terminal(t, errors.New("terminal gone"))
	if code, _, _ := e.run(); code != cli.ExitRuntime || e.total() != 0 {
		t.Fatalf("failed question: exit %d, runs %v", code, e.runs)
	}
}

// planEnv attaches doctor to one check, "disk", whose finding current returns, and answers through the options
// of the application, without the test seams. during runs while the question is open.
func planEnv(t *testing.T, answer bool, during func(), current func() []Finding) (*env, *int) {
	t.Helper()
	e, questions := &env{}, 0
	reg := New(Options{})
	must(t, reg, Check{ID: "disk", Title: "disk", Run: func(context.Context) ([]Finding, error) { return current(), nil }})
	e.prog = e.build(t, reg, CommandOptions{
		Terminal: func() bool { return true },
		Ask:      func(string) (bool, error) { questions++; during(); return answer, nil },
		Applied:  func(_ context.Context, a Applied) error { e.hooks = append(e.hooks, a); return nil },
	})
	return e, &questions
}

func TestFindingIsCheckedAgainAfterTheAnswer(t *testing.T) {
	const changed = "disk.data: repair not run, the check no longer gives the plan shown above. See the current state with: tool doctor "
	for name, tc := range map[string]struct {
		answer bool
		during func(f *Finding) []Finding // the findings after the answer
		runs   int
		code   int
		want   string
	}{
		"unchanged":  {true, func(f *Finding) []Finding { return []Finding{*f} }, 1, 0, "disk.data: repair ran and the check no longer reports it\n"},
		"cause only": {true, func(f *Finding) []Finding { f.Cause = "worse"; return []Finding{*f} }, 1, 0, "disk.data: repair ran"},
		"declined":   {false, func(f *Finding) []Finding { return []Finding{*f} }, 0, DefaultErrorExit, "declined, the repair plan was not run\n"},
		"gone":       {true, func(*Finding) []Finding { return nil }, 0, 0, "disk.data: repair not run, the check no longer reports the finding\n"},
		"gone beside another": {true, func(*Finding) []Finding {
			return []Finding{{ID: "disk.home", Severity: SeverityWarning}, {ID: "disk", Severity: SeverityWarning}}
		}, 0, 0, "the check no longer reports the finding\n"},
		"steps":        {true, func(f *Finding) []Finding { f.Repair.Display = []string{"rm b"}; return []Finding{*f} }, 0, DefaultErrorExit, changed + "disk.data\n"},
		"summary":      {true, func(f *Finding) []Finding { f.Repair.Summary = "other"; return []Finding{*f} }, 0, DefaultErrorExit, changed + "disk.data\n"},
		"needs root":   {true, func(f *Finding) []Finding { f.Repair.NeedsRoot = true; return []Finding{*f} }, 0, DefaultErrorExit, changed + "disk.data\n"},
		"no repair":    {true, func(f *Finding) []Finding { f.Repair = nil; return []Finding{*f} }, 0, DefaultErrorExit, changed + "disk.data\n"},
		"check failed": {true, func(*Finding) []Finding { return []Finding{{ID: "foreign", Severity: SeverityOK}} }, 0, DefaultErrorExit, changed + "disk\n"},
	} {
		t.Run(name, func(t *testing.T) {
			runs := 0
			f := Finding{ID: "disk.data", Severity: SeverityError}
			findings := []Finding{}
			f.Repair = &Repair{Summary: "free space", Display: []string{"rm a"}, Run: func(context.Context) error {
				runs++
				findings = nil
				return nil
			}}
			findings = append(findings, f)
			e, questions := planEnv(t, tc.answer, func() {
				later := f
				rep := *f.Repair
				later.Repair = &rep
				findings = tc.during(&later)
			}, func() []Finding { return findings })
			code, out, errw := e.run()
			if code != tc.code || runs != tc.runs || len(e.hooks) != tc.runs || *questions != 1 || !strings.Contains(errw, tc.want) {
				t.Errorf("exit %d, runs %d, hooks %d, questions %d: %s", code, runs, len(e.hooks), *questions, errw)
			}
			// Only after a no does the first report still stand.
			if want := map[bool]int{true: 2, false: 1}[tc.answer]; strings.Count(out, "SEVERITY") != want {
				t.Errorf("want %d report(s):\n%s", want, out)
			}
		})
	}
}

func TestRepairThatIsNoLongerHarmlessDoesNotRunUnasked(t *testing.T) {
	calls, runs := 0, 0
	e, questions := planEnv(t, false, func() {}, func() []Finding {
		calls++
		return []Finding{{Severity: SeverityWarning, Repair: &Repair{
			Summary: "fix", Harmless: calls == 1, Run: func(context.Context) error { runs++; return nil },
		}}}
	})
	if _, _, errw := e.run(); runs != 0 || *questions != 0 || !strings.Contains(errw, "disk: repair not run") {
		t.Errorf("runs %d, questions %d: %s", runs, *questions, errw)
	}
}

func TestOptionsForTheQuestionKeepTheOtherConditions(t *testing.T) {
	asked := 0
	opts := CommandOptions{
		Terminal: func() bool { return true },
		Ask:      func(string) (bool, error) { asked++; return false, errors.New("terminal gone") },
	}
	for _, args := range [][]string{{"--agent"}, {"--output", "json"}} {
		e := newEnv(t, true, opts, nil)
		e.safe["disk"] = true
		if code, _, errw := e.run(args...); code != DefaultErrorExit || errw != "" || e.total() != 0 || asked != 0 {
			t.Errorf("%v: exit %d, runs %v, asked %d: %s", args, code, e.runs, asked, errw)
		}
	}
	e := newEnv(t, true, opts, nil)
	if code, _, _ := e.run(); code != cli.ExitRuntime || e.total() != 0 || asked != 1 {
		t.Errorf("failed question: exit %d, runs %v, asked %d", code, e.runs, asked)
	}
}

func TestHarmlessRunsAtATerminalWhateverTheAnswer(t *testing.T) {
	asked := terminal(t, declinedAnswer())
	e := newEnv(t, true, CommandOptions{}, nil)
	e.safe["disk"] = true
	_, out, errw := e.run()
	if e.runs["disk"] != 1 || e.total() != 1 || len(*asked) != 1 || !strings.Contains((*asked)[0], "3 repair(s)") ||
		strings.Count(out, "SEVERITY") != 2 {
		t.Fatalf("runs %v, asked %q: %s", e.runs, *asked, out)
	}
	if !strings.Contains(errw, "without a question (1):\n  disk:") || !strings.Contains(errw, "Repair plan (3)") {
		t.Errorf("plan does not tell them apart:\n%s", errw)
	}
	// Only a harmless repair to run means no question.
	e.fixed["disk"] = false
	if _, _, _ = e.run("disk"); e.runs["disk"] != 2 || len(*asked) != 1 {
		t.Errorf("runs %v, asked %q", e.runs, *asked)
	}
}

func TestOnlyReportsWithoutATerminalOrForMachines(t *testing.T) {
	for name, tc := range map[string]struct {
		terminal bool
		args     []string
	}{
		"no terminal": {false, nil},
		"agent":       {true, []string{"--agent"}},
		"json":        {true, []string{"--output", "json"}},
		"compact":     {true, []string{"--output", "compact"}},
	} {
		t.Run(name, func(t *testing.T) {
			asked := new([]string)
			if tc.terminal {
				asked = terminal(t, nil)
			}
			e := newEnv(t, true, CommandOptions{}, nil)
			e.safe["disk"] = true
			code, out, errw := e.run(tc.args...)
			if code != DefaultErrorExit || out == "" || errw != "" || e.total() != 0 || len(*asked) != 0 {
				t.Errorf("exit %d, runs %v, asked %q, stderr %q", code, e.runs, *asked, errw)
			}
		})
	}
}

func TestRedirectedStreamsAreNoTerminal(t *testing.T) {
	// The test binary's standard input is not a terminal under go test.
	if atTerminal() {
		t.Error("atTerminal is true without a terminal")
	}
}

func TestNothingToRepairAsksNothing(t *testing.T) {
	asked := terminal(t, nil)
	e := newEnv(t, true, CommandOptions{}, nil)
	for _, id := range []string{"disk", "unit", "fail", "boom"} {
		e.fixed[id] = true
	}
	code, out, errw := e.run()
	if code != 0 || errw != "" || len(*asked) != 0 || strings.Count(out, "SEVERITY") != 1 {
		t.Fatalf("exit %d, asked %q: %s %s", code, *asked, out, errw)
	}
}

func TestConfirmRepairsAndWritesOneReport(t *testing.T) {
	asked := terminal(t, nil)
	for _, args := range [][]string{{"--confirm", "--output", "json"}, {"--confirm", "--agent", "--output", "json"}} {
		e := newEnv(t, true, CommandOptions{}, nil)
		e.safe["disk"] = true
		code, out, errw := e.run(args...)
		var rows []map[string]any
		if err := json.Unmarshal([]byte(out), &rows); err != nil || code != 0 || e.total() != 4 || rows[1]["severity"] != "ok" {
			t.Fatalf("%v: exit %d, runs %v: %v %s %s", args, code, e.runs, err, out, errw)
		}
		if len(e.hooks) != 4 || e.hooks[0].After == nil || e.hooks[0].After.Severity != SeverityOK || len(e.hooks[0].Steps) != 1 {
			t.Errorf("hooks %+v", e.hooks)
		}
	}
	if len(*asked) != 0 {
		t.Errorf("asked %q", *asked)
	}
}

func TestFailureAndPanicOfARepairAreReported(t *testing.T) {
	var red redact.Redactor
	red.Add(secret)
	e := newEnv(t, true, CommandOptions{}, &red)
	code, out, errw := e.run("--confirm")
	if e.total() != 4 || code != 0 {
		t.Fatalf("exit %d, runs %v: %s", code, e.runs, errw)
	}
	for _, want := range []string{"fail: repair failed: denied", "boom: repair failed: repair panicked: kaboom"} {
		if !strings.Contains(errw, want) {
			t.Errorf("stderr lacks %q:\n%s", want, errw)
		}
	}
	if strings.Contains(errw+out, secret) {
		t.Errorf("secret leaked:\n%s\n%s", errw, out)
	}
	if len(e.hooks) != 4 || e.hooks[2].Error == "" || e.hooks[3].Error == "" || e.hooks[2].After.Severity != SeverityWarning {
		t.Errorf("hooks %+v", e.hooks)
	}
	for _, h := range e.hooks {
		if strings.Contains(h.Error, secret) {
			t.Errorf("hook error leaks: %q", h.Error)
		}
	}
}

func TestRepairsNeedingRootWithoutRoot(t *testing.T) {
	asked := terminal(t, nil)
	e := newEnv(t, false, CommandOptions{}, nil)
	e.safe["unit"] = true // harmless does not lift the need for root
	code, out, errw := e.run("unit")
	if e.total() != 0 || len(*asked) != 0 || code != DefaultErrorExit || strings.Count(out, "SEVERITY") != 1 ||
		!strings.Contains(errw, "sudo tool doctor unit") {
		t.Fatalf("exit %d, runs %v, asked %q: %s", code, e.runs, *asked, errw)
	}
	// With others to repair the question is about those alone.
	_, _, errw = e.run()
	if e.runs["unit"] != 0 || e.total() != 3 || len(*asked) != 1 || !strings.Contains((*asked)[0], "3 repair(s)") ||
		!strings.Contains(errw, "sudo tool doctor unit") {
		t.Fatalf("runs %v, asked %q: %s", e.runs, *asked, errw)
	}
	if _, _, errw = e.run("unit", "--confirm"); e.runs["unit"] != 0 || !strings.Contains(errw, "sudo tool doctor --confirm unit") {
		t.Errorf("runs %v: %s", e.runs, errw)
	}
}

func TestArgumentsRestrictReportAndRepairs(t *testing.T) {
	e := newEnv(t, true, CommandOptions{}, nil)
	e.fixed["fail"] = true // reports ok and offers no repair, which is still a finding to name
	code, out, errw := e.run("disk", "fail", "--output", "json")
	var rows []map[string]any
	if err := json.Unmarshal([]byte(out), &rows); err != nil || code != 0 || errw != "" || len(rows) != 2 || e.total() != 0 {
		t.Fatalf("exit %d: %v %s %s", code, err, out, errw)
	}
	code, out, _ = e.run("disk", "--confirm", "--output", "json")
	if err := json.Unmarshal([]byte(out), &rows); err != nil || code != 0 || len(rows) != 1 || rows[0]["severity"] != "ok" ||
		e.runs["disk"] != 1 || e.total() != 1 {
		t.Fatalf("exit %d, runs %v: %v %s", code, e.runs, err, out)
	}
	code, out, errw = e.run("unit", "nope", "--confirm")
	if code != cli.ExitUsage || out != "" || e.total() != 1 || !strings.Contains(errw, "Choose from: disk, unit, fail, boom") ||
		strings.Contains(errw, "Usage:") {
		t.Fatalf("exit %d, runs %v: %s", code, e.runs, errw)
	}
}

func TestRestrictKeepsTheCheckOfAGoneFinding(t *testing.T) {
	after := Report{Findings: []Finding{{ID: "paths"}, {ID: "disk"}}}
	if got := restrict(after, []string{"paths.data"}); len(got.Findings) != 1 || got.Findings[0].ID != "paths" {
		t.Errorf("got %+v", got)
	}
}

func TestHookFailureIsAWarning(t *testing.T) {
	for name, hook := range map[string]func(context.Context, Applied) error{
		"error": func(context.Context, Applied) error { return errors.New("disk full " + secret) },
		"panic": func(context.Context, Applied) error { panic("hook " + secret) },
	} {
		var red redact.Redactor
		red.Add(secret)
		e := newEnv(t, true, CommandOptions{Applied: hook}, &red)
		code, _, errw := e.run("--confirm")
		if code != 0 || e.runs["disk"] != 1 { // a failing hook leaves the repair valid
			t.Fatalf("%s: exit %d, runs %v", name, code, e.runs)
		}
		if !strings.Contains(errw, "warning: the repair of disk ran, but recording it failed") || strings.Contains(errw, secret) {
			t.Errorf("%s: stderr %s", name, errw)
		}
		if !strings.Contains(errw, "disk: repair ran and the check now reports ok") {
			t.Errorf("%s: repair not reported valid: %s", name, errw)
		}
	}
}

func TestMaskingThroughCommand(t *testing.T) {
	var red redact.Redactor
	red.Add(secret)
	for _, format := range []string{"table", "json", "compact"} {
		e := newEnv(t, true, CommandOptions{}, &red)
		_, out, _ := e.run("--output", format)
		_, _, plan := e.run("--confirm")
		if strings.Contains(out+plan, secret) || strings.ContainsRune(out+plan, 0x1b) {
			t.Errorf("%s leaks: %q %q", format, out, plan)
		}
		if !strings.Contains(out, redact.Marker) || !strings.Contains(plan, redact.Marker) {
			t.Errorf("%s: no marker: %q %q", format, out, plan)
		}
	}
	e := newEnv(t, true, CommandOptions{}, nil)
	_, out, _ := e.run("--output", "json")
	if !strings.Contains(out, `\u001b`) {
		t.Errorf("json does not escape the control character: %q", out)
	}
	_, _, plan := e.run("--confirm")
	if !strings.Contains(plan, `\u001b[0m`) {
		t.Errorf("plan does not show the control character: %q", plan)
	}
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("closed") }

func TestExitCodes(t *testing.T) {
	// With an error finding the code is the application's, without one it is 0.
	e := newEnv(t, true, CommandOptions{ErrorExit: 7}, nil)
	if code, _, errw := e.run(); code != 7 || errw != "" {
		t.Errorf("error finding: exit %d, stderr %q", code, errw)
	}
	e.fixed["unit"] = true
	if code, _, _ := e.run(); code != 0 {
		t.Errorf("no error finding: exit %d", code)
	}
	// A runtime failure of the command itself is 1, so the two cases differ.
	e.fixed["unit"] = false
	if code := e.prog.Execute([]string{"doctor"}, failWriter{}, &strings.Builder{}); code != cli.ExitRuntime {
		t.Errorf("runtime failure: exit %d", code)
	}
	if DefaultErrorExit == cli.ExitRuntime || DefaultErrorExit == cli.ExitUsage {
		t.Error("default error exit collides with the kit")
	}
}

func TestAttachRefusals(t *testing.T) {
	reg := New(Options{})
	prog, err := cobracli.New(&cobra.Command{Use: "tool"}, cobracli.Options{Version: "1"})
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range []int{1, 2, 126, -3} {
		if err := Attach(&cobra.Command{Use: "doctor"}, prog, reg, CommandOptions{ErrorExit: code}); err == nil {
			t.Errorf("ErrorExit %d accepted", code)
		}
	}
	if err := Attach(&cobra.Command{Use: "doctor", RunE: func(*cobra.Command, []string) error { return nil }}, prog, reg, CommandOptions{}); err == nil {
		t.Error("command with a run function accepted")
	}
	if err := Attach(nil, prog, reg, CommandOptions{}); err == nil {
		t.Error("nil command accepted")
	}
}
