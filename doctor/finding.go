package doctor

import (
	"context"
	"regexp"
	"strings"

	"github.com/castrowithcee/qatlas-kit/redact"
)

// Severity classifies a finding.
type Severity string

// The severities, from harmless to blocking. SeverityUnchecked means the check did not run; the finding's
// Reason says why.
const (
	SeverityOK        Severity = "ok"
	SeverityInfo      Severity = "info"
	SeverityWarning   Severity = "warning"
	SeverityError     Severity = "error"
	SeverityUnchecked Severity = "unchecked"
)

// Repair describes a change that would resolve a finding. It is data only: the doctor package never runs
// it. Display lists the exact commands or file changes, one per entry, for the plan a person confirms.
type Repair struct {
	// Summary says in plain words what the repair does.
	Summary string
	// Display lists the exact commands or file changes, as shown to the person before they confirm.
	Display []string
	// NeedsRoot reports whether Run requires root.
	NeedsRoot bool
	// Harmless marks a repair that may run at a terminal without a question. The zero value asks, since a
	// repair may change rights, move files aside or restart services.
	Harmless bool
	// Run performs the repair. It is called only by code that has a person's confirmation or, for a harmless
	// repair, a person at a terminal.
	Run func(ctx context.Context) error
}

// Finding is one result of a check.
type Finding struct {
	// ID is the check ID, optionally followed by "." and a suffix (see IDPattern) when a check reports
	// several findings. Empty means the check ID. Run fills it in.
	ID string
	// Check is the ID of the check that produced the finding. Run sets it.
	Check string
	// Area is the area of the check. Run sets it.
	Area string
	// Severity classifies the finding.
	Severity Severity
	// Subject is what was examined.
	Subject string
	// Cause says why the severity is not ok.
	Cause string
	// NextStep says what a person does next.
	NextStep string
	// Reason says why an unchecked finding did not run.
	Reason string
	// Repair is optional.
	Repair *Repair
}

const idSegment = `[a-z][a-z0-9]*(?:-[a-z0-9]+)*`

var (
	checkID   = regexp.MustCompile(`^` + idSegment + `$`)
	findingID = regexp.MustCompile(`^` + idSegment + `(?:\.` + idSegment + `)?$`)
)

// IDPattern documents the syntax of a check ID: lower-case letters, digits and single hyphens, starting
// with a letter. A finding ID is a check ID, optionally followed by "." and one more such segment.
const IDPattern = `^[a-z][a-z0-9]*(-[a-z0-9]+)*$`

// sanitize applies the redactor and replaces invalid UTF-8, which the text formats refuse.
func sanitize(r *redact.Redactor, s string) string {
	if r != nil {
		s = r.Apply(s)
	}
	return strings.ToValidUTF8(s, "�")
}

func (f *Finding) sanitize(r *redact.Redactor) {
	f.Area = sanitize(r, f.Area)
	f.Subject = sanitize(r, f.Subject)
	f.Cause = sanitize(r, f.Cause)
	f.NextStep = sanitize(r, f.NextStep)
	f.Reason = sanitize(r, f.Reason)
	if f.Repair != nil {
		rep := *f.Repair
		rep.Summary = sanitize(r, rep.Summary)
		rep.Display = make([]string, len(f.Repair.Display))
		for i, d := range f.Repair.Display {
			rep.Display[i] = sanitize(r, d)
		}
		f.Repair = &rep
	}
}
