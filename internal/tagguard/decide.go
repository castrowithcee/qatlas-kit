package main

import (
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

// decide returns nil when version may be tagged on ref. The lookups run only after the cheap checks pass,
// so an invalid request never reaches the network.
func decide(version, ref string, tagExists func() (bool, error), checks func() ([]checkRun, error)) error {
	if !versionPattern.MatchString(version) {
		return fmt.Errorf("version %q is not a valid vX.Y.Z number", version)
	}
	if ref != releaseRef {
		return fmt.Errorf("the workflow started on %q, tags are set only on %s", ref, releaseRef)
	}
	exists, err := tagExists()
	if err != nil {
		return fmt.Errorf("cannot determine whether tag %s exists: %w", version, err)
	}
	if exists {
		return fmt.Errorf("tag %s already exists", version)
	}
	runs, err := checks()
	if err != nil {
		return fmt.Errorf("cannot read the checks of the commit: %w", err)
	}
	return judge(runs)
}

// judge requires every required check to be completed and successful, taking the newest run per name.
func judge(runs []checkRun) error {
	newest := map[string]checkRun{}
	for _, r := range runs {
		if cur, ok := newest[r.Name]; !ok || r.ID > cur.ID {
			newest[r.Name] = r
		}
	}
	var problems []string
	for _, name := range requiredChecks {
		r, ok := newest[name]
		switch {
		case !ok:
			problems = append(problems, fmt.Sprintf("no status for %q", name))
		case r.Status != "completed":
			problems = append(problems, fmt.Sprintf("%q is still %s", name, r.Status))
		case r.Conclusion != "success":
			problems = append(problems, fmt.Sprintf("%q ended with %s", name, r.Conclusion))
		}
	}
	if len(problems) > 0 {
		return fmt.Errorf("the commit has no green CI: %s", strings.Join(problems, "; "))
	}
	return nil
}
