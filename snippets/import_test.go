package snippets

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const oldFile = `# all of mine
version: 1
extra: 5
snippets:
  # lists files
  - name: List files # short
    # with details
    command: ls -l {} | grep '{{what}}x' # sizes
    color: blue # unknown
    tags: [a, b]

    confirm: true
  - {name: "🚀", command: "cat {}", files: "*.log", keys: {viewer: l}, shell: powershell} # in one line
  - name: list-files
    command: "a\tb"
    kind: 5
    os: [beos]
    variables: none
    replaces: {a: b}
    text: "x\ey"
    old-text: 7
  # the last one
  - name: con
    command: ls
`

// importer returns a file with content, an empty source and the path of the file that remembers.
func importer(t *testing.T, content string) (*File, *Source, string) {
	t.Helper()
	return newFile(t, content), newSource(t, nil), filepath.Join(t.TempDir(), "done.yaml")
}

func names(all []Stored) string {
	out := ""
	for _, s := range all {
		out += s.ID + "=" + s.Name + ";"
	}
	return out
}

func TestImportTakesEverythingOver(t *testing.T) {
	text := strings.Replace(oldFile, `"a\tb"`, "a b", 1)
	old, s, done := importer(t, text)
	want, _, err := old.Load()
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Import(old, done)
	if err != nil || names(got) != "list-files=List files;snippet=🚀;list-files-2=list-files;con-2=con;" {
		t.Fatalf("got %s %v", names(got), err)
	}
	_, ids, problems := load(t, s)
	if ids != "con-2;list-files;list-files-2;snippet;" || problems != "" {
		t.Errorf("got %s %s", ids, problems)
	}
	for i, sn := range got {
		if !reflect.DeepEqual(sn.Snippet, want[i]) || !reflect.DeepEqual(stored(t, s, sn.ID), sn) {
			t.Errorf("got  %+v\nwant %+v", sn, want[i])
		}
	}
	for id, parts := range map[string][]string{
		"list-files":   {"# lists files\n", "# short", "# with details\n", "text: ls -l {} | grep '{{what}}x' # sizes\n", "color: blue # unknown\n", "tags: [a, b]\n"},
		"snippet":      {"# in one line\n", "name: \"🚀\"\ntext: \"cat {}\"\n", "keys: {viewer: l}\n"},
		"list-files-2": {"old-kind: 5\n", "old-os: [beos]\n", "old-variables: none\n", "old-replaces: {a: b}\n", `old-old-text: "x\ey"`, "old-text: 7\n"},
		"con-2":        {"# the last one\n"},
	} {
		for _, part := range parts {
			if !strings.Contains(content(t, s, id), part) {
				t.Errorf("%s: missing %q in\n%s", id, part, content(t, s, id))
			}
		}
	}
	entries, err := os.ReadDir(filepath.Dir(old.Path()))
	if err != nil || len(entries) != 1 || read(t, old) != text {
		t.Errorf("the old file or its folder changed: %v %v", entries, err)
	}
	// With nothing new, nothing is written.
	before := tree(t, s)
	if again, err := s.Import(old, done); err != nil || again != nil || !reflect.DeepEqual(tree(t, s), before) {
		t.Errorf("got %s %v", names(again), err)
	}
}

func TestImportComesBackOnlyForNewNames(t *testing.T) {
	old, s, done := importer(t, "snippets:\n  - {name: a, command: ls}\n  - {name: b, command: ls}\n  - {name: c, command: ls}\n")
	if _, err := s.Import(old, done); err != nil {
		t.Fatal(err)
	}
	a, b := stored(t, s, "a"), stored(t, s, "b")
	_, err := s.Change("a", a.Revision, Snippet{Name: "renamed", Command: "pwd"})
	if err := errors.Join(err, s.Remove("b", b.Revision), old.Apply(Add(Snippet{Name: "d", Command: "ls"}), Change("c", func(s *Snippet) error {
		s.Command = "changed"
		return nil
	}))); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Import(old, done); err != nil || names(got) != "d=d;" {
		t.Errorf("got %s %v", names(got), err)
	}
	if _, ids, _ := load(t, s); ids != "a;c;d;" {
		t.Errorf("got %s", ids)
	}
}

func TestImportMakesNoSecondCopy(t *testing.T) {
	old, s, done := importer(t, "snippets:\n  - {name: a, command: ls, color: red}\n  - {name: b, command: ls}\n")
	if _, err := s.Import(old, done); err != nil {
		t.Fatal(err)
	}
	// Another device, or a stop before the names were remembered.
	if got, err := s.Import(old, filepath.Join(t.TempDir(), "done.yaml")); err != nil || len(got) != 0 {
		t.Errorf("got %s %v", names(got), err)
	}
	// Another unknown key is another content, which must not get lost.
	other := newFile(t, "snippets:\n  - {name: a, command: ls, color: blue}\n  - {name: b, command: pwd}\n")
	if got, err := s.Import(other, filepath.Join(t.TempDir(), "done.yaml")); err != nil || names(got) != "a-2=a;b-2=b;" {
		t.Errorf("got %s %v", names(got), err)
	}
}

func TestImportRefusesWhatItCannotRead(t *testing.T) {
	const good = "snippets:\n  - {name: a, command: ls}\n"
	for name, tc := range map[string]struct{ old, done string }{
		"damaged": {"snippets:\n  - {name: a, command: ls}\n  - 5\n", ""}, "newer": {"version: 2\n" + good, ""},
		"damaged names": {good, "imported: ["}, "newer names": {good, "version: 2\nimported: []\n"}, "emptied names": {good, "\n"},
		"another file": {good, "version: 1\nsnippets: []\n"},
	} {
		old, s, done := importer(t, tc.old)
		if tc.done != "" {
			if err := os.WriteFile(done, []byte(tc.done), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if got, err := s.Import(old, done); err == nil || got != nil || len(tree(t, s)) != 0 || read(t, old) != tc.old {
			t.Errorf("%s: got %s %v", name, names(got), err)
		}
		if data, _ := os.ReadFile(done); string(data) != tc.done {
			t.Errorf("%s: wrote %q", name, data)
		}
	}
	// A wrong path is no reason to overwrite the old file.
	old, s, _ := importer(t, good)
	if _, err := s.Import(old, old.Path()); err == nil || read(t, old) != good {
		t.Errorf("got %v\n%s", err, read(t, old))
	}
	// Without an old file there is nothing to do.
	old, s, done := importer(t, "")
	if got, err := s.Import(old, done); err != nil || got != nil || len(tree(t, s)) != 0 {
		t.Errorf("got %s %v", names(got), err)
	}
}

func TestImportNamesWhatASourceCannotHold(t *testing.T) {
	old, s, done := importer(t, "snippets:\n  - {name: big, command: "+strings.Repeat("a", maxFileSize)+"}\n  - {name: b, command: ls}\n")
	for i, want := range []string{"b=b;", ""} {
		got, err := s.Import(old, done)
		if err == nil || !strings.Contains(err.Error(), `import "big"`) || names(got) != want {
			t.Errorf("%d: got %s %v", i, names(got), err)
		}
	}
}
