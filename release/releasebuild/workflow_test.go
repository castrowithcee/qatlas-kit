package releasebuild_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// TestReleaseWorkflowIsolatesSigning checks the reusable workflow for the properties its callers rely on.
func TestReleaseWorkflowIsolatesSigning(t *testing.T) {
	data, err := os.ReadFile("../../.github/workflows/release.yml")
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	if !strings.Contains(text, "\non:\n  workflow_call:\n") || regexp.MustCompile(`(?m)^  (push|pull_request|pull_request_target|workflow_dispatch|schedule):`).MatchString(text) {
		t.Error("the workflow must run only through workflow_call")
	}
	if !strings.Contains(text, "\npermissions: {}\n") {
		t.Error("the workflow must grant no default permissions")
	}
	pinned := regexp.MustCompile(`^\s*(- )?uses: [^@\s]+@[0-9a-f]{40}( #.*)?$`)
	jobHeader := regexp.MustCompile(`^  ([a-z-]+):$`)
	jobs := map[string]string{}
	inJobs, job := false, ""
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, "uses:") && !pinned.MatchString(line) {
			t.Errorf("action is not pinned to a commit: %s", strings.TrimSpace(line))
		}
		if line == "jobs:" {
			inJobs = true
		} else if header := jobHeader.FindStringSubmatch(line); inJobs && header != nil {
			job = header[1]
		} else if job != "" {
			jobs[job] += line + "\n"
		}
	}
	if len(jobs) != 6 || jobs["plan"] == "" || jobs["build"] == "" || jobs["merge"] == "" || jobs["sign"] == "" || jobs["tag"] == "" || jobs["publish"] == "" {
		t.Fatalf("jobs = %d, want plan, build, merge, sign, tag and publish", len(jobs))
	}
	sign := jobs["sign"]
	if !strings.Contains(sign, "    needs: merge\n") || strings.Count(sign, "download-artifact") != 1 || !strings.Contains(sign, "name: signing-input\n") {
		t.Error("the sign job must wait for the merge job and download only signing-input")
	}
	var steps []string
	for _, line := range strings.Split(sign, "\n") {
		if strings.HasPrefix(line, "      - ") {
			steps = append(steps, strings.TrimPrefix(line, "      - "))
		}
	}
	if len(steps) != 3 || !strings.HasPrefix(steps[0], "uses: actions/download-artifact@") || steps[1] != "name: Sign checksums.txt" || !strings.HasPrefix(steps[2], "uses: actions/upload-artifact@") {
		t.Errorf("steps of the sign job = %q, want download, sign and upload", steps)
	}
	for _, name := range []string{"build", "merge"} {
		if !strings.Contains(jobs[name], "    needs: ") || !strings.Contains(jobs[name], "      contents: read\n") {
			t.Errorf("job %s must wait for the plan and read contents only", name)
		}
	}
	if !strings.Contains(jobs["build"], "    runs-on: ${{ matrix.runner }}\n") || !strings.Contains(jobs["build"], "        include: ${{ fromJSON(needs.plan.outputs.groups) }}\n") ||
		!strings.Contains(jobs["merge"], "    runs-on: ubuntu-latest\n") || !strings.Contains(jobs["merge"], "          pattern: part-*\n") {
		t.Error("the build job must run on the machines of the plan and the merge job on Linux")
	}
	for _, forbidden := range []string{"actions/checkout", "actions/setup-go", "go run", "go build", "go test", "contents: write"} {
		if strings.Contains(sign, forbidden) {
			t.Errorf("the sign job must not use %q", forbidden)
		}
	}
	if !strings.Contains(sign, "environment: ${{ inputs.environment }}") {
		t.Error("the sign job must run in the protected environment")
	}
	for name, body := range jobs {
		if name != "sign" && strings.Contains(body, "secrets.") {
			t.Errorf("job %s reads a secret", name)
		}
	}
	if strings.Count(text, "secrets.") != 1 || !strings.Contains(sign, "${{ secrets.RELEASE_SIGNING_KEY }}") {
		t.Error("only the sign job may read the signing key secret")
	}
	if !strings.Contains(jobs["tag"], "contents: write") || !strings.Contains(jobs["publish"], "contents: write") || strings.Count(text, "contents: write") != 2 {
		t.Error("only the tag and publish jobs may write contents")
	}
	tag := jobs["tag"]
	if !strings.Contains(tag, "    needs: sign\n    if: ${{ !inputs.dry-run && inputs.set-tag }}\n") {
		t.Error("the tag job must wait for the sign job and run only with set-tag outside a dry run")
	}
	for _, forbidden := range []string{"uses:", "go run", "go build", "go test", "environment:"} {
		if strings.Contains(tag, forbidden) {
			t.Errorf("the tag job must not use %q", forbidden)
		}
	}
	condition := "    if: ${{ !cancelled() && !inputs.dry-run && needs.sign.result == 'success' && (needs.tag.result == 'success' || (!inputs.set-tag && needs.tag.result == 'skipped')) }}\n"
	if !strings.Contains(jobs["publish"], "    needs: [sign, tag]\n") || !strings.Contains(jobs["publish"], condition) {
		t.Error("the publish job must run only after a successful sign job and a successful or unused tag job")
	}
	if !regexp.MustCompile(`(?m)^      set-tag:\n(        .*\n)*?        type: boolean\n        default: false\n`).MatchString(text) {
		t.Error("input set-tag must be an optional boolean that is off by default")
	}
	if !regexp.MustCompile(`(?m)^      signature-asset:\n(        .*\n)*?        required: true\n`).MatchString(text) {
		t.Error("the signature file name must be a required input")
	}
	for _, name := range []string{"build", "merge"} {
		if !strings.Contains(jobs[name], `-signature-asset "$SIGNATURE_ASSET"`) {
			t.Errorf("the %s job must pass the signature file name to releasebuild", name)
		}
	}
	if !strings.Contains(sign, "SIGNATURE_ASSET: ${{ inputs.signature-asset }}") || strings.Contains(sign, "needs.build") {
		t.Error("the sign job must take the signature file name from the workflow input")
	}
	if !strings.Contains(sign, `-s "../signatures/$SIGNATURE_ASSET"`) || !strings.Contains(sign, "path: signatures\n") {
		t.Error("the sign job must verify and upload the file named by the input")
	}
	for _, name := range []string{"previous-namespace", "previous-signature-asset"} {
		if !regexp.MustCompile(`(?m)^      ` + name + `:\n(        .*\n)*?        default: ''\n`).MatchString(text) {
			t.Errorf("input %s must be optional with an empty default", name)
		}
	}
	check := text[strings.Index(text, "- name: Check inputs"):strings.Index(text, "- uses: actions/checkout")]
	for _, want := range []string{
		`[a-z0-9][a-z0-9._-]{0,127}`, `"$PREVIOUS_NAMESPACE" != "$NAMESPACE"`, `"$PREVIOUS_SIGNATURE_ASSET" != "$SIGNATURE_ASSET"`,
		`case "$PREVIOUS_SIGNATURE_ASSET" in checksums.txt|allowed-signers|install.sh|install.ps1|install-user.sh)`, "set together",
	} {
		if !strings.Contains(check, want) {
			t.Errorf("Check inputs lacks %q", want)
		}
	}
	for _, name := range []string{"build", "merge"} {
		if !strings.Contains(jobs[name], `-previous-namespace "$PREVIOUS_NAMESPACE" -previous-signature-asset "$PREVIOUS_SIGNATURE_ASSET"`) {
			t.Errorf("the %s job must pass the former signature names to releasebuild", name)
		}
	}
	for _, want := range []string{
		"PREVIOUS_NAMESPACE: ${{ inputs.previous-namespace }}", "PREVIOUS_SIGNATURE_ASSET: ${{ inputs.previous-signature-asset }}",
		`-n "$PREVIOUS_NAMESPACE" checksums.txt`, `-I "$NAMESPACE" -n "$PREVIOUS_NAMESPACE"`,
	} {
		if !strings.Contains(sign, want) {
			t.Errorf("the sign job lacks %q", want)
		}
	}
}

