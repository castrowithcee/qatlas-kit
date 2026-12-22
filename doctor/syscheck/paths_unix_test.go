//go:build unix

package syscheck

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/doctor"
)

func pathsFixture(t *testing.T) (root string, spec PathsSpec) {
	t.Helper()
	root = t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "state"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(root, "state"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "app.conf"), nil, 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(root, "app.conf"), 0o640); err != nil {
		t.Fatal(err)
	}
	uid, gid := uint32(os.Getuid()), uint32(os.Getgid())
	return root, PathsSpec{
		Root:        root,
		LookupUser:  func(string) (uint32, error) { return uid, nil },
		LookupGroup: func(string) (uint32, error) { return gid, nil },
		Paths: []PathSpec{
			{ID: "state", Path: "/state", Dir: true, Owner: "svc", Group: "grp", Mode: 0o750},
			{ID: "conf", Path: "/app.conf", Owner: "svc", Group: "grp", Mode: 0o640},
		},
	}
}

func TestPathsSatisfied(t *testing.T) {
	_, spec := pathsFixture(t)
	wantSeverity(t, runCheck(t, NewPaths(base(), spec)), doctor.SeverityOK)
}

func TestPathsViolations(t *testing.T) {
	root, spec := pathsFixture(t)
	var rec calls
	spec.Runner = rec.run
	if err := os.Chmod(filepath.Join(root, "state"), 0o755); err != nil {
		t.Fatal(err)
	}
	other := spec.LookupUser
	spec.LookupUser = func(n string) (uint32, error) { id, _ := other(n); return id + 1, nil }
	fs := runCheck(t, NewPaths(base(), spec))
	if len(fs) != 2 || fs[0].ID != "example.state" || fs[1].ID != "example.conf" {
		t.Fatalf("findings = %+v", fs)
	}
	for _, f := range fs {
		if f.Severity != doctor.SeverityError || f.Subject == "" || !strings.Contains(f.Cause, "owner") {
			t.Errorf("finding = %+v", f)
		}
	}
	if !strings.Contains(fs[0].Cause, "mode is 0755 instead of 0750") {
		t.Errorf("cause = %q", fs[0].Cause)
	}
	rep := fs[0].Repair
	if rep == nil || !rep.NeedsRoot || len(rep.Display) != 2 ||
		!strings.HasPrefix(rep.Display[0], "chown -h svc:grp ") || !strings.HasPrefix(rep.Display[1], "chmod 0750 ") {
		t.Fatalf("repair = %+v", rep)
	}
	if len(rec.list) != 0 {
		t.Fatal("check ran a command")
	}
	if err := rep.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if strings.Join(rec.list, "\n") != strings.Join(rep.Display, "\n") {
		t.Fatalf("ran %q, displayed %q", rec.list, rep.Display)
	}
}

func TestPathsLinkMissingAndType(t *testing.T) {
	root, spec := pathsFixture(t)
	var rec calls
	spec.Runner = rec.run
	target := t.TempDir()
	if err := os.Remove(filepath.Join(root, "state")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(root, "state")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, "app.conf")); err != nil {
		t.Fatal(err)
	}
	spec.Paths = append(spec.Paths, PathSpec{ID: "kind", Path: "/kind", Dir: true, Mode: 0o700})
	if err := os.WriteFile(filepath.Join(root, "kind"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	fs := runCheck(t, NewPaths(base(), spec))
	if len(fs) != 3 {
		t.Fatalf("findings = %+v", fs)
	}
	for i, want := range []string{"symbolic link", "does not exist", "is not a directory"} {
		if fs[i].Severity != doctor.SeverityError || !strings.Contains(fs[i].Cause, want) || fs[i].Repair != nil {
			t.Errorf("finding %d = %+v, want cause with %q and no repair", i, fs[i], want)
		}
	}
}

func TestPathsRepairRefusesLinkAppearingLater(t *testing.T) {
	root, spec := pathsFixture(t)
	var rec calls
	spec.Runner = rec.run
	spec.Paths = spec.Paths[:1]
	if err := os.Chmod(filepath.Join(root, "state"), 0o755); err != nil {
		t.Fatal(err)
	}
	f := runCheck(t, NewPaths(base(), spec))[0]
	if err := os.Remove(filepath.Join(root, "state")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(root, "state")); err != nil {
		t.Fatal(err)
	}
	if err := f.Repair.Run(context.Background()); err == nil || len(rec.list) != 0 {
		t.Fatalf("repair = %v, commands %q", err, rec.list)
	}
}

func TestPathsInvalidSpec(t *testing.T) {
	_, spec := pathsFixture(t)
	spec.Paths[1].ID = spec.Paths[0].ID
	f := wantSeverity(t, runCheck(t, NewPaths(base(), spec)), doctor.SeverityError)
	if !strings.Contains(f.Cause, "invalid path specification") {
		t.Fatalf("cause = %q", f.Cause)
	}
}
