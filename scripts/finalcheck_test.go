package scripts

import (
	"maps"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

type matrixJob struct {
	Strategy struct {
		Matrix struct {
			Include []map[string]string `yaml:"include"`
		} `yaml:"matrix"`
	} `yaml:"strategy"`
}

// TestFinalCheckCoverage checks that the ubuntu parts of the final check together run every package once, and
// Windows and macOS all of them.
func TestFinalCheckCoverage(t *testing.T) {
	checkCoverage(t, "../.github/workflows/final-check.yml", "part")
}

// TestPRCheckCoverage checks the same for the pull request checks, and that they cut ubuntu like the final check.
func TestPRCheckCoverage(t *testing.T) {
	pr := checkCoverage(t, "../.github/workflows/ci.yml", "platform")
	final := checkCoverage(t, "../.github/workflows/final-check.yml", "part")
	if !maps.Equal(pr, final) {
		t.Errorf("the ubuntu parts differ:\nci.yml: %v\nfinal-check.yml: %v", pr, final)
	}
}

// checkCoverage reads the ubuntu parts of the job "part" and the Windows and macOS entries of the job
// systemJob, and returns the part each package runs in on ubuntu.
func checkCoverage(t *testing.T, file, systemJob string) map[string]string {
	t.Helper()
	workflow, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var wf struct {
		Jobs map[string]yaml.Node `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(workflow, &wf); err != nil {
		t.Fatal(err)
	}
	include := func(job string) []map[string]string {
		node := wf.Jobs[job]
		var j matrixJob
		if err := node.Decode(&j); err != nil {
			t.Fatalf("%s: job %s: %v", file, job, err)
		}
		return j.Strategy.Matrix.Include
	}
	cmd := exec.Command("go", "list", "./...")
	cmd.Dir = ".."
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	all := strings.Fields(string(out))
	module := all[0] // the root package comes first and carries the module path

	runs := map[string]string{}
	for _, part := range include("part") {
		if part["os"] != "" || part["packages"] == "" {
			continue
		}
		for _, pkg := range matchArgs(module, all, strings.Fields(part["packages"])) {
			if prev, dup := runs[pkg]; dup {
				t.Errorf("%s: %s runs in part %s and in part %s", file, pkg, prev, part["part"])
			}
			runs[pkg] = part["part"]
		}
	}
	for _, pkg := range all {
		if runs[pkg] == "" {
			t.Errorf("%s is in no ubuntu part of %s", pkg, file)
		}
	}

	var systems []string
	for _, entry := range include(systemJob) {
		if entry["os"] == "" {
			continue
		}
		systems = append(systems, entry["os"])
		if got := matchArgs(module, all, strings.Fields(entry["packages"])); !slices.Equal(got, all) {
			t.Errorf("%s: %s runs %d of %d packages", file, entry["os"], len(got), len(all))
		}
	}
	slices.Sort(systems)
	if want := []string{"macos-latest", "windows-latest"}; !slices.Equal(systems, want) {
		t.Errorf("%s: systems %v, want %v", file, systems, want)
	}
	return runs
}

// matchArgs resolves package arguments of "just test": patterns add packages, a leading minus removes them.
func matchArgs(module string, all, args []string) []string {
	var inc, exc []string
	for _, a := range args {
		if p, ok := strings.CutPrefix(a, "-"); ok {
			exc = append(exc, p)
		} else {
			inc = append(inc, a)
		}
	}
	var res []string
	for _, pkg := range all {
		if slices.ContainsFunc(inc, func(p string) bool { return matches(module, p, pkg) }) &&
			!slices.ContainsFunc(exc, func(p string) bool { return matches(module, p, pkg) }) {
			res = append(res, pkg)
		}
	}
	return res
}

// matches reports whether the package pattern ".", "./dir" or "./dir/..." names pkg.
func matches(module, pattern, pkg string) bool {
	full := module + strings.TrimPrefix(pattern, ".")
	if dir, ok := strings.CutSuffix(full, "/..."); ok {
		return pkg == dir || strings.HasPrefix(pkg, dir+"/")
	}
	return pkg == full
}
