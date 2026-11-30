//go:build linux

package syscheck

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/doctor"
)

const wantUnit = "[Service]\nExecStart=/usr/local/bin/svc\n"

func unitFixture(t *testing.T) (root string, spec UnitSpec) {
	t.Helper()
	root = t.TempDir()
	dir := filepath.Join(root, "usr/local/lib/systemd/system")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "svc.service"), []byte(wantUnit), 0o644); err != nil {
		t.Fatal(err)
	}
	return root, UnitSpec{Service: "svc", Path: "/usr/local/lib/systemd/system/svc.service", Want: []byte(wantUnit), Root: root,
		Validate: func(b []byte) error {
			if strings.Contains(string(b), "User=root") {
				return errors.New("runs as root")
			}
			return nil
		}}
}

func TestUnitSatisfied(t *testing.T) {
	_, spec := unitFixture(t)
	wantSeverity(t, runCheck(t, NewUnit(base(), spec)), doctor.SeverityOK)
}

func TestUnitMissingRepair(t *testing.T) {
	root, spec := unitFixture(t)
	var rec calls
	spec.Runner = rec.run
	path := filepath.Join(root, spec.Path)
	os.Remove(path)
	f := wantSeverity(t, runCheck(t, NewUnit(base(), spec)), doctor.SeverityError)
	if f.ID != "example.installed" || f.Repair == nil || !f.Repair.NeedsRoot || len(f.Repair.Display) != 2 ||
		!strings.HasPrefix(f.Repair.Display[0], "write ") || f.Repair.Display[1] != "systemctl daemon-reload" {
		t.Fatalf("finding = %+v", f)
	}
	if len(rec.list) != 0 {
		t.Fatal("the check ran a command")
	}
	if err := f.Repair.Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); string(got) != wantUnit || len(rec.list) != 1 || rec.list[0] != "systemctl daemon-reload" {
		t.Fatalf("file %q calls %v", got, rec.list)
	}
	wantSeverity(t, runCheck(t, NewUnit(base(), spec)), doctor.SeverityOK)
}

func TestUnitDiffersAndInvalid(t *testing.T) {
	root, spec := unitFixture(t)
	path := filepath.Join(root, spec.Path)
	os.WriteFile(path, []byte(wantUnit+"User=root\n"), 0o644)
	fs := runCheck(t, NewUnit(base(), spec))
	if len(fs) != 2 || fs[0].ID != "example.content" || fs[1].ID != "example.valid" ||
		fs[0].Repair == nil || fs[1].Repair == nil || !strings.Contains(fs[1].Cause, "runs as root") {
		t.Fatalf("findings = %+v", fs)
	}
	// An embedded unit that is invalid is never offered.
	spec.Want = []byte(wantUnit + "User=root\n")
	spec.Validate = func([]byte) error { return errors.New("nope") }
	for _, f := range runCheck(t, NewUnit(base(), spec)) {
		if f.Repair != nil {
			t.Fatalf("repair for an invalid embedded unit: %+v", f)
		}
	}
}

func TestUnitShadowed(t *testing.T) {
	root, spec := unitFixture(t)
	etc := filepath.Join(root, "etc/systemd/system")
	os.MkdirAll(filepath.Join(etc, "svc.service.d"), 0o755)
	wantSeverity(t, runCheck(t, NewUnit(base(), spec)), doctor.SeverityOK) // a drop-in does not shadow
	os.WriteFile(filepath.Join(etc, "svc.service"), []byte("x"), 0o644)
	f := wantSeverity(t, runCheck(t, NewUnit(base(), spec)), doctor.SeverityWarning)
	if f.ID != "example.shadowed" || f.Repair != nil {
		t.Fatalf("finding = %+v", f)
	}
}

func TestUnitLinkNotWritten(t *testing.T) {
	root, spec := unitFixture(t)
	path := filepath.Join(root, spec.Path)
	target := filepath.Join(root, "target")
	os.WriteFile(target, []byte("keep"), 0o644)
	os.Remove(path)
	os.Symlink(target, path)
	f := wantSeverity(t, runCheck(t, NewUnit(base(), spec)), doctor.SeverityError)
	if f.ID != "example.installed" || f.Repair != nil || !strings.Contains(f.Cause, "symbolic link") {
		t.Fatalf("finding = %+v", f)
	}
	// A link that appears after the plan was shown is refused by the repair.
	os.Remove(path)
	f = wantSeverity(t, runCheck(t, NewUnit(base(), spec)), doctor.SeverityError)
	os.Symlink(target, path)
	if err := f.Repair.Run(t.Context()); err == nil {
		t.Fatal("repair replaced a link")
	}
	if got, _ := os.ReadFile(target); string(got) != "keep" {
		t.Fatal("link target changed")
	}
}

func TestUnitInvalidSpec(t *testing.T) {
	_, spec := unitFixture(t)
	spec.Service = "../x"
	wantSeverity(t, runCheck(t, NewUnit(base(), spec)), doctor.SeverityError)
}
