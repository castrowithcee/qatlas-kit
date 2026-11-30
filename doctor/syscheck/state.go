package syscheck

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"unicode"

	"github.com/castrowithcee/qatlas-kit/doctor"
)

// Querier runs one command without a shell and returns its standard output.
type Querier func(ctx context.Context, name string, args ...string) ([]byte, error)

// ExecQuerier runs the command with os/exec and returns its standard output.
func ExecQuerier(ctx context.Context, name string, args ...string) ([]byte, error) {
	out, err := exec.CommandContext(ctx, name, args...).Output()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return out, nil
}

// StateSpec names the service whose state systemd reports.
type StateSpec struct {
	// Service is the unit name without ".service".
	Service string
	// Query asks systemd. Nil uses ExecQuerier.
	Query Querier
	// Runner runs the commands of a repair. Nil uses ExecRunner.
	Runner Runner
}

const stateProps = "LoadState,ActiveState,SubState,Result"

// NewState returns the check that systemd keeps the service active. It asks "systemctl show" and reports
// one finding with the ID suffix "notloaded" (not found, masked or broken), "limit" (restart limit reached),
// "failed" or "inactive" (also while it is starting or stopping), with the states as systemd names them. The
// text of systemd is only read, never put into a command. The repair, offered for failed, limit and
// inactive, resets the failed state and restarts the unit. A failed query is an error of the check. The check
// applies to Linux only. base supplies ID, Title, Area, Requires and Timeout; its Run is replaced.
func NewState(base doctor.Check, s StateSpec) doctor.Check {
	return prepare(base, s.run)
}

func (s StateSpec) run(ctx context.Context) ([]doctor.Finding, error) {
	if f := notLinux(s.Service); f != nil {
		return f, nil
	}
	if !unitName.MatchString(s.Service) {
		return nil, errors.New("invalid state specification: need a plain service name")
	}
	query := s.Query
	if query == nil {
		query = ExecQuerier
	}
	unit := s.Service + ".service"
	out, err := query(ctx, "systemctl", "show", "--no-pager", "-p", stateProps, unit)
	if err != nil {
		return nil, fmt.Errorf("ask systemd about %s: %w", unit, err)
	}
	p := parseShow(out)
	active := p["ActiveState"]
	if active == "" {
		return nil, fmt.Errorf("systemd gave no state for %s", unit)
	}
	text := fmt.Sprintf("LoadState=%s ActiveState=%s SubState=%s Result=%s", p["LoadState"], active, p["SubState"], p["Result"])
	f := doctor.Finding{Severity: doctor.SeverityError, Subject: unit, Cause: "systemd reports " + text}
	repair := func() *doctor.Repair {
		return rootRepair("Reset and restart "+unit, s.Runner,
			command{"systemctl", []string{"reset-failed", unit}}, command{"systemctl", []string{"restart", unit}})
	}
	switch {
	case p["LoadState"] != "loaded":
		f.ID, f.NextStep = "notloaded", "Install the unit and reload systemd, or unmask it."
	case active == "active":
		return nil, nil
	case active == "failed" && strings.Contains(p["Result"], "start-limit-hit"):
		f.ID, f.NextStep, f.Repair = "limit", "Find out why the service stops (journalctl -u "+s.Service+"), then reset and restart it.", repair()
	case active == "failed":
		f.ID, f.NextStep, f.Repair = "failed", "Find out why the service failed (journalctl -u "+s.Service+"), then restart it.", repair()
	case active == "inactive":
		f.ID, f.NextStep, f.Repair = "inactive", "Start the service.", repair()
	default: // activating, deactivating, reloading, maintenance: a transition, so no repair
		f.ID, f.Severity, f.NextStep = "inactive", doctor.SeverityWarning, "Wait for the transition to end and run the check again."
	}
	return []doctor.Finding{f}, nil
}

// parseShow reads "key=value" lines. The values are untrusted: control characters are dropped and the length
// is bounded, so they are safe to show.
func parseShow(out []byte) map[string]string {
	m := map[string]string{}
	for _, line := range bytes.Split(out, []byte("\n")) {
		k, v, ok := strings.Cut(string(line), "=")
		if !ok {
			continue
		}
		v = strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return -1
			}
			return r
		}, v)
		if len(v) > 64 {
			v = v[:64]
		}
		m[k] = v
	}
	return m
}
