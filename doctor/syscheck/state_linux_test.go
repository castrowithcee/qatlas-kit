//go:build linux

package syscheck

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/doctor"
)

func fakeShow(out string, err error, got *[]string) Querier {
	return func(_ context.Context, name string, args ...string) ([]byte, error) {
		*got = append(*got, strings.Join(append([]string{name}, args...), " "))
		return []byte(out), err
	}
}

func TestState(t *testing.T) {
	cases := []struct {
		name, out, id string
		sev           doctor.Severity
		repair        bool
	}{
		{"active", "LoadState=loaded\nActiveState=active\nSubState=running\nResult=success\n", "", doctor.SeverityOK, false},
		{"failed", "LoadState=loaded\nActiveState=failed\nSubState=failed\nResult=exit-code\n", "example.failed", doctor.SeverityError, true},
		{"limit", "LoadState=loaded\nActiveState=failed\nSubState=failed\nResult=start-limit-hit\n", "example.limit", doctor.SeverityError, true},
		{"inactive", "LoadState=loaded\nActiveState=inactive\nSubState=dead\nResult=success\n", "example.inactive", doctor.SeverityError, true},
		{"activating", "LoadState=loaded\nActiveState=activating\nSubState=auto-restart\nResult=exit-code\n", "example.inactive", doctor.SeverityWarning, false},
		{"notfound", "LoadState=not-found\nActiveState=inactive\nSubState=dead\nResult=success\n", "example.notloaded", doctor.SeverityError, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var asked []string
			var rec calls
			fs := runCheck(t, NewState(base(), StateSpec{Service: "svc", Query: fakeShow(c.out, nil, &asked), Runner: rec.run}))
			f := wantSeverity(t, fs, c.sev)
			if f.ID != c.id && !(c.id == "" && f.ID == "example") {
				t.Fatalf("ID = %q, want %q", f.ID, c.id)
			}
			if (f.Repair != nil) != c.repair {
				t.Fatalf("repair = %+v", f.Repair)
			}
			if len(asked) != 1 || asked[0] != "systemctl show --no-pager -p LoadState,ActiveState,SubState,Result svc.service" {
				t.Fatalf("asked %v", asked)
			}
			if c.sev != doctor.SeverityOK && !strings.Contains(f.Cause, "ActiveState="+strings.SplitN(strings.SplitN(c.out, "ActiveState=", 2)[1], "\n", 2)[0]) {
				t.Fatalf("cause = %q", f.Cause)
			}
			if c.repair {
				if got := strings.Join(f.Repair.Display, "|"); got != "systemctl reset-failed svc.service|systemctl restart svc.service" {
					t.Fatalf("display = %s", got)
				}
				if err := f.Repair.Run(t.Context()); err != nil || strings.Join(rec.list, "|") != strings.Join(f.Repair.Display, "|") {
					t.Fatalf("err %v calls %v", err, rec.list)
				}
			}
		})
	}
}

func TestStateUntrustedText(t *testing.T) {
	var asked []string
	out := "LoadState=loaded\nActiveState=failed\nSubState=\x1b[31mfailed\nResult=a; rm -rf /\n"
	f := wantSeverity(t, runCheck(t, NewState(base(), StateSpec{Service: "svc", Query: fakeShow(out, nil, &asked)})), doctor.SeverityError)
	if strings.ContainsRune(f.Cause, 0x1b) {
		t.Fatalf("cause = %q", f.Cause)
	}
	for _, d := range f.Repair.Display {
		if strings.Contains(d, "rm") {
			t.Fatalf("systemd text in a command: %s", d)
		}
	}
}

func TestStateErrors(t *testing.T) {
	var asked []string
	f := wantSeverity(t, runCheck(t, NewState(base(), StateSpec{Service: "svc", Query: fakeShow("", errors.New("no bus"), &asked)})), doctor.SeverityError)
	if !strings.Contains(f.Cause, "no bus") {
		t.Fatalf("cause = %q", f.Cause)
	}
	wantSeverity(t, runCheck(t, NewState(base(), StateSpec{Service: "svc", Query: fakeShow("junk\n", nil, &asked)})), doctor.SeverityError)
	wantSeverity(t, runCheck(t, NewState(base(), StateSpec{Service: "-x", Query: fakeShow("", nil, &asked)})), doctor.SeverityError)
}
