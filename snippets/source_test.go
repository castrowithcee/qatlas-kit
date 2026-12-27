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

// newSource writes files, given by their path with /, into a folder.
func newSource(t *testing.T, files map[string]string) *Source {
	t.Helper()
	s, err := NewSource(filepath.Join(t.TempDir(), "source"))
	if err != nil {
		t.Fatal(err)
	}
	for at, text := range files {
		if err := os.MkdirAll(filepath.Dir(s.file(at)), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(s.file(at), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

// load returns what s holds, with the IDs and the problems as text.
func load(t *testing.T, s *Source) (c Contents, ids, problems string) {
	t.Helper()
	c, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, sn := range c.Snippets {
		ids += sn.ID + ";"
	}
	for _, p := range c.Problems {
		problems += p.Path + ": " + p.Err.Error() + "\n"
	}
	return c, ids, problems
}

// symlink makes a link at name, where the system lets this user make one.
func symlink(t *testing.T, target, name string) {
	t.Helper()
	if err := os.Symlink(target, name); err != nil {
		if runtime.GOOS == "windows" {
			t.Skip("the system lets this user make no links")
		}
		t.Fatal(err)
	}
}

const fullSnippet = `# about it
name: Release install
kind: command
text: |
  curl -fsSL https://example.com/{{project}}/v{{version}}/install.sh | sh
  echo "done"
tags: [release, install]
os: [linux, macos]
shell: sh
variables:
  version:
    comment: without v, such as 0.30
    default: 0.30
    choices: [0.30, 0.2.0, 2026-01-02]
  project:
replaces: other/release-install
confirm: true
files: "*.log"
keys: {viewer: l}
translations: {de: {name: anders}}
`

func TestSourceReadsEveryField(t *testing.T) {
	s := newSource(t, map[string]string{SourceFile: "version: 1\nname: My snippets\nother: 5\n", "snippets/work/release.yaml": fullSnippet})
	c, _, problems := load(t, s)
	if c.Name != "My snippets" || len(c.Snippets) != 1 || problems != "" {
		t.Fatalf("got %+v", c)
	}
	want := Snippet{
		Name: "Release install", Kind: KindCommand,
		Command: "curl -fsSL https://example.com/{{project}}/v{{version}}/install.sh | sh\necho \"done\"\n",
		Tags:    []string{"release", "install"}, OS: []string{OSLinux, OSMacOS}, Shell: ShellSh,
		Variables: map[string]Variable{
			"version": {Comment: "without v, such as 0.30", Default: "0.30", Choices: []string{"0.30", "0.2.0", "2026-01-02"}}, "project": {},
		},
		Replaces: "other/release-install", Confirm: true, Files: "*.log", Keys: map[string]string{"viewer": "l"},
		Translations: map[string]Translation{"de": {Name: "anders"}},
	}
	got := c.Snippets[0]
	if got.ID != "work/release" || got.Revision == "" || !reflect.DeepEqual(got.Snippet, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
	// A snippet written and read again is the same.
	node, err := entryNode(want)
	if err != nil {
		t.Fatal(err)
	}
	data, err := encode(node)
	if err != nil {
		t.Fatal(err)
	}
	if again, _, err := parseSnippet("x", data); err != nil || !reflect.DeepEqual(again, want) {
		t.Errorf("got %+v %v from\n%s", again, err, data)
	}
}

func TestSourceWithoutFiles(t *testing.T) {
	for _, files := range []map[string]string{nil, {SourceFile: ""}, {SourceFile: "version: 1\n"}, {"README.md": "x"}} {
		if c, ids, problems := load(t, newSource(t, files)); c.Name != "" || ids != "" || problems != "" {
			t.Errorf("%v: got %+v", files, c)
		}
	}
	// Without its own file a source has version 1. Two snippets may share a name.
	_, ids, problems := load(t, newSource(t, map[string]string{
		"snippets/a.yaml": "name: x\ntext: ls\n", "snippets/b/a.yaml": "name: x\ntext: Don't\nkind: text\n",
		"snippets/README.md": "no snippet", "snippets/.hidden.yaml": "[", "snippets/.git/x.yaml": "[", "snippets/a.yaml.lock": "",
	}))
	if ids != "a;b/a;" || problems != "" {
		t.Errorf("got %s %s", ids, problems)
	}
}

func TestDamagedFileLeavesTheOthers(t *testing.T) {
	bad := map[string]struct {
		text   string
		line   int
		reason string
	}{
		"syntax":    {"name: a\ntext: [x\n", 0, "did not find"},
		"empty":     {"", 0, "name must not be empty"},
		"list":      {"- a\n", 1, "keys with values"},
		"two":       {"name: a\ntext: b\n---\nname: c\n", 0, "more than one"},
		"alias":     {"name: &x a\ntext: *x\n", 2, "aliases"},
		"no-text":   {"name: a\ncommand: ls\n", 1, "text must not be empty"},
		"kind":      {"name: a\ntext: b\nkind: script\n", 3, "kind must be"},
		"shell":     {"name: a\ntext: b\nshell: fish\n", 3, "shell must be"},
		"text":      {"name: a\ntext: b\nkind: text\nshell: sh\n", 4, "a text has no shell"},
		"os":        {"name: a\ntext: b\nos: [linux, darwin]\n", 3, "os must list"},
		"name":      {"name: \"a\\nb\"\ntext: b\n", 1, "control characters"},
		"tag":       {"name: a\ntext: b\ntags: [\"a\\tb\"]\n", 3, "control characters"},
		"escape":    {"name: a\ntext: \"b\\e[2J\"\n", 2, "other than line breaks"},
		"return":    {"name: a\ntext: \"b\\r\\n\"\n", 2, "other than line breaks"},
		"replaces":  {"name: a\ntext: b\nreplaces: \"a\\nb\"\n", 3, "control characters"},
		"variable":  {"name: a\ntext: b\nvariables: {a b: {}}\n", 3, "must have only letters"},
		"default":   {"name: a\ntext: b\nvariables:\n  a: {default: \"\\e\"}\n", 4, "other than line breaks"},
		"variables": {"name: a\ntext: b\nvariables: [a]\n", 3, ""},
		"binary":    {"name: a\ntext: !!binary gICA\n", 2, "control characters"},
		"long":      {"name: a\ntext: " + strings.Repeat("b", maxFileSize) + "\n", 0, "larger than 64 KiB"},
	}
	files := map[string]string{"snippets/good.yaml": "name: a\ntext: ls\n", "snippets/upper.YAML": "name: a\ntext: b\n", "snippets/short.yml": "name: a\ntext: b\n"}
	for name, tc := range bad {
		files["snippets/bad/"+name+".yaml"] = tc.text
	}
	s := newSource(t, files)
	c, ids, problems := load(t, s)
	if ids != "good;" || len(c.Problems) != len(bad)+2 || strings.Count(problems, "must end with .yaml") != 2 {
		t.Errorf("got %s\n%s", ids, problems)
	}
	for _, p := range c.Problems {
		tc, ok := bad[strings.TrimSuffix(strings.TrimPrefix(p.Path, "snippets/bad/"), ".yaml")]
		var fe *FormatError
		if !ok || !strings.Contains(p.Err.Error(), tc.reason) {
			if ok {
				t.Errorf("%s: %v", p.Path, p.Err)
			}
			continue
		}
		if errors.As(p.Err, &fe) != !strings.Contains(p.Path, "long") || fe != nil && (tc.line != 0 && fe.Line != tc.line || fe.Path != s.file(p.Path)) {
			t.Errorf("%s: %v, want line %d", p.Path, p.Err, tc.line)
		}
	}
}

func TestSourceHead(t *testing.T) {
	files := map[string]string{"snippets/a.yaml": "name: a\ntext: ls\n"}
	files[SourceFile] = "version: 2\nname: {de: x}\n"
	var newer *NewerError
	if c, err := newSource(t, files).Load(); !errors.As(err, &newer) || newer.Found != 2 || !reflect.DeepEqual(c, Contents{}) {
		t.Errorf("newer: got %+v %v", c, err)
	}
	// Without a version nobody knows how to read the rest.
	for _, text := range []string{"version: x\n", "version: 1\n<<<<<<< HEAD\n", "- a\n", "version: 1\n" + strings.Repeat("#", maxFileSize)} {
		files[SourceFile] = text
		if c, err := newSource(t, files).Load(); err == nil || !reflect.DeepEqual(c, Contents{}) || !strings.Contains(err.Error(), SourceFile) {
			t.Errorf("%.20q: got %+v %v", text, c, err)
		}
	}
	for _, text := range []string{"version: 1\nname: \"a\\e\"\n", "name: [a]\n"} {
		files[SourceFile] = text
		if c, ids, problems := load(t, newSource(t, files)); ids != "a;" || c.Name != "" || !strings.HasPrefix(problems, SourceFile+": ") {
			t.Errorf("%q: got %+v", text, c)
		}
	}
}

func TestSourceFollowsNoLinks(t *testing.T) {
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "x.yaml"), []byte("name: secret\ntext: ls\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := func(s *Source, target, at string) {
		t.Helper()
		symlink(t, target, s.file(at))
	}
	s := newSource(t, map[string]string{"snippets/a.yaml": "name: a\ntext: ls\n"})
	link(s, filepath.Join(outside, "x.yaml"), "snippets/file.yaml")
	link(s, outside, "snippets/folder")
	link(s, "a.yaml", "snippets/inside.yaml")
	link(s, "nowhere", "snippets/dangling.yaml")
	if _, ids, problems := load(t, s); ids != "a;" || strings.Count(problems, "links are not followed") != 4 {
		t.Errorf("got %s\n%s", ids, problems)
	}
	s = newSource(t, map[string]string{"README.md": ""})
	link(s, outside, "snippets")
	if _, ids, problems := load(t, s); ids != "" || !strings.Contains(problems, "links are not followed") {
		t.Errorf("folder of the snippets: got %s\n%s", ids, problems)
	}
	s = newSource(t, map[string]string{"snippets/a.yaml": "name: a\ntext: ls\n"})
	link(s, filepath.Join(outside, "x.yaml"), SourceFile)
	if _, err := s.Load(); err == nil {
		t.Error("the link of the source file was read")
	}
	// The folder itself comes from the application and may be a link.
	s = newSource(t, map[string]string{"snippets/a.yaml": "name: a\ntext: ls\n"})
	through, _ := NewSource(filepath.Join(outside, "source"))
	if err := os.Symlink(s.Dir(), through.Dir()); err != nil {
		t.Fatal(err)
	}
	if _, ids, _ := load(t, through); ids != "a;" {
		t.Errorf("got %s", ids)
	}
}

func TestSourceNamesForEverySystem(t *testing.T) {
	const text = "name: a\ntext: ls\n"
	files := map[string]string{"snippets/a.yaml": text, "snippets/com0.yaml": text}
	want := 0
	if runtime.GOOS != "windows" {
		for _, at := range []string{"con.yaml", "aux.x.yaml", "a?.yaml", "a..yaml", "a .yaml", `a\b.yaml`, "nul/a.yaml", "b./a.yaml"} {
			files["snippets/"+at] = text
			want++
		}
	}
	files["snippets/"+strings.Repeat("a", maxPart+1)+".yaml"] = text
	files["snippets/"+strings.Repeat("d/", maxDepth)+"ok.yaml"] = text
	files["snippets/"+strings.Repeat("e/", maxDepth+1)+"deep.yaml"] = text
	c, ids, problems := load(t, newSource(t, files))
	if ids != "a;com0;"+strings.Repeat("d/", maxDepth)+"ok;" || len(c.Problems) != want+2 {
		t.Errorf("got %s\n%s", ids, problems)
	}
}

func TestSourceIDsThatDifferInCase(t *testing.T) {
	s := newSource(t, map[string]string{"snippets/a.yaml": "name: small\ntext: ls\n"})
	if _, err := os.Stat(s.file("snippets/A.yaml")); err == nil {
		t.Skip("the file system does not tell capital letters from small ones")
	}
	write := func(text string) {
		if err := os.WriteFile(s.file("snippets/A.yaml"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("name: capital\ntext: ls\n")
	if _, ids, problems := load(t, s); ids != "A;" || !strings.Contains(problems, `snippets/a.yaml: the ID is the same as "A"`) {
		t.Errorf("got %s\n%s", ids, problems)
	}
	// A damaged file takes no other with it.
	write("name: [")
	if _, ids, problems := load(t, s); ids != "a;" || !strings.HasPrefix(problems, "snippets/A.yaml: ") {
		t.Errorf("got %s\n%s", ids, problems)
	}
}

func TestSourceLimitOfFiles(t *testing.T) {
	s := newSource(t, map[string]string{"snippets/x.yaml": "name: a\ntext: ls\n"})
	for i := range maxEntries {
		if err := os.WriteFile(s.file(fmt.Sprintf("snippets/%d.txt", i)), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, problems := load(t, s); !strings.Contains(problems, "more than 5000 files and folders") {
		t.Errorf("got %s", problems)
	}
}

func TestSourceRevisionNamesTheContent(t *testing.T) {
	s := newSource(t, map[string]string{"snippets/a.yaml": "name: a\ntext: ls\n"})
	first, _, _ := load(t, s)
	f, err := New(s.file("snippets/a.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	// It is the revision configfile gives, so a change can be based on it.
	if _, rev, err := f.disk.Snapshot(); err != nil || rev != first.Snippets[0].Revision {
		t.Errorf("got %q %v, want %q", rev, err, first.Snippets[0].Revision)
	}
	if err := os.WriteFile(s.file("snippets/a.yaml"), []byte("name: a\ntext: pwd\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if again, _, _ := load(t, s); again.Snippets[0].Revision == first.Snippets[0].Revision {
		t.Error("a change kept the revision")
	}
}

func TestFileRefusesWhatNeedsASource(t *testing.T) {
	for _, s := range []Snippet{
		{Name: "a", Command: "ls", Kind: KindText}, {Name: "a", Command: "ls", OS: []string{OSLinux}}, {Name: "a", Command: "ls", Replaces: "x/y"},
		{Name: "a", Command: "ls", Variables: map[string]Variable{"x": {}}},
	} {
		f := newFile(t, "")
		if err := f.Apply(Add(s)); err == nil {
			t.Errorf("accepted %+v", s)
		}
	}
	// In a file these keys stay unknown, so they are kept and no reason to refuse it.
	f := newFile(t, "snippets:\n  - name: a\n    command: ls\n    os: 5\n")
	if err := f.Apply(Change("a", func(s *Snippet) error { s.Command = "pwd"; return nil })); err != nil || !strings.Contains(read(t, f), "os: 5") {
		t.Errorf("got %v\n%s", err, read(t, f))
	}
}
