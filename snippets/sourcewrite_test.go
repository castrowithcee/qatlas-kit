package snippets

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
)

// tree returns every file below the source with its content, and every folder with an empty one. It leaves out the
// folder for the work.
func tree(t *testing.T, s *Source) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(s.Dir(), func(name string, entry fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) || name == s.Dir() {
			return nil
		}
		if err != nil {
			return err
		}
		at, _ := filepath.Rel(s.Dir(), name)
		at = filepath.ToSlash(at)
		switch {
		case at == WorkFolder && entry.IsDir():
			return fs.SkipDir
		case entry.Type().IsRegular():
			data, err := os.ReadFile(name)
			out[at] = string(data)
			return err
		}
		out[at] = ""
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func content(t *testing.T, s *Source, id string) string {
	t.Helper()
	data, err := os.ReadFile(s.file(snippetPath(id)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// stored returns the snippet id of s.
func stored(t *testing.T, s *Source, id string) Stored {
	t.Helper()
	c, _, problems := load(t, s)
	for _, sn := range c.Snippets {
		if sn.ID == id {
			return sn
		}
	}
	t.Fatalf("no snippet %q, problems: %s", id, problems)
	return Stored{}
}

func TestAddMakesASource(t *testing.T) {
	s := newSource(t, nil)
	want := Snippet{Name: "Größe ändern", Command: "a\n\tb\n", Tags: []string{"x"}, Variables: map[string]Variable{"a": {Comment: "one\ntwo", Default: "0.30"}}}
	first, err := s.Add(want)
	if err != nil || first.ID != "groesse-aendern" || !reflect.DeepEqual(first.Snippet, want) {
		t.Fatalf("got %+v %v", first, err)
	}
	if got := stored(t, s, first.ID); !reflect.DeepEqual(got, first) {
		t.Errorf("got %+v, want %+v", got, first)
	}
	// The same name gets another ID.
	if second, err := s.Add(want); err != nil || second.ID != "groesse-aendern-2" {
		t.Errorf("got %+v %v", second, err)
	}
	got := tree(t, s)
	if len(got) != 4 || got[SourceFile] != "version: 1\n" || !strings.Contains(got["snippets/groesse-aendern.yaml"], "text: |\n  a\n  \tb\n") ||
		!strings.Contains(got["snippets/groesse-aendern.yaml"], "comment: |-\n") {
		t.Errorf("got %q", got)
	}
	// What a change needs for itself lies in one folder that git passes over.
	entries, err := os.ReadDir(s.file(WorkFolder))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() != ignoreFile && e.Name() != ignoreFile+".lock" {
			t.Errorf("left %s", e.Name())
		}
	}
	if data, err := os.ReadFile(s.file(WorkFolder + "/" + ignoreFile)); err != nil || string(data) != "*\n" {
		t.Errorf("got %q %v", data, err)
	}
}

func TestAddTakesNoNameInUse(t *testing.T) {
	// A damaged file, one with the wrong ending, a folder and a name in capital letters all have it.
	s := newSource(t, map[string]string{"snippets/a.yaml": "[", "snippets/a-2.YAML": "", "snippets/a-3.yaml/x": "", "snippets/A-4.yaml": "name: a\ntext: b\n"})
	if got, err := s.Add(Snippet{Name: "a", Command: "ls"}); err != nil || got.ID != "a-5" {
		t.Errorf("got %+v %v", got, err)
	}
	if content(t, s, "a") != "[" {
		t.Error("the damaged file changed")
	}
}

func TestSourceRefusesWhatItCouldNotRead(t *testing.T) {
	s := newSource(t, map[string]string{"snippets/a.yaml": "name: a\ntext: ls\n"})
	before, a := tree(t, s), stored(t, s, "a")
	for name, sn := range map[string]Snippet{
		"name": {Command: "ls"}, "text": {Name: "a"}, "control": {Name: "a", Command: "a\rb"}, "shell": {Name: "a", Command: "b", Kind: KindText, Shell: ShellSh},
		"os": {Name: "a", Command: "b", OS: []string{"darwin"}}, "variable": {Name: "a", Command: "b", Variables: map[string]Variable{"a b": {}}},
		"large": {Name: "a", Command: strings.Repeat("a", maxFileSize)},
	} {
		if _, err := s.Add(sn); err == nil {
			t.Errorf("%s: added", name)
		}
		if _, err := s.Change("a", a.Revision, sn); err == nil {
			t.Errorf("%s: changed", name)
		}
	}
	if err := s.SetName(""); err == nil {
		t.Error("empty name of the source")
	}
	if err := s.SetName("a\nb"); err == nil {
		t.Error("name of the source with a line break")
	}
	if after := tree(t, s); !reflect.DeepEqual(after, before) {
		t.Errorf("got %q", after)
	}
}

func TestEveryFieldCanBeChanged(t *testing.T) {
	text := strings.Replace(fullSnippet, "  project:\n", "  project: # which one\n    unknown: 7\n    comment: old\n", 1)
	text = strings.Replace(text, "[release, install]", "[release, install] # some", 1) + "future: 0x10 # later\n"
	s := newSource(t, map[string]string{"snippets/work/release.yaml": text})
	for name, change := range map[string]func(*Snippet){
		"name": func(s *Snippet) { s.Name = "Other: name" }, "kind": func(s *Snippet) { s.Kind, s.Shell = KindText, "" },
		"text": func(s *Snippet) { s.Command = "one\n\n  two\n" }, "one line": func(s *Snippet) { s.Command = "ls" },
		"tags": func(s *Snippet) { s.Tags = []string{"release", "new", "0.30", "null"} }, "no tags": func(s *Snippet) { s.Tags = nil },
		"os": func(s *Snippet) { s.OS = []string{OSWindows} }, "shell": func(s *Snippet) { s.Shell = ShellPowerShell },
		"dialect":  func(s *Snippet) { s.Dialect = DialectBash },
		"comment":  func(s *Snippet) { s.Variables["project"] = Variable{Comment: "new"} },
		"default":  func(s *Snippet) { s.Variables["project"] = Variable{Comment: "old", Default: "0.10"} },
		"choices":  func(s *Snippet) { s.Variables["version"] = Variable{Choices: []string{"0.30", "null", "true"}} },
		"variable": func(s *Snippet) { s.Variables["third"] = Variable{} }, "no variables": func(s *Snippet) { s.Variables = nil },
		"replaces": func(s *Snippet) { s.Replaces = "" }, "confirm": func(s *Snippet) { s.Confirm = false },
		"files": func(s *Snippet) { s.Files = "*" }, "keys": func(s *Snippet) { s.Keys = map[string]string{"viewer": "n", "other": "o"} },
	} {
		if err := os.WriteFile(s.file("snippets/work/release.yaml"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		was, next := stored(t, s, "work/release"), stored(t, s, "work/release")
		change(&next.Snippet)
		got, err := s.Change(was.ID, was.Revision, next.Snippet)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		// The ID stays, whatever changed.
		again := stored(t, s, "work/release")
		if !reflect.DeepEqual(again, got) || !reflect.DeepEqual(got.Snippet, next.Snippet) || got.Revision == was.Revision {
			t.Errorf("%s: got  %+v\nwant %+v", name, again, next)
		}
		after := content(t, s, "work/release")
		for _, want := range []string{"# about it", "translations: {de: {name: anders}}", "future: 0x10 # later"} {
			if !strings.Contains(after, want) {
				t.Errorf("%s: missing %q in\n%s", name, want, after)
			}
		}
		if name != "no variables" && (!strings.Contains(after, "unknown: 7") || !strings.Contains(after, "# which one")) {
			t.Errorf("%s: a variable lost what belongs to nobody\n%s", name, after)
		}
		if name != "no tags" && !strings.Contains(after, "] # some") {
			t.Errorf("%s: the tags lost their form or comment\n%s", name, after)
		}
		if name != "choices" && name != "no variables" && !strings.Contains(after, "choices: [0.30, 0.2.0, 2026-01-02]") {
			t.Errorf("%s: a value that stayed is written another way\n%s", name, after)
		}
		// And back: the same snippet as before.
		if back, err := s.Change(got.ID, got.Revision, was.Snippet); err != nil || !reflect.DeepEqual(back.Snippet, was.Snippet) {
			t.Errorf("%s: back: got %+v %v", name, back, err)
		}
	}
}

func TestChangeOfNothingKeepsEveryByte(t *testing.T) {
	const text = "name:   'a'\n\n\n# odd\ntext:   \"ls\"\nkind: command\nshell: sh\ntags: []\n"
	s := newSource(t, map[string]string{"snippets/a.yaml": text})
	a := stored(t, s, "a")
	for _, sn := range []Snippet{a.Snippet, {Name: "a", Command: "ls"}} {
		got, err := s.Change("a", a.Revision, sn)
		if err != nil || !reflect.DeepEqual(got, a) || content(t, s, "a") != text {
			t.Errorf("got %+v %v\n%s", got, err, content(t, s, "a"))
		}
	}
	if err := errors.Join(s.SetName("x"), os.WriteFile(s.file(SourceFile), []byte("version:  1\n\nname:   x\n"), 0o600), s.SetName("x")); err != nil {
		t.Fatal(err)
	}
	if got := tree(t, s)[SourceFile]; got != "version:  1\n\nname:   x\n" {
		t.Errorf("got %q", got)
	}
}

func TestTextStaysABlock(t *testing.T) {
	s := newSource(t, nil)
	for text, want := range map[string]string{
		"a\nb":                        "text: |-\n  a\n  b\n",
		"a  \nb \n":                   "text: |\n  a  \n  b \n",
		"Hi 🚀 \n{{b}}\n\n":            "text: |+\n  Hi 🚀 \n  {{b}}\n\n",
		"  a\nb\n":                    "text: |2\n    a\n  b\n",
		"\n\na\n":                     "text: |2\n\n\n  a\n",
		"# a\n--- \n...\nb: 'c'\n":    "text: |\n  # a\n  --- \n  ...\n  b: 'c'\n",
		"a \ue000\U000f0000\nb\u00a0": "text: |-\n  a \ue000\U000f0000\n  b\u00a0\n",
		// Here a block would be read in another way.
		"\ta\nb\n": "text: \"\\ta\\nb\\n\"\n",
		" \na\n":   "text: \" \\na\\n\"\n",
		"🚀":        "text: 🚀\n",
		"\ufeff🚀":  "text: \"\\uFEFF\\U0001F680\"\n",
	} {
		got, err := s.Add(Snippet{Name: "a 🚀", Command: text, Kind: KindText})
		if err != nil {
			t.Errorf("%q: %v", text, err)
			continue
		}
		if after := content(t, s, got.ID); got.Command != text || !strings.Contains(after, want) || !strings.HasPrefix(after, "name: a 🚀\n") {
			t.Errorf("%q: got\n%s", text, after)
		}
		if stored(t, s, got.ID).Command != text {
			t.Errorf("%q: read %q", text, stored(t, s, got.ID).Command)
		}
	}
	// A block written by hand that the library could not write again.
	if err := os.WriteFile(s.file("snippets/tab.yaml"), []byte("name: a\ntext: |2\n  \ta\n  b\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	tab := stored(t, s, "tab")
	tab.Name = "b"
	if _, err := s.Change("tab", tab.Revision, tab.Snippet); err != nil || stored(t, s, "tab").Command != "\ta\nb\n" {
		t.Errorf("got %v\n%s", err, content(t, s, "tab"))
	}
}

func TestChangedFileIsNotWritten(t *testing.T) {
	s, other := newSource(t, map[string]string{"snippets/a.yaml": "name: a\ntext: ls\n"}), newSource(t, nil)
	a := stored(t, s, "a")
	try := func(why string) {
		t.Helper()
		before := tree(t, s)
		_, errChange := s.Change("a", a.Revision, Snippet{Name: "b", Command: "ls"})
		_, errMove := s.Move("a", a.Revision, other)
		for i, err := range []error{errChange, s.Remove("a", a.Revision), errMove} {
			if !errors.Is(err, ErrChanged) {
				t.Errorf("%s, %d: got %v", why, i, err)
			}
		}
		if after := tree(t, s); !reflect.DeepEqual(after, before) {
			t.Errorf("%s: got %q", why, after)
		}
	}
	if err := os.WriteFile(s.file("snippets/a.yaml"), []byte("name: a\ntext: pwd\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	try("changed")
	if err := os.Remove(s.file("snippets/a.yaml")); err != nil {
		t.Fatal(err)
	}
	try("deleted")
	a.Revision = ""
	try("no revision")
	for _, s := range []*Source{s, other} {
		if _, err := os.Lstat(s.file(WorkFolder)); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("a refused change left the folder for the work: %v", err)
		}
	}
	if err := s.Remove("../a", "x"); !errors.Is(err, ErrNotFound) {
		t.Errorf("got %v", err)
	}
}

func TestRemoveDeletesOneFile(t *testing.T) {
	s := newSource(t, map[string]string{"snippets/a.yaml": "[", "snippets/b/c.yaml": "name: a\ntext: ls\n", "snippets/d.yaml": "name: a\ntext: ls\n"})
	c, _, _ := load(t, s)
	if len(c.Problems) != 1 || c.Problems[0].ID != "a" {
		t.Fatalf("got %+v", c.Problems)
	}
	// A damaged file is never overwritten, but a person may delete it.
	bad := c.Problems[0]
	var fe *FormatError
	if _, err := s.Change("a", bad.Revision, Snippet{Name: "a", Command: "ls"}); !errors.As(err, &fe) || content(t, s, "a") != "[" {
		t.Errorf("got %v", err)
	}
	if _, err := s.Move("a", bad.Revision, newSource(t, nil)); !errors.As(err, &fe) || content(t, s, "a") != "[" {
		t.Errorf("got %v", err)
	}
	if err := errors.Join(s.Remove("a", bad.Revision), s.Remove("b/c", stored(t, s, "b/c").Revision)); err != nil {
		t.Fatal(err)
	}
	if _, ids, problems := load(t, s); ids != "d;" || problems != "" {
		t.Errorf("got %s %s", ids, problems)
	}
}

func TestUnreadableVersionIsNeverWritten(t *testing.T) {
	for _, head := range []string{"version: 2\n", "version: x\n", "<<<<<<< HEAD\n", "- a\n"} {
		s := newSource(t, map[string]string{SourceFile: head, "snippets/a.yaml": "name: a\ntext: ls\n"})
		good := newSource(t, map[string]string{"snippets/a.yaml": "name: a\ntext: ls\n"})
		rev := stored(t, good, "a").Revision
		old := newFile(t, "snippets:\n  - {name: a, command: ls}\n")
		before, beforeGood := tree(t, s), tree(t, good)
		_, errAdd := s.Add(Snippet{Name: "b", Command: "ls"})
		_, errChange := s.Change("a", rev, Snippet{Name: "b", Command: "ls"})
		_, errFrom := s.Move("a", rev, good)
		_, errTo := good.Move("a", rev, s)
		_, errImport := s.Import(old, filepath.Join(t.TempDir(), "done.yaml"))
		for i, err := range []error{errAdd, errChange, s.Remove("a", rev), errFrom, errTo, s.SetName("x"), errImport} {
			if err == nil {
				t.Errorf("%q, %d: written", head, i)
			}
		}
		if after := tree(t, s); !reflect.DeepEqual(after, before) || !reflect.DeepEqual(tree(t, good), beforeGood) {
			t.Errorf("%q: got %q", head, after)
		}
		if _, err := os.Lstat(s.file(WorkFolder)); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%q: made the folder for the work", head)
		}
	}
}

func TestSetName(t *testing.T) {
	s := newSource(t, map[string]string{SourceFile: "# mine\nother: 5 # keep\n"})
	for _, name := range []string{"My snippets", "0.30"} {
		if err := s.SetName(name); err != nil {
			t.Fatal(err)
		}
		if c, _, _ := load(t, s); c.Name != name {
			t.Errorf("got %q", c.Name)
		}
	}
	if got := tree(t, s)[SourceFile]; got != "# mine\nother: 5 # keep\nname: \"0.30\"\nversion: 1\n" {
		t.Errorf("got\n%s", got)
	}
	s = newSource(t, nil)
	if err := s.SetName("New"); err != nil || tree(t, s)[SourceFile] != "version: 1\nname: New\n" {
		t.Errorf("got %v %q", err, tree(t, s))
	}
}

func TestMoveKeepsEveryByte(t *testing.T) {
	s, to := newSource(t, map[string]string{"snippets/work/a.yaml": fullSnippet}), newSource(t, nil)
	a := stored(t, s, "work/a")
	got, err := s.Move("work/a", a.Revision, to)
	if err != nil || !reflect.DeepEqual(got, a) || content(t, to, "work/a") != fullSnippet {
		t.Fatalf("got %+v %v", got, err)
	}
	if _, ids, _ := load(t, s); ids != "" {
		t.Errorf("got %s", ids)
	}
	// An ID in use, also in other letters, gives way.
	if err := os.Rename(to.file("snippets/work/a.yaml"), to.file("snippets/work/A.yaml")); err != nil {
		t.Fatal(err)
	}
	s = newSource(t, map[string]string{"snippets/work/a.yaml": "name: other\ntext: ls\n"})
	if got, err := s.Move("work/a", stored(t, s, "work/a").Revision, to); err != nil || got.ID != "work/a-2" || content(t, to, "work/A") != fullSnippet {
		t.Fatalf("got %+v %v", got, err)
	}
	// The same file in the target is what an interrupted move left there.
	const text = "name: b\ntext: ls\n"
	s, to = newSource(t, map[string]string{"snippets/b.yaml": text}), newSource(t, map[string]string{"snippets/b.yaml": text})
	if got, err := s.Move("b", stored(t, s, "b").Revision, to); err != nil || got.ID != "b" {
		t.Errorf("got %+v %v", got, err)
	}
	if _, ids, _ := load(t, to); ids != "b;" || len(tree(t, s)) != 1 {
		t.Errorf("got %s and %q", ids, tree(t, s))
	}
	// Two names of one folder would wait for each other.
	same, _ := NewSource(filepath.Join(to.Dir(), ".", "snippets", ".."))
	if _, err := to.Move("b", stored(t, to, "b").Revision, same); err == nil || content(t, to, "b") != text {
		t.Errorf("moved into itself: %v", err)
	}
}

// A move that cannot delete the original takes its copy back.
func TestMoveThatFailsLeavesBothAsTheyWere(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("nothing keeps this user from deleting the file")
	}
	s, to := newSource(t, map[string]string{"snippets/x/a.yaml": "name: a\ntext: ls\n"}), newSource(t, map[string]string{"snippets/x/b.yaml": "name: b\ntext: ls\n"})
	if err := os.Chmod(s.file("snippets/x"), 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(s.file("snippets/x"), 0o700) })
	_, err := s.Move("x/a", stored(t, s, "x/a").Revision, to)
	if _, ids, _ := load(t, to); err == nil || ids != "x/b;" {
		t.Errorf("got %v, the target holds %s", err, ids)
	}
	stored(t, s, "x/a")
}

func TestSourceWritesThroughNoLink(t *testing.T) {
	const text = "name: a\ntext: ls\n"
	outside := newSource(t, map[string]string{"a.yaml": text, "scripts/a.yaml": text})
	rev, err := outside.disk.RevisionOf([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	before := tree(t, outside)
	try := func(at string, s *Source, id string) {
		t.Helper()
		inside := tree(t, s)
		_, errChange := s.Change(id, rev, Snippet{Name: "b", Command: "ls"})
		from := newSource(t, map[string]string{snippetPath(id): text})
		_, errMove := s.Move(id, rev, newSource(t, nil))
		_, errTo := from.Move(id, rev, s)
		for i, err := range []error{errChange, s.Remove(id, rev), errMove, errTo} {
			// A link in place of the file only takes the ID.
			if err == nil && !(i == 3 && at == snippetPath(id)) {
				t.Errorf("%s, %d: written through a link", at, i)
			}
		}
		if at != snippetPath(id) && !reflect.DeepEqual(tree(t, s), inside) {
			t.Errorf("%s: got %q", at, tree(t, s))
		}
		if !reflect.DeepEqual(tree(t, outside), before) {
			t.Fatalf("%s: written outside: %q", at, tree(t, outside))
		}
	}
	for at, id := range map[string]string{"snippets/a.yaml": "a", "snippets/folder": "folder/a", "snippets": "a"} {
		target := outside.Dir()
		if at == "snippets/a.yaml" {
			target = outside.file("a.yaml")
		}
		s := newSource(t, map[string]string{"README.md": "", "snippets/b/b.yaml": text})
		if at == "snippets" {
			s = newSource(t, map[string]string{"README.md": ""})
		}
		symlink(t, target, s.file(at))
		try(at, s, id)
	}
	// Also a link that stays in the source.
	s := newSource(t, map[string]string{"scripts/a.yaml": text, "snippets/b.yaml": text})
	symlink(t, s.file("scripts"), s.file("snippets/folder"))
	try("inside", s, "folder/a")
	// Neither the file of the source nor the folder for the work leads elsewhere.
	for at, target := range map[string]string{SourceFile: outside.file("a.yaml"), WorkFolder: outside.Dir(), WorkFolder + "/" + ignoreFile: outside.file("a.yaml"),
		WorkFolder + "/" + ignoreFile + ".lock": outside.file("a.yaml")} {
		s := newSource(t, map[string]string{"snippets/a.yaml": text})
		if strings.HasPrefix(at, WorkFolder+"/") {
			if err := os.Mkdir(s.file(WorkFolder), 0o700); err != nil {
				t.Fatal(err)
			}
		}
		symlink(t, target, s.file(at))
		if _, err := s.Add(Snippet{Name: "b", Command: "ls"}); err == nil {
			t.Errorf("%s: added", at)
		}
		try(at, s, "a")
	}
	// What an interrupted change left is replaced and never followed.
	s = newSource(t, map[string]string{WorkFolder + "/" + ignoreFile: "*\n", "snippets/a.yaml": text})
	symlink(t, outside.file("a.yaml"), s.file(WorkFolder+"/"+newContent))
	if _, err := s.Change("a", rev, Snippet{Name: "b", Command: "ls"}); err != nil || !reflect.DeepEqual(tree(t, outside), before) {
		t.Errorf("got %v", err)
	}
}

func TestSourceIsPrivate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("permission bits do not apply")
	}
	s := newSource(t, nil)
	a, err := s.Add(Snippet{Name: "a", Command: "ls"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(s.file(snippetPath("a")), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Change("a", a.Revision, Snippet{Name: "b", Command: "ls"}); err != nil {
		t.Fatal(err)
	}
	from := newSource(t, map[string]string{"snippets/x/y/a.yaml": "name: a\ntext: ls\n"})
	if _, err := from.Move("x/y/a", stored(t, from, "x/y/a").Revision, s); err != nil {
		t.Fatal(err)
	}
	err = filepath.WalkDir(s.Dir(), func(name string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if info, err := os.Lstat(name); err != nil || info.Mode().Perm()&0o077 != 0 {
			t.Errorf("%s: %v %v", name, info.Mode(), err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSourceNeverGrowsAboveItsLimit(t *testing.T) {
	s := newSource(t, map[string]string{"snippets/a.yaml": "name: a\ntext: ls\n"})
	root, err := os.OpenRoot(s.Dir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	files := takeStock(root)
	if files.count != 1 {
		t.Fatalf("got %d", files.count)
	}
	files.count = maxEntries - 1
	// The new folder counts too.
	if _, err := s.create(root, files, "b/c", []byte("name: a\ntext: ls\n"), Snippet{}); err == nil || len(tree(t, s)) != 2 {
		t.Errorf("got %v %q", err, tree(t, s))
	}
	if err := os.Mkdir(s.file(WorkFolder), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := s.create(root, files, "b", []byte("name: a\ntext: ls\n"), Snippet{}); err != nil || files.count != maxEntries {
		t.Errorf("got %v", err)
	}
	if _, err := s.create(root, files, "c", []byte("name: a\ntext: ls\n"), Snippet{}); err == nil {
		t.Error("one more than the limit")
	}
}

// Two programs add, change and move at the same time, in both directions.
func TestTwoProgramsLoseNothingInSources(t *testing.T) {
	const each = 8
	dirs := []string{filepath.Join(t.TempDir(), "a"), filepath.Join(t.TempDir(), "b")}
	open := func(dir string) *Source {
		s, err := NewSource(dir)
		if err != nil {
			t.Error(err)
		}
		return s
	}
	var wg sync.WaitGroup
	for p := range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			from, to := open(dirs[p]), open(dirs[1-p])
			for i := range each {
				// The IDs come from the name, so both ask for the same ones.
				got, err := from.Add(Snippet{Name: "same", Command: fmt.Sprintf("%d-%d", p, i)})
				if err == nil {
					sn := got.Snippet
					sn.Tags = []string{"changed"}
					got, err = from.Change(got.ID, got.Revision, sn)
				}
				if err == nil && i%2 == 0 {
					_, err = from.Move(got.ID, got.Revision, to)
				}
				if err != nil {
					t.Error(err)
					return
				}
			}
		}()
	}
	wg.Wait()
	var got []string
	for _, dir := range dirs {
		c, _, problems := load(t, open(dir))
		if problems != "" {
			t.Error(problems)
		}
		for _, sn := range c.Snippets {
			got = append(got, sn.Command+strings.Join(sn.Tags, ""))
		}
	}
	slices.Sort(got)
	if n := len(got); n != 2*each || len(slices.Compact(got)) != n || slices.ContainsFunc(got, func(s string) bool { return !strings.HasSuffix(s, "changed") }) {
		t.Errorf("got %d: %v", n, got)
	}
}

func TestEditContent(t *testing.T) {
	const file = "# by hand\nname: 'A'\n\ntext: ls\nmine: 1\n"
	same := func(*Snippet) error { return nil }
	if got, err := EditSnippet([]byte(file), same); err != nil || string(got) != file {
		t.Errorf("%q, %v", got, err)
	}
	if got, err := EditSnippet([]byte(file), func(s *Snippet) error { s.Name = "B"; return nil }); err != nil || string(got) != "# by hand\nname: B\ntext: ls\nmine: 1\n" {
		t.Errorf("%q, %v", got, err)
	}
	refused := errors.New("refused")
	for _, err := range []error{
		func() error { _, err := EditSnippet([]byte("name: A\n"), same); return err }(),
		func() error {
			_, err := EditSnippet([]byte(file), func(s *Snippet) error { s.Name = ""; return nil })
			return err
		}(),
		func() error {
			_, err := EditScriptInfo([]byte("text: x\n"), func(*ScriptInfo) error { return nil })
			return err
		}(),
		func() error {
			_, err := EditScriptInfo(nil, func(i *ScriptInfo) error { i.Args = "'"; return nil })
			return err
		}(),
	} {
		if err == nil {
			t.Error("it is taken")
		}
	}
	if _, err := EditSnippet([]byte(file), func(*Snippet) error { return refused }); !errors.Is(err, refused) {
		t.Error(err)
	}
	const meta = "args: a # why\nmine: 1\n"
	if got, err := EditScriptInfo([]byte(meta), func(i *ScriptInfo) error { i.Name += ""; return nil }); err != nil || string(got) != meta {
		t.Errorf("%q, %v", got, err)
	}
	if got, err := EditScriptInfo([]byte(meta), func(i *ScriptInfo) error { i.Args = "b"; return nil }); err != nil || string(got) != "args: b # why\nmine: 1\n" {
		t.Errorf("%q, %v", got, err)
	}
}
