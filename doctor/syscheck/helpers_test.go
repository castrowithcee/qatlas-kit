package syscheck

import (
	"context"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/doctor"
)

type calls struct{ list []string }

func (c *calls) run(_ context.Context, name string, args ...string) error {
	c.list = append(c.list, strings.Join(append([]string{name}, args...), " "))
	return nil
}

// runCheck registers c and returns its findings, which also validates them against the registry.
func runCheck(t *testing.T, c doctor.Check) []doctor.Finding {
	t.Helper()
	r := doctor.New(doctor.Options{})
	if err := r.Register(c); err != nil {
		t.Fatal(err)
	}
	rep, err := r.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return rep.Findings
}

func base() doctor.Check { return doctor.Check{ID: "example", Title: "Example", Area: "host"} }

func wantSeverity(t *testing.T, fs []doctor.Finding, sev doctor.Severity) doctor.Finding {
	t.Helper()
	if len(fs) != 1 || fs[0].Severity != sev {
		t.Fatalf("findings = %+v, want one %s", fs, sev)
	}
	return fs[0]
}