// signStep returns the script of the sign step of the workflow.
func signStep(t *testing.T) string {
	t.Helper()
	return stepScript(t, "Sign checksums.txt")
}

// stepScript returns the run script of the named step of the workflow.
func stepScript(t *testing.T, step string) string {
	t.Helper()
	data, err := os.ReadFile("../../.github/workflows/release.yml")
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	_, rest, ok := strings.Cut(text, "      - name: "+step+"\n")
	if !ok {
		t.Fatalf("step %q not found", step)
	}
	_, rest, ok = strings.Cut(rest, "        run: |\n")
	if !ok {
		t.Fatalf("script of step %q not found", step)
	}
	var script strings.Builder
	for _, line := range strings.SplitAfter(rest, "\n") {
		if line != "\n" && !strings.HasPrefix(line, "          ") {
			break
		}
		script.WriteString(strings.TrimPrefix(line, "          "))
	}
	return script.String()
}

// TestSignStepSignsBothNamespaces runs the sign script of the workflow with a throwaway key.
func TestSignStepSignsBothNamespaces(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the sign job runs on Linux")
	}
	keygen, err := exec.LookPath("ssh-keygen")
	if err != nil {
		t.Skip("ssh-keygen is not available")
	}
	script := signStep(t)
	const checksums = "0000000000000000000000000000000000000000000000000000000000000000  sample-tool_v1.0.0_linux_amd64.tar.gz\n"
	tests := map[string]struct {
		asset, previousNS, previousAsset string
		wantErr                          bool
		want                             []string
	}{
		"current only":               {asset: "demo.sig", want: []string{"demo.sig"}},
		"both":                       {asset: "demo.sig", previousNS: "olddemo-release", previousAsset: "olddemo.sig", want: []string{"demo.sig", "olddemo.sig"}},
		"previous is default name":   {asset: "demo.sig", previousNS: "olddemo-release", previousAsset: "checksums.txt.sig", want: []string{"checksums.txt.sig", "demo.sig"}},
		"current is default name":    {asset: "checksums.txt.sig", previousNS: "olddemo-release", previousAsset: "olddemo.sig", want: []string{"checksums.txt.sig", "olddemo.sig"}},
		"same names":                 {asset: "demo.sig", previousNS: "olddemo-release", previousAsset: "demo.sig", wantErr: true},
		"same namespace":             {asset: "demo.sig", previousNS: "sample-release", previousAsset: "olddemo.sig", wantErr: true},
		"previous is checksums":      {asset: "demo.sig", previousNS: "olddemo-release", previousAsset: "checksums.txt", wantErr: true},
		"only previous namespace":    {asset: "demo.sig", previousNS: "olddemo-release", wantErr: true},
		"only previous asset":        {asset: "demo.sig", previousAsset: "olddemo.sig", wantErr: true},
		"invalid previous asset":     {asset: "demo.sig", previousNS: "olddemo-release", previousAsset: "../x", wantErr: true},
		"invalid previous namespace": {asset: "demo.sig", previousNS: "Old Release", previousAsset: "olddemo.sig", wantErr: true},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			key := filepath.Join(dir, "key")
			if out, err := exec.Command(keygen, "-q", "-t", "ed25519", "-N", "", "-f", key).CombinedOutput(); err != nil {
				t.Fatalf("ssh-keygen: %v\n%s", err, out)
			}
			pub, err := os.ReadFile(key + ".pub")
			if err != nil {
				t.Fatal(err)
			}
			privateKey, err := os.ReadFile(key)
			if err != nil {
				t.Fatal(err)
			}
			work := filepath.Join(dir, "work")
			input := filepath.Join(work, "signing-input")
			if err := os.MkdirAll(input, 0o755); err != nil {
				t.Fatal(err)
			}
			fields := strings.Fields(string(pub))
			signers := "sample-release " + fields[0] + " " + fields[1] + "\n"
			for file, body := range map[string]string{"checksums.txt": checksums, "allowed-signers": signers} {
				if err := os.WriteFile(filepath.Join(input, file), []byte(body), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			cmd := exec.Command("bash", "-c", script)
			cmd.Dir = work
			cmd.Env = append(os.Environ(), "NAMESPACE=sample-release", "SIGNATURE_ASSET="+tc.asset, "PREVIOUS_NAMESPACE="+tc.previousNS,
				"PREVIOUS_SIGNATURE_ASSET="+tc.previousAsset, "RUNNER_TEMP="+dir, "RELEASE_SIGNING_KEY="+strings.TrimSpace(string(privateKey)))
			out, err := cmd.CombinedOutput()
			if tc.wantErr {
				if err == nil {
					t.Fatalf("the script succeeded, want failure:\n%s", out)
				}
				return
			}
			if err != nil {
				t.Fatalf("script: %v\n%s", err, out)
			}
			entries, err := os.ReadDir(filepath.Join(work, "signatures"))
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, e := range entries {
				got = append(got, e.Name())
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("signatures = %v, want %v", got, tc.want)
			}
			verify := func(file, namespace string, ok bool) {
				t.Helper()
				cmd := exec.Command(keygen, "-Y", "verify", "-f", "allowed-signers", "-I", "sample-release", "-n", namespace, "-s", filepath.Join("..", "signatures", file))
				cmd.Dir = input
				cmd.Stdin = strings.NewReader(checksums)
				if err := cmd.Run(); (err == nil) != ok {
					t.Errorf("verify %s under %s: err = %v, want ok = %v", file, namespace, err, ok)
				}
			}
			verify(tc.asset, "sample-release", true)
			verify(tc.asset, "olddemo-release", false)
			if tc.previousAsset != "" {
				verify(tc.previousAsset, tc.previousNS, true)
				verify(tc.previousAsset, "sample-release", false)
			}
		})
	}
}

