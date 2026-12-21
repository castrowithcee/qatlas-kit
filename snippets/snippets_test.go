package snippets

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

func newFile(t *testing.T, content string) *File {
	t.Helper()
	path := filepath.Join(t.TempDir(), "list.yaml")
	if content != "" {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	f, err := New(path)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func read(t *testing.T, f *File) string {
	t.Helper()
	b, err := os.ReadFile(f.Path())
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

const sample = `# my list
version: 1
extra: keep me # about extra
snippets:
  # first one
  - name: list
    command: ls -l {}
    color: blue # unknown key
    tags: [a, b]
  # second one
  - name: show
    command: cat {}
`

func TestLoad(t *testing.T) {
	f := newFile(t, sample)
	got, rev, err := f.Load()
	if err != nil || rev == "" || len(got) != 2 {
		t.Fatalf("got %v %q %v", got, rev, err)
	}
	if got[0].Name != "list" || got[0].Command != "ls -l {}" || strings.Join(got[0].Tags, ",") != "a,b" {
		t.Errorf("got %+v", got[0])
	}
}

func TestLoadMissingFile(t *testing.T) {
	got, rev, err := newFile(t, "").Load()
	if err != nil || got != nil || rev != "" {
		t.Fatalf("got %v %q %v", got, rev, err)
	}
}

func TestOlderFormatWithoutVersionGetsOne(t *testing.T) {
	f := newFile(t, "snippets:\n  - name: a\n    command: ls\n")
	if err := f.Apply(Add(Snippet{Name: "b", Command: "pwd"})); err != nil {
		t.Fatal(err)
	}
	if out := read(t, f); !strings.HasPrefix(out, "version: 1\n") || !strings.Contains(out, "name: b") {
		t.Errorf("got:\n%s", out)
	}
}

func TestNewerFormatIsNeverReadOrWritten(t *testing.T) {
	text := "version: 2\nsnippets:\n  - name: a\n    command: 5\n    mode: [x\n"
	f := newFile(t, strings.Replace(text, "    mode: [x\n", "", 1))
	var newer *NewerError
	if got, _, err := f.Load(); !errors.As(err, &newer) || got != nil || newer.Found != 2 || newer.Known != Version {
		t.Fatalf("got %v %v", got, err)
	}
	before := read(t, f)
	if err := f.Apply(Add(Snippet{Name: "b", Command: "pwd"})); !errors.As(err, &newer) {
		t.Fatalf("got %v", err)
	}
	_, rev, _ := f.Load()
	if err := f.ApplyFrom(rev, Remove("a")); !errors.As(err, &newer) {
		t.Fatalf("got %v", err)
	}
	if read(t, f) != before {
		t.Error("file changed")
	}
}

func TestChangesKeepCommentsOrderAndUnknownKeys(t *testing.T) {
	f := newFile(t, sample)
	if err := f.Apply(
		Add(Snippet{Name: "new", Command: "pwd", Keys: map[string]string{"tool": "x"}}),
		Change("show", func(s *Snippet) error { s.Command = "bat {}"; s.Confirm = true; return nil }),
		Replace("list", Snippet{Name: "ls", Command: "ls -la {}"}),
	); err != nil {
		t.Fatal(err)
	}
	out := read(t, f)
	for _, want := range []string{"# my list", "extra: keep me # about extra", "# first one", "# second one",
		"color: blue # unknown key", "name: ls", "command: ls -la {}", "command: bat {}", "confirm: true", "tool: x"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "tags") {
		t.Errorf("tags should be gone:\n%s", out)
	}
	if !(strings.Index(out, "name: ls") < strings.Index(out, "name: show") && strings.Index(out, "name: show") < strings.Index(out, "name: new")) {
		t.Errorf("order changed:\n%s", out)
	}
	if err := f.Apply(Remove("show")); err != nil {
		t.Fatal(err)
	}
	got, _, err := f.Load()
	if err != nil || len(got) != 2 || got[0].Name != "ls" || got[1].Name != "new" {
		t.Fatalf("got %v %v", got, err)
	}
	if out := read(t, f); strings.Contains(out, "bat") || !strings.Contains(out, "# first one") {
		t.Errorf("got:\n%s", out)
	}
}

func TestUntouchedFileIsByteIdentical(t *testing.T) {
	f := newFile(t, sample)
	if err := f.Apply(); err != nil {
		t.Fatal(err)
	}
	if out := read(t, f); out != sample {
		t.Errorf("got:\n%s", out)
	}
}

func TestOpErrors(t *testing.T) {
	f := newFile(t, sample)
	for name, op := range map[string]Op{
		"add twice":     Add(Snippet{Name: "list", Command: "x"}),
		"remove":        Remove("nope"),
		"change":        Change("nope", func(*Snippet) error { return nil }),
		"rename to use": Replace("show", Snippet{Name: "list", Command: "x"}),
	} {
		if err := f.Apply(op); !errors.Is(err, ErrExists) && !errors.Is(err, ErrNotFound) {
			t.Errorf("%s: got %v", name, err)
		}
	}
	if read(t, f) != sample {
		t.Error("file changed")
	}
}

func TestControlCharactersAreRejected(t *testing.T) {
	for _, s := range []Snippet{
		{Name: "a\nb", Command: "ls"},
		{Name: "a", Command: "ls\necho hi"},
		{Name: "a", Command: "ls\x1b[2J"},
		{Name: "a", Command: "ls", Tags: []string{"t\tab"}},
		{Name: "a", Command: "ls\u2028x"},
		{Name: "", Command: "ls"},
		{Name: "a", Command: ""},
	} {
		f := newFile(t, "")
		if err := f.Apply(Add(s)); err == nil {
			t.Errorf("accepted %+v", s)
		}
		if _, err := os.Stat(f.Path()); err == nil {
			t.Errorf("wrote %+v", s)
		}
	}
}

func TestDamagedFile(t *testing.T) {
	for name, tc := range map[string]struct {
		text   string
		line   int
		reason string
	}{
		"syntax":       {"version: 1\nsnippets: [a\n", 0, "did not find"},
		"not a list":   {"snippets: 5\n", 1, "must be a list"},
		"bad version":  {"version: x\n", 1, "whole number"},
		"missing":      {"snippets:\n  - name: a\n", 2, "command must not be empty"},
		"control":      {"snippets:\n  - name: a\n    command: \"ls\\n\"\n", 3, "control characters"},
		"wrong type":   {"snippets:\n  - name: a\n    command: ls\n    tags: 5\n", 4, ""},
		"twice":        {"snippets:\n  - {name: a, command: ls}\n  - {name: a, command: ls}\n", 3, "used twice"},
		"alias":        {"snippets:\n  - &x {name: a, command: ls}\n  - *x\n", 3, "aliases"},
		"two docs":     {"a: 1\n---\nb: 2\n", 0, "more than one"},
		"root is list": {"- a\n", 1, "keys with values"},
	} {
		f := newFile(t, tc.text)
		_, _, err := f.Load()
		var fe *FormatError
		if !errors.As(err, &fe) {
			t.Errorf("%s: got %v", name, err)
			continue
		}
		if tc.line != 0 && fe.Line != tc.line || fe.Line == 0 && tc.reason != "more than one" || !strings.Contains(fe.Reason, tc.reason) || !strings.Contains(err.Error(), f.Path()) {
			t.Errorf("%s: got %v (line %d)", name, err, fe.Line)
		}
		if err := f.Apply(Add(Snippet{Name: "z", Command: "ls"})); !errors.As(err, &fe) {
			t.Errorf("%s apply: got %v", name, err)
		}
		if read(t, f) != tc.text {
			t.Errorf("%s: damaged file was changed", name)
		}
	}
}

func TestChangeFromOutsideIsDetected(t *testing.T) {
	f := newFile(t, sample)
	_, rev, _ := f.Load()
	other, _ := New(f.Path())
	if err := other.Apply(Add(Snippet{Name: "x", Command: "ls"})); err != nil {
		t.Fatal(err)
	}
	after := read(t, f)
	if err := f.ApplyFrom(rev, Remove("show")); !errors.Is(err, ErrChanged) {
		t.Fatalf("got %v", err)
	}
	if read(t, f) != after {
		t.Error("file changed")
	}
	_, rev, _ = f.Load()
	if err := f.ApplyFrom(rev, Remove("show")); err != nil {
		t.Fatal(err)
	}
}

func TestApplyFromCreatesMissingFile(t *testing.T) {
	f := newFile(t, "")
	if err := f.ApplyFrom("", Add(Snippet{Name: "a", Command: "ls"})); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := f.Load(); len(got) != 1 {
		t.Errorf("got %v", got)
	}
}

func TestFileIsPrivate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("permission bits do not apply")
	}
	f := newFile(t, "")
	if err := f.Apply(Add(Snippet{Name: "a", Command: "ls"})); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(f.Path(), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := f.Apply(Add(Snippet{Name: "b", Command: "ls"})); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(f.Path()); fi.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", fi.Mode())
	}
}

func TestTwoWritersLoseNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "list.yaml")
	const each = 15
	var wg sync.WaitGroup
	for w := range 2 {
		f, err := New(path)
		if err != nil {
			t.Fatal(err)
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range each {
				if err := f.Apply(Add(Snippet{Name: fmt.Sprintf("w%d-%d", w, i), Command: "ls"})); err != nil {
					t.Error(err)
					return
				}
			}
		}()
	}
	wg.Wait()
	f, _ := New(path)
	if got, _, err := f.Load(); err != nil || len(got) != 2*each {
		t.Fatalf("got %d snippets, %v", len(got), err)
	}
}

func TestEmptyListAndCommentOnlyFile(t *testing.T) {
	for _, text := range []string{"snippets: []\n", "snippets:\n", "# only a note\n"} {
		f := newFile(t, text)
		if err := f.Apply(Add(Snippet{Name: "a", Command: "ls"})); err != nil {
			t.Fatalf("%q: %v", text, err)
		}
		got, _, err := f.Load()
		if err != nil || len(got) != 1 {
			t.Fatalf("%q: got %v %v", text, got, err)
		}
		if strings.HasPrefix(text, "#") && !strings.Contains(read(t, f), "# only a note") {
			t.Errorf("comment lost:\n%s", read(t, f))
		}
	}
}
