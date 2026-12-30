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
			if st.Err != nil || st.Tool != name {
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
	tree = Tree{Files: without{device(t), "rg"}, Root: root, UseRg: true, UseGrep: true}
	if found, st := lookFor(t, tree, Query{Text: "needle"}); len(found) != 1 || st.Err != nil || st.Tool != "grep" {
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
		"uml":   "Über Äpfel\nxÜber\nÜberx\nneedle\u0301\n",
		"long":  strings.Repeat("y", 100) + "needle\r\n" + strings.Repeat("y", 94) + "needle\r\n",
	})
	bad := "bad:1:ab\xff [needle] \xfe"
	for _, c := range []struct {
		q    Query
		want []string
		// grep of BSD judges differently here, and its locale may not know the letters.
		gnu bool
	}{
		{Query{Text: "needle", Names: "late utf16"}, nil, true},
		{Query{Text: "needle", Names: "bom bad"}, []string{bad, "bom:1:\ufeff[needle] bom"}, false},
		{Query{Text: "^needle", Regexp: true, Names: "bom"}, nil, false},
		{Query{Text: "needle$", Regexp: true, Names: "crlf"}, []string{"crlf:1:one [needle]", "crlf:3:last [needle]"}, false},
		{Query{Text: "[$]|two$", Regexp: true, Names: "crlf"}, []string{"crlf:2:needle [two]"}, false},
		{Query{Text: "über", Word: true, Names: "uml"}, []string{"uml:1:[Über] Äpfel"}, true},
		{Query{Text: "ÄPFEL", Names: "uml"}, []string{"uml:1:Über [Äpfel]"}, true},
	} {
		for name, tree := range ways(t, root) {
			if name == "grep" && c.gnu && runtime.GOOS != "linux" {
				continue
			}
			found, st := lookFor(t, tree, c.q)
			if got := short(found); st.Err != nil || st.Tool != name || !slices.Equal(got, c.want) {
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
		// A combining mark is part of a word, but not for grep.
		if found, _ := lookFor(t, tree, Query{Text: "needle", Word: true, Names: "uml"}); name != "grep" && len(found) != 0 {
			t.Errorf("%q: %q", name, short(found))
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

func TestBeforeCR(t *testing.T) {
	for in, want := range map[string]string{
		"a$": "a(\r$|$)", `\$`: `\$`, "[$]": "[$]", "[]$]$": "[]$](\r$|$)", "[^]$]": "[^]$]", "[[:digit:]$]|$": "[[:digit:]$]|(\r$|$)",
	} {
		if got := beforeCR(in); got != want {
			t.Errorf("%q gives %q, want %q", in, got, want)
		}
	}
}

// TestStop ends a search while a file is read.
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
