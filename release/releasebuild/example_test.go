package releasebuild_test

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/release/releasebuild"
)

const exampleDir = "testdata/example"

// TestExampleConfig checks the sample of the release dry run: cgo with a preparing step for all six
// targets, darwin on the macOS machine and the rest on Linux.
func TestExampleConfig(t *testing.T) {
	c, err := releasebuild.LoadConfig(filepath.Join(exampleDir, "release.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Targets) != 6 || len(c.CGO) != 6 {
		t.Fatalf("targets = %v, cgo = %d, want six targets with cgo", c.Targets, len(c.CGO))
	}
	for target, g := range c.CGO {
		if g.Compiler[0] != "{prepare}/zig" || len(g.Prepare) == 0 {
			t.Errorf("target %s does not install and use zig through the preparing step", target)
		}
	}
	groups, err := c.Groups()
	if err != nil {
		t.Fatal(err)
	}
	want := []releasebuild.Group{
		{Runner: "macos-latest", Targets: []string{"darwin/amd64", "darwin/arm64"}},
		{Runner: "ubuntu-latest", Targets: []string{"linux/amd64", "linux/arm64", "windows/amd64", "windows/arm64"}},
	}
	if len(groups) != 2 || !slices.Equal(groups[0].Targets, want[0].Targets) || groups[0].Runner != want[0].Runner || !slices.Equal(groups[1].Targets, want[1].Targets) || groups[1].Runner != want[1].Runner {
		t.Errorf("groups = %v, want %v", groups, want)
	}
	// Without cgo and runners the workflow starts one build job on Linux.
	plain, err := releasebuild.Config{Targets: []string{"linux/amd64", "darwin/arm64", "windows/amd64"}}.Groups()
	if err != nil || len(plain) != 1 || plain[0].Runner != "ubuntu-latest" || len(plain[0].Targets) != 3 {
		t.Errorf("groups without cgo and runners = %v, %v, want one group on ubuntu-latest", plain, err)
	}
}

// TestInstallZigRefusesOtherFile checks that the installation stops, without extracting anything, when the
// download does not have the fixed SHA-256.
func TestInstallZigRefusesOtherFile(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("the script runs on Linux and macOS")
	}
	for _, tool := range []string{"sh", "tar"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not available", tool)
		}
	}
	if out, err := exec.Command("uname", "-sm").Output(); err != nil || (string(out) != "Linux x86_64\n" && string(out) != "Darwin arm64\n") {
		t.Skip("no Zig checksum for this host")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	target := filepath.Join(dir, "zig")
	for _, d := range []string{bin, target} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// The stand-in for curl writes a tar file that is not Zig to the file named after -o.
	fake := "#!/bin/sh\nwhile [ $# -gt 1 ]; do [ \"$1\" = -o ] && { printf 'other file' > \"$2\"; exit 0; }; shift; done\nexit 1\n"
	if err := os.WriteFile(filepath.Join(bin, "curl"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("sh", filepath.Join(exampleDir, "install-zig.sh"), target)
	cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	out, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(out), "does not match the expected SHA-256") {
		t.Errorf("err = %v, output %q, want a refusal for the checksum", err, out)
	}
	if entries, _ := os.ReadDir(target); len(entries) != 0 {
		t.Errorf("the refused download was extracted: %v", entries)
	}
}

// TestInstallZigTriesNextSource checks that a source that fails and one that delivers another file are left
// for the next one, whose file is installed.
func TestInstallZigTriesNextSource(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("the script runs on Linux and macOS")
	}
	if out, err := exec.Command("uname", "-sm").Output(); err != nil || (string(out) != "Linux x86_64\n" && string(out) != "Darwin arm64\n") {
		t.Skip("no Zig checksum for this host")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	target := filepath.Join(dir, "zig")
	for _, d := range []string{bin, target, filepath.Join(dir, "src", "zig-x")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "src", "zig-x", "zig"), []byte("compiler"), 0o755); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(dir, "good.tar.xz")
	if out, err := exec.Command("tar", "-cJf", archive, "-C", filepath.Join(dir, "src"), "zig-x").CombinedOutput(); err != nil {
		t.Skipf("tar cannot write xz: %v %s", err, out)
	}
	data, err := os.ReadFile(archive)
	if err != nil {
		t.Fatal(err)
	}
	script, err := os.ReadFile(filepath.Join(exampleDir, "install-zig.sh"))
	if err != nil {
		t.Fatal(err)
	}
	// The copy of the script expects the checksum of the test archive.
	script = regexp.MustCompile(`sum=[0-9a-f]{64}`).ReplaceAll(script, fmt.Appendf(nil, "sum=%x", sha256.Sum256(data)))
	// The stand-in for curl times out, then writes another file, then the archive.
	curl := `#!/bin/sh
echo x >>"$FAKE/calls"
while [ "$1" != -o ]; do shift; done
case $(wc -l <"$FAKE/calls" | tr -d ' ') in
1) printf partial >"$2"; exit 28 ;;
2) printf 'other file' >"$2" ;;
*) cp "$FAKE/good.tar.xz" "$2" ;;
esac
`
	for name, text := range map[string]string{
		"bin/curl":       curl,
		"bin/xcrun":      "#!/bin/sh\necho /sdk\n",
		"install-zig.sh": string(script),
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("sh", filepath.Join(dir, "install-zig.sh"), target)
	cmd.Env = append(os.Environ(), "FAKE="+dir, "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("install: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "no Zig download from") || !strings.Contains(string(out), "does not match the expected SHA-256") {
		t.Errorf("output %q does not name both sources it left", out)
	}
	if got, err := os.ReadFile(filepath.Join(target, "zig")); err != nil || string(got) != "compiler" {
		t.Errorf("installed compiler = %q, %v", got, err)
	}
}

// TestDryRunPathFilter checks that the dry run starts on the release path only: the filter lists every
// package that cmd/releasebuild imports from this module, and the same paths for both events.
func TestDryRunPathFilter(t *testing.T) {
	data, err := os.ReadFile("../../.github/workflows/release-dry-run.yml")
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	lists := regexp.MustCompile(`(?m)^    paths:\n((?:      - ".*"\n)+)`).FindAllStringSubmatch(text, -1)
	if len(lists) != 2 || lists[0][1] != lists[1][1] {
		t.Fatal("the pull request and the push to main must filter on the same paths")
	}
	var filter []string
	for _, line := range strings.Split(strings.TrimSpace(lists[0][1]), "\n") {
		filter = append(filter, strings.Trim(strings.TrimPrefix(strings.TrimSpace(line), "- "), `"`))
	}
	covered := func(dir string) bool {
		for _, p := range filter {
			if prefix, ok := strings.CutSuffix(p, "/**"); ok && (dir == prefix || strings.HasPrefix(dir, prefix+"/")) {
				return true
			}
		}
		return false
	}
	for _, want := range []string{".github/workflows/release.yml", ".github/workflows/release-dry-run.yml", "go.mod", "go.sum"} {
		if !slices.Contains(filter, want) {
			t.Errorf("the filter lacks %s", want)
		}
	}
	for _, other := range []string{"tui", "vault", "web", "cobracli"} {
		if covered(other) {
			t.Errorf("the filter covers %s, which is not on the release path", other)
		}
	}
	mod, err := exec.Command("go", "list", "-m").Output()
	if err != nil {
		t.Skipf("go list: %v", err)
	}
	module := strings.TrimSpace(string(mod))
	out, err := exec.Command("go", "list", "-deps", "-f", "{{.ImportPath}}", "../../cmd/releasebuild").Output()
	if err != nil {
		t.Skipf("go list: %v", err)
	}
	for _, pkg := range strings.Fields(string(out)) {
		if rest, ok := strings.CutPrefix(pkg, module+"/"); ok && !covered(path.Clean(rest)) {
			t.Errorf("the filter does not cover %s, which cmd/releasebuild imports", pkg)
		}
	}
	if strings.Contains(text, "secrets.") || !strings.Contains(text, "      dry-run: true\n") {
		t.Error("the dry run must set dry-run and read no secret")
	}
}