// TestCheckInputsStepChecksNamespace runs the input check of the build job, which must accept the same
// namespaces as Build.
func TestCheckInputsStepChecksNamespace(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the build job runs on Linux")
	}
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash is not available")
	}
	script := stepScript(t, "Check inputs")
	tests := map[string]bool{
		"sample-tool-release":                true,
		"sample-suite-release":               true,
		strings.Repeat("a", 64) + "-release": true,
		"Sample-tool-release":                false,
		"sample-tool":                        false,
		"-release":                           false,
		strings.Repeat("a", 65) + "-release": false,
		"sample_tool-release":                false,
		"1sample-release":                    false,
		"x y\nsample-release":                false,
		"sample-release\nx":                  false,
	}
	for namespace, ok := range tests {
		t.Run(strings.ReplaceAll(namespace, "\n", "_"), func(t *testing.T) {
			cmd := exec.Command("bash", "-c", script)
			cmd.Env = append(os.Environ(), "GITHUB_REF_TYPE=tag", "GITHUB_REF_NAME=v1.2.3", "PROGRAM=sample-tool", "NAMESPACE="+namespace,
				"SIGNATURE_ASSET=demo.sig", "PREVIOUS_NAMESPACE=", "PREVIOUS_SIGNATURE_ASSET=", "ENVIRONMENT=release")
			out, err := cmd.CombinedOutput()
			if (err == nil) != ok {
				t.Errorf("err = %v, want ok = %v\n%s", err, ok, out)
			}
		})
	}
}

// TestDryRunSkipsSigningAndPublishing checks that a dry run reaches neither the signing environment, the
// secret nor the release.
func TestDryRunSkipsSigningAndPublishing(t *testing.T) {
	data, err := os.ReadFile("../../.github/workflows/release.yml")
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	_, jobsText, _ := strings.Cut(text, "\njobs:\n")
	build, rest, _ := strings.Cut(jobsText, "\n  sign:\n")
	sign, publish, _ := strings.Cut(rest, "\n  publish:\n")
	sign, tag, _ := strings.Cut(sign, "\n  tag:\n")
	if tag == "" || strings.Contains(tag, "secrets.") {
		t.Error("the tag job must exist and read no secret")
	}
	if build == "" || sign == "" || publish == "" {
		t.Fatal("jobs build, sign and publish not found")
	}
	jobIf := regexp.MustCompile(`(?m)^    if: \$\{\{ !inputs\.dry-run \}\}$`)
	// The condition stands before the steps, so it belongs to the job and not to a step.
	publishIf := regexp.MustCompile(`(?m)^    if: \$\{\{ !cancelled\(\) && !inputs\.dry-run && `)
	for name, want := range map[string]struct {
		body string
		cond *regexp.Regexp
	}{"sign": {sign, jobIf}, "publish": {publish, publishIf}} {
		head, _, _ := strings.Cut(want.body, "    steps:\n")
		if !want.cond.MatchString(head) {
			t.Errorf("job %s must be skipped in a dry run", name)
		}
	}
	if regexp.MustCompile(`(?m)^    if:`).MatchString(build) {
		t.Error("the build job must run in a dry run")
	}
	if !strings.Contains(sign, "\n    environment: ") || strings.Count(text, "environment: ${{") != 1 || strings.Contains(build, "environment:") || strings.Contains(publish, "environment:") {
		t.Error("only the sign job may enter an environment")
	}
	if strings.Contains(build, "secrets.") || strings.Contains(publish, "secrets.") {
		t.Error("only the sign job may read a secret")
	}
	if !strings.Contains(publish, `[ "$GITHUB_REF_TYPE" = tag ]`) {
		t.Error("the publish job must check for a tag itself")
	}
	for _, want := range []string{"      dry-run:\n        description:", "        type: boolean\n        default: false\n", "      version:\n        description:"} {
		if !strings.Contains(text, want) {
			t.Errorf("the workflow lacks the input %q", want)
		}
	}
}

