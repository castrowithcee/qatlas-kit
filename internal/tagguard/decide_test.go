package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func finalRun(id int64, status, conclusion string) checkRun {
	r := checkRun{ID: id, Name: "final-check", Status: status, Conclusion: conclusion}
	r.App.Slug = "github-actions"
	return r
}

func green() []checkRun {
	return []checkRun{finalRun(2, "completed", "success"), {ID: 4, Name: "other", Status: "completed", Conclusion: "failure"}}
}

func TestDecide(t *testing.T) {
	running := []checkRun{finalRun(2, "in_progress", "")}
	red := []checkRun{finalRun(2, "completed", "failure")}
	skipped := []checkRun{finalRun(2, "completed", "skipped")}
	rerunRed := append(green(), finalRun(9, "completed", "failure"))
	rerunGreen := []checkRun{finalRun(2, "completed", "failure"), finalRun(9, "completed", "success")}
	oldRedFirst := append([]checkRun{finalRun(1, "completed", "failure")}, green()...)
	foreign := finalRun(9, "completed", "success")
	foreign.App.Slug = "someone-else"
	pullRequestOnly := []checkRun{{ID: 1, Name: "test (ubuntu-latest)", Status: "completed", Conclusion: "success"}}

	tests := []struct {
		name    string
		version string
		ref     string
		exists  bool
		runs    []checkRun
		want    string // empty means success
		reason  string
	}{
		{"success", "v1.2.3", "refs/heads/main", false, green(), "", ""},
		{"success with newest rerun green", "v0.28.0", "refs/heads/main", false, rerunGreen, "", ""},
		{"success ignores older failed run", "v0.28.0", "refs/heads/main", false, oldRedFirst, "", ""},
		{"empty version", "", "refs/heads/main", false, green(), "not a valid", reasonVersion},
		{"no v prefix", "1.2.3", "refs/heads/main", false, green(), "not a valid", reasonVersion},
		{"two parts", "v1.2", "refs/heads/main", false, green(), "not a valid", reasonVersion},
		{"prerelease", "v1.2.3-rc1", "refs/heads/main", false, green(), "not a valid", reasonVersion},
		{"leading zero", "v01.2.3", "refs/heads/main", false, green(), "not a valid", reasonVersion},
		{"injection attempt", "v1.2.3\nrm", "refs/heads/main", false, green(), "not a valid", reasonVersion},
		{"other branch", "v1.2.3", "refs/heads/feature", false, green(), "refs/heads/main", reasonRef},
		{"tag ref", "v1.2.3", "refs/tags/v1.2.2", false, green(), "refs/heads/main", reasonRef},
		{"existing tag", "v1.2.3", "refs/heads/main", true, green(), "already exists", reasonTagExists},
		{"no status at all", "v1.2.3", "refs/heads/main", false, nil, "no status for", reasonNoStatus},
		{"only pull request checks", "v1.2.3", "refs/heads/main", false, pullRequestOnly, `no status for "final-check"`, reasonNoStatus},
		{"final check of a foreign app", "v1.2.3", "refs/heads/main", false, []checkRun{foreign}, "no status for", reasonNoStatus},
		{"foreign app does not hide red", "v1.2.3", "refs/heads/main", false, append([]checkRun{foreign}, red...), "ended with failure", reasonFailed},
		{"running final check", "v1.2.3", "refs/heads/main", false, running, `"final-check" is still in_progress`, reasonRunning},
		{"red final check", "v1.2.3", "refs/heads/main", false, red, `"final-check" ended with failure`, reasonFailed},
		{"skipped final check", "v1.2.3", "refs/heads/main", false, skipped, "ended with skipped", reasonFailed},
		{"newest rerun red", "v1.2.3", "refs/heads/main", false, rerunRed, `"final-check" ended with failure`, reasonFailed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := decide(tt.version, tt.ref,
				func() (bool, error) { return tt.exists, nil },
				func() ([]checkRun, error) { return tt.runs, nil })
			if tt.want == "" {
				if err != nil {
					t.Fatalf("unexpected rejection: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want it to contain %q", err, tt.want)
			}
			if r, ok := errors.AsType[*refusal](err); !ok || r.reason != tt.reason {
				t.Fatalf("refusal of %v, want reason %q", err, tt.reason)
			}
		})
	}
}

func TestDecideSkipsLookupsForInvalidRequests(t *testing.T) {
	fail := func() (bool, error) { t.Fatal("tag lookup must not run"); return false, nil }
	failRuns := func() ([]checkRun, error) { t.Fatal("check lookup must not run"); return nil, nil }
	if decide("bad", "refs/heads/main", fail, failRuns) == nil {
		t.Fatal("invalid version accepted")
	}
	if decide("v1.0.0", "refs/heads/x", fail, failRuns) == nil {
		t.Fatal("foreign ref accepted")
	}
}

func TestDecideRefusesWhenStateCannotBeRead(t *testing.T) {
	boom := errors.New("network down")
	err := decide("v1.0.0", "refs/heads/main",
		func() (bool, error) { return false, boom },
		func() ([]checkRun, error) { return green(), nil })
	if !errors.Is(err, boom) {
		t.Fatalf("tag lookup error = %v", err)
	}
	err = decide("v1.0.0", "refs/heads/main",
		func() (bool, error) { return false, nil },
		func() ([]checkRun, error) { return nil, boom })
	if !errors.Is(err, boom) {
		t.Fatalf("check lookup error = %v", err)
	}
}

// Every reason needs a step of the workflow named after it, or a refusal would not say why.
func TestWorkflowNamesEveryReason(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", ".github", "workflows", "tag.yml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, reason := range []string{reasonVersion, reasonRef, reasonTagExists, reasonUnreadable, reasonNoStatus,
		reasonRunning, reasonFailed} {
		if !strings.Contains(string(data), "steps.guard.outputs.reason == '"+reason+"'") {
			t.Errorf("tag.yml has no step for reason %q", reason)
		}
	}
}

// The required check is the job of the final check workflow with this name.
func TestFinalCheckWorkflowHasTheRequiredCheck(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", ".github", "workflows", "final-check.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "\n    name: "+requiredCheck+"\n") {
		t.Errorf("final-check.yml has no job named %q", requiredCheck)
	}
}
