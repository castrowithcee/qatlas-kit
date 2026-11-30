package main

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

const releaseRef = "refs/heads/main"

var (
	versionPattern = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
	requiredChecks = []string{"test (ubuntu-latest)", "test (windows-latest)", "test (macos-latest)"}
)

// checkRun is the part of a GitHub check run the decision needs.
type checkRun struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
}

// Reasons of a refusal. The workflow names a failing step after each, because the step names of a job can
// be read where the text of an annotation cannot.
const (
	reasonVersion    = "version"
	reasonRef        = "ref"
	reasonTagExists  = "tag-exists"
	reasonUnreadable = "unreadable"
	reasonNoStatus   = "no-status"
	reasonRunning    = "running"
	reasonFailed     = "failed"
)

// refusal is why a tag must not be created: reason is one of the constants above, msg the detail.
type refusal struct {
	reason, msg string
	err         error
}

func (r *refusal) Error() string { return r.msg }
func (r *refusal) Unwrap() error { return r.err }

func refuse(reason, format string, args ...any) *refusal {
	err := fmt.Errorf(format, args...)
	return &refusal{reason: reason, msg: err.Error(), err: errors.Unwrap(err)}
}

// decide returns nil when version may be tagged on ref, else a *refusal. The lookups run only after the
// cheap checks pass, so an invalid request never reaches the network.
func decide(version, ref string, tagExists func() (bool, error), checks func() ([]checkRun, error)) error {
	if !versionPattern.MatchString(version) {
		return refuse(reasonVersion, "version %q is not a valid vX.Y.Z number", version)
	}
	if ref != releaseRef {
		return refuse(reasonRef, "the workflow started on %q, tags are set only on %s", ref, releaseRef)
	}
	exists, err := tagExists()
	if err != nil {
		return refuse(reasonUnreadable, "cannot determine whether tag %s exists: %w", version, err)
	}
	if exists {
		return refuse(reasonTagExists, "tag %s already exists", version)
	}
	runs, err := checks()
	if err != nil {
		return refuse(reasonUnreadable, "cannot read the checks of the commit: %w", err)
	}
	return judge(runs)
}

// judge requires every required check to be completed and successful, taking the newest run per name. With
// several problems the reason is the most final one: a failed check before a running one before a missing
// status.
func judge(runs []checkRun) error {
	newest := map[string]checkRun{}
	for _, r := range runs {
		if cur, ok := newest[r.Name]; !ok || r.ID > cur.ID {
			newest[r.Name] = r
		}
	}
	var problems []string
	reason := ""
	for _, name := range requiredChecks {
		r, ok := newest[name]
		switch {
		case !ok:
			problems = append(problems, fmt.Sprintf("no status for %q", name))
			if reason == "" {
				reason = reasonNoStatus
			}
		case r.Status != "completed":
			problems = append(problems, fmt.Sprintf("%q is still %s", name, r.Status))
			if reason != reasonFailed {
				reason = reasonRunning
			}
		case r.Conclusion != "success":
			problems = append(problems, fmt.Sprintf("%q ended with %s", name, r.Conclusion))
			reason = reasonFailed
		}
	}
	if len(problems) > 0 {
		return refuse(reason, "the commit has no green CI: %s", strings.Join(problems, "; "))
	}
	return nil
}
