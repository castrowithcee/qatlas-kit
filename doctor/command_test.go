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
	"github.com/castrowithcee/qatlas-kit/redact"
)

const secret = "s3cr3t-token"

type env struct {
	prog  *cobracli.Program
	runs  map[string]int // repair runs by finding ID
	fixed map[string]bool
	hooks []Applied
}

// newEnv builds a program with the command "doctor" over four repairable findings: disk (repairs fine),
// unit (error, needs root), fail (repair fails with a secret) and boom (repair panics).
func newEnv(t *testing.T, root bool, opts CommandOptions, red *redact.Redactor) *env {
	t.Helper()
	e := &env{runs: map[string]int{}, fixed: map[string]bool{}}
	reg := New(Options{IsRoot: func() bool { return root }, Redactor: red})
	add := func(id string, sev Severity, needsRoot bool, run func() error) {
		must(t, reg, Check{ID: id, Title: id, Area: "core", Run: func(context.Context) ([]Finding, error) {
			if e.fixed[id] {
				return nil, nil
			}
			return []Finding{{Severity: sev, Subject: id, Cause: "bad " + secret + "\x1b[31m",
				Repair: &Repair{Summary: "fix " + id, Display: []string{"tool fix " + id + " --key " + secret + "\x1b[0m"},
					NeedsRoot: needsRoot, Run: func(context.Context) error {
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

func TestFixWithoutConfirmShowsPlanOnly(t *testing.T) {
	e := newEnv(t, true, CommandOptions{}, nil)
	code, out, errw := e.run("--fix")
	if code != cli.ExitUsage || e.total() != 0 || out != "" || len(e.hooks) != 0 {
		t.Fatalf("exit %d, runs %v, stdout %q", code, e.runs, out)
	}
	for _, want := range []string{"Repair plan, 4 repair(s)", "disk: fix disk", "tool fix unit", "needs root: yes", "confirmation-required"} {
		if !strings.Contains(errw, want) {
			t.Errorf("stderr lacks %q:\n%s", want, errw)
		}
	}
}

func TestFixWithConfirmButNoAnswerRunsNothing(t *testing.T) {
	e := newEnv(t, true, CommandOptions{}, nil)
	// No terminal in tests, so the question cannot be answered.
	code, _, errw := e.run("--fix", "--confirm")
	if code != cli.ExitUsage || e.total() != 0 || !strings.Contains(errw, "--yes") {
		t.Fatalf("exit %d, runs %v: %s", code, e.runs, errw)
	}
	if code, _, _ := e.run("--fix", "--agent", "--confirm"); code != cli.ExitUsage || e.total() != 0 {
		t.Fatalf("--agent without --yes: exit %d, runs %v", code, e.runs)
	}
}

func TestFixRunsAndChecksAgain(t *testing.T) {
	e := newEnv(t, true, CommandOptions{}, nil)
	code, out, errw := e.run("--fix", "disk", "unit", "--confirm", "--yes", "--output", "json")
	if e.runs["disk"] != 1 || e.runs["unit"] != 1 || e.total() != 2 {
		t.Fatalf("runs %v", e.runs)
	}
	// unit was the only error and is fixed, so the state afterwards has none.
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errw)
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(out), &rows); err != nil || rows[0]["severity"] != "ok" || rows[1]["severity"] != "ok" {
		t.Fatalf("%v: %s", err, out)
	}
	if !strings.Contains(errw, "disk: repair ran and the check now reports ok") {
		t.Errorf("stderr: %s", errw)
	}
	if len(e.hooks) != 2 || e.hooks[0].ID != "disk" || e.hooks[0].Error != "" || e.hooks[0].After == nil ||
		e.hooks[0].After.Severity != SeverityOK || len(e.hooks[0].Steps) != 1 {
		t.Errorf("hooks %+v", e.hooks)
	}
}

func TestFixAllReportsFailureAndPanic(t *testing.T) {
	var red redact.Redactor
	red.Add(secret)
	e := newEnv(t, true, CommandOptions{}, &red)
	code, out, errw := e.run("--fix", "--confirm", "--yes")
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

func TestFixNeedsRootWithoutRoot(t *testing.T) {
	e := newEnv(t, false, CommandOptions{}, nil)
	// The check of unit does not need root; only its repair does.
	code, _, errw := e.run("--fix", "unit", "--confirm", "--yes")
	if e.total() != 0 || len(e.hooks) != 0 || code != DefaultErrorExit {
		t.Fatalf("exit %d, runs %v, hooks %v", code, e.runs, e.hooks)
	}
	if !strings.Contains(errw, "not available") || !strings.Contains(errw, "unit: not run, the repair needs root") {
		t.Errorf("stderr: %s", errw)
	}
}

func TestUnknownOrUnrepairableFindingIsUsageBeforeAnyEffect(t *testing.T) {
	e := newEnv(t, true, CommandOptions{}, nil)
	e.fixed["fail"] = true // no longer offers a repair
	for _, id := range []string{"nope", "fail"} {
		code, _, errw := e.run("--fix", "disk", id, "--confirm", "--yes")
		if code != cli.ExitUsage || e.total() != 0 || !strings.Contains(errw, "Choose from: disk, unit, boom") ||
			strings.Contains(errw, "Usage:") {
			t.Fatalf("%s: exit %d, runs %v: %s", id, code, e.runs, errw)
		}
	}
}

func TestArgumentsNeedFix(t *testing.T) {
	e := newEnv(t, true, CommandOptions{}, nil)
	code, out, errw := e.run("disk")
	if code != cli.ExitUsage || out != "" || e.total() != 0 || !strings.Contains(errw, "--fix") {
		t.Fatalf("exit %d: %s", code, errw)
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
		code, _, errw := e.run("--fix", "disk", "--confirm", "--yes")
		if code != DefaultErrorExit || e.runs["disk"] != 1 { // unit error remains, repair stays valid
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
		_, _, plan := e.run("--fix")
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
	_, _, plan := e.run("--fix")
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
