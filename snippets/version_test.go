package snippets

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
)

const foreign = `# how we water
name: Water
text: echo {{bed}} # slowly
keys: {viewer: w, other: x}
rating: 5
`

func TestAddVersionKeepsWhatItDoesNotKnow(t *testing.T) {
	of := newSource(t, map[string]string{"snippets/water.yaml": foreign})
	own := newSource(t, nil)
	orig := stored(t, of, "water")
	sn := orig.Snippet
	sn.Replaces, sn.Tags = "team/water", []string{"garden"}
	got, err := own.AddVersion(of, "water", orig.Revision, sn)
	if err != nil || !reflect.DeepEqual(got, stored(t, own, "water")) {
		t.Fatalf("got %+v %v", got, err)
	}
	const want = `# how we water
name: Water
text: echo {{bed}} # slowly
keys: {viewer: w, other: x}
rating: 5
tags:
  - garden
replaces: team/water
`
	if have := content(t, own, "water"); have != want {
		t.Errorf("got\n%s", have)
	}
	if content(t, of, "water") != foreign {
		t.Error("the original changed")
	}
	// A second one gets an ID of its own, and an original that changed gives none.
	if got, err = own.AddVersion(of, "water", orig.Revision, sn); err != nil || got.ID != "water-2" {
		t.Errorf("got %+v %v", got, err)
	}
	before := tree(t, own)
	if _, err := of.Change("water", orig.Revision, Snippet{Name: "Water", Command: "true"}); err != nil {
		t.Fatal(err)
	}
	for _, err := range []error{
		second(own.AddVersion(of, "water", orig.Revision, sn)),
		second(own.AddVersion(of, "gone", orig.Revision, sn)),
	} {
		if !errors.Is(err, ErrChanged) {
			t.Errorf("error %v", err)
		}
	}
	if _, err := own.AddVersion(of, "water", stored(t, of, "water").Revision, Snippet{Name: "x"}); err == nil {
		t.Error("an empty text was written")
	}
	if !reflect.DeepEqual(tree(t, own), before) {
		t.Error("a refused version was written")
	}
}

func second[T any](_ T, err error) error { return err }

func TestAddScriptWritesBothFiles(t *testing.T) {
	s := newSource(t, nil)
	info := ScriptInfo{Name: "Save", Args: "{{days}}", Confirm: true}
	got, err := s.AddScript("backup/db.sh", []byte("#!/bin/sh\n\x00"), info)
	if err != nil || !reflect.DeepEqual(got, script(t, s, "backup/db.sh")) || !reflect.DeepEqual(got.ScriptInfo, info) {
		t.Fatalf("got %+v %v", got, err)
	}
	files := tree(t, s)
	if files["scripts/backup/db.sh"] != "#!/bin/sh\n\x00" || files[SourceFile] != "version: 1\n" {
		t.Errorf("files %q", files)
	}
	// Without more than the file name there are no metadata.
	if _, err := s.AddScript("a.sh", []byte("x"), ScriptInfo{Name: "a.sh"}); err != nil || tree(t, s)["scripts/a.sh.yaml"] != "" {
		t.Errorf("error %v, files %q", err, tree(t, s))
	}
}

func TestAddScriptNeverOverwrites(t *testing.T) {
	s := newSource(t, map[string]string{"scripts/a.sh": "old", "scripts/lost.sh.yaml": "name: Lost\n", "scripts/dir/b.sh": "b"})
	before := tree(t, s)
	for _, at := range []string{"a.sh", "A.sh", "lost.sh", "Dir/c.sh"} {
		if _, err := s.AddScript(at, []byte("new"), ScriptInfo{Name: "x"}); !errors.Is(err, ErrScriptExists) {
			t.Errorf("%s: %v", at, err)
		}
	}
	for _, at := range []string{"dir", "a.sh/b.sh", "../a.sh", "", "x.yaml", "a}}.sh"} {
		if _, err := s.AddScript(at, []byte("new"), ScriptInfo{Name: "x"}); err == nil {
			t.Errorf("%q was written", at)
		}
	}
	if _, err := s.AddScript("new.sh", nil, ScriptInfo{Args: "'"}); err == nil {
		t.Error("an open quote was written")
	}
	if !reflect.DeepEqual(tree(t, s), before) {
		t.Errorf("a refused script was written: %q", tree(t, s))
	}
	// What an interrupted call left behind is taken up.
	if _, err := s.AddScript("lost.sh", []byte("found"), ScriptInfo{Name: "Lost"}); err != nil || tree(t, s)["scripts/lost.sh"] != "found" {
		t.Errorf("error %v", err)
	}
}

