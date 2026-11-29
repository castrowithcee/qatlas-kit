package doctor

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/redact"
)

// DefaultTimeout applies to a check whose Timeout is zero.
const DefaultTimeout = 30 * time.Second

// Check is one registered check.
type Check struct {
	// ID is stable and follows IDPattern.
	ID string
	// Title names what the check examines. It is the subject of an unchecked or failed check.
	Title string
	// Area groups checks for display.
	Area string
	// Requires lists IDs of checks registered earlier. This check runs only when all of their findings are ok.
	Requires []string
	// NeedsRoot makes the check unchecked unless Options.IsRoot reports true.
	NeedsRoot bool
	// Timeout bounds one run. Zero means DefaultTimeout; a negative value is refused.
	Timeout time.Duration
	// Run returns the findings. No findings means ok. A returned error becomes an error finding.
	Run func(ctx context.Context) ([]Finding, error)
}

// Options configure a Registry. The zero value is safe.
type Options struct {
	// Redactor masks every finding text. Nil leaves texts unchanged.
	Redactor *redact.Redactor
	// IsRoot reports whether the process has root. Nil means no, so checks that need root are unchecked.
	IsRoot func() bool
	// NoRootReason is the reason of an unchecked finding for a check that needs root. Empty gives a generic one.
	NoRootReason string
}

// Registry holds checks in registration order. It has no state beyond what the application registers.
type Registry struct {
	opts   Options
	checks []Check
	index  map[string]int
}

// New creates an empty Registry.
func New(opts Options) *Registry {
	return &Registry{opts: opts, index: map[string]int{}}
}

// Register adds a check after the ones already registered. It refuses an invalid or duplicate ID, an unknown
// prerequisite, a missing Run function and a negative Timeout.
func (r *Registry) Register(c Check) error {
	switch {
	case !checkID.MatchString(c.ID):
		return fmt.Errorf("doctor: check ID %q does not match %s", c.ID, IDPattern)
	case r.has(c.ID):
		return fmt.Errorf("doctor: duplicate check ID %q", c.ID)
	case c.Run == nil:
		return fmt.Errorf("doctor: check %q has no Run function", c.ID)
	case c.Timeout < 0:
		return fmt.Errorf("doctor: check %q has a negative timeout", c.ID)
	}
	for _, req := range c.Requires {
		if !r.has(req) {
			return fmt.Errorf("doctor: check %q requires %q, which is not registered before it", c.ID, req)
		}
	}
	c.Requires = append([]string(nil), c.Requires...)
	r.index[c.ID] = len(r.checks)
	r.checks = append(r.checks, c)
	return nil
}

func (r *Registry) has(id string) bool { _, ok := r.index[id]; return ok }

// Run executes the checks in registration order and returns their findings in that order. Without ids it
// runs every check. With ids it reports only the named checks, in registration order, but evaluates their
// prerequisites first, so a re-run of one check sees current prerequisites. An unknown ID is an error.
//
// A check whose prerequisite has a finding that is not ok, or that needs root without root, is not called.
// An error, a panic and an expired timeout become an error finding. A cancelled ctx ends the running check
// and gives each remaining one an error finding.
func (r *Registry) Run(ctx context.Context, ids ...string) (Report, error) {
	want := map[string]bool{}
	for _, id := range ids {
		if !r.has(id) {
			return Report{}, fmt.Errorf("doctor: unknown check %q", id)
		}
		want[id] = true
	}
	// Prerequisites come earlier, so one backward pass closes the set.
	need := map[string]bool{}
	for i := len(r.checks) - 1; i >= 0; i-- {
		c := r.checks[i]
		if len(ids) == 0 || want[c.ID] || need[c.ID] {
			need[c.ID] = true
			for _, req := range c.Requires {
				need[req] = true
			}
		}
	}

	root := r.opts.IsRoot != nil && r.opts.IsRoot()
	okByCheck := map[string]bool{}
	var report Report
	for _, c := range r.checks {
		if !need[c.ID] {
			continue
		}
		fs := r.runOne(ctx, c, root, okByCheck)
		ok := true
		for i := range fs {
			fs[i].sanitize(r.opts.Redactor)
			ok = ok && fs[i].Severity == SeverityOK
		}
		okByCheck[c.ID] = ok
		if len(ids) == 0 || want[c.ID] {
			report.Findings = append(report.Findings, fs...)
		}
	}
	return report, nil
}

