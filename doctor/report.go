package doctor

import (
	"strings"

	"github.com/castrowithcee/qatlas-kit/output"
)

// Report is the result of a run: findings in the order of the registered checks.
type Report struct {
	Findings []Finding
}

// HasError reports whether any finding has severity error.
func (r Report) HasError() bool {
	for _, f := range r.Findings {
		if f.Severity == SeverityError {
			return true
		}
	}
	return false
}

// Find returns the finding with the given ID.
func (r Report) Find(id string) (Finding, bool) {
	for _, f := range r.Findings {
		if f.ID == id {
			return f, true
		}
	}
	return Finding{}, false
}

// columns are the fixed columns of Result, in order.
var columns = []string{"id", "area", "severity", "subject", "cause", "next_step", "reason", "repair", "repair_steps", "repair_root"}

// Result maps the report to a collection for output.Encode. Repair.Summary is "repair", Repair.Display is
// "repair_steps" with one step per line, and "repair_root" is set only when the repair needs root. An empty
// cause, next step or reason is a missing value, which the encoders drop and JSON shows as null.
func (r Report) Result() output.Result {
	rows := make([]output.Row, len(r.Findings))
	for i, f := range r.Findings {
		row := output.Row{"id": f.ID, "area": f.Area, "severity": string(f.Severity), "subject": f.Subject}
		for k, v := range map[string]string{"cause": f.Cause, "next_step": f.NextStep, "reason": f.Reason} {
			if v != "" {
				row[k] = v
			}
		}
		if f.Repair != nil {
			row["repair"] = f.Repair.Summary
			row["repair_steps"] = strings.Join(f.Repair.Display, "\n")
			row["repair_root"] = f.Repair.NeedsRoot
		}
		rows[i] = row
	}
	return output.Collection{Columns: append([]string(nil), columns...), Rows: rows}
}
