package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

const diffSample = `diff --git a/a_test.go b/a_test.go
--- a/a_test.go
+++ b/a_test.go
@@ -3,0 +4,2 @@ x
+a
+b
@@ -20 +22 @@ y
-c
+d
@@ -30,2 +31,0 @@ z
diff --git a/internal/x/b_test.go b/internal/x/b_test.go
--- /dev/null
+++ b/internal/x/b_test.go
@@ -0,0 +1,5 @@
`

func TestParseDiff(t *testing.T) {
	got := parseDiff(diffSample)
	want := map[string][]span{
		"a_test.go":            {{4, 5}, {22, 22}, {31, 32}},
		"internal/x/b_test.go": {{1, 5}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestChangedTests(t *testing.T) {
	src := `package p

import "testing"

func TestA(t *testing.T) {
	t.Log("a")
}

func Testa(t *testing.T) {}

func helper() {}

func TestB(t *testing.T) {
	t.Log("b")
}

func (s S) TestM() {}
`
	got, err := changedTests("p_test.go", []byte(src), []span{{6, 6}, {9, 9}, {11, 11}, {15, 15}, {17, 17}})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"TestA", "TestB"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestFormatCaps(t *testing.T) {
	lines, skipped := format(map[string][]string{".": {"TestB", "TestA"}, "./x": {"TestC", "TestD"}}, 3)
	if want := []string{".\tTestA|TestB", "./x\tTestC"}; !reflect.DeepEqual(lines, want) || skipped != 1 {
		t.Fatalf("got %q, skipped %d", lines, skipped)
	}
}

func TestCollectSkipsDeletedFiles(t *testing.T) {
	got, err := collect(t.TempDir(), map[string][]span{"gone_test.go": {{1, 1}}, "x.go": {{1, 1}}})
	if err != nil || len(got) != 0 {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestParseDiffPureDeletion(t *testing.T) {
	got := parseDiff("+++ b/a_test.go\n@@ -5,3 +4,0 @@\n")
	if want := map[string][]span{"a_test.go": {{4, 5}}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRun(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	dir := t.TempDir()
	git(t, dir, "init", "-q")
	write(t, dir, "a_test.go", "package a\n\nimport \"testing\"\n\nfunc TestOne(t *testing.T) {\n\tt.Log(1)\n}\n\nfunc TestTwo(t *testing.T) {\n\tt.Log(2)\n\tt.Log(3)\n}\n")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "base")

	// TestOne edited, a line deleted inside TestTwo, a new package added.
	write(t, dir, "a_test.go", "package a\n\nimport \"testing\"\n\nfunc TestOne(t *testing.T) {\n\tt.Log(9)\n}\n\nfunc TestTwo(t *testing.T) {\n\tt.Log(2)\n}\n")
	write(t, dir, "sub/b_test.go", "package b\n\nimport \"testing\"\n\nfunc TestB(t *testing.T) {}\n\nfunc TestA(t *testing.T) {}\n")
	git(t, dir, "add", ".")

	lines, skipped, err := run(dir, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{".\tTestOne|TestTwo", "./sub\tTestA|TestB"}
	if !reflect.DeepEqual(lines, want) || skipped != 0 {
		t.Fatalf("got %q, skipped %d, want %q", lines, skipped, want)
	}
}

func TestRunBadBase(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	dir := t.TempDir()
	git(t, dir, "init", "-q")
	if _, _, err := run(dir, "no-such-rev"); err == nil {
		t.Fatal("want error")
	}
}
