package snippetsync

import (
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/snippets"
)

// tree is a state by paths. A content that begins with a mode and a colon has that mode.
type tree map[string]string

// merged merges three states without Git, both ways round.
func merged(t *testing.T, base, mine, other tree, limited bool) (tree, error) {
	t.Helper()
	blobs := map[string][]byte{}
	state := func(from tree) map[string]file {
		out := map[string]file{}
		for at, content := range from {
			f := file{mode: modeFile, path: at}
			if mode, rest, ok := strings.Cut(content, ":"); ok && len(mode) == len(modeFile) {
				f.mode, content = mode, rest
			}
			f.id, f.size = blobID([]byte(content), 40), int64(len(content))
			blobs[f.id] = []byte(content)
			out[at] = f
		}
		return out
	}
	run := func(mine, other tree) (tree, error) {
		m := &merging{limited: limited, contents: map[string][]byte{}, made: map[string]bool{}, read: func(ids []string, each func(string, []byte)) error {
			for _, id := range ids {
				each(id, blobs[id])
			}
			return nil
		}}
		files, err := m.merge(state(base), state(mine), state(other))
		out := tree{}
		for at, f := range files {
			content, known := blobs[f.id]
			if m.made[f.id] {
				content, known = m.contents[f.id], true
			}
			if !known || f.path != at || f.size != int64(len(content)) {
				t.Errorf("%s: %+v", at, f)
			}
			out[at] = string(content)
			if f.mode != modeFile {
				out[at] = f.mode + ":" + out[at]
			}
		}
		return out, err
	}
	one, errOne := run(mine, other)
	two, errTwo := run(other, mine)
	if !limited && !maps.Equal(one, two) {
		t.Errorf("the other device gets\n%q, %v\nand not\n%q, %v", two, errTwo, one, errOne)
	}
	return one, errOne
}

// snippet is the file of a snippet with a comment that has to stay.
func snippet(name, text string) string {
	return "# by hand\nname: " + name + "\ntext: " + text + "\n"
}

// ordered returns two contents, first the one that keeps the place.
func ordered(a, b string) (first, last string) {
	if blobID([]byte(b), 40) < blobID([]byte(a), 40) {
		return b, a
	}
	return a, b
}