// TestCheckInputsStepChecksDryRun runs the input check of the build job for the modes of dry run, release
// on a tag and release from a calling workflow.
func TestCheckInputsStepChecksDryRun(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the build job runs on Linux")
	}
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash is not available")
	}
	script := stepScript(t, "Check inputs")
	const sha = "0123456789abcdef0123456789abcdef01234567"
	tests := map[string]struct {
		dryRun, refType, version, commit string
		ok                               bool
	}{
		"dry run on a branch":                       {"true", "branch", "v1.2.3", "", true},
		"dry run with pre-release":                  {"true", "branch", "v1.2.3-rc.1", "", true},
		"dry run on a tag":                          {"true", "tag", "v1.2.3", "", true},
		"dry run without version":                   {"true", "branch", "", "", false},
		"dry run on a tag without version":          {"true", "tag", "", "", false},
		"dry run version without v":                 {"true", "branch", "1.2.3", "", false},
		"dry run version without patch":             {"true", "branch", "v1.2", "", false},
		"dry run version with leading zero":         {"true", "branch", "v01.2.3", "", false},
		"dry run version with empty suffix":         {"true", "branch", "v1.2.3-", "", false},
		"dry run version with build metadata":       {"true", "branch", "v1.2.3+b1", "", false},
		"dry run version with space":                {"true", "branch", "v1.2.3 ", "", false},
		"dry run version with second line":          {"true", "branch", "v1.2.3\nx", "", false},
		"dry run version with leading line":         {"true", "branch", "x\nv1.2.3", "", false},
		"dry run version with path":                 {"true", "branch", "v1.2.3/../x", "", false},
		"dry run with commit":                       {"true", "branch", "v1.2.3", sha, false},
		"dry run with only commit":                  {"true", "branch", "", sha, false},
		"release on a tag":                          {"false", "tag", "", "", true},
		"release on a branch":                       {"false", "branch", "", "", false},
		"release on a branch with version":          {"false", "branch", "v1.2.3", "", false},
		"release on a tag with version":             {"false", "tag", "v1.2.3", "", false},
		"release on a tag with commit":              {"false", "tag", "", sha, false},
		"release on a branch with commit":           {"false", "branch", "", sha, false},
		"release with unset dry run on branch":      {"", "branch", "", "", false},
		"release from a call on a branch":           {"false", "branch", "v1.2.3", sha, true},
		"release from a call on a tag":              {"false", "tag", "v1.2.3", sha, true},
		"release from a call with unset dry run":    {"", "branch", "v1.2.3", sha, true},
		"release from a call leaves format to step": {"false", "branch", "1.2", "main", true},
	}
	setTag := map[string]struct {
		dryRun, refType, version, commit string
		ok                               bool
	}{
		"set-tag from a call":                {"false", "branch", "v1.2.3", sha, true},
		"set-tag on a pushed tag":            {"false", "tag", "", "", false},
		"set-tag without commit":             {"false", "branch", "v1.2.3", "", false},
		"set-tag without version":            {"false", "branch", "", sha, false},
		"set-tag has no effect in a dry run": {"true", "branch", "v1.2.3", "", true},
	}
	for name, tc := range setTag {
		t.Run(name, func(t *testing.T) {
			cmd := exec.Command("bash", "-c", script)
			cmd.Env = append(os.Environ(), "GITHUB_REF_TYPE="+tc.refType, "GITHUB_REF_NAME=v1.2.3", "PROGRAM=sample-tool", "NAMESPACE=sample-tool-release",
				"SIGNATURE_ASSET=demo.sig", "PREVIOUS_NAMESPACE=", "PREVIOUS_SIGNATURE_ASSET=", "ENVIRONMENT=release", "DRY_RUN="+tc.dryRun, "VERSION="+tc.version,
				"COMMIT="+tc.commit, "SET_TAG=true")
			out, err := cmd.CombinedOutput()
			if (err == nil) != tc.ok {
				t.Errorf("err = %v, want ok = %v\n%s", err, tc.ok, out)
			}
		})
	}
	for name, tc := range map[string]struct {
		verified string
		ok       bool
	}{
		"verified-commit unset":          {"", true},
		"verified-commit":                {sha, true},
		"verified-commit is short":       {sha[:39], false},
		"verified-commit is upper case":  {strings.ToUpper(sha), false},
		"verified-commit is a ref":       {"main", false},
		"verified-commit has a new line": {sha + "\n", false},
	} {
		for _, dryRun := range []string{"false", "true"} {
			t.Run(name+", dry run "+dryRun, func(t *testing.T) {
				commit := sha
				if dryRun == "true" {
					commit = ""
				}
				cmd := exec.Command("bash", "-c", script)
				cmd.Env = append(os.Environ(), "GITHUB_REF_TYPE=branch", "GITHUB_REF_NAME=main", "PROGRAM=sample-tool", "NAMESPACE=sample-tool-release",
					"SIGNATURE_ASSET=demo.sig", "PREVIOUS_NAMESPACE=", "PREVIOUS_SIGNATURE_ASSET=", "ENVIRONMENT=release", "DRY_RUN="+dryRun, "VERSION=v1.2.3",
					"COMMIT="+commit, "VERIFIED_COMMIT="+tc.verified)
				if out, err := cmd.CombinedOutput(); (err == nil) != tc.ok {
					t.Errorf("err = %v, want ok = %v\n%s", err, tc.ok, out)
				}
			})
		}
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			cmd := exec.Command("bash", "-c", script)
			cmd.Env = append(os.Environ(), "GITHUB_REF_TYPE="+tc.refType, "GITHUB_REF_NAME=v1.2.3", "PROGRAM=sample-tool", "NAMESPACE=sample-tool-release",
				"SIGNATURE_ASSET=demo.sig", "PREVIOUS_NAMESPACE=", "PREVIOUS_SIGNATURE_ASSET=", "ENVIRONMENT=release", "DRY_RUN="+tc.dryRun, "VERSION="+tc.version,
				"COMMIT="+tc.commit)
			out, err := cmd.CombinedOutput()
			if (err == nil) != tc.ok {
				t.Errorf("err = %v, want ok = %v\n%s", err, tc.ok, out)
			}
		})
	}
	t.Run("dry run still checks the namespace", func(t *testing.T) {
		cmd := exec.Command("bash", "-c", script)
		cmd.Env = append(os.Environ(), "GITHUB_REF_TYPE=branch", "GITHUB_REF_NAME=main", "PROGRAM=sample-tool", "NAMESPACE=sample-tool",
			"SIGNATURE_ASSET=demo.sig", "PREVIOUS_NAMESPACE=", "PREVIOUS_SIGNATURE_ASSET=", "ENVIRONMENT=release", "DRY_RUN=true", "VERSION=v1.2.3", "COMMIT=")
		if out, err := cmd.CombinedOutput(); err == nil {
			t.Errorf("the script succeeded, want failure\n%s", out)
		}
	})
}

