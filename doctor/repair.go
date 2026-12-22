package doctor

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode"
)

// Applied describes one repair that was executed, for the application's hook. It carries no function, so a
// hook cannot run a repair again. Its texts passed through the redactor.
type Applied struct {
	// ID is the ID of the finding that was repaired.
	ID string
	// Summary and Steps are the sentence and the commands or file changes of the confirmed plan.
	Summary string
	Steps   []string
	// NeedsRoot reports whether the repair needed root.
	NeedsRoot bool
	// Error is empty when the repair succeeded and says why it failed otherwise, also after a panic.
	Error string
	// After is the finding with the same ID after the same check ran again, without its repair. It is nil
	// when the check no longer reports that finding.
	After *Finding
}

// apply runs the repair of f and checks again. It is unexported on purpose: the only caller is the command,
// after the confirmation gate. A repair that needs root is not run without root and reports ran false.
func (r *Registry) apply(ctx context.Context, f Finding, root bool) (a Applied, ran bool, err error) {
	rep := f.Repair
	a = Applied{ID: f.ID, Summary: rep.Summary, Steps: slices.Clone(rep.Display), NeedsRoot: rep.NeedsRoot}
	if rep.NeedsRoot && !root {
		return a, false, nil
	}
	if rerr := runRepair(ctx, rep.Run); rerr != nil {
		a.Error = sanitize(r.opts.Redactor, rerr.Error())
	}
	after, err := r.Run(ctx, f.Check)
	if err != nil {
		return a, true, err
	}
	if n, ok := after.Find(f.ID); ok {
		n.Repair = nil
		a.After = &n
	}
	return a, true, nil
}

// runRepair turns an error and a panic of a repair into an error.
func runRepair(ctx context.Context, run func(context.Context) error) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("repair panicked: %v", p)
		}
	}()
	return run(ctx)
}

func (a Applied) outcome() string {
	now := "check no longer reports it"
	if a.After != nil {
		now = "check now reports " + string(a.After.Severity)
	}
	if a.Error != "" {
		return "repair failed: " + a.Error + ". The " + now
	}
	return "repair ran and the " + now
}

// visible makes control characters of a text visible so a plan or a line of stderr cannot hide anything.
func visible(s string) string {
	var b strings.Builder
	for _, c := range s {
		switch {
		case c == '\n':
			b.WriteString(`\n`)
		case unicode.IsControl(c) || c == '\u2028' || c == '\u2029':
			fmt.Fprintf(&b, `\u%04x`, c)
		default:
			b.WriteRune(c)
		}
	}
	return b.String()
}