func TestMergeRules(t *testing.T) {
	const at, second = "snippets/a.yaml", "snippets/a-2.yaml"
	x, y := ordered(snippet("X", "echo x"), snippet("Y", "echo y"))
	marked := func(content string, n int) string {
		mark := fmt.Sprintf(" (%d)", n)
		return strings.NewReplacer("name: X", "name: X"+mark, "name: Y", "name: Y"+mark).Replace(content)
	}
	s1, s2 := ordered("echo 1\r\n", "echo 2")
	d1, d2 := ordered("name: [\n", "text: \xff")
	n1, n2 := ordered("one", "two")
	old, later := snippet("X", "echo old"), snippet("X", "echo new")
	for name, test := range map[string]struct{ base, mine, other, want tree }{
		"changed on one side":     {tree{at: old, "note": "1"}, tree{at: x, "note": "1"}, tree{at: old, "note": "2"}, tree{at: x, "note": "2"}},
		"new on each side":        {nil, tree{at: x}, tree{"snippets/b.yaml": y}, tree{at: x, "snippets/b.yaml": y}},
		"the same on both":        {tree{at: old}, tree{at: x, "b": "1"}, tree{at: x, "b": "1"}, tree{at: x, "b": "1"}},
		"deleted on one side":     {tree{at: old, "b": "1"}, tree{"b": "1"}, tree{at: old, "b": "1"}, tree{"b": "1"}},
		"deleted against changed": {tree{at: old, "scripts/s": "1", "scripts/s.yaml": "args: a"}, tree{at: x}, tree{"scripts/s": "2"}, tree{at: x, "scripts/s": "2"}},
		"changed on both":         {tree{at: old}, tree{at: x}, tree{at: y}, tree{at: x, second: marked(y, 2)}},
		"made on both":            {nil, tree{at: x}, tree{at: y}, tree{at: x, second: marked(y, 2)}},
		"with the ID in use": {nil, tree{at: x, "snippets/A-2.yaml": old}, tree{at: y, "snippets/a-3.yaml/x": "1"},
			tree{at: x, "snippets/A-2.yaml": old, "snippets/a-3.yaml/x": "1", "snippets/a-4.yaml": marked(y, 4)}},
		"kept beside before":    {nil, tree{at: x, second: marked(y, 2)}, tree{at: y}, tree{at: x, second: marked(y, 2)}},
		"damaged on one side":   {nil, tree{at: y}, tree{at: d1}, tree{at: y, second: d1}},
		"damaged on both sides": {nil, tree{at: d1}, tree{at: d2}, tree{at: d1, second: d2}},
		"scripts": {tree{"scripts/a/db.sh": "0"}, tree{"scripts/a/db.sh": s1}, tree{"scripts/a/db.sh": s2, "scripts/a/db.sh.yaml": "name: DB\nargs: x\n"},
			tree{"scripts/a/db.sh": s1, "scripts/a/db-2.sh": s2, "scripts/a/db-2.sh.yaml": "name: DB (2)\nargs: x\n"}},
		// The metadata may say that the script asks first, so they are not mixed.
		"script against its metadata": {tree{"scripts/s": s1, "scripts/s.yaml": "args: a\n"}, tree{"scripts/s": s2, "scripts/s.yaml": "args: a\n"}, tree{"scripts/s": s1, "scripts/s.yaml": "args: b\n"},
			tree{"scripts/s": s1, "scripts/s.yaml": "args: b\n", "scripts/s-2": s2, "scripts/s-2.yaml": "args: a\n"}},
		"metadata of nothing": {nil, tree{"scripts/s-2": "1", "scripts/s.yaml": n1}, tree{"scripts/s.yaml": n2}, tree{"scripts/s-2": "1", "scripts/s.yaml": n1, "scripts/s-3.yaml": n2}},
		"another file":        {tree{"AGENTS.md": "0"}, tree{"AGENTS.md": n1, ".env": n2}, tree{"AGENTS.md": n2, ".env": n1}, tree{"AGENTS.md": n1, "AGENTS-2.md": n2, ".env": n1, ".env-2": n2}},
		"only the mode": {tree{"scripts/s": "1", "scripts/t": "1", "u": modeProgram + ":1"}, tree{"scripts/s": modeProgram + ":1", "scripts/t": "2", "u": "1"},
			tree{"scripts/s": "2", "scripts/t": modeProgram + ":1", "u": modeProgram + ":2"}, tree{"scripts/s": modeProgram + ":2", "scripts/t": modeProgram + ":2", "u": "2"}},
		"a link":              {nil, tree{"l": modeLink + ":a"}, tree{"l": "a"}, tree{"l": "a", "l-2": modeLink + ":a"}},
		"a file and a folder": {nil, tree{"n.txt": "1", "snippets/a/b.yaml": x}, tree{"n.txt/b": "2", "snippets/a": "3"}, tree{"n-2.txt": "1", "n.txt/b": "2", "snippets/a/b.yaml": x, "snippets/a-2": "3"}},
		// The other device merged while this one went on.
		"settled, then changed again": {tree{at: x}, tree{at: later}, tree{at: y, second: marked(x, 2)}, tree{at: y, second: marked(later, 2)}},
		"the source, newer version":   {tree{snippets.SourceFile: "version: 2"}, tree{snippets.SourceFile: "version: 1"}, tree{snippets.SourceFile: "version: 2"}, tree{snippets.SourceFile: "version: 2"}},
		"the source, one name":        {nil, tree{snippets.SourceFile: "version: 1\n"}, tree{snippets.SourceFile: "name: A\n"}, tree{snippets.SourceFile: "name: A\n"}},
		"the source, deleted":         {tree{snippets.SourceFile: "version: 1\n"}, tree{"a": "1"}, tree{snippets.SourceFile: "version: 1\n", "a": "1"}, tree{"a": "1"}},
		"the source, damaged version": {nil, tree{snippets.SourceFile: "version: 1\n"}, tree{snippets.SourceFile: "version: x\n"}, tree{snippets.SourceFile: "version: x\n"}},
	} {
		if got, err := merged(t, test.base, test.mine, test.other, false); err != nil || !maps.Equal(got, test.want) {
			t.Errorf("%s: %v\n%q\nnot\n%q", name, err, got, test.want)
		}
	}
	a, b := "name: A\n", "name: B\n"
	got, err := merged(t, nil, tree{snippets.SourceFile: a}, tree{snippets.SourceFile: b}, false)
	if err != nil || len(got) != 1 || got[snippets.SourceFile] != a && got[snippets.SourceFile] != b {
		t.Errorf("%q, %v", got, err)
	}
}

