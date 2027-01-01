package snippets

import (
	"maps"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func TestDialectOf(t *testing.T) {
	for _, tc := range []struct {
		s    Snippet
		want string
	}{
		{Snippet{}, ""}, {Snippet{Dialect: DialectBash}, DialectBash}, {Snippet{Dialect: DialectZsh, Shell: ShellSh}, DialectZsh}, {Snippet{Dialect: "fish"}, ""},
		{Snippet{Dialect: DialectBash, Shell: ShellPowerShell}, ""}, {Snippet{Dialect: DialectBash, Kind: KindText}, ""},
	} {
		if got := tc.s.DialectOf(); got != tc.want {
			t.Errorf("%+v: got %q", tc.s, got)
		}
		if tc.s.Shell == "" && tc.s.ShellOf() != ShellSh {
			t.Errorf("%+v is for %q", tc.s, tc.s.ShellOf())
		}
	}
}

func TestDialectIsWrittenAndReadAgain(t *testing.T) {
	s := newSource(t, nil)
	got, err := s.Add(Snippet{Name: "a", Command: "ls", Dialect: DialectBash})
	if err != nil || content(t, s, "a") != "name: a\ntext: ls\ndialect: bash\n" || !reflect.DeepEqual(got, stored(t, s, "a")) {
		t.Fatalf("got %+v %v\n%s", got, err, content(t, s, "a"))
	}
	got.Dialect = DialectZsh
	if got, err = s.Change("a", got.Revision, got.Snippet); err != nil || !strings.Contains(content(t, s, "a"), "dialect: zsh\n") {
		t.Errorf("got %v\n%s", err, content(t, s, "a"))
	}
	own := newSource(t, nil)
	if version, err := own.AddVersion(s, "a", got.Revision, got.Snippet); err != nil || version.Dialect != DialectZsh {
		t.Errorf("got %+v %v", version, err)
	}
	got.Dialect = ""
	if _, err = s.Change("a", got.Revision, got.Snippet); err != nil || content(t, s, "a") != "name: a\ntext: ls\n" {
		t.Errorf("got %v\n%s", err, content(t, s, "a"))
	}
}

// A value of a later version means no dialect. It damages nothing and stays until another one takes its place.
func TestUnknownDialectIsKept(t *testing.T) {
	for _, value := range []string{"fish", "5", "[bash, fish] # both", "{min: 5}"} {
		file := "name: a\ntext: ls )\ndialect: " + value + "\n"
		s := newSource(t, map[string]string{"snippets/a.yaml": file})
		a := stored(t, s, "a")
		if a.DialectOf() != "" {
			t.Errorf("%s: got %q", value, a.DialectOf())
		}
		a.Name = "b"
		a, err := s.Change("a", a.Revision, a.Snippet)
		if want := strings.Replace(file, "name: a", "name: b", 1); err != nil || content(t, s, "a") != want {
			t.Errorf("%s: got %v\n%s", value, err, content(t, s, "a"))
		}
		a.Dialect = DialectBash
		if a, err = s.Change("a", a.Revision, a.Snippet); err != nil || a.DialectOf() != DialectBash || strings.Contains(content(t, s, "a"), "fish") {
			t.Errorf("%s: got %v\n%s", value, err, content(t, s, "a"))
		}

		f := newFile(t, "snippets:\n  - name: a\n    command: ls\n    dialect: "+value+"\n")
		if err := f.Apply(Change("a", func(s *Snippet) error { s.Command = "pwd"; return nil })); err != nil || !strings.Contains(read(t, f), "dialect: "+value+"\n") {
			t.Errorf("%s: got %v\n%s", value, err, read(t, f))
		}
	}
}

// A program from before the key shares the folder. It knows neither the key nor another value of shell, so the file has
// to be a snippet for sh to it, and the key is one of those it keeps.
func TestDialectSuitsOlderPrograms(t *testing.T) {
	s := newSource(t, nil)
	sn := Snippet{Name: "a", Command: "[[ -f x ]]", Dialect: DialectBash}
	if _, err := s.Add(sn); err != nil {
		t.Fatal(err)
	}
	var file struct {
		Name, Text, Dialect string
	}
	dec := yaml.NewDecoder(strings.NewReader(content(t, s, "a")))
	dec.KnownFields(true)
	if err := dec.Decode(&file); err != nil || file.Dialect != DialectBash {
		t.Fatalf("got %+v %v", file, err)
	}
	older := maps.Clone(inSource)
	delete(older, dialectKey)
	doc, err := document("a", []byte(content(t, s, "a")), 0)
	if err != nil {
		t.Fatal(err)
	}
	sn.Dialect = ""
	old := fieldsNode(sn).Node
	sn.Name = "b"
	merge(doc.Content[0], old, fieldsNode(sn).Node, older)
	if data, err := encode(doc); err != nil || string(data) != "name: b\ntext: '[[ -f x ]]'\ndialect: bash\n" {
		t.Errorf("got %v\n%s", err, data)
	}
}

// What an older program did to the kind or the shell leaves the key behind, which is no damage.
func TestDialectBesideAnotherShell(t *testing.T) {
	_, ids, problems := load(t, newSource(t, map[string]string{
		"snippets/a.yaml": "name: a\ntext: ls\nshell: powershell\ndialect: bash\n", "snippets/b.yaml": "name: b\ntext: ls\nkind: text\ndialect: bash\n",
		"snippets/c.yaml": "name: c\ntext: ls\nshell: bash\n",
	}))
	if ids != "a;b;" || !strings.Contains(problems, "shell must be") {
		t.Errorf("got %s\n%s", ids, problems)
	}
}

func TestImportTakesTheDialect(t *testing.T) {
	old := newFile(t, "snippets:\n  - name: a\n    command: ls\n    shell: sh\n    dialect: zsh\n")
	s := newSource(t, nil)
	got, err := s.Import(old, filepath.Join(t.TempDir(), "done.yaml"))
	if err != nil || len(got) != 1 || got[0].Dialect != DialectZsh || content(t, s, "a") != "name: a\ntext: ls\nshell: sh\ndialect: zsh\n" {
		t.Errorf("got %+v %v", got, err)
	}
}