// Where the script cannot be written, its metadata do not stay alone.
func TestAddScriptIsAllOrNothing(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a folder the user cannot write to")
	}
	s := newSource(t, map[string]string{"scripts/dir/b.sh": "b"})
	if _, err := s.AddScript("a.sh", []byte("a"), ScriptInfo{}); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(s.Dir(), "scripts", "dir")
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod(dir, 0o700) }()
	before := tree(t, s)
	if _, err := s.AddScript("dir/c.sh", []byte("c"), ScriptInfo{Name: "C"}); err == nil {
		t.Fatal("no error")
	}
	if !reflect.DeepEqual(tree(t, s), before) {
		t.Errorf("files %q", tree(t, s))
	}
}

func TestAddScriptVersion(t *testing.T) {
	const meta = "# about it\nname: Save\nrating: 5\n"
	of := newSource(t, map[string]string{"scripts/db.sh": "old", "scripts/db.sh.yaml": meta})
	own := newSource(t, nil)
	orig := script(t, of, "db.sh")
	info := orig.ScriptInfo
	info.Replaces = "team/db.sh"
	got, err := own.AddScriptVersion(of, "db.sh", orig.Revision, "mine/db.sh", []byte("new"), info)
	if err != nil || !reflect.DeepEqual(got, script(t, own, "mine/db.sh")) {
		t.Fatalf("got %+v %v", got, err)
	}
	if files := tree(t, own); files["scripts/mine/db.sh"] != "new" || files["scripts/mine/db.sh.yaml"] != meta+"replaces: team/db.sh\n" {
		t.Errorf("files %q", files)
	}
	if _, err := own.AddScriptVersion(of, "db.sh", "other", "b.sh", nil, info); !errors.Is(err, ErrChanged) {
		t.Errorf("error %v", err)
	}
	if files := tree(t, of); files["scripts/db.sh"] != "old" || files["scripts/db.sh.yaml"] != meta {
		t.Error("the original changed")
	}
}

// The names stay known while a placeholder is typed and while it stands where it is refused.
func TestNamesWhileTyping(t *testing.T) {
	for _, tt := range []struct {
		sn   Snippet
		want []string
	}{
		{Snippet{Command: "echo {{a}} {{b"}, []string{"a"}},
		{Snippet{Command: "echo '{{a}} {{b}}"}, []string{"a", "b"}},
		{Snippet{Command: "echo # {{a}}\n{{b}} {{a}}"}, []string{"a", "b"}},
		{Snippet{Command: "echo {{script:x.sh}} {{a}} {}"}, []string{"a"}},
		{Snippet{Command: `"{{a}}"`, Shell: ShellPowerShell}, []string{"a"}},
		{Snippet{Command: `"{{a}}" \{{b}}`, Kind: KindText}, []string{"a"}},
		{Snippet{Command: "{{}} {{a b}}"}, nil},
	} {
		if got := tt.sn.Names(); !slices.Equal(got, tt.want) {
			t.Errorf("%q: %q, want %q", tt.sn.Command, got, tt.want)
		}
	}
	for args, want := range map[string]string{"'{{a}} {{b}}": "a b", "{{a}}{{a}} {{b": "a", "{} {{script:x}} {{c}}": "c", "": ""} {
		if got := strings.Join(ScriptInfo{Args: args}.Names(), " "); got != want {
			t.Errorf("%q: %q, want %q", args, got, want)
		}
	}
}
