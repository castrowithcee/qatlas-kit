package main

import (
	"errors"
	"strings"
	"testing"
)

func green() []checkRun {
	return []checkRun{
		{ID: 1, Name: "test (ubuntu-latest)", Status: "completed", Conclusion: "success"},
		{ID: 2, Name: "test (windows-latest)", Status: "completed", Conclusion: "success"},
		{ID: 3, Name: "test (macos-latest)", Status: "completed", Conclusion: "success"},
		{ID: 4, Name: "other", Status: "completed", Conclusion: "failure"},
	}
}

func without(runs []checkRun, name string) []checkRun {
	var out []checkRun
	for _, r := range runs {
		if r.Name != name {
			out = append(out, r)
		}
	}
	return out
}

func TestDecide(t *testing.T) {
	running := green()
	running[1] = checkRun{ID: 2, Name: "test (windows-latest)", Status: "in_progress"}
	red := green()
	red[2].Conclusion = "failure"
	skipped := green()
	skipped[0].Conclusion = "skipped"
	rerunRed := append(green(), checkRun{ID: 9, Name: "test (ubuntu-latest)", Status: "completed", Conclusion: "failure"})
	rerunGreen := append(red, checkRun{ID: 9, Name: "test (macos-latest)", Status: "completed", Conclusion: "success"})
	oldRedFirst := append([]checkRun{{ID: 0, Name: "test (ubuntu-latest)", Status: "completed", Conclusion: "failure"}}, green()...)

	tests := []struct {
		name    string
		version string
		ref     string
		exists  bool
		runs    []checkRun
		want    string // empty means success
	}{
		{"success", "v1.2.3", "refs/heads/main", false, green(), ""},
		{"success with newest rerun green", "v0.28.0", "refs/heads/main", false, rerunGreen, ""},
		{"success ignores older failed run", "v0.28.0", "refs/heads/main", false, oldRedFirst, ""},
		{"empty version", "", "refs/heads/main", false, green(), "not a valid"},
		{"no v prefix", "1.2.3", "refs/heads/main", false, green(), "not a valid"},
		{"two parts", "v1.2", "refs/heads/main", false, green(), "not a valid"},
		{"prerelease", "v1.2.3-rc1", "refs/heads/main", false, green(), "not a valid"},
		{"leading zero", "v01.2.3", "refs/heads/main", false, green(), "not a valid"},
		{"injection attempt", "v1.2.3\nrm", "refs/heads/main", false, green(), "not a valid"},
		{"other branch", "v1.2.3", "refs/heads/feature", false, green(), "refs/heads/main"},
		{"tag ref", "v1.2.3", "refs/tags/v1.2.2", false, green(), "refs/heads/main"},
		{"existing tag", "v1.2.3", "refs/heads/main", true, green(), "already exists"},
		{"no status at all", "v1.2.3", "refs/heads/main", false, nil, "no status for"},
		{"one check missing", "v1.2.3", "refs/heads/main", false, without(green(), "test (macos-latest)"), `no status for "test (macos-latest)"`},
		{"running ci", "v1.2.3", "refs/heads/main", false, running, `"test (windows-latest)" is still in_progress`},
		{"red ci", "v1.2.3", "refs/heads/main", false, red, `"test (macos-latest)" ended with failure`},
		{"skipped ci", "v1.2.3", "refs/heads/main", false, skipped, "ended with skipped"},
		{"newest rerun red", "v1.2.3", "refs/heads/main", false, rerunRed, `"test (ubuntu-latest)" ended with failure`},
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