// TestReleaseFromCallWorkflow checks how the workflow wires the release from a calling workflow: the checks
// guard the steps that use the inputs, and every reason of a refusal has a failing step that names it.
func TestReleaseFromCallWorkflow(t *testing.T) {
	data, err := os.ReadFile("../../.github/workflows/release.yml")
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	if !regexp.MustCompile(`(?m)^      commit:\n(        .*\n)*?        default: ''\n`).MatchString(text) {
		t.Error("input commit must be optional with an empty default")
	}
	_, jobsText, _ := strings.Cut(text, "\njobs:\n")
	build, _, _ := strings.Cut(jobsText, "\n  sign:\n")
	_, publish, _ := strings.Cut(jobsText, "\n  publish:\n")
	order := []string{"- name: Check inputs\n", "- name: Check release version\n", "- uses: actions/checkout@", "- name: Check release tag\n", "- name: Release version and source date\n"}
	last := -1
	for _, step := range order {
		i := strings.Index(build, step)
		if i <= last {
			t.Fatalf("the build job must run %q after the steps before it in %q", step, order)
		}
		last = i
	}
	checkout := build[strings.Index(build, "- uses: actions/checkout@"):strings.Index(build, "- name: Check release tag\n")]
	if !strings.Contains(checkout, "          ref: ${{ inputs.commit }}\n") {
		t.Error("the checkout must use the input commit")
	}
	for id, step := range map[string]string{"release-version": "Check release version", "release-tag": "Check release tag"} {
		head, _, _ := strings.Cut(build[strings.Index(build, "- name: "+step+"\n"):], "        run: |\n")
		if !strings.Contains(head, "        id: "+id+"\n") || !strings.Contains(head, "        if: ${{ !inputs.dry-run && inputs.commit != '' }}\n") {
			t.Errorf("step %s must have the id %s and run only for a release from a calling workflow", step, id)
		}
		reasons := regexp.MustCompile(`refuse ([a-z-]+) "`).FindAllStringSubmatch(stepScript(t, step), -1)
		if len(reasons) == 0 {
			t.Errorf("step %s refuses for no reason", step)
		}
		for _, r := range reasons {
			refused := regexp.MustCompile(`(?m)^      - name: "Refused: [^"]+"\n        if: failure\(\) && steps\.` + id + `\.outputs\.reason == '` + r[1] + `'\n        run: exit 1\n`)
			if !refused.MatchString(build) {
				t.Errorf("no failing step names the reason %s of step %s", r[1], step)
			}
		}
	}
	if !strings.Contains(publish, `gh release create "$release_version" dist/*`) || !strings.Contains(publish, "--verify-tag") {
		t.Error("the publish job must create the release of the release version from an existing tag")
	}
}

// releaseRepo creates a repository with a first commit, tagged lightweight as v1.2.3 and annotated as
// v1.3.0-rc.1, and a second commit tagged v2.0.0, and returns it with the SHAs of both commits.
func releaseRepo(t *testing.T, dir string) (repo, first, second string, env []string) {
	t.Helper()
	repo = filepath.Join(dir, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	env = append(os.Environ(), "HOME="+dir, "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull, "GIT_AUTHOR_NAME=a", "GIT_AUTHOR_EMAIL=a@example.invalid",
		"GIT_COMMITTER_NAME=a", "GIT_COMMITTER_EMAIL=a@example.invalid")
	git := func(date string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		cmd.Env = append(env, "GIT_COMMITTER_DATE="+date, "GIT_AUTHOR_DATE="+date)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("1000000000 +0000", "init", "-q")
	git("1000000000 +0000", "commit", "-q", "--allow-empty", "-m", "first")
	first = git("1000000000 +0000", "rev-parse", "HEAD")
	git("1000000000 +0000", "tag", "v1.2.3")
	git("1000000050 +0000", "tag", "-a", "-m", "rc", "v1.3.0-rc.1")
	git("1000000100 +0000", "commit", "-q", "--allow-empty", "-m", "second")
	second = git("1000000100 +0000", "rev-parse", "HEAD")
	git("1000000100 +0000", "tag", "v2.0.0")
	return repo, first, second, env
}

// runRefusingStep runs the script of a check step and returns the reason it wrote to GITHUB_OUTPUT, or ""
// when the script succeeded.
func runRefusingStep(t *testing.T, script, dir string, env []string) string {
	t.Helper()
	output := filepath.Join(t.TempDir(), "output")
	cmd := exec.Command("bash", "-c", script)
	cmd.Dir = dir
	cmd.Env = append(env, "GITHUB_OUTPUT="+output)
	out, err := cmd.CombinedOutput()
	data, _ := os.ReadFile(output)
	reason, _ := strings.CutPrefix(strings.TrimSpace(string(data)), "reason=")
	if err == nil {
		if reason != "" {
			t.Errorf("the script succeeded with reason %q", reason)
		}
		return ""
	}
	if reason == "" || !strings.Contains(string(out), "::error::") {
		t.Errorf("the script failed without ::error:: and reason: %v\n%s", err, out)
	}
	return reason
}

// TestCheckReleaseVersionStep runs the format check of version and commit for a release from a calling
// workflow.
func TestCheckReleaseVersionStep(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the build job runs on Linux")
	}
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash is not available")
	}
	script := stepScript(t, "Check release version")
	const sha = "0123456789abcdef0123456789abcdef01234567"
	tests := map[string]struct{ version, commit, reason string }{
		"valid":                    {"v1.2.3", sha, ""},
		"pre-release":              {"v1.2.3-rc.1", sha, ""},
		"version without v":        {"1.2.3", sha, "version"},
		"version with metadata":    {"v1.2.3+b1", sha, "version"},
		"version with second line": {"v1.2.3\nx", sha, "version"},
		"version with path":        {"v1.2.3/../x", sha, "version"},
		"commit is a ref":          {"v1.2.3", "main", "commit"},
		"commit is short":          {"v1.2.3", sha[:12], "commit"},
		"commit is uppercase":      {"v1.2.3", strings.ToUpper(sha), "commit"},
		"commit is too long":       {"v1.2.3", sha + "0", "commit"},
		"commit with second line":  {"v1.2.3", sha + "\n" + sha, "commit"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if got := runRefusingStep(t, script, t.TempDir(), append(os.Environ(), "VERSION="+tc.version, "COMMIT="+tc.commit)); got != tc.reason {
				t.Errorf("reason = %q, want %q", got, tc.reason)
			}
		})
	}
}

