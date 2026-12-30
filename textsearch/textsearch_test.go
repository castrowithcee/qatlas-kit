package textsearch

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/local"
	"github.com/castrowithcee/qatlas-kit/fsys/memfs"
	"github.com/castrowithcee/qatlas-kit/internal/testwait"
)

// without is a host that lacks a program.
type without struct {
	fsys.FS
	program string
}

func (w without) Run(ctx context.Context, c fsys.Command) (int, error) {
	if slices.Contains(c.Args, w.program) {
		return 0, &fsys.Error{Op: fsys.OpRun, Path: w.program, Kind: fsys.ErrNotExist}
	}
	return w.FS.Run(ctx, c)
}

func device(t *testing.T) fsys.FS {
	t.Helper()
	f, err := local.New(local.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// runs says whether this device has a program.
func runs(t *testing.T, program string) bool {
	t.Helper()
	code, err := device(t).Run(t.Context(), fsys.Command{Args: []string{program, "--version"}})
	return err == nil && code == 0
}

// ways are the three ways to search the same folder. One that this device lacks is left out.
func ways(t *testing.T, root string) map[string]Tree {
	t.Helper()
	f := device(t)
	out := map[string]Tree{"": {Files: f, Root: root}}
	if runtime.GOOS == "windows" {
		return out
	}
	for name, tree := range map[string]Tree{"grep": {Files: f, Root: root, UseGrep: true}, "rg": {Files: f, Root: root, UseRg: true}} {
		if !runs(t, name) {
			t.Logf("no %s on this device", name)
			continue
		}
		out[name] = tree
	}
	return out
}

// usedAs says whether the search went the way of that name. The grep of other systems may not find the same, and then
// the package reads itself.
func usedAs(st Status, name string) bool {
	return st.Tool == name || name == "grep" && st.Tool == "" && runtime.GOOS != "linux"
}

func lookFor(t *testing.T, tree Tree, q Query) ([]Match, Status) {
	t.Helper()
	s := Start(t.Context(), tree, q)
	testwait.Until(t, 20*time.Second, "the end of the search", func() bool { _, st := s.Since(0); return st.Done })
	found, st := s.Since(0)
	found = slices.Clone(found)
	slices.SortStableFunc(found, func(a, b Match) int {
		return cmp.Or(strings.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line))
	})
	return found, st
}

// short writes matches as "path:line:text" with the hits in brackets.
func short(found []Match) []string {
	var out []string
	for _, m := range found {
		text, at := "", 0
		for _, h := range m.Hits {
			text += m.Text[at:h[0]] + "[" + m.Text[h[0]:h[1]] + "]"
			at = h[1]
		}
		out = append(out, fmt.Sprintf("%s:%d:%s", m.Path, m.Line, text+m.Text[at:]))
	}
	return out
}

func write(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, text := range files {
		at := fsys.Native("", path.Join(root, name))
		if err := errors.Join(os.MkdirAll(filepath.Dir(at), 0o755), os.WriteFile(at, []byte(text), 0o644)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestEveryWayFindsTheSame(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows takes no such names")
	}
	root := fsys.ParsePath(t.TempDir())
	write(t, root, map[string]string{
		"a.txt":             "one\r\nTwo needle needle\r\nthree",
		"-e":                "a needle\n",
		"b/größe *.md":      "Maß Über $(id) \"quoted\" 'x' needles\n-v needle_x\n",
		"b/line\nbreak.txt": "\n\nneedle",
		"b/zero":            "needle\n\x00",
		"b/empty":           "",
		".hidden":           "needle\n",
		"node_modules/x.js": "needle\n",
		"long":              strings.Repeat("x", maxLine) + "needle\nneedle after\n",
	})
	if err := os.Symlink("a.txt", filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	plain := []string{"-e:1:a [needle]", "a.txt:2:Two [needle] [needle]", "b/größe *.md:1:Maß Über $(id) \"quoted\" 'x' [needle]s",
		"b/größe *.md:2:-v [needle]_x", "b/line\nbreak.txt:3:[needle]", "long:2:[needle] after"}
	for _, c := range []struct {
		q    Query
		want []string
	}{
		{Query{Text: "needle"}, plain},
		{Query{Text: "NEEDLE"}, plain},
		{Query{Text: "NEEDLE", Case: true}, nil},
		{Query{Text: "needle", Word: true}, []string{plain[0], plain[1], plain[4], plain[5]}},
		{Query{Text: "ÜBER"}, []string{"b/größe *.md:1:Maß [Über] $(id) \"quoted\" 'x' needles"}},
		{Query{Text: `$(id) "quoted" 'x'`}, []string{"b/größe *.md:1:Maß Über [$(id) \"quoted\" 'x'] needles"}},
		{Query{Text: "-v"}, []string{"b/größe *.md:2:[-v] needle_x"}},
		{Query{Text: "--"}, nil},
		{Query{Text: "n.e"}, nil},
		{Query{Text: "(two|three)$", Regexp: true}, []string{"a.txt:3:[three]"}},
		{Query{Text: "^-?(a|v) ne+dle", Regexp: true}, []string{"-e:1:[a needle]", "b/größe *.md:2:[-v needle]_x"}},
		{Query{Text: "needle", Names: "*.md, *.txt !a*"}, []string{plain[2], plain[3], plain[4]}},
		{Query{Text: "needle", Names: "b/*.md"}, []string{plain[2], plain[3]}},
	} {
		for name, tree := range ways(t, root) {
			found, st := lookFor(t, tree, c.q)
			if st.Err != nil || !usedAs(st, name) {
				t.Errorf("%+v with %q: %+v", c.q, name, st)
			}
			if got := short(found); !slices.Equal(got, c.want) {
				t.Errorf("%+v with %q gives\n%q, want\n%q", c.q, name, got, c.want)
			}
		}
	}
	for name, tree := range ways(t, root) {
		tree.Hidden, tree.All = true, true
		if found, _ := lookFor(t, tree, Query{Text: "needle"}); len(found) != len(plain)+2 {
			t.Errorf("%q finds %q with hidden and ignored ones", name, short(found))
		}
	}
}

// TestPlaces reads the hits where the matches say they are.
func TestPlaces(t *testing.T) {
	root := fsys.ParsePath(t.TempDir())
	text := "first\r\nä" + strings.Repeat("ö", 500) + " needle " + strings.Repeat("ü", 500) + "\nlast needle"
	write(t, root, map[string]string{"f": text})
	for name, tree := range ways(t, root) {
		found, _ := lookFor(t, tree, Query{Text: "needle"})
		if len(found) != 2 {
			t.Fatalf("%q finds %q", name, short(found))
		}
		for i, m := range found {
			if got := text[m.Start:m.End]; got != "needle" || m.Line != int64(i+2) {
				t.Errorf("%q: match %d in line %d is %q", name, i, m.Line, got)
			}
		}
		if m := found[0]; !m.Skipped || len(m.Text) > around+4 || !strings.Contains(m.Text, "ö needle ü") || strings.ContainsRune(m.Text, '�') {
			t.Errorf("%q: the long line shows as %+v", name, m)
		}
	}
}

func TestWrongExpression(t *testing.T) {
	root := fsys.ParsePath(t.TempDir())
	write(t, root, map[string]string{"f": "x"})
	for name, tree := range ways(t, root) {
		_, st := lookFor(t, tree, Query{Text: "(x", Regexp: true})
		var syntax *SyntaxError
		if !errors.As(st.Err, &syntax) || syntax.Detail == "" {
			t.Errorf("%q: %+v", name, st)
		}
	}
	if err := CheckNames("*.go [a"); err == nil {
		t.Error("a wrong pattern for names passes")
	}
}

func TestUnreadableFiles(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows keeps no such rights")
	}
	if os.Geteuid() == 0 {
		t.Skip("root reads everything")
	}
	root := fsys.ParsePath(t.TempDir())
	write(t, root, map[string]string{"a": "needle", "b": "needle"})
	if err := os.Chmod(filepath.Join(root, "b"), 0); err != nil {
		t.Fatal(err)
	}
	for name, tree := range ways(t, root) {
		if found, st := lookFor(t, tree, Query{Text: "needle"}); len(found) != 1 || st.Unreadable != 1 || st.Err != nil {
			t.Errorf("%q: %q, %+v", name, short(found), st)
		}
	}
}

func TestTooManyMatches(t *testing.T) {
	root := fsys.ParsePath(t.TempDir())
	write(t, root, map[string]string{"a": strings.Repeat("needle\n", maxMatches+5), "b": "needle"})
	for name, tree := range ways(t, root) {
		if found, st := lookFor(t, tree, Query{Text: "needle"}); len(found) != maxMatches || !st.Full || st.Err != nil {
			t.Errorf("%q: %d matches, %+v", name, len(found), st)
		}
	}
}

// TestNoProgramUnlessAsked searches a host that has programs without asking for one.
func TestNoProgramUnlessAsked(t *testing.T) {
	f := memfs.New()
	if err := f.Create(t.Context(), "/home/user/f", 0o644, strings.NewReader("needle")); err != nil {
		t.Fatal(err)
	}
	f.Command = func(_ context.Context, c fsys.Command) (int, error) {
		t.Errorf("started %q", c.Args)
		return 0, nil
	}
	if found, st := lookFor(t, Tree{Files: f, Root: memfs.HomeDir}, Query{Text: "needle"}); len(found) != 1 || st.Err != nil || st.Tool != "" {
		t.Errorf("%q, %+v", short(found), st)
	}
}

func TestWithoutThePrograms(t *testing.T) {
	f := memfs.New()
	if err := f.Create(t.Context(), "/home/user/f", 0o644, strings.NewReader("needle")); err != nil {
		t.Fatal(err)
	}
	tree := Tree{Files: f, Root: memfs.HomeDir, UseRg: true, UseGrep: true}
	for _, lacks := range []bool{false, true} {
		f.Lacks = map[fsys.Capability]bool{fsys.CanRun: lacks}
		if found, st := lookFor(t, tree, Query{Text: "needle"}); len(found) != 1 || st.Err != nil || st.Tool != "" {
			t.Errorf("lacks %v: %q, %+v", lacks, short(found), st)
		}
	}
	if runtime.GOOS == "windows" || !runs(t, "grep") {
		return
	}
	root := fsys.ParsePath(t.TempDir())
	write(t, root, map[string]string{"f": "needle"})
	tree = Tree{Files: without{device(t), "xargs"}, Root: root, UseRg: true, UseGrep: true}
	if found, st := lookFor(t, tree, Query{Text: "needle"}); len(found) != 1 || st.Err != nil || st.Tool != "" {
		t.Errorf("without xargs: %q, %+v", short(found), st)
	}
	tree = Tree{Files: without{device(t), "rg"}, Root: root, UseRg: true, UseGrep: true}
	if found, st := lookFor(t, tree, Query{Text: "needle"}); len(found) != 1 || st.Err != nil || !usedAs(st, "grep") {
		t.Errorf("without rg: %q, %+v", short(found), st)
	}
}

// TestSameTextInEveryWay has the files that programs treat in their own way unless they are told otherwise.
func TestSameTextInEveryWay(t *testing.T) {
	root := fsys.ParsePath(t.TempDir())
	write(t, root, map[string]string{
		// A zero byte far behind the matches.
		"late":  "needle\n" + strings.Repeat("filler line\n", 20_000) + "\x00\nneedle\n",
		"utf16": "\xff\xfen\x00e\x00e\x00d\x00l\x00e\x00\n\x00",
		"bom":   "\xef\xbb\xbfneedle bom\n",
		"crlf":  "one needle\r\nneedle two\r\nlast needle",
		"bad":   "ab\xff needle \xfe\n",
		"uml":   "Über Äpfel\nxÜber\nÜberx\nneedle\u0301\nxx needle x needle\n",
		"sharp": "Straße\nSTRAẞE\nstrasse\n",
		"long":  strings.Repeat("y", 100) + "needle\r\n" + strings.Repeat("y", 94) + "needle\r\n",
	})
	bad := "bad:1:ab\xff [needle] \xfe"
	for _, c := range []struct {
		q    Query
		want []string
	}{
		{Query{Text: "needle", Names: "late utf16"}, nil},
		{Query{Text: "needle", Names: "bom bad"}, []string{bad, "bom:1:\ufeff[needle] bom"}},
		{Query{Text: "^needle", Regexp: true, Names: "bom"}, nil},
		{Query{Text: "needle$", Regexp: true, Names: "crlf"}, []string{"crlf:1:one [needle]", "crlf:3:last [needle]"}},
		{Query{Text: "[$]|two$", Regexp: true, Names: "crlf"}, []string{"crlf:2:needle [two]"}},
		{Query{Text: "über", Word: true, Names: "uml"}, []string{"uml:1:[Über] Äpfel"}},
		{Query{Text: "ÄPFEL", Names: "uml"}, []string{"uml:1:Über [Äpfel]"}},
		// A combining mark is part of a word.
		{Query{Text: "needle", Word: true, Names: "uml"}, []string{"uml:5:xx [needle] x [needle]"}},
		{Query{Text: "x needle", Word: true, Names: "uml"}, []string{"uml:5:xx needle [x needle]"}},
	} {
		for name, tree := range ways(t, root) {
			found, st := lookFor(t, tree, c.q)
			if got := short(found); st.Err != nil || !usedAs(st, name) || !slices.Equal(got, c.want) {
				t.Errorf("%+v with %q gives\n%q, want\n%q, %+v", c.q, name, got, c.want, st)
			}
		}
	}
	for name, tree := range ways(t, root) {
		tree.MaxLine = 100
		found, st := lookFor(t, tree, Query{Text: "needle", Names: "long"})
		if len(found) != 1 || found[0].Line != 2 || st.LongLines != 1 {
			t.Errorf("%q: %q, %+v", name, short(found), st)
		}
		// Not every program knows the large sharp s.
		found, st = lookFor(t, tree, Query{Text: "straße", Names: "sharp"})
		if len(found) != 2 || st.Err != nil || !usedAs(st, name) {
			t.Errorf("%q: %q, %+v", name, short(found), st)
		}
	}
}

// TestLongLineBelowOddName has a name with a line break before a line that is too long for the output of grep.
func TestLongLineBelowOddName(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows takes no such names")
	}
	root := fsys.ParsePath(t.TempDir())
	write(t, root, map[string]string{"a\nb": strings.Repeat("y", maxName+1000) + "needle", "a:1": "needle\r\r\n"})
	for name, tree := range ways(t, root) {
		tree.MaxLine = 100
		found, st := lookFor(t, tree, Query{Text: "needle"})
		if got := short(found); !slices.Equal(got, []string{"a:1:1:[needle]\r"}) || st.LongLines != 1 || st.Err != nil {
			t.Errorf("%q: %q, %+v", name, got, st)
		}
	}
}

func TestLimits(t *testing.T) {
	root := fsys.ParsePath(t.TempDir())
	write(t, root, map[string]string{"big": "needle\n" + strings.Repeat("x", 100), "small": "needle\nneedle\n"})
	for name, tree := range ways(t, root) {
		tree.MaxFileSize = 50
		if found, st := lookFor(t, tree, Query{Text: "needle"}); len(found) != 2 || st.Large != 1 || st.Full || st.Err != nil {
			t.Errorf("%q: %q, %+v", name, short(found), st)
		}
		tree.MaxFileSize, tree.MaxMatches = -1, 3
		if found, st := lookFor(t, tree, Query{Text: "needle"}); len(found) != 3 || st.Large != 0 || st.Full {
			t.Errorf("%q: %q, %+v", name, short(found), st)
		}
		tree.MaxMatches = 1
		s := Start(t.Context(), tree, Query{Text: "needle"})
		testwait.Until(t, 20*time.Second, "the end of the search", func() bool { _, st := s.Since(0); return st.Done })
		if found, st := s.Since(0); len(found) != 1 || !st.Full || st.Err != nil {
			t.Errorf("%q: %q, %+v", name, short(found), st)
		}
		for _, n := range []int{-1, 5} {
			found, _ := s.Since(n)
			if want := max(0, min(1, -n)); len(found) != want {
				t.Errorf("%q: since %d gives %q", name, n, short(found))
			}
		}
	}
}

// TestExpressionsInEveryWay has expressions that programs would read in their own way.
func TestExpressionsInEveryWay(t *testing.T) {
	root := fsys.ParsePath(t.TempDir())
	var signs strings.Builder
	for c := ' '; c <= '~'; c++ {
		signs.WriteString("<" + string(c) + ">\n")
	}
	write(t, root, map[string]string{
		"signs": signs.String(),
		"text":  "a1\r\nab\xff2\n\u0663\nTASK \u212a \u017f\nfoofoo bar\nx\ry\nneedles\nGrün 12\n\r\nb abc\r\r\n",
	})
	for _, c := range []struct {
		text string
		// tool says that a program may have it.
		tool bool
	}{
		{`^a[0-9]$`, true}, {`\d+$`, true}, {`(foo){2} bar`, true}, {`(foo|needle)s?$`, true}, {`[a-z]+k`, true}, {`[k-s]`, true},
		{`^\w+$`, true}, {`grün \d{1,}`, true}, {`^x$|^y`, true}, {`a*?b`, true}, {`needle`, true}, {`$^`, true}, {`abc$|b`, true},
		{`b.2`, false}, {`[^a-z]2`, false}, {`\bfoo`, false}, {`\s`, false}, {`\pN`, false}, {`(?i)TASK`, false}, {`foo|`, false},
		{`[[:punct:]]`, false}, {`\Qa.\E.`, false},
	} {
		for _, q := range []Query{{Text: c.text, Regexp: true}, {Text: c.text, Regexp: true, Case: true, Word: true}} {
			want, st := lookFor(t, Tree{Files: device(t), Root: root}, q)
			if st.Err != nil {
				t.Fatalf("%+v: %v", q, st.Err)
			}
			for name, tree := range ways(t, root) {
				found, st := lookFor(t, tree, q)
				if !slices.Equal(short(found), short(want)) || st.Err != nil {
					t.Errorf("%+v with %q gives\n%q, want\n%q, %+v", q, name, short(found), short(want), st)
				}
				if c.tool && !usedAs(st, name) || !c.tool && c.text != `(?i)TASK` && st.Tool != "" {
					t.Errorf("%+v with %q went the way %q", q, name, st.Tool)
				}
			}
		}
	}
	// Every sign stands for itself.
	for _, c := range " !\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~" {
		for name, tree := range ways(t, root) {
			q := Query{Text: "<" + regexp.QuoteMeta(string(c)) + ">", Regexp: true, Case: true, Names: "signs"}
			if found, st := lookFor(t, tree, q); len(found) != 1 || found[0].Line != int64(c-' '+1) || !usedAs(st, name) {
				t.Errorf("%q with %q: %q, %+v", c, name, short(found), st)
			}
		}
	}
}

func TestStop(t *testing.T) {
	f := memfs.New()
	if err := f.Create(t.Context(), "/home/user/f", 0o644, strings.NewReader("needle")); err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(t.Context())
	f.Before = func(ctx context.Context, op fsys.Op, _ string) error {
		if op == fsys.OpRead {
			stop()
			<-ctx.Done()
		}
		return nil
	}
	s := Start(ctx, Tree{Files: f, Root: memfs.HomeDir}, Query{Text: "needle"})
	testwait.Until(t, 10*time.Second, "the end of the search", func() bool { _, st := s.Since(0); return st.Done })
	if found, st := s.Since(0); len(found) != 0 || !errors.Is(st.Err, context.Canceled) {
		t.Errorf("%v, %+v", found, st)
	}
}

func TestSplitter(t *testing.T) {
	type line struct {
		number, off int64
		text        string
	}
	const text = "a\n\nlonger than five\r\nfive5\n12345\r\nend"
	want := []line{{1, 0, "a"}, {2, 2, ""}, {4, 21, "five5"}, {6, 34, "end"}}
	for step := 1; step <= len(text); step++ {
		var got []line
		l := splitter{longest: 5, take: func(number, off int64, p []byte) error {
			got = append(got, line{number, off, string(p)})
			return nil
		}}
		for at := 0; at < len(text); at += step {
			_, _ = l.Write([]byte(text[at:min(at+step, len(text))]))
		}
		_ = l.end()
		if !reflect.DeepEqual(got, want) || l.long != 2 {
			t.Fatalf("in steps of %d: %v, %d too long", step, got, l.long)
		}
	}
}
