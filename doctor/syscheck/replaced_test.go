//go:build linux

package syscheck

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/doctor"
)

// procFixture builds a fake process tree in which process 123 runs a hard link of the program file.
func procFixture(t *testing.T) (spec ReplacedSpec, program, exe string) {
	t.Helper()
	dir := t.TempDir()
	program = filepath.Join(dir, "program")
	if err := os.WriteFile(program, []byte("v1"), 0o755); err != nil {
		t.Fatal(err)
	}
	running := filepath.Join(dir, "running")
	if err := os.Link(program, running); err != nil {
		t.Fatal(err)
	}
	proc := filepath.Join(dir, "proc")
	if err := os.MkdirAll(filepath.Join(proc, "123"), 0o755); err != nil {
		t.Fatal(err)
	}
	exe = filepath.Join(proc, "123", "exe")
	if err := os.Symlink(running, exe); err != nil {
		t.Fatal(err)
	}
	return ReplacedSpec{Program: program, ProcRoot: proc, Service: "example",
		PID: func(context.Context) (int, error) { return 123, nil }}, program, exe
}

func TestReplacedProgram(t *testing.T) {
	spec, program, exe := procFixture(t)
	var rec calls
	spec.Runner = rec.run
	wantSeverity(t, runCheck(t, NewReplacedProgram(base(), spec)), doctor.SeverityOK)

	// A new file takes the place of the program: the process still runs the old inode.
	next := program + ".new"
	if err := os.WriteFile(next, []byte("v2"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(next, program); err != nil {
		t.Fatal(err)
	}
	f := wantSeverity(t, runCheck(t, NewReplacedProgram(base(), spec)), doctor.SeverityWarning)
	if !strings.Contains(f.Cause, "replaced") || f.Subject != program {
		t.Fatalf("finding = %+v", f)
	}
	if f.Repair == nil || !f.Repair.NeedsRoot || strings.Join(f.Repair.Display, "") != "systemctl restart example" {
		t.Fatalf("repair = %+v", f.Repair)
	}
	if err := f.Repair.Run(context.Background()); err != nil || strings.Join(rec.list, "") != "systemctl restart example" {
		t.Fatalf("run = %v, %q", err, rec.list)
	}

	// The kernel marks the target of a removed executable.
	if err := os.Remove(exe); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(program+" (deleted)", exe); err != nil {
		t.Fatal(err)
	}
	f = wantSeverity(t, runCheck(t, NewReplacedProgram(base(), spec)), doctor.SeverityWarning)
	if !strings.Contains(f.Cause, "removed or replaced") {
		t.Fatalf("cause = %q", f.Cause)
	}
}

func TestReplacedProgramGoneAndNotRunning(t *testing.T) {
	spec, program, _ := procFixture(t)
	if err := os.Remove(program); err != nil {
		t.Fatal(err)
	}
	f := wantSeverity(t, runCheck(t, NewReplacedProgram(base(), spec)), doctor.SeverityWarning)
	if !strings.Contains(f.Cause, "gone") {
		t.Fatalf("cause = %q", f.Cause)
	}
	spec.Service = ""
	if f := runCheck(t, NewReplacedProgram(base(), spec))[0]; f.Repair != nil {
		t.Fatal("repair without a service")
	}
	spec.PID = func(context.Context) (int, error) { return 0, nil }
	wantSeverity(t, runCheck(t, NewReplacedProgram(base(), spec)), doctor.SeverityOK)
	spec.PID = func(context.Context) (int, error) { return 999, nil }
	wantSeverity(t, runCheck(t, NewReplacedProgram(base(), spec)), doctor.SeverityError)
}