// TestCheckReleaseTagStep runs the tag check of a release from a calling workflow against a local repository.
func TestCheckReleaseTagStep(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the build job runs on Linux")
	}
	for _, tool := range []string{"bash", "git"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not available", tool)
		}
	}
	script := stepScript(t, "Check release tag")
	dir := t.TempDir()
	repo, first, second, env := releaseRepo(t, dir)
	checkout := exec.Command("git", "checkout", "-q", "--detach", first)
	checkout.Dir = repo
	checkout.Env = env
	if out, err := checkout.CombinedOutput(); err != nil {
		t.Fatalf("git checkout: %v\n%s", err, out)
	}
	tests := map[string]struct{ version, commit, reason string }{
		"lightweight tag":               {"v1.2.3", first, ""},
		"annotated tag":                 {"v1.3.0-rc.1", first, ""},
		"tag is missing":                {"v9.9.9", first, "tag-missing"},
		"tag points to another commit":  {"v1.2.3", second, "tag-commit"},
		"annotated tag of other commit": {"v1.3.0-rc.1", second, "tag-commit"},
		"checkout is not commit":        {"v2.0.0", second, "checkout"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if got := runRefusingStep(t, script, repo, append(env, "VERSION="+tc.version, "COMMIT="+tc.commit)); got != tc.reason {
				t.Errorf("reason = %q, want %q", got, tc.reason)
			}
		})
	}
	setTag := map[string]struct{ version, commit, reason string }{
		"missing tag":                   {"v9.9.9", first, ""},
		"lightweight tag":               {"v1.2.3", first, ""},
		"annotated tag":                 {"v1.3.0-rc.1", first, ""},
		"tag points to another commit":  {"v2.0.0", first, "tag-commit"},
		"annotated tag of other commit": {"v1.3.0-rc.1", second, "tag-commit"},
		"checkout is not commit":        {"v9.9.9", second, "checkout"},
	}
	for name, tc := range setTag {
		t.Run("set-tag "+name, func(t *testing.T) {
			if got := runRefusingStep(t, script, repo, append(env, "VERSION="+tc.version, "COMMIT="+tc.commit, "SET_TAG=true")); got != tc.reason {
				t.Errorf("reason = %q, want %q", got, tc.reason)
			}
		})
	}
}

// TestVerifyStepSkipsOnlyProvedTests runs the script of the plan job with stand-ins that name each call.
func TestVerifyStepSkipsOnlyProvedTests(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the plan job runs on Linux")
	}
	for _, tool := range []string{"bash", "git"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not available", tool)
		}
	}
	text, err := os.ReadFile("../../.github/workflows/release.yml")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(text), "      - name: Verify\n        env:\n          VERIFIED_COMMIT: ${{ inputs.verified-commit }}\n        run: |\n") {
		t.Error("the step must run in every mode and take the commit from the input")
	}
	script := stepScript(t, "Verify")
	dir := t.TempDir()
	repo, first, second, env := releaseRepo(t, dir)
	bin := filepath.Join(dir, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, tool := range []string{"go", "gofmt"} {
		if err := os.WriteFile(filepath.Join(bin, tool), []byte("#!/bin/sh\necho \""+tool+" $*\" >> \"$CALLS\"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	const checks, tests = "gofmt -l .\ngo vet ./...\n", "go test -count=1 -timeout 25m ./...\n"
	for name, tc := range map[string]struct{ verified, want string }{
		"no commit":      {"", checks + tests},
		"this commit":    {second, checks},
		"another commit": {first, checks + tests},
	} {
		t.Run(name, func(t *testing.T) {
			calls := filepath.Join(t.TempDir(), "calls")
			cmd := exec.Command("bash", "-c", script)
			cmd.Dir = repo
			cmd.Env = append(env, "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"), "CALLS="+calls, "VERIFIED_COMMIT="+tc.verified)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			if got, _ := os.ReadFile(calls); string(got) != tc.want {
				t.Errorf("calls:\n%swant:\n%s", got, tc.want)
			}
		})
	}
}

// TestCreateReleaseTagStep runs the script of the tag job with a stand-in for gh that keeps the refs in a
// local repository.
func TestCreateReleaseTagStep(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the tag job runs on Linux")
	}
	for _, tool := range []string{"bash", "git"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not available", tool)
		}
	}
	script := stepScript(t, "Create the release tag")
	fake := `#!/bin/sh
if [ "$2" = --method ]; then
  git update-ref "${6#ref=}" "${8#sha=}" ""
  exit
fi
case "$2" in
  */git/ref/tags/*) out=$(git for-each-ref --format='%(objecttype) %(objectname)' "refs/tags/${2##*/}") ;;
  */git/tags/*) out=$(git cat-file -p "${2##*/}" | awk '$1=="object"{o=$2} $1=="type"{k=$2} END{print k, o}') ;;
esac
[ -n "$out" ] && echo "$out"
`
	dir := t.TempDir()
	repo, first, second, env := releaseRepo(t, dir)
	bin := filepath.Join(dir, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	env = append(env, "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"), "GITHUB_REPOSITORY=example/sample")
	tests := map[string]struct {
		version, commit string
		ok              bool
		wantTagged      string
	}{
		"creates a missing tag":         {"v9.9.9", first, true, first},
		"tag already on commit":         {"v1.2.3", first, true, first},
		"annotated tag on commit":       {"v1.3.0-rc.1", first, true, first},
		"tag on another commit":         {"v2.0.0", first, false, second},
		"annotated tag of other commit": {"v1.3.0-rc.1", second, false, first},
		"invalid version":               {"v1.2", first, false, ""},
		"commit is a ref":               {"v9.9.8", "main", false, ""},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			cmd := exec.Command("bash", "-c", script)
			cmd.Dir = repo
			cmd.Env = append(env, "VERSION="+tc.version, "COMMIT="+tc.commit)
			if out, err := cmd.CombinedOutput(); (err == nil) != tc.ok {
				t.Errorf("err = %v, want ok = %v\n%s", err, tc.ok, out)
			}
			show := exec.Command("git", "rev-parse", "-q", "--verify", "refs/tags/"+tc.version+"^{commit}")
			show.Dir = repo
			show.Env = env
			out, _ := show.Output()
			if got := strings.TrimSpace(string(out)); got != tc.wantTagged {
				t.Errorf("tagged commit = %q, want %q", got, tc.wantTagged)
			}
		})
	}
}

