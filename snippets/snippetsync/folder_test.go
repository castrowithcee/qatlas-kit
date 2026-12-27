package snippetsync

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/snippets"
)

func newFolder(t *testing.T) *Folder {
	t.Helper()
	f, err := New(filepath.Join(t.TempDir(), "sources"))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func writeList(t *testing.T, f *Folder, text string) {
	t.Helper()
	write(t, f.list.Path(), text)
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(path, []byte(text), 0o600)); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestList(t *testing.T) {
	f := newFolder(t)
	if entries, err := f.Load(); err != nil || entries != nil {
		t.Fatal(entries, err)
	}
	if _, err := os.Lstat(f.dir); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("reading made the folder")
	}
	own := Entry{Name: "own", Own: true}
	team := Entry{Name: "Team-2", Address: "git@example.com:team/snippets.git", Disabled: true}
	for _, e := range []Entry{own, team} {
		if err := f.Add(e); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := f.Load(); err != nil || !reflect.DeepEqual(got, []Entry{own, team}) {
		t.Fatal(got, err)
	}
	if !strings.Contains(read(t, f.list.Path()), "version: 1\n") {
		t.Error("the list has no version")
	}
	if err := f.Add(Entry{Name: "TEAM-2"}); !errors.Is(err, ErrExists) {
		t.Errorf("a name in other letters: %v", err)
	}
	if err := errors.Join(f.SetDisabled("own", true), f.SetDisabled("team-2", false)); err != nil {
		t.Fatal(err)
	}
	own.Disabled, team.Disabled = true, false
	if got, err := f.Load(); err != nil || !reflect.DeepEqual(got, []Entry{own, team}) {
		t.Fatal(got, err)
	}
	if err := f.SetDisabled("other", true); !errors.Is(err, ErrUnknown) {
		t.Error(err)
	}
}

func TestListKeepsWhatItDoesNotKnow(t *testing.T) {
	f := newFolder(t)
	const text = `# mine
future: {a: 1}
sources:
  # the first
  - name: own # here
    color: red
`
	writeList(t, f, text)
	if err := f.SetDisabled("own", false); err != nil {
		t.Fatal(err)
	}
	if got := read(t, f.list.Path()); got != text {
		t.Fatalf("a change of nothing wrote\n%s", got)
	}
	if err := errors.Join(f.SetDisabled("own", true), f.Add(Entry{Name: "b"})); err != nil {
		t.Fatal(err)
	}
	const want = `# mine
future: {a: 1}
sources:
  # the first
  - name: own # here
    color: red
    disabled: true
  - name: b
version: 1
`
	if got := read(t, f.list.Path()); got != want {
		t.Errorf("got\n%s", got)
	}
	if err := errors.Join(f.setAddress("own", "git@example.com:a"), f.setAddress("own", "git@example.com:b"), f.setAddress("own", ""), f.drop("b"), f.drop("b")); err != nil {
		t.Fatal(err)
	}
	if got := read(t, f.list.Path()); got != strings.Replace(want, "  - name: b\n", "", 1) {
		t.Errorf("got\n%s", got)
	}
	if err := f.setAddress("own", "https://ada:x@example.com/a"); err == nil {
		t.Error("the address is in the list")
	}
}

func TestAddToAnEmptyList(t *testing.T) {
	for _, text := range []string{"", "# mine\n", "---\n", "sources:\n", "sources: []\n", "version: 1\n"} {
		f := newFolder(t)
		writeList(t, f, text)
		if err := f.Add(Entry{Name: "own"}); err != nil {
			t.Errorf("%q: %v", text, err)
			continue
		}
		got := read(t, f.list.Path())
		if entries, err := f.Load(); err != nil || len(entries) != 1 || !strings.Contains(got, "version: 1\n") ||
			strings.Contains(text, "#") != strings.Contains(got, "# mine") {
			t.Errorf("%q gives %v, %v\n%s", text, entries, err, got)
		}
	}
}

func TestDamagedListIsNeverWritten(t *testing.T) {
	for _, text := range []string{
		"a", "- a", "sources: a", "sources: [a]", "sources: {name: a}", "sources: [{name: [a]}]", "sources: [{name: a, disabled: perhaps}]",
		"version: x", "version: 0", "a: 1\na: 2", "a: 1\n---\nb: 2", "a: [", "sources: [{name: a}, {name: A}]",
		"sources: [{address: 'https://example.com/a'}]", "sources: [{name: ../a}]", "sources: [{name: local}]",
		"sources: [{name: a, address: 'https://user:hunter2@example.com/a'}]",
		"sources: [{name: a, disabled: 'https://user:hunter2@example.com/a'}]",
	} {
		f := newFolder(t)
		writeList(t, f, text)
		entries, err := f.Load()
		var format *snippets.FormatError
		if entries != nil || !errors.As(err, &format) || strings.Contains(err.Error(), "hunter2") {
			t.Errorf("%q: %v, %v", text, entries, err)
		}
		if err := f.Add(Entry{Name: "b"}); err == nil || read(t, f.list.Path()) != text || strings.Contains(err.Error(), "hunter2") {
			t.Errorf("%q was written: %v", text, err)
		}
	}
	f := newFolder(t)
	const newer = "version: 2\nsources: {a: b}\n"
	writeList(t, f, newer)
	var newerErr *snippets.NewerError
	if _, err := f.Load(); !errors.As(err, &newerErr) || newerErr.Found != 2 {
		t.Error(err)
	}
	if err := f.Add(Entry{Name: "b"}); !errors.As(err, &newerErr) || read(t, f.list.Path()) != newer {
		t.Error(err)
	}
}

func TestCheckName(t *testing.T) {
	for _, name := range []string{"a", "own", "Team_2-b", "0", strings.Repeat("a", maxName), "locals", "com10"} {
		if err := CheckName(name); err != nil {
			t.Error(err)
		}
	}
	f := newFolder(t)
	for _, name := range []string{
		"", ".", "..", "../a", "a/b", `a\b`, "a.", "a b", ".git", "-a", "_a", "sources.yaml", "büro", "a\n",
		"local", "LOCAL", "Local", "backups", "con", "Nul", "COM1", strings.Repeat("a", maxName+1),
	} {
		if CheckName(name) == nil {
			t.Errorf("%q is allowed", name)
		}
		if _, err := f.Source(name); err == nil {
			t.Errorf("%q gives a source", name)
		}
		if f.Add(Entry{Name: name}) == nil {
			t.Errorf("%q was added", name)
		}
	}
	if err := f.Add(Entry{Name: "a", Address: "https://user@example.com/a"}); !errors.Is(err, ErrCredentials) {
		t.Error(err)
	}
	if _, err := os.Lstat(f.dir); !errors.Is(err, fs.ErrNotExist) {
		t.Error("a refusal made the folder")
	}
}
