//go:build linux

package syscheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/doctor"
)

func TestTmpfiles(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "usr/lib/tmpfiles.d"), 0o755)
	var rec calls
	spec := TmpfilesSpec{Path: "/usr/lib/tmpfiles.d/svc.conf", Want: []byte("d /run/svc 0750 svc svc\n"), Root: root, Runner: rec.run}
	full := filepath.Join(root, spec.Path)

	f := wantSeverity(t, runCheck(t, NewTmpfiles(base(), spec)), doctor.SeverityError) // missing
	if f.ID != "example" || f.Repair == nil || !f.Repair.NeedsRoot || len(f.Repair.Display) != 2 ||
		f.Repair.Display[1] != "systemd-tmpfiles --create "+full {
		t.Fatalf("finding = %+v", f)
	}
	if err := f.Repair.Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(full); string(got) != string(spec.Want) || len(rec.list) != 1 {
		t.Fatalf("file %q calls %v", got, rec.list)
	}
	wantSeverity(t, runCheck(t, NewTmpfiles(base(), spec)), doctor.SeverityOK)

	os.WriteFile(full, []byte("other"), 0o644)
	f = wantSeverity(t, runCheck(t, NewTmpfiles(base(), spec)), doctor.SeverityError)
	if !strings.Contains(f.Cause, "differs") || f.Repair == nil {
		t.Fatalf("finding = %+v", f)
	}

	target := filepath.Join(root, "target")
	os.WriteFile(target, []byte("keep"), 0o644)
	os.Remove(full)
	os.Symlink(target, full)
	f = wantSeverity(t, runCheck(t, NewTmpfiles(base(), spec)), doctor.SeverityError)
	if !strings.Contains(f.Cause, "symbolic link") || f.Repair != nil {
		t.Fatalf("finding = %+v", f)
	}
	if got, _ := os.ReadFile(target); string(got) != "keep" {
		t.Fatal("link target changed")
	}

	spec.Path = "relative"
	wantSeverity(t, runCheck(t, NewTmpfiles(base(), spec)), doctor.SeverityError)
}