// TestReleaseVersionStep runs the script that takes the release version and the source date and checks
// what it writes to the outputs of the plan job.
func TestReleaseVersionStep(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the plan job runs on Linux")
	}
	for _, tool := range []string{"bash", "git"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not available", tool)
		}
	}
	script := stepScript(t, "Release version and source date")
	dir := t.TempDir()
	// HEAD is the second commit; the first carries the tags v1.2.3 and v1.3.0-rc.1.
	repo, first, _, env := releaseRepo(t, dir)
	tests := map[string]struct {
		dryRun, refType, refName, version, commit string
		wantEpoch, wantVersion                    string
	}{
		"dry run uses version and HEAD":                {"true", "branch", "main", "v9.8.7", "", "1000000100", "v9.8.7"},
		"release uses the tag and its commit":          {"false", "tag", "v1.2.3", "", "", "1000000000", "v1.2.3"},
		"dry run on a tag still uses HEAD":             {"true", "tag", "v1.2.3", "v9.8.7-rc.1", "", "1000000100", "v9.8.7-rc.1"},
		"release with unset dry run is release":        {"", "tag", "v1.2.3", "", "", "1000000000", "v1.2.3"},
		"release from a call uses version and its tag": {"false", "branch", "main", "v1.2.3", first, "1000000000", "v1.2.3"},
		"release from a call with an annotated tag":    {"false", "branch", "main", "v1.3.0-rc.1", first, "1000000000", "v1.3.0-rc.1"},
		"release from a call ignores the ref of a tag": {"false", "tag", "v2.0.0", "v1.2.3", first, "1000000000", "v1.2.3"},
		"release from a call before the tag exists":    {"false", "branch", "main", "v9.9.9", first, "1000000000", "v9.9.9"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			output := filepath.Join(dir, "output")
			os.Remove(output)
			cmd := exec.Command("bash", "-c", script)
			cmd.Dir = repo
			cmd.Env = append(env, "GITHUB_OUTPUT="+output, "GITHUB_REF_TYPE="+tc.refType, "GITHUB_REF_NAME="+tc.refName, "DRY_RUN="+tc.dryRun, "VERSION="+tc.version, "COMMIT="+tc.commit)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("script: %v\n%s", err, out)
			}
			data, err := os.ReadFile(output)
			if err != nil {
				t.Fatal(err)
			}
			if want := "version=" + tc.wantVersion + "\nepoch=" + tc.wantEpoch + "\n"; string(data) != want {
				t.Errorf("outputs = %q, want %q", data, want)
			}
		})
	}
}

// TestBuildAndMergeSteps runs the scripts of the build and merge jobs with a stand-in for the go command
// and checks the arguments of releasebuild.
func TestBuildAndMergeSteps(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the build and merge jobs run on Linux in this test")
	}
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash is not available")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	fake := "#!/bin/sh\nprintf '%s\\n' \"$SOURCE_DATE_EPOCH\" \"$@\" > \"$RECORD\"\n"
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "parts", "part-macos-latest"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "parts", "part-ubuntu-latest"), 0o755); err != nil {
		t.Fatal(err)
	}
	// The layout of a single artifact, which download-artifact unpacks without a directory of its name.
	if err := os.MkdirAll(filepath.Join(dir, "single", "parts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "single", "parts", "sample-tool_v1.2.3_linux_amd64.tar.gz"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	tests := map[string]struct {
		step, previous, sub string
		want                []string
	}{
		"build":               {step: "Build release archives", want: []string{"-version", "v1.2.3", "-targets", "linux/amd64,windows/amd64;touch x", "-out", "part"}},
		"build with previous": {step: "Build release archives", previous: "old-release", want: []string{"-previous-namespace", "old-release", "-targets", "linux/amd64,windows/amd64;touch x"}},
		"merge":               {step: "Merge release assets", want: []string{"-version", "v1.2.3", "-part", "parts/part-macos-latest", "-part", "parts/part-ubuntu-latest", "-out", "dist"}},
		"merge of one part":   {step: "Merge release assets", sub: "single", want: []string{"-part", "parts", "-out", "dist"}},
		"merge with previous": {step: "Merge release assets", previous: "old-release", want: []string{"-previous-namespace", "old-release", "-part", "parts/part-macos-latest"}},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			record := filepath.Join(dir, "record")
			os.Remove(record)
			cmd := exec.Command("bash", "-c", stepScript(t, tc.step))
			cmd.Dir = filepath.Join(dir, tc.sub)
			cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"), "RECORD="+record, "GITHUB_SERVER_URL=https://example.invalid",
				"GITHUB_REPOSITORY=example/sample", "PROGRAM=sample-tool", "NAMESPACE=sample-tool-release", "SIGNATURE_ASSET=demo.sig", "PREVIOUS_NAMESPACE="+tc.previous,
				"PREVIOUS_SIGNATURE_ASSET=old.sig", "CONFIG=release.json", "ALLOWED_SIGNERS=signers", "VERSION=v1.2.3", "SOURCE_DATE_EPOCH=1000000000",
				"TARGETS=linux/amd64,windows/amd64;touch x")
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("script: %v\n%s", err, out)
			}
			data, err := os.ReadFile(record)
			if err != nil {
				t.Fatal(err)
			}
			lines := strings.Split(strings.TrimSpace(string(data)), "\n")
			if lines[0] != "1000000000" || !slices.Contains(lines, "-version") {
				t.Errorf("arguments = %q", lines)
			}
			isBuild := tc.step == "Build release archives"
			if slices.Contains(lines, "-targets") != isBuild || slices.Contains(lines, "-part") == isBuild {
				t.Errorf("arguments = %q, want -targets only for the build and -part only for the merge", lines)
			}
			for _, want := range tc.want {
				if !slices.Contains(lines, want) {
					t.Errorf("arguments = %q, lack %q", lines, want)
				}
			}
			if _, err := os.Stat(filepath.Join(dir, "x")); err == nil {
				t.Error("a target list was run as a command")
			}
		})
	}
}