func (r *Registry) runOne(ctx context.Context, c Check, root bool, okByCheck map[string]bool) []Finding {
	unchecked := func(reason string) []Finding {
		return []Finding{{ID: c.ID, Check: c.ID, Area: c.Area, Severity: SeverityUnchecked, Subject: c.Title, Reason: reason}}
	}
	for _, req := range c.Requires {
		if !okByCheck[req] {
			return unchecked(fmt.Sprintf("prerequisite %q is not ok", req))
		}
	}
	if c.NeedsRoot && !root {
		reason := r.opts.NoRootReason
		if reason == "" {
			reason = "requires root"
		}
		return unchecked(reason)
	}
	if ctx.Err() != nil {
		// Not unchecked: a cancelled run must not look clean.
		f := unchecked("")[0]
		f.Severity, f.Cause = SeverityError, "run cancelled before the check started"
		return []Finding{f}
	}

	timeout := c.Timeout
	if timeout == 0 {
		timeout = DefaultTimeout
	}
	fs, err := call(ctx, c, timeout)
	if err != nil {
		return []Finding{{
			ID: c.ID, Check: c.ID, Area: c.Area, Severity: SeverityError, Subject: c.Title, Cause: err.Error(),
			NextStep: "Run the check again. If it keeps failing, report the cause.",
		}}
	}
	if len(fs) == 0 {
		return []Finding{{ID: c.ID, Check: c.ID, Area: c.Area, Severity: SeverityOK, Subject: c.Title}}
	}
	out := make([]Finding, len(fs))
	for i, f := range fs {
		if f.ID == "" {
			f.ID = c.ID
		}
		if err := validateFinding(c.ID, f); err != nil {
			return []Finding{{
				ID: c.ID, Check: c.ID, Area: c.Area, Severity: SeverityError, Subject: c.Title, Cause: err.Error(),
				NextStep: "Report the cause; the check returned an invalid finding.",
			}}
		}
		f.Check, f.Area = c.ID, c.Area
		out[i] = f
	}
	return out
}

func validateFinding(check string, f Finding) error {
	switch {
	case !findingID.MatchString(f.ID) || f.ID != check && !strings.HasPrefix(f.ID, check+"."):
		return fmt.Errorf("finding ID %q is not %q or %q followed by a suffix", f.ID, check, check+".")
	case f.Severity != SeverityOK && f.Severity != SeverityInfo && f.Severity != SeverityWarning &&
		f.Severity != SeverityError && f.Severity != SeverityUnchecked:
		return fmt.Errorf("finding %q has unknown severity %q", f.ID, f.Severity)
	case f.Severity == SeverityUnchecked && f.Reason == "":
		return fmt.Errorf("unchecked finding %q has no reason", f.ID)
	case f.Repair != nil && f.Repair.Run == nil:
		return fmt.Errorf("repair of finding %q has no Run function", f.ID)
	}
	return nil
}

// call runs c.Run in its own goroutine so the timeout holds even when the function ignores its context. A
// function that hangs keeps running in the background after call returns; the kit cannot stop it.
func call(ctx context.Context, c Check, timeout time.Duration) ([]Finding, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	type result struct {
		fs  []Finding
		err error
	}
	done := make(chan result, 1)
	go func() {
		defer func() {
			if p := recover(); p != nil {
				done <- result{err: fmt.Errorf("check panicked: %v", p)}
			}
		}()
		fs, err := c.Run(ctx)
		done <- result{fs, err}
	}()
	select {
	case res := <-done:
		return res.fs, res.err
	case <-ctx.Done():
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, fmt.Errorf("check timed out after %s", timeout)
		}
		return nil, errors.New("check cancelled")
	}
}