func TestSecondVersionHasItsNumberInEveryLanguage(t *testing.T) {
	const names = "translations:\n  de:\n    name: Sichern\n  fr:\n    text: x\n"
	numbered := strings.Replace(names, "Sichern", "Sichern (2)", 1)
	a, b := ordered(snippet("X", "echo x")+names, snippet("X", "echo y")+names)
	c, d := ordered("echo 1", "echo 2")
	got, err := merged(t, nil, tree{"snippets/a.yaml": a, "scripts/s": c, "scripts/s.yaml": names}, tree{"snippets/a.yaml": b, "scripts/s": d, "scripts/s.yaml": names}, false)
	if err != nil || got["snippets/a-2.yaml"] != strings.NewReplacer("name: X", "name: X (2)", names, numbered).Replace(b) || got["scripts/s-2.yaml"] != numbered {
		t.Errorf("%q, %v", got, err)
	}
}

// Each version of a snippet goes on with the script it was written with.
func TestReferencesAfterAMerge(t *testing.T) {
	const script = "scripts/s.sh"
	first, second := ordered("1", "2")
	refers := func(name, to string) string { return snippet(name, "run {{script:"+to+"}} x") }
	base := tree{script: "0", "snippets/same.yaml": refers("s", "s.sh"), "snippets/both.yaml": refers("b", "s.sh")}
	mine := tree{script: first, "snippets/same.yaml": refers("s", "s.sh"), "snippets/both.yaml": refers("b1", "s.sh"), "snippets/one.yaml": refers("one", "s.sh")}
	other := tree{script: second, "snippets/same.yaml": refers("s", "s.sh"), "snippets/both.yaml": refers("b2", "s.sh"), "snippets/two.yaml": refers("two", "s.sh"), "snippets/other.yaml": refers("o", "t.sh")}
	got, err := merged(t, base, mine, other, false)
	if err != nil || got[script] != first || got["scripts/s-2.sh"] != second {
		t.Fatalf("%q, %v", got, err)
	}
	for at, want := range map[string]string{"same": refers("s", "s.sh"), "one": refers("one", "s.sh"), "two": refers("two", "s-2.sh"), "other": refers("o", "t.sh")} {
		if got["snippets/"+at+".yaml"] != want {
			t.Errorf("%s: %q", at, got["snippets/"+at+".yaml"])
		}
	}
	for _, at := range []string{"both", "both-2"} {
		content := got["snippets/"+at+".yaml"]
		if strings.Contains(content, "b1") != strings.Contains(content, "script:s.sh") || strings.Contains(content, "b2") != strings.Contains(content, "script:s-2.sh") {
			t.Errorf("%s: %q", at, content)
		}
	}
	// A folder takes the path of the script, so nobody has it there any more.
	got, err = merged(t, tree{"snippets/same.yaml": refers("s", "s.sh")}, tree{script: "1", "snippets/same.yaml": refers("s", "s.sh")},
		tree{script + "/x": "2", "snippets/same.yaml": refers("s", "s.sh")}, false)
	if err != nil || got["scripts/s-2.sh"] != "1" || got["snippets/same.yaml"] != refers("s", "s-2.sh") {
		t.Errorf("%q, %v", got, err)
	}
}

func TestMergeOfALimitedSource(t *testing.T) {
	base := tree{"README.md": "0", "gone": "0", "snippets/a.yaml": "0"}
	mine := tree{"README.md": "mine", "gone": "0", "extra": "mine", "snippets/a.yaml": "1", "scripts/readme": "1"}
	other := tree{"README.md": "2", "snippets/a.yaml": "2", "scripts/readme": "2", "scripts/x.md": "2"}
	got, err := merged(t, base, mine, other, true)
	if want := []string{"README.md", "scripts/readme", "scripts/readme-2", "scripts/x.md", "snippets/a-2.yaml", "snippets/a.yaml"}; err != nil ||
		!slices.Equal(slices.Sorted(maps.Keys(got)), want) || got["README.md"] != "2" {
		t.Errorf("%q, %v", got, err)
	}
	for _, other := range []tree{{"snippets": "a file"}, {snippets.SourceFile + "/x": "1"}} {
		if got, err := merged(t, nil, tree{"snippets/a.yaml": "1", snippets.SourceFile: "version: 1"}, other, true); !errors.Is(err, ErrDiverged) {
			t.Errorf("%q, %v", got, err)
		}
	}
}