// TestPublishStepChecksTag runs the publish script with a stand-in for the gh command, which answers the
// lookup of the tag and records the release it would create.
func TestPublishStepChecksTag(t *testing.T) {
	// The script relies on bash 4 or later for an empty array under set -u, as on the Linux runner.
	if runtime.GOOS != "linux" {
		t.Skip("the publish job runs on Linux")
	}
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash is not available")
	}
	script := stepScript(t, "Publish GitHub release")
	const (
		sha   = "0123456789abcdef0123456789abcdef01234567"
		other = "89abcdef0123456789abcdef0123456789abcdef"
		obj   = "fedcba9876543210fedcba9876543210fedcba98"
	)
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	if err := os.MkdirAll(filepath.Join(dir, "dist"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "dist", "checksums.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	// REF answers the reference of the tag (empty: not found), TAG the annotated tag object it points to.
	fake := `#!/bin/sh
case "$1 $2" in
"api repos/example/sample/git/ref/tags/$WANT_VERSION") [ -n "$REF" ] || exit 1; printf '%s\n' "$REF" ;;
"api repos/example/sample/git/tags/` + obj + `") printf '%s\n' "$TAG" ;;
"release create") shift 2; printf '%s\n' "$@" > "$RECORD" ;;
*) echo "unexpected gh call: $*" >&2; exit 2 ;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	tests := map[string]struct {
		refType, refName, version, commit, ref, tag string
		want                                        []string
	}{
		"release on a tag":                          {refType: "tag", refName: "v1.2.3", want: []string{"v1.2.3"}},
		"pre-release on a tag":                      {refType: "tag", refName: "v1.2.3-rc.1", want: []string{"v1.2.3-rc.1", "--prerelease"}},
		"release on a branch":                       {refType: "branch", refName: "main"},
		"release from a call with lightweight tag":  {refType: "branch", refName: "main", version: "v1.2.3", commit: sha, ref: "commit " + sha, want: []string{"v1.2.3"}},
		"release from a call with annotated tag":    {refType: "branch", refName: "main", version: "v1.2.3-rc.1", commit: sha, ref: "tag " + obj, tag: "commit " + sha, want: []string{"v1.2.3-rc.1", "--prerelease"}},
		"release from a call ignores the tag ref":   {refType: "tag", refName: "v2.0.0", version: "v1.2.3", commit: sha, ref: "commit " + sha, want: []string{"v1.2.3"}},
		"release from a call with moved tag":        {refType: "branch", refName: "main", version: "v1.2.3", commit: sha, ref: "commit " + other},
		"release from a call with moved annotation": {refType: "branch", refName: "main", version: "v1.2.3", commit: sha, ref: "tag " + obj, tag: "commit " + other},
		"release from a call with missing tag":      {refType: "branch", refName: "main", version: "v1.2.3", commit: sha},
		"release from a call with a tree tag":       {refType: "branch", refName: "main", version: "v1.2.3", commit: sha, ref: "tag " + obj, tag: "tree " + sha},
		"release from a call with invalid commit":   {refType: "branch", refName: "main", version: "v1.2.3", commit: "main", ref: "commit " + sha},
		"release from a call with invalid version":  {refType: "branch", refName: "main", version: "v1.2", commit: sha, ref: "commit " + sha},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			record := filepath.Join(dir, "record")
			os.Remove(record)
			cmd := exec.Command("bash", "-c", script)
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"), "RECORD="+record, "GITHUB_REF_TYPE="+tc.refType,
				"GITHUB_REF_NAME="+tc.refName, "GITHUB_REPOSITORY=example/sample", "GH_TOKEN=token", "VERSION="+tc.version, "COMMIT="+tc.commit,
				"WANT_VERSION="+tc.version, "REF="+tc.ref, "TAG="+tc.tag)
			out, err := cmd.CombinedOutput()
			data, _ := os.ReadFile(record)
			if tc.want == nil {
				if err == nil || len(data) > 0 {
					t.Fatalf("the script published, want refusal: %v\n%s", err, out)
				}
				return
			}
			if err != nil {
				t.Fatalf("script: %v\n%s", err, out)
			}
			args := strings.Fields(string(data))
			if len(args) == 0 || args[0] != tc.want[0] || !slices.Contains(args, "--verify-tag") || slices.Contains(args, "--prerelease") != slices.Contains(tc.want, "--prerelease") {
				t.Errorf("gh release create %v, want tag %v with --verify-tag", args, tc.want)
			}
		})
	}
}
