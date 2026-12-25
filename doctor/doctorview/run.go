package doctorview

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/doctor"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// done is the message of a finished run: the report of every check, or after a repair the repair's error and
// the report of its check alone. view and token name the run, so a late or foreign message changes nothing.
type done struct {
	view     *View
	token    uint64
	repaired bool
	finding  doctor.Finding
	fixErr   error
	report   doctor.Report
	err      error
}

// Run starts a run of every check and returns its command; nil while a run or a repair is under way. The
// application calls it when it opens the view and hands the message of the command to Handle.
func (v *View) Run() tea.Cmd {
	if v.busy || v.dialog != nil {
		return nil
	}
	return v.start(nil)
}

// start marks the view busy and returns the command that repairs f, where f is set, and then checks again.
// It is the only place that hands a finding to the executor, and it is reached from a confirmed question or
// from the repair action on a harmless repair alone.
func (v *View) start(f *doctor.Finding) tea.Cmd {
	v.token++
	v.busy, v.msg, v.subject = true, nil, ""
	token, check, repair := v.token, v.spec.Check, v.spec.Repair
	if f == nil {
		return func() tea.Msg {
			m := done{view: v, token: token}
			m.report, m.err = runCheck(check)
			return m
		}
	}
	finding := *f
	v.subject = name(finding)
	return func() tea.Msg {
		m := done{view: v, token: token, repaired: true, finding: finding}
		m.fixErr = safely(func() error { return repair(context.Background(), finding) })
		m.report, m.err = runCheck(check, finding.Check)
		return m
	}
}

// runCheck calls check and turns a panic into an error.
func runCheck(check func(context.Context, ...string) (doctor.Report, error), ids ...string) (r doctor.Report, err error) {
	err = safely(func() error {
		var cerr error
		r, cerr = check(context.Background(), ids...)
		return cerr
	})
	return r, err
}

// safely calls f and turns a panic into an error, so a failing function of the application never crashes the
// program.
func safely(f func() error) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("panic: %v", p)
		}
	}()
	return f()
}

// Handle takes the message of a command the view returned and shows its result. It reports false for any
// other message, which the application handles itself, and true but changes nothing for the message of an
// earlier run.
func (v *View) Handle(msg tea.Msg) bool {
	m, ok := msg.(done)
	if !ok || m.view != v {
		return false
	}
	if m.token != v.token || !v.busy {
		return true
	}
	v.busy, v.subject = false, ""
	switch {
	case m.repaired:
		if m.err == nil {
			v.findings = merge(v.findings, m.finding.Check, m.report.Findings)
		}
		v.msg = v.outcome(m)
	case m.err != nil:
		v.msg = &tui.Message{Kind: tui.MessageError, Text: v.text.Lookup(TextCheckFailed, tui.Escape(m.err.Error()))}
	default:
		v.findings, v.ran, v.msg = m.report.Findings, true, nil
	}
	v.refresh()
	return true
}

// merge replaces the findings of check in old by fresh, at the place of the first of them, so the other
// checks keep their state and their order.
func merge(old []doctor.Finding, check string, fresh []doctor.Finding) []doctor.Finding {
	out := make([]doctor.Finding, 0, len(old)+len(fresh))
	placed := false
	for _, f := range old {
		if f.Check != check {
			out = append(out, f)
			continue
		}
		if !placed {
			out, placed = append(out, fresh...), true
		}
	}
	if !placed {
		out = append(out, fresh...)
	}
	return out
}

// outcome is the message on a repair: whether it ran or failed and what its check reports now.
func (v *View) outcome(m done) *tui.Message {
	subject := tui.Escape(name(m.finding))
	kind := tui.MessageResult
	parts := []string{v.text.Lookup(TextRepairRan, subject)}
	if m.fixErr != nil {
		kind = tui.MessageError
		parts = []string{v.text.Lookup(TextRepairFailed, subject, tui.Escape(m.fixErr.Error()))}
	}
	switch after, found := m.report.Find(m.finding.ID); {
	case m.err != nil:
		kind = tui.MessageError
		parts = append(parts, v.text.Lookup(TextRecheckFailed, tui.Escape(m.err.Error())))
	case found:
		parts = append(parts, v.text.Lookup(TextNowReports, v.word(after.Severity)))
		if kind == tui.MessageResult && after.Severity != doctor.SeverityOK && after.Severity != doctor.SeverityInfo {
			kind = tui.MessageWarning
		}
	default:
		parts = append(parts, v.text.Lookup(TextNoLongerReports))
	}
	return &tui.Message{Kind: kind, Text: strings.Join(parts, " ")}
}
