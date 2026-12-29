package snippets

import (
	"errors"
	"maps"
	"os"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestChangeScriptKeepsWhatItDoesNotKnow(t *testing.T) {
	s := newSource(t, map[string]string{"scripts/db.sh": "#!/bin/sh\n", "scripts/db.sh.yaml": fullMeta})
	sc := script(t, s, "db.sh")
	// Nothing to change leaves every byte.
	if got, err := s.ChangeScript("db.sh", sc.Revision, sc.ScriptInfo); err != nil || !reflect.DeepEqual(got, sc) || tree(t, s)["scripts/db.sh.yaml"] != fullMeta {
		t.Fatalf("got %+v %v", got, err)
	}
	next := sc.ScriptInfo
	next.Args, next.Tags, next.Confirm = "{{x}}", nil, false
	next.Variables = map[string]Variable{"x": {Default: "0.30"}}
	got, err := s.ChangeScript("db.sh", sc.Revision, next)
	if err != nil || !reflect.DeepEqual(got.ScriptInfo, next) || !reflect.DeepEqual(got, script(t, s, "db.sh")) || got.Revision == sc.Revision {
		t.Fatalf("got %+v %v", got, err)
	}
	const want = `# about it
name: Save the database
kind: command
args: '{{x}}'
os: [linux]
files: "*.sql"
variables:
  x:
    default: "0.30"
keys: {viewer: b}
replaces: other/db.sh
translations: {de: {name: Sichern}}
`
	if meta := tree(t, s)["scripts/db.sh.yaml"]; meta != want {
		t.Errorf("got\n%s", meta)
	}
	for _, info := range []ScriptInfo{{Args: "'a"}, {Args: "a\nb"}, {Name: "a\nb"}, {OS: []string{"beos"}}, {Args: strings.Repeat("a", maxFileSize)}} {
		if _, err := s.ChangeScript("db.sh", got.Revision, info); err == nil {
			t.Errorf("changed to %.50v", info)
		}
	}
	if _, err := s.ChangeScript("db.sh", sc.Revision, next); !errors.Is(err, ErrChanged) {
		t.Errorf("old revision: %v", err)
	}
	if tree(t, s)["scripts/db.sh.yaml"] != want {
		t.Error("a refused change was written")
	}
}

func TestChangeScriptWithoutMetadata(t *testing.T) {
	s := newSource(t, map[string]string{"scripts/a.sh": "x"})
	sc := script(t, s, "a.sh")
	if _, err := s.ChangeScript("a.sh", sc.Revision, sc.ScriptInfo); err != nil || len(tree(t, s)) != 2 {
		t.Errorf("got %v %q", err, tree(t, s))
	}
	sc.Args = "{}"
	got, err := s.ChangeScript("a.sh", sc.Revision, sc.ScriptInfo)
	// The file name does not become a name of its own.
	if meta := tree(t, s)["scripts/a.sh.yaml"]; err != nil || got.Name != "a.sh" || meta != "args: '{}'\n" {
		t.Errorf("got %+v %v %q", got, err, meta)
	}
	if got, err = s.RenameScript("a.sh", got.Revision, "b.sh"); err != nil || got.Name != "b.sh" || got.Args != "{}" {
		t.Errorf("got %+v %v", got, err)
	}
	bad := newSource(t, map[string]string{"scripts/a.sh": "x", "scripts/a.sh.yaml": "["})
	if _, err := bad.ChangeScript("a.sh", script(t, bad, "a.sh").Revision, ScriptInfo{Name: "a"}); err == nil || tree(t, bad)["scripts/a.sh.yaml"] != "[" {
		t.Errorf("damaged metadata were written: %v", err)
	}
}

func TestWriteScriptKeepsEveryByte(t *testing.T) {
	s := newSource(t, nil)
	const text = "\ufeff#!/bin/sh\r\n\t\x00\xff  \n\n"
	got, err := s.WriteScript("x/a.sh", "", []byte(text))
	if err != nil || !reflect.DeepEqual(got, script(t, s, "x/a.sh")) {
		t.Fatalf("got %+v %v", got, err)
	}
	files := tree(t, s)
	if files["scripts/x/a.sh"] != text || files[SourceFile] != "version: 1\n" || len(files) != 4 {
		t.Errorf("got %q", files)
	}
	if _, err := s.WriteScript("x/a.sh", "", nil); !errors.Is(err, ErrChanged) {
		t.Errorf("written over another one: %v", err)
	}
	if _, err := s.WriteScript("X/b.sh", "", nil); !errors.Is(err, ErrScriptExists) {
		t.Errorf("a folder in other letters: %v", err)
	}
	if _, err := s.WriteScript("x/a.sh", got.Revision, make([]byte, maxScriptSize+1)); err == nil {
		t.Error("larger than the limit")
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(s.file("scripts/x/a.sh"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	next, err := s.WriteScript("x/a.sh", got.Revision, []byte("new"))
	if err != nil || next.Revision == got.Revision || tree(t, s)["scripts/x/a.sh"] != "new" {
		t.Fatalf("got %+v %v", next, err)
	}
	if info, err := os.Stat(s.file("scripts/x/a.sh")); runtime.GOOS != "windows" && (err != nil || info.Mode().Perm() != 0o700) {
		t.Errorf("got %v %v", info.Mode(), err)
	}
	if _, err := s.WriteScript("x/a.sh", got.Revision, nil); !errors.Is(err, ErrChanged) {
		t.Errorf("old revision: %v", err)
	}
	if _, err := s.ReadScript("x/a.sh", got.Revision); !errors.Is(err, ErrChanged) {
		t.Errorf("old revision read: %v", err)
	}
}

func TestRemoveScript(t *testing.T) {
	s := newSource(t, map[string]string{"scripts/a.sh": "x", "scripts/a.sh.yaml": "[", "scripts/b.sh": ""})
	sc := script(t, s, "a.sh")
	for _, rev := range []Revision{"", "x", script(t, s, "b.sh").Revision} {
		if err := s.RemoveScript("a.sh", rev); !errors.Is(err, ErrChanged) {
			t.Errorf("%q: %v", rev, err)
		}
	}
	if err := errors.Join(s.RemoveScript("a.sh", sc.Revision), s.RemoveScript("b.sh", script(t, s, "b.sh").Revision)); err != nil {
		t.Fatal(err)
	}
	if got := tree(t, s); len(got) != 1 {
		t.Errorf("got %q", got)
	}
	if err := s.RemoveScript("a.sh", ""); !errors.Is(err, ErrChanged) {
		t.Errorf("gone: %v", err)
	}
}

// renameFiles is a source with references in several forms, one of them where a person does not see the snippet.
var renameFiles = map[string]string{
	"scripts/backup/db.sh": "#!/bin/sh\r\n\techo\n", "scripts/backup/db.sh.yaml": fullMeta, "scripts/other.sh": "",
	"snippets/a.yaml":        "# mine\nname: a\nunknown: 5 # keep\ntext: |\n  sh {{script:backup/db.sh}} {{x}}\n  sh {{script:other.sh}} | sh {{script:backup/db.sh}}\n",
	"snippets/b/quoted.yaml": "text: sh '{{script:backup/db.sh}}'\nname: b\n", "snippets/c.yaml": "name: c\nkind: text\ntext: See {{script:backup/db.sh}} \\{{script:backup/db.sh}}\n",
	"snippets/ps.yaml":   "name: d\nshell: powershell\ntext: \"& {{script:backup/db.sh}} \\\\{} '\\\\{{script:backup/db.sh}}'\"\n",
	"snippets/none.yaml": "name:   e\ntext:   echo {{script:backup/db}} {{script:other.sh}}\n", "snippets/damaged.yaml": "name: [\n",
}

func TestRenameScriptChangesEveryReference(t *testing.T) {
	for _, to := range []string{"backup/save it's.sh", "new/folder/db.sh", "db", "a\u2019]].sh"} {
		s := newSource(t, renameFiles)
		if runtime.GOOS != "windows" {
			if err := os.Chmod(s.file("scripts/backup/db.sh"), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		got, err := s.RenameScript("backup/db.sh", script(t, s, "backup/db.sh").Revision, to)
		if err != nil {
			t.Errorf("%s: %v", to, err)
			continue
		}
		if !reflect.DeepEqual(got, script(t, s, to)) || !got.Confirm {
			t.Errorf("%s: got %+v", to, got)
		}
		files := tree(t, s)
		if files["scripts/"+to] != renameFiles["scripts/backup/db.sh"] || files["scripts/"+to+".yaml"] != fullMeta {
			t.Errorf("%s: got %q", to, files)
		}
		for _, gone := range []string{"scripts/backup/db.sh", "scripts/backup/db.sh.yaml"} {
			if _, ok := files[gone]; ok {
				t.Errorf("%s: %s is still there", to, gone)
			}
		}
		for at, want := range map[string]string{
			"snippets/a.yaml":        "# mine\nname: a\nunknown: 5 # keep\ntext: |\n  sh {{script:NEW}} {{x}}\n  sh {{script:other.sh}} | sh {{script:NEW}}\n",
			"snippets/b/quoted.yaml": "text: sh '{{script:NEW}}'\nname: b\n",
			"snippets/c.yaml":        "name: c\nkind: text\ntext: See {{script:NEW}} \\{{script:backup/db.sh}}\n",
			"snippets/none.yaml":     renameFiles["snippets/none.yaml"], "snippets/damaged.yaml": renameFiles["snippets/damaged.yaml"],
		} {
			if want = strings.ReplaceAll(want, "NEW", to); files[at] != want {
				t.Errorf("%s, %s: got\n%s", to, at, files[at])
			}
		}
		if ps := stored(t, s, "ps").Command; ps != "& {{script:"+to+`}} \{} '\{{script:`+to+"}}'" {
			t.Errorf("%s: got %s", to, ps)
		}
		if info, err := os.Stat(got.File); runtime.GOOS != "windows" && (err != nil || info.Mode().Perm() != 0o700) {
			t.Errorf("got %v %v", info.Mode(), err)
		}
	}
}

// After every step each reference names a script and nothing is lost, and the same call finishes the rest.
func TestInterruptedRenameIsFinished(t *testing.T) {
	const from, to = "backup/db.sh", "new/db.sh"
	files := maps.Clone(renameFiles)
	delete(files, "snippets/damaged.yaml")
	whole := newSource(t, files)
	seen := script(t, whole, from).Revision
	if _, err := whole.RenameScript(from, seen, to); err != nil {
		t.Fatal(err)
	}
	want := tree(t, whole)
	for done, total := 0, 1; done <= total; done++ {
		s := newSource(t, files)
		err := s.locked(func(root *os.Root) error {
			steps, err := s.renameSteps(root, from, seen, to)
			total = len(steps)
			for i := range done {
				err = errors.Join(err, steps[i]())
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		c, _, _ := load(t, s)
		for _, sn := range c.Snippets {
			if missing := c.MissingScripts(sn.Snippet); len(missing) > 0 && sn.ID != "none" {
				t.Errorf("after %d steps %s misses %q", done, sn.ID, missing)
			}
		}
		for _, sc := range c.Scripts {
			if sc.Path != "other.sh" && !sc.Confirm {
				t.Errorf("after %d steps %s has lost its metadata", done, sc.Path)
			}
		}
		// The file a step was about to put in place.
		if err := os.WriteFile(s.file(WorkFolder+"/"+newContent), []byte("half"), 0o600); err != nil {
			t.Fatal(err)
		}
		if got, err := s.RenameScript(from, seen, to); err != nil || got.Path != to || got.Revision != seen {
			t.Errorf("after %d steps: got %+v %v", done, got, err)
		}
		if got := tree(t, s); !reflect.DeepEqual(got, want) {
			t.Errorf("after %d steps: got %q", done, got)
		}
		if done == total && total != 8 {
			t.Errorf("%d steps", total)
		}
	}
}

func TestRenameScriptRefusals(t *testing.T) {
	const from = "backup/db.sh"
	with := func(more map[string]string) *Source {
		files := maps.Clone(renameFiles)
		maps.Copy(files, more)
		return newSource(t, files)
	}
	large := "name: a\ntext: \"{{script:" + from + "}}" + strings.Repeat("a", maxFileSize-100) + "\"\n"
	for name, tc := range map[string]struct {
		s    *Source
		to   string
		want error
		text string
	}{
		"in use":             {with(nil), "other.sh", ErrScriptExists, "other.sh"},
		"other metadata":     {with(map[string]string{"scripts/new.sh.yaml": "name: x\n"}), "new.sh", ErrScriptExists, "new.sh"},
		"same but metadata":  {with(map[string]string{"scripts/new.sh": renameFiles["scripts/"+from], "scripts/new.sh.yaml": "name: x\n"}), "new.sh", ErrScriptExists, "new.sh"},
		"folder":             {with(map[string]string{"scripts/new.sh/x": ""}), "new.sh", nil, "no regular file"},
		"below a file":       {with(nil), "other.sh/x", nil, "no folder"},
		"capital letters":    {with(nil), "backup/DB.sh", ErrScriptExists, "differs only in capital letters"},
		"folder in capitals": {with(nil), "Backup/new.sh", ErrScriptExists, "differs only in capital letters"},
		"damaged snippet":    {with(map[string]string{"snippets/x.yaml": "name: a\ntext: b {{script:it\nos: [x]\n"}), "new.sh", nil, "x.yaml"},
		"large snippet":      {with(map[string]string{"snippets/x.yaml": strings.Repeat("a", maxFileSize+1)}), "new.sh", nil, "x.yaml"},
		"too large then":     {with(map[string]string{"snippets/x.yaml": large}), strings.Repeat("a", 160), nil, "x.yaml"},
		"other reference":    {with(map[string]string{"snippets/x.yaml": "name: a\ntext: |-\n  echo `{{script:backup/db.sh}} '\\{{script:b}}'`\n"}), "it`s.sh", nil, "x.yaml"},
	} {
		before := tree(t, tc.s)
		_, err := tc.s.RenameScript(from, script(t, tc.s, from).Revision, tc.to)
		if err == nil || tc.want != nil && !errors.Is(err, tc.want) || !strings.Contains(err.Error(), tc.text) {
			t.Errorf("%s: got %v", name, err)
		}
		if !reflect.DeepEqual(tree(t, tc.s), before) {
			t.Errorf("%s: something was written", name)
		}
	}
	s := with(nil)
	before, seen := tree(t, s), script(t, s, from).Revision
	for _, tc := range []struct {
		from string
		rev  Revision
	}{{from, ""}, {from, "x"}, {from, script(t, s, "other.sh").Revision}, {"gone.sh", seen}, {"gone.sh", ""}} {
		if _, err := s.RenameScript(tc.from, tc.rev, "new.sh"); !errors.Is(err, ErrChanged) {
			t.Errorf("%v: got %v", tc, err)
		}
	}
	if got, err := s.RenameScript(from, seen, from); err != nil || got.Path != from || got.Revision != seen {
		t.Errorf("to itself: got %+v %v", got, err)
	}
	if !reflect.DeepEqual(tree(t, s), before) {
		t.Errorf("got %q", tree(t, s))
	}
}

// A snippet that Load leaves out, as its ID differs from another only in capital letters, changes too.
func TestRenameScriptReachesSnippetsThatAreLeftOut(t *testing.T) {
	s := newSource(t, map[string]string{"scripts/a.sh": "", "snippets/X.yaml": "name: a\ntext: sh {{script:a.sh}}\n"})
	if err := os.WriteFile(s.file("snippets/x.yaml"), []byte("name: b\ntext: sh {{script:a.sh}}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RenameScript("a.sh", script(t, s, "a.sh").Revision, "b.sh"); err != nil {
		t.Fatal(err)
	}
	for at, text := range tree(t, s) {
		if strings.HasPrefix(at, "snippets/") && !strings.Contains(text, "{{script:b.sh}}") {
			t.Errorf("%s: %q", at, text)
		}
	}
}

func TestScriptsOfAnUnreadableVersionAreNeverWritten(t *testing.T) {
	good := newSource(t, map[string]string{"scripts/a.sh": "x"})
	rev := script(t, good, "a.sh").Revision
	s := newSource(t, map[string]string{"scripts/a.sh": "x", SourceFile: "version: 2\n"})
	before := tree(t, s)
	_, errWrite := s.WriteScript("a.sh", rev, nil)
	_, errChange := s.ChangeScript("a.sh", rev, ScriptInfo{Name: "x"})
	_, errRename := s.RenameScript("a.sh", rev, "b.sh")
	errs := []error{errWrite, errChange, errRename, s.RemoveScript("a.sh", rev)}
	if slices.Contains(errs, nil) || !reflect.DeepEqual(tree(t, s), before) {
		t.Errorf("got %v and %q", errs, tree(t, s))
	}
}