func TestSecondName(t *testing.T) {
	long := strings.Repeat("ä", 100)
	for at, want := range map[string]string{
		"snippets/x/a.yaml": "snippets/x/a-2.yaml", "scripts/run": "scripts/run-2", "a.tar.gz": "a.tar-2.gz", ".gitattributes": ".gitattributes-2",
		"snippets/aux.yaml": "snippets/aux-2.yaml", "scripts/aux.x.sh": "scripts/file-2.sh", "scripts/a?b.sh": "scripts/file-2.sh", "a:b/c.txt": "file-2.txt",
		"snippets/con/a.yaml": "snippets/file-2.yaml", "x. ": "file-2", "a\xff": "file-2", "snippets/" + long + ".yaml": "snippets/" + strings.Repeat("ä", 76) + "-2.yaml",
		"a." + long: "a." + strings.Repeat("ä", 78) + "-2",
	} {
		if got := secondName(at, 2, false); got != want {
			t.Errorf("%q: %q", at, got)
		}
	}
	for _, at := range []string{"scripts/x.md", "scripts/.env", "snippets/" + long + long + ".yaml"} {
		if got := secondName(at, 12, true); nameProblem(got, true, "darwin")+nameProblem(got, true, "windows") != "" {
			t.Errorf("%q: %q", at, got)
		}
	}
}

// Whatever happens on two devices, no change is lost, and both get the same tree, which Git can hold.
func TestAnyMerge(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	places := []string{"snippets/a.yaml", "snippets/a-2.yaml", "snippets/a.yaml/b.yaml", "scripts/s.sh", "scripts/s.sh.yaml", "scripts/s-2.sh", "scripts/s-2.sh.yaml", "scripts/s.sh/x", "n", "n-2", "n/n"}
	count := 0
	change := func(from tree) tree {
		out := maps.Clone(from)
		for range 1 + random.IntN(5) {
			at := places[random.IntN(len(places))]
			if delete(out, at); random.IntN(4) == 0 {
				continue
			}
			for other := range out { // no file has the name of a folder within one state
				if strings.HasPrefix(other, at+"/") || strings.HasPrefix(at, other+"/") {
					delete(out, other)
				}
			}
			count++
			text := fmt.Sprintf("=%d=", count)
			switch {
			case strings.HasPrefix(at, "snippets/") && random.IntN(5) > 0:
				text = snippet("N", "run {{script:s.sh}} "+text)
			case strings.HasSuffix(at, ".sh.yaml"):
				text = "name: M\nargs: " + text + "\n"
			}
			out[at] = text
		}
		return out
	}
	number := func(content string) string { return strings.Split(content, "=")[1] }
	check := func(base, mine, other tree) tree {
		t.Helper()
		got, err := merged(t, base, mine, other, false)
		if err != nil {
			t.Fatal(err)
		}
		all, before := strings.Join(slices.Collect(maps.Values(got)), "\n"), strings.Join(slices.Collect(maps.Values(base)), "\n")
		for _, side := range []tree{mine, other} {
			for at, content := range side {
				if n := "=" + number(content) + "="; !strings.Contains(before, n) && !strings.Contains(all, n) {
					t.Errorf("%s with %s is lost", at, n)
				}
			}
		}
		for at := range got {
			for dir := path.Dir(at); dir != "."; dir = path.Dir(dir) {
				if _, both := got[dir]; both {
					t.Errorf("%s is a file and a folder", dir)
				}
			}
		}
		if t.Failed() {
			t.Fatalf("base  %q\nmine  %q\nother %q\ngot   %q", base, mine, other, got)
		}
		return got
	}
	for range 2000 {
		base := change(tree{})
		mine, other := change(base), change(base)
		got := check(base, mine, other)
		check(mine, change(mine), got) // the first device went on meanwhile
	}
}
