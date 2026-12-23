package main

import (
	"errors"
	"fmt"
	"regexp"
)

const (
	releaseRef    = "refs/heads/main"
	requiredCheck = "final-check"
	// Any app may report a check of any name, so only the runs of GitHub Actions count.
	requiredApp = "github-actions"
)

var versionPattern = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

// checkRun is the part of a GitHub check run the decision needs.
type checkRun struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	App        struct {
		Slug string `json:"slug"`
	} `json:"app"`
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

// judge requires the required check to be completed and successful, taking its newest run.
func judge(runs []checkRun) error {
	var newest *checkRun
	for _, r := range runs {
		if r.Name == requiredCheck && r.App.Slug == requiredApp && (newest == nil || r.ID > newest.ID) {
			newest = &r
		}
	}
	const prefix = "the commit has no green final check: "
	switch {
	case newest == nil:
		return refuse(reasonNoStatus, prefix+"no status for %q", requiredCheck)
	case newest.Status != "completed":
		return refuse(reasonRunning, prefix+"%q is still %s", requiredCheck, newest.Status)
	case newest.Conclusion != "success":
		return refuse(reasonFailed, prefix+"%q ended with %s", requiredCheck, newest.Conclusion)
	}
	return nil
}
