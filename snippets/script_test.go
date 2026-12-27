package snippets

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

const fullMeta = `# about it
name: Save the database
kind: command
args: "{{database}} --keep={{days}} 'a b' {}"
tags: [backup]
os: [linux]
files: "*.sql"
confirm: true
variables:
  days: {default: 7}
keys: {viewer: b}
replaces: other/db.sh
translations: {de: {name: Sichern}}
`

// script returns the script at of s.
func script(t *testing.T, s *Source, at string) StoredScript {
	t.Helper()
	c, _, problems := load(t, s)
	i := c.script(at)
	if i < 0 {
		t.Fatalf("no script %q, problems: %s", at, problems)
	}
	return c.Scripts[i]
}

func paths(c Contents) (out string) {
	for _, sc := range c.Scripts {
		out += sc.Path + ";"
	}
	return out
}

func TestScriptsWithAndWithoutMetadata(t *testing.T) {
	const text = "#!/bin/sh\r\n\techo\x00 \"$1\"\n\n"
	s := newSource(t, map[string]string{
		"scripts/backup/db.sh": text, "scripts/backup/db.sh.yaml": fullMeta, "scripts/plain": "", "scripts/.hidden.sh": "", "scripts/.git/x.sh": "",
		"scripts/noname.sh": "", "scripts/noname.sh.yaml": "args: a\n", "snippets/a.yaml": "name: a\ntext: ls\n",
	})
	c, ids, problems := load(t, s)
	if paths(c) != "backup/db.sh;noname.sh;plain;" || ids != "a;" || problems != "" {
		t.Fatalf("got %s %s %s", paths(c), ids, problems)
	}
	got := c.Scripts[0]
	want := ScriptInfo{
		Name: "Save the database", Tags: []string{"backup"}, OS: []string{OSLinux}, Files: "*.sql", Confirm: true,
		Variables: map[string]Variable{"days": {Default: "7"}}, Keys: map[string]string{"viewer": "b"}, Replaces: "other/db.sh",
		Args:         "{{database}} --keep={{days}} 'a b' {}",
		Translations: map[string]Translation{"de": {Name: "Sichern"}},
	}
	if !reflect.DeepEqual(got.ScriptInfo, want) || got.Err != nil || got.File != s.file("scripts/backup/db.sh") {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
	if need, err := got.Needs(); err != nil || !reflect.DeepEqual(need, Needs{Names: []string{"database", "days"}, List: true}) {
		t.Errorf("got %+v %v", need, err)
	}
	if !reflect.DeepEqual(c.Scripts[1].ScriptInfo, ScriptInfo{Name: "noname.sh", Args: "a"}) || !reflect.DeepEqual(c.Scripts[2].ScriptInfo, ScriptInfo{Name: "plain"}) {
		t.Errorf("got %+v", c.Scripts[1:])
	}
	if data, err := s.ReadScript("backup/db.sh", got.Revision); err != nil || string(data) != text {
		t.Errorf("got %q %v", data, err)
	}
}

func TestScriptFilesThatAreProblems(t *testing.T) {
	s := newSource(t, map[string]string{
		"scripts/a.sh": "", "scripts/a.sh.yaml": "name: [\n", "scripts/gone.sh.yaml": "name: a\n", "scripts/b.sh": "", "scripts/b.sh.yml": "name: a\n",
		"scripts/compose.YAML": "x", "scripts/x}}.sh": "", "scripts/y}": "", "scripts/large": strings.Repeat("a", maxScriptSize+1),
		"scripts/most.sh": strings.Repeat("a", maxScriptSize), "scripts/text.sh": "", "scripts/text.sh.yaml": "text: ls\n",
		"scripts/args.sh": "", "scripts/args.sh.yaml": "args: \"'a\"\n", "scripts/big.sh": "", "scripts/big.sh.yaml": "#" + strings.Repeat("a", maxFileSize),
		"scripts/ref.sh": "", "scripts/ref.sh.yaml": "args: \"{{script:a.sh}}\"\n", "scripts/kind.sh": "", "scripts/kind.sh.yaml": "kind: text\n",
		"scripts/shell.sh": "", "scripts/shell.sh.yaml": "shell: sh\n",
	})
	c, _, problems := load(t, s)
	if paths(c) != "a.sh;args.sh;b.sh;big.sh;kind.sh;most.sh;ref.sh;shell.sh;text.sh;" {
		t.Errorf("got %s", paths(c))
	}
	for _, want := range []string{
		"scripts/a.sh.yaml: ", "scripts/gone.sh.yaml: it holds the metadata of the script \"gone.sh\", which is missing", "scripts/b.sh.yml: the metadata of a script must end with .yaml",
		"scripts/compose.YAML: the metadata", "scripts/x}}.sh: it holds }}", "scripts/y}: it holds }}", "large: it is larger than 1024 KiB",
		"the text of a script is its file", "a quote is not closed", "scripts/big.sh.yaml: ", "cannot refer to another script", "the kind of a script", "names its interpreter",
	} {
		if !strings.Contains(problems, want) {
			t.Errorf("no %q in\n%s", want, problems)
		}
	}
	if n := strings.Count(problems, "scripts/"); n < 13 {
		t.Errorf("%d problems", n)
	}
	// Nobody knows whether a script with damaged metadata asks first, so it gives no call.
	for _, at := range []string{"a.sh", "big.sh"} {
		sc := script(t, s, at)
		if sc.Name != at || sc.Err == nil || sc.Revision == "" {
			t.Errorf("got %+v", sc)
		}
		if _, err := sc.Call(Target{}, Values{}); !errors.Is(err, sc.Err) {
			t.Errorf("%s: call %v", at, err)
		}
		if _, err := sc.Line(ShellSh, Target{}, Values{}); !errors.Is(err, sc.Err) {
			t.Errorf("%s: line %v", at, err)
		}
	}
}

func TestScriptNamesThatSomeSystemRefuses(t *testing.T) {
	for _, at := range []string{"a\"b.sh", "a.sh.", "nul.sh", "../a.sh", "/a.sh", "a//b.sh", "a\nb.sh", "a:b", ".a", "a.yaml", "a.YML", "a}}b/c.sh", "", strings.Repeat("a/", 9) + "a"} {
		if scriptProblem(at) == "" {
			t.Errorf("%q is allowed", at)
		}
		s := newSource(t, map[string]string{"scripts/ok.sh": "a", "secret.sh": "b"})
		ok := script(t, s, "ok.sh")
		_, errWrite := s.WriteScript(at, "", nil)
		_, errTo := s.RenameScript("ok.sh", ok.Revision, at)
		_, errFrom := s.RenameScript(at, ok.Revision, "new.sh")
		_, errRead := s.ReadScript(at, ok.Revision)
		_, errChange := s.ChangeScript(at, ok.Revision, ScriptInfo{})
		for i, err := range []error{errWrite, errTo, errFrom, errRead, errChange, s.RemoveScript(at, ok.Revision)} {
			if err == nil {
				t.Errorf("%q, %d: accepted", at, i)
			}
		}
		if got := tree(t, s); len(got) != 3 || got["scripts/ok.sh"] != "a" {
			t.Errorf("%q: got %q", at, got)
		}
	}
	for _, at := range []string{"it's.sh", " a  b.sh", "-n", "$(x).sh", "a}/b", "{a}.sh"} {
		if why := scriptProblem(at); why != "" {
			t.Errorf("%q: %s", at, why)
		}
	}
	if runtime.GOOS != "windows" {
		c, _, problems := load(t, newSource(t, map[string]string{"scripts/a\"b.sh": "", "scripts/ok.sh": ""}))
		if paths(c) != "ok.sh;" || !strings.HasPrefix(problems, "scripts/a\"b.sh: ") {
			t.Errorf("got %s %s", paths(c), problems)
		}
	}
}

func TestScriptsFollowNoLinks(t *testing.T) {
	outside := newSource(t, map[string]string{"x.sh": "secret", "x.sh.yaml": "name: secret\n"})
	s := newSource(t, map[string]string{"scripts/ok.sh": "", "scripts/meta.sh": "", "scripts/real/a.sh": ""})
	symlink(t, outside.file("x.sh"), s.file("scripts/file.sh"))
	symlink(t, outside.Dir(), s.file("scripts/folder"))
	symlink(t, s.file("scripts/real"), s.file("scripts/inside"))
	symlink(t, outside.file("x.sh.yaml"), s.file("scripts/meta.sh.yaml"))
	c, _, problems := load(t, s)
	if paths(c) != "meta.sh;ok.sh;real/a.sh;" || c.Scripts[0].Name != "meta.sh" || c.Scripts[0].Err == nil {
		t.Errorf("got %+v", c.Scripts)
	}
	if n := strings.Count(problems, "links are not followed"); n != 5 {
		t.Errorf("%d of 5 in\n%s", n, problems)
	}
	before, beforeIn := tree(t, outside), tree(t, s)
	meta, ok := script(t, s, "meta.sh"), script(t, s, "ok.sh")
	rev, err := s.readScriptRevision("x.sh", outside)
	if err != nil {
		t.Fatal(err)
	}
	for _, at := range []string{"file.sh", "folder/x.sh", "inside/a.sh"} {
		_, errRead := s.ReadScript(at, rev)
		_, errWrite := s.WriteScript(at, rev, []byte("new"))
		_, errNew := s.WriteScript(at, "", []byte("new"))
		_, errFrom := s.RenameScript(at, rev, "new.sh")
		_, errTo := s.RenameScript("ok.sh", ok.Revision, at)
		for i, err := range []error{errRead, errWrite, errNew, errFrom, errTo, s.RemoveScript(at, rev)} {
			if err == nil {
				t.Errorf("%s, %d: went through a link", at, i)
			}
		}
	}
	_, errChange := s.ChangeScript("meta.sh", meta.Revision, ScriptInfo{Name: "new"})
	_, errRename := s.RenameScript("meta.sh", meta.Revision, "new.sh")
	for i, err := range []error{errChange, errRename, s.RemoveScript("meta.sh", meta.Revision)} {
		if err == nil {
			t.Errorf("%d: metadata through a link", i)
		}
	}
	if !reflect.DeepEqual(tree(t, outside), before) || !reflect.DeepEqual(tree(t, s), beforeIn) {
		t.Errorf("got %q and %q", tree(t, outside), tree(t, s))
	}
	s = newSource(t, map[string]string{"README.md": ""})
	symlink(t, outside.Dir(), s.file(ScriptFolder))
	if c, _, problems := load(t, s); len(c.Scripts) != 0 || !strings.Contains(problems, "links are not followed") {
		t.Errorf("got %+v %s", c, problems)
	}
	if _, err := s.WriteScript("new.sh", "", nil); err == nil || !reflect.DeepEqual(tree(t, outside), before) {
		t.Errorf("wrote through the folder: %v", err)
	}
}

// readScriptRevision is the revision of a script that lies at the top of other.
func (s *Source) readScriptRevision(at string, other *Source) (Revision, error) {
	content, err := os.ReadFile(other.file(at))
	if err != nil {
		return "", err
	}
	meta, err := os.ReadFile(other.file(at + fileEnding))
	if err != nil {
		return "", err
	}
	a, errA := s.disk.RevisionOf(content)
	b, errB := s.disk.RevisionOf(meta)
	rev, err := s.disk.RevisionOf([]byte(string(a) + "\n" + string(b)))
	return rev, errors.Join(errA, errB, err)
}

func TestScriptRevisionNamesBothFiles(t *testing.T) {
	files := map[string]string{"scripts/a.sh": "a", "scripts/a.sh.yaml": "name: a\n"}
	seen := map[Revision]bool{}
	for _, change := range []map[string]string{nil, {"scripts/a.sh": "b"}, {"scripts/a.sh.yaml": "name: b\n"}, {"scripts/a.sh.yaml": "name: a\nx: 1\n"}, {"scripts/a.sh.yaml": "["}} {
		s := newSource(t, files)
		for at, text := range change {
			if err := os.WriteFile(s.file(at), []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		seen[script(t, s, "a.sh").Revision] = true
	}
	seen[script(t, newSource(t, map[string]string{"scripts/a.sh": "a"}), "a.sh").Revision] = true
	if len(seen) != 6 || seen[""] {
		t.Errorf("got %v", seen)
	}
}

func TestScriptsThatDifferInCase(t *testing.T) {
	s := newSource(t, map[string]string{"scripts/Db.sh": "1"})
	if err := os.WriteFile(s.file("scripts/db.sh"), []byte("2"), 0o600); err != nil {
		t.Fatal(err)
	}
	if entries, err := os.ReadDir(s.file(ScriptFolder)); err != nil || len(entries) != 2 {
		t.Skip("this system does not tell them apart")
	}
	if c, _, problems := load(t, s); paths(c) != "Db.sh;" || !strings.Contains(problems, "scripts/db.sh: the name is the same as \"Db.sh\"") {
		t.Errorf("got %s %s", paths(c), problems)
	}
}

func TestLimitOfScripts(t *testing.T) {
	// Every name counts, also one that is passed over.
	s := newSource(t, map[string]string{"scripts/x/a.sh": "", "snippets/a.yaml": "name: a\ntext: ls\n"})
	for i := range maxScripts - 2 {
		if err := os.WriteFile(filepath.Join(s.file(ScriptFolder), fmt.Sprintf(".%d", i)), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	c, ids, problems := load(t, s)
	if len(c.Scripts) != 1 || ids != "a;" || problems != "" {
		t.Fatalf("got %d %s %s", len(c.Scripts), ids, problems)
	}
	if _, err := s.WriteScript("new.sh", "", nil); err == nil {
		t.Error("one more than the limit")
	}
	if _, err := s.ChangeScript("x/a.sh", script(t, s, "x/a.sh").Revision, ScriptInfo{Name: "a"}); err == nil {
		t.Error("metadata above the limit")
	}
	if err := os.WriteFile(s.file("scripts/more.sh"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, problems := load(t, s); !strings.Contains(problems, "more than 2000 files and folders") {
		t.Errorf("got %s", problems)
	}
}
