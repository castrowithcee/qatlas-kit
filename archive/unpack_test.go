package archive

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

const onWindows = runtime.GOOS == "windows"

func newLocal(t testing.TB) *Local {
	t.Helper()
	l, err := OpenLocal(t.TempDir(), LocalOptions{})
	must(t, err)
	t.Cleanup(func() { _ = l.Close() })
	return l
}

// holds describes everything on the disk below dir.
func holds(t testing.TB, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	must(t, filepath.WalkDir(dir, func(at string, e fs.DirEntry, err error) error {
		if err != nil || at == dir {
			return err
		}
		name, err := filepath.Rel(dir, at)
		must(t, err)
		name = filepath.ToSlash(name)
		switch e.Type() {
		case fs.ModeDir:
			out[name] = "folder"
		case fs.ModeSymlink:
			link, err := os.Readlink(at)
			must(t, err)
			out[name] = "-> " + filepath.ToSlash(link)
		default:
			data, err := os.ReadFile(at)
			must(t, err)
			out[name] = string(data)
		}
		return nil
	}))
	return out
}

func wantHolds(t testing.TB, dir string, want map[string]string) {
	t.Helper()
	if got := holds(t, dir); !maps.Equal(got, want) {
		t.Errorf("the folder holds\n%.3000q, want\n%.3000q", got, want)
	}
}

// needLinks skips a test where the user may make no links, as on Windows without developer mode.
func needLinks(t testing.TB) {
	t.Helper()
	if err := os.Symlink("x", filepath.Join(t.TempDir(), "l")); err != nil {
		t.Skip(err)
	}
}

func TestUnpack(t *testing.T) {
	needLinks(t)
	for ending, pack := range packers {
		t.Run(ending, func(t *testing.T) {
			large := strings.Repeat("0123456789", 300_000)
			members := []member{{name: "a b/", mode: 0o750}, {name: "a b/é.txt", content: "one"}, {name: "run.sh", content: "#!", mode: 0o4755},
				{name: "-x", content: "option", mode: 0o600}, {name: "implied/deep/file", content: "deep"}, {name: "closed/", mode: 0o555},
				{name: "closed/in", content: "x", mode: 0o400}, {name: "closed/below/", mode: 0o500}, {name: "nothing"}, {name: "large", content: large},
				{name: "run", link: "run.sh"}, {name: "a b/up", link: "../implied/deep"}}
			want := map[string]string{"a b": "folder", "a b/é.txt": "one", "run.sh": "#!", "-x": "option", "implied": "folder", "implied/deep": "folder",
				"implied/deep/file": "deep", "closed": "folder", "closed/in": "x", "closed/below": "folder", "nothing": "", "large": large,
				"run": "-> run.sh", "a b/up": "-> ../implied/deep"}
			if ending != ".zip" {
				members = append(members, member{name: "again", hard: "run.sh"}, member{name: "large 2", hard: "large"})
				want["again"], want["large 2"] = "#!", large
			}
			l := newLocal(t)
			t.Cleanup(func() { _ = os.Chmod(filepath.Join(l.root.Name(), "x/closed"), 0o700) })
			var last Progress
			made, err := readArchive(t, "a", pack(t, members...)).Unpack(t.Context(), l, "x", UnpackOptions{Progress: func(p Progress) { last = p }})
			must(t, err)
			if made.Name != "x" || len(made.Left) > 0 || made.Leftover != nil {
				t.Errorf("made %+v", made)
			}
			if last.Files != last.TotalFiles || last.Bytes != last.TotalBytes || last.TotalBytes < int64(len(large)) || last.Entry == "" {
				t.Errorf("the progress ends at %+v", last)
			}
			wantHolds(t, filepath.Join(l.root.Name(), "x"), want)
			wantOnly(t, l, "x")
			checkRights(t, filepath.Join(l.root.Name(), "x"))
		})
	}
}

func checkRights(t *testing.T, dir string) {
	t.Helper()
	for name, want := range map[string]fs.FileMode{"run.sh": 0o755, "-x": 0o600, "closed": fs.ModeDir | 0o555, "closed/below": fs.ModeDir | 0o500, "closed/in": 0o400, "a b": fs.ModeDir | 0o750} {
		st, err := os.Lstat(filepath.Join(dir, name))
		must(t, err)
		if !onWindows && st.Mode()&^0o022 != want&^0o022 {
			t.Errorf("%s has the rights %v, want %v", name, st.Mode(), want)
		}
		if !st.ModTime().Equal(longAgo) {
			t.Errorf("%s is of %v", name, st.ModTime())
		}
	}
}

func wantOnly(t testing.TB, l *Local, names ...string) {
	t.Helper()
	found, err := l.List(t.Context(), ".")
	must(t, err)
	var got []string
	for _, info := range found {
		got = append(got, info.Name)
	}
	slices.Sort(got)
	if !slices.Equal(got, names) {
		t.Errorf("the target holds %q, want %q", got, names)
	}
}

// TestNothingOutside has archives whose entries want to go somewhere else.
func TestNothingOutside(t *testing.T) {
	outside := t.TempDir()
	must(t, os.WriteFile(filepath.Join(outside, "theirs"), []byte("theirs"), 0o600))
	there := filepath.ToSlash(outside)
	for ending, pack := range packers {
		bad := map[string][]member{
			"up": {{name: "../up", content: "x"}}, "through a folder": {{name: "a/../../up", content: "x"}}, "absolute": {{name: there + "/absolute", content: "x"}},
			"through an absolute link": {{name: "l", link: there}, {name: "l/through", content: "x"}}, "through a link up": {{name: "l", link: ".."}, {name: "l/through", content: "x"}},
			"through a link to a link":    {{name: "k", link: ".."}, {name: "l", link: "k"}, {name: "l/through", content: "x"}},
			"a link in place of a folder": {{name: "l/", mode: 0o755}, {name: "l/through", content: "x"}, {name: "l", link: there}},
			"a link behind a file":        {{name: "l/through", content: "x"}, {name: "l", link: there}},
			"a file in place of a link":   {{name: "l", link: there + "/theirs"}, {name: "l", content: "x"}},
			"a link in place of a file":   {{name: "l", content: "x"}, {name: "l", link: there + "/theirs"}},
		}
		if ending != ".zip" {
			bad["a hard link"] = []member{{name: "h", hard: there + "/theirs"}}
			bad["a hard link up"] = []member{{name: "h", hard: "../a"}}
			bad["a pipe"] = []member{{name: "pipe", kind: tar.TypeFifo}}
			bad["a device"] = []member{{name: "device", kind: tar.TypeChar}}
			bad["a disk"] = []member{{name: "disk", kind: tar.TypeBlock}}
		}
		for about, members := range bad {
			t.Run(ending+" "+about, func(t *testing.T) {
				l := newLocal(t)
				made, err := readArchive(t, "a", pack(t, append(members, member{name: "good", content: "good"})...)).Unpack(t.Context(), l, "x", UnpackOptions{OutsideLinks: true})
				must(t, err)
				if len(made.Left) == 0 {
					t.Error("nothing is reported")
				}
				replaced := map[string]string{"a file in place of a link": "x", "a link in place of a file": "-> " + there + "/theirs"}[about]
				if replaced != "" && (made.Left[0].Name != "l" || !errors.Is(made.Left[0].Err, ErrReplaced)) {
					t.Errorf("out is %+v, want the first l", made.Left)
				}
				for _, left := range made.Left {
					if !errors.Is(left.Err, ErrUnsafe) && !(replaced != "" && errors.Is(left.Err, ErrReplaced)) && !errors.Is(left.Err, ErrSpecial) && !(onWindows && (errors.Is(left.Err, ErrName) || errors.Is(left.Err, errors.ErrUnsupported))) {
						t.Errorf("%q: %v", left.Name, left.Err)
					}
				}
				wantOnly(t, l, "x")
				if got := holds(t, filepath.Join(l.root.Name(), "x")); got["good"] != "good" || replaced != "" && got["l"] != replaced && !(onWindows && got["l"] == "") {
					t.Errorf("the folder holds %q", got)
				}
				if entries, err := os.ReadDir(filepath.Dir(l.root.Name())); err != nil || slices.ContainsFunc(entries, func(e fs.DirEntry) bool { return e.Name() == "up" || e.Name() == "through" }) {
					t.Errorf("beside the target: %v, %v", entries, err)
				}
				wantHolds(t, outside, map[string]string{"theirs": "theirs"})
			})
		}
	}
}

// TestLinksOutside leaves links out that lead out of the folder on any way.
func TestLinksOutside(t *testing.T) {
	needLinks(t)
	inside := []member{{name: "d/e/f", content: "f"}, {name: "top", link: "."}, {name: "d/up", link: ".."}, {name: "d/e/file", link: "../e/f"},
		{name: "nowhere", link: "none/at/all"}, {name: "by", link: "d/up/d/e"}}
	outside := map[string]string{
		"absolute": "/etc/passwd", "up": "..", "far": "d/../../x", "back in": "../x/d", "by a link": "d/up/..", "by two": "by/../../..", "lexical": "by/../../../d/e",
		"unknown": "none/../..", "other letters": "D/Up/..", "behind a file": "d/e/f/..", "itself": "itself", "by one that is left out": "up/x",
	}
	for ending, pack := range packers {
		members, want := slices.Clone(inside), []string{}
		for _, name := range slices.Sorted(maps.Keys(outside)) {
			members, want = append(members, member{name: name, link: outside[name]}), append(want, name)
		}
		a := readArchive(t, "a", pack(t, members...))
		l := newLocal(t)
		made, err := a.Unpack(t.Context(), l, "x", UnpackOptions{})
		must(t, err)
		var left []string
		for _, one := range made.Left {
			is(t, one.Err, ErrOutside)
			left = append(left, one.Name)
		}
		if slices.Sort(left); !slices.Equal(left, want) {
			t.Errorf("%s: out are %q, want %q", ending, left, want)
		}
		made, err = a.Unpack(t.Context(), l, "all", UnpackOptions{OutsideLinks: true})
		must(t, err)
		if got := holds(t, filepath.Join(l.root.Name(), "all")); !onWindows && (len(made.Left) > 0 || got["absolute"] != "-> /etc/passwd" || got["far"] != "-> d/../../x") {
			t.Errorf("%s: %+v, %q", ending, made, got)
		}
	}
}

// TestSameNames takes the later one of two entries with one name and tells of the other.
func TestSameNames(t *testing.T) {
	for ending, pack := range packers {
		for about, members := range map[string][]member{
			"twice":             {{name: "a", content: "old"}, {name: "a", content: "new"}},
			"twice, cleaned":    {{name: "a", content: "old"}, {name: "./a", content: "new"}},
			"a file and folder": {{name: "a", content: "old"}, {name: "a/b", content: "new"}},
		} {
			l := newLocal(t)
			made, err := readArchive(t, "a", pack(t, members...)).Unpack(t.Context(), l, "x", UnpackOptions{})
			must(t, err)
			if len(made.Left) != 1 || !errors.Is(made.Left[0].Err, ErrReplaced) && !errors.Is(made.Left[0].Err, ErrUnsafe) {
				t.Errorf("%s %s: %+v", ending, about, made)
			}
			if got := fmt.Sprint(holds(t, l.root.Name())); !strings.Contains(got, ":new") || strings.Contains(got, ":old") {
				t.Errorf("%s %s: %s", ending, about, got)
			}
		}
		// Two folders are one.
		l := newLocal(t)
		made, err := readArchive(t, "a", pack(t, member{name: "a/"}, member{name: "a/"}, member{name: "a/b/c"}, member{name: "a/"})).Unpack(t.Context(), l, "x", UnpackOptions{})
		if err != nil || len(made.Left) > 0 {
			t.Errorf("%s: %+v, %v", ending, made, err)
		}
	}
}

// TestNamesInOtherLetters loses no file, whether the file system tells such names apart or not.
func TestNamesInOtherLetters(t *testing.T) {
	needLinks(t)
	for about, members := range map[string][]member{
		"files": {{name: "A", content: "1"}, {name: "a", content: "2"}}, "folders": {{name: "A/x", content: "1"}, {name: "a/y", content: "2"}},
		"a folder and a link": {{name: "A/x", content: "1"}, {name: "a", link: "A"}}, "accents": {{name: "\u00e9", content: "1"}, {name: "e\u0301", content: "2"}},
	} {
		l := newLocal(t)
		_, err := readArchive(t, "a", tarOf(t, members...)).Unpack(t.Context(), l, "x", UnpackOptions{})
		if err != nil {
			is(t, err, fs.ErrExist)
			wantOnly(t, l)
			continue
		}
		if got := holds(t, filepath.Join(l.root.Name(), "x")); len(got) != map[string]int{"files": 2, "folders": 4, "a folder and a link": 3, "accents": 2}[about] {
			t.Errorf("%s: %q", about, got)
		}
	}
	blind := &fakeTarget{Local: newLocal(t), blind: true}
	_, err := readArchive(t, "a", tarOf(t, member{name: "A", content: "1"}, member{name: "a", content: "2"})).Unpack(t.Context(), blind, "x", UnpackOptions{})
	is(t, err, fs.ErrExist)
	wantOnly(t, blind.Local)
}

func TestWindowsNames(t *testing.T) {
	bad := []string{"aux.c", "NUL", "com1", "lpt¹.txt", "CON .x", "what?", "a:b", `a\b`, "dot.", "space ", "bell\a", "bad\xff", strings.Repeat("x", 256), "conout$"}
	members := []member{{name: "good", content: "good"}, {name: "d/good", content: "2"}, {name: "com", content: "3"}, {name: "com10.txt", content: "4"}, {name: "nul-x", content: "5"}}
	for _, name := range bad {
		members = append(members, member{name: name, content: "x"}, member{name: "in " + name + "/y", content: "x"})
	}
	target := &fakeTarget{Local: newLocal(t), windows: true}
	made, err := readArchive(t, "a", tarOf(t, append(members, member{name: "again", hard: "NUL"}, member{name: "drive", link: `C:x`}, member{name: "back", link: `a\..\..`})...)).
		Unpack(t.Context(), target, "x", UnpackOptions{})
	must(t, err)
	for _, name := range append(slices.Clone(bad), "again", "drive", "back") {
		at := slices.IndexFunc(made.Left, func(l Left) bool { return l.Name == name })
		if at < 0 {
			t.Errorf("%q is not left out", name)
		} else if err := made.Left[at].Err; !errors.Is(err, ErrName) && !errors.Is(err, ErrOutside) {
			t.Errorf("%q: %v", name, err)
		}
	}
	got := holds(t, filepath.Join(target.root.Name(), "x"))
	for name := range got {
		for elem := range strings.SplitSeq(name, "/") {
			if err := windowsName(elem); err != nil {
				t.Errorf("%q: %v", name, err)
			}
		}
	}
	if got["good"] != "good" || got["com10.txt"] != "4" {
		t.Errorf("the folder holds %q", got)
	}
	_, err = readArchive(t, "a.tar", tarOf(t)).Unpack(t.Context(), target, "aux", UnpackOptions{})
	is(t, err, ErrName)
}

func TestTaken(t *testing.T) {
	a := readArchive(t, "a", tarOf(t, member{name: "a", content: "new"}))
	for about, take := range map[string]func(at string) error{
		"a file": func(at string) error { return os.WriteFile(at, []byte("old"), 0o600) }, "an empty folder": func(at string) error { return os.Mkdir(at, 0o700) },
		"a link": func(at string) error { return os.Symlink("nowhere", at) },
	} {
		if about == "a link" {
			needLinks(t)
		}
		l := newLocal(t)
		must(t, take(filepath.Join(l.root.Name(), "x")))
		before := holds(t, l.root.Name())
		made, err := a.Unpack(t.Context(), l, "x", UnpackOptions{})
		is(t, err, fs.ErrExist)
		if made.Name != "" {
			t.Errorf("%s: made %+v", about, made)
		}
		wantHolds(t, l.root.Name(), before)

		must(t, take(filepath.Join(l.root.Name(), "x 1")))
		made, err = a.Unpack(t.Context(), l, "x", UnpackOptions{Another: func(n int) string { return fmt.Sprintf("x %d", n) }})
		if err != nil || made.Name != "x 2" {
			t.Errorf("%s: %+v, %v", about, made, err)
		}
		_, err = a.Unpack(t.Context(), l, "x", UnpackOptions{Another: func(int) string { return "" }})
		is(t, err, fs.ErrExist)
		wantOnly(t, l, "x", "x 1", "x 2")

		// Something may take the name at the last moment.
		late := &fakeTarget{Local: l}
		late.before = func(op, name string) error {
			if op == "publish" {
				return take(filepath.Join(l.root.Name(), "late"))
			}
			return nil
		}
		_, err = a.Unpack(t.Context(), late, "late", UnpackOptions{})
		is(t, err, fs.ErrExist)
		wantOnly(t, l, "late", "x", "x 1", "x 2")
	}
	for _, name := range []string{"", ".", "..", "a/b", "/a", "../a", "a\x00"} {
		_, err := a.Unpack(t.Context(), newLocal(t), name, UnpackOptions{})
		is(t, err, fs.ErrInvalid)
	}
}

// TestUnpackBroken leaves nothing of an archive that is damaged or needs a password.
func TestUnpackBroken(t *testing.T) {
	for ending, pack := range packers {
		data := pack(t, member{name: "a/b", content: strings.Repeat("0123456789abcdef", 1<<12)}, member{name: "c", content: "1"})
		for i := 1; i < 20; i++ {
			l := newLocal(t)
			bad := bytes.Clone(data)
			if i%2 == 0 {
				bad = bad[:len(bad)*i/20]
			} else {
				bad[len(bad)*i/20] ^= 0x55
			}
			a, err := Read(t.Context(), file("a"+ending, bad), withToy)
			if err == nil {
				_, err = a.Unpack(t.Context(), l, "x", UnpackOptions{})
			}
			if err != nil {
				wantOnly(t, l)
			}
		}
	}
	l := newLocal(t)
	_, err := readArchive(t, "a.zip", locked(zipOf(t, zip.Deflate, member{name: "a", content: "1"}))).Unpack(t.Context(), l, "x", UnpackOptions{})
	is(t, err, ErrEncrypted)
	wantOnly(t, l)
}

// TestLimit counts what comes out of an archive, and also what it writes more than once.
func TestLimit(t *testing.T) {
	const size = 3 << 20
	content := string(make([]byte, size))
	for ending, pack := range packers {
		data := pack(t, member{name: "a", content: content}, member{name: "b", content: "1"})
		for _, limit := range []int64{size, size + 1<<20} {
			l := newLocal(t)
			opts := withToy
			opts.MaxBytes = limit
			a, err := Read(t.Context(), file("a"+ending, data), opts)
			if err == nil {
				_, err = a.Unpack(t.Context(), l, "x", UnpackOptions{})
			}
			if limit == size {
				is(t, err, ErrTooLarge)
				wantOnly(t, l)
			} else {
				must(t, err)
			}
		}
	}
	a, err := Read(t.Context(), file("a", tarOf(t, member{name: "a", content: content}, member{name: "b", hard: "a"})), Options{MaxBytes: size + 1})
	must(t, err)
	l := newLocal(t)
	_, err = a.Unpack(t.Context(), l, "x", UnpackOptions{})
	is(t, err, ErrTooLarge)

	// What an entry says of its size does not count, only what comes out.
	a.cat.opts.MaxBytes = 2*size - 1
	r := &unpacking{Archive: a}
	_, err = io.Copy(io.Discard, io.MultiReader(&counted{r: r, in: strings.NewReader(content)}, &counted{r: r, in: strings.NewReader(content)}))
	is(t, err, ErrTooLarge)
}

// TestLyingSize has a zip file whose entry holds more than it says.
func TestLyingSize(t *testing.T) {
	data := zipOf(t, zip.Deflate, member{name: "a", content: strings.Repeat("x", 100_000)})
	at := bytes.Index(data, []byte("PK\x01\x02")) + 24
	copy(data[at:], []byte{10, 0, 0, 0})
	l := newLocal(t)
	_, err := readArchive(t, "a.zip", data).Unpack(t.Context(), l, "x", UnpackOptions{})
	is(t, err, ErrDamaged)
	wantOnly(t, l)
}

// TestClosedFileAgain repeats a file that nobody may read.
func TestClosedFileAgain(t *testing.T) {
	l := newLocal(t)
	made, err := readArchive(t, "a", tarOf(t, member{name: "a", content: "1", mode: 0o200}, member{name: "b", hard: "a"}, member{name: "c", hard: "a"})).Unpack(t.Context(), l, "x", UnpackOptions{})
	must(t, err)
	for _, name := range []string{"a", "b", "c"} {
		st, err := os.Lstat(filepath.Join(l.root.Name(), made.Name, name))
		must(t, err)
		if st.Size() != 1 || !onWindows && st.Mode() != 0o200 {
			t.Errorf("%s is %v with %d bytes", name, st.Mode(), st.Size())
		}
	}
}

func TestArchiveChangedMeanwhile(t *testing.T) {
	f := file("a", tarOf(t, member{name: "a", content: "1"}))
	a, err := Read(t.Context(), f, Options{})
	must(t, err)
	f.mod = f.mod.Add(time.Minute)
	l := newLocal(t)
	_, err = a.Unpack(t.Context(), l, "x", UnpackOptions{})
	is(t, err, ErrChanged)
	wantOnly(t, l)
}

// fakeTarget is a Local that lets a test look into every call.
type fakeTarget struct {
	*Local
	// windows makes it take only names of Windows, and blind makes it ignore the case.
	windows, blind bool
	// before, where not nil, runs before every call. Its error is that of the call.
	before func(op, name string) error
	// stuck, where not nil, is what Discard says.
	stuck error

	mu    sync.Mutex
	names map[string]bool
}

type fakeStage struct {
	Stage
	t *fakeTarget
}

func (f *fakeTarget) WindowsNames() bool { return f.windows || f.Local.WindowsNames() }

func (f *fakeTarget) call(op, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.before == nil {
		return nil
	}
	return f.before(op, name)
}

// taken makes two names in other letters one.
func (f *fakeTarget) taken(name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	low := strings.ToLower(name)
	if f.blind && f.names[low] {
		return named(name, fs.ErrExist)
	}
	if f.names == nil {
		f.names = map[string]bool{}
	}
	f.names[low] = true
	return nil
}

func (f *fakeTarget) Stage(ctx context.Context) (Stage, error) {
	if err := f.call("stage", ""); err != nil {
		return nil, err
	}
	s, err := f.Local.Stage(ctx)
	return &fakeStage{s, f}, err
}

func (s *fakeStage) Mkdir(ctx context.Context, name string, perm fs.FileMode) error {
	return cmpErr(s.t.call("mkdir", name), func() error { return s.Stage.Mkdir(ctx, name, perm) })
}

func (s *fakeStage) Create(ctx context.Context, name string, perm fs.FileMode, content io.Reader) error {
	return cmpErr(s.t.call("create", name), func() error {
		return cmpErr(s.t.taken(name), func() error { return s.Stage.Create(ctx, name, perm, content) })
	})
}

func (s *fakeStage) Open(ctx context.Context, name string) (File, error) {
	if err := s.t.call("open", name); err != nil {
		return nil, err
	}
	return s.Stage.Open(ctx, name)
}

func (s *fakeStage) Symlink(ctx context.Context, target, name string) error {
	return cmpErr(s.t.call("link", name), func() error { return s.Stage.Symlink(ctx, target, name) })
}

func (s *fakeStage) SetModTime(ctx context.Context, name string, at time.Time) error {
	return cmpErr(s.t.call("time", name), func() error { return s.Stage.SetModTime(ctx, name, at) })
}

func (s *fakeStage) Restrict(ctx context.Context, name string, perm fs.FileMode) error {
	return cmpErr(s.t.call("restrict", name), func() error { return s.Stage.Restrict(ctx, name, perm) })
}

func (s *fakeStage) Publish(ctx context.Context, name string) error {
	return cmpErr(s.t.call("publish", name), func() error { return s.Stage.Publish(ctx, name) })
}

func (s *fakeStage) PublishFile(ctx context.Context, from, name string) error {
	return cmpErr(s.t.call("publish", name), func() error { return s.Stage.PublishFile(ctx, from, name) })
}

func (s *fakeStage) Discard(ctx context.Context) error {
	return cmp.Or(s.Stage.Discard(ctx), s.t.stuck)
}

func cmpErr(err error, next func() error) error {
	if err != nil {
		return err
	}
	return next()
}

// TestStoppedAnywhere ends an unpacking at every call and every read, by a stop and by an error, and finds nothing of
// it in the target.
func TestStoppedAnywhere(t *testing.T) {
	broken := errors.New("broken")
	for ending, pack := range packers {
		members := []member{{name: "closed/", mode: 0o500}, {name: "closed/deep/", mode: 0o500}, {name: "closed/deep/a", content: "1"}, {name: "b/c", content: "2"},
			{name: "large", content: strings.Repeat("0123456789", 150_000)}, {name: "l", link: "b/c"}}
		if ending != ".zip" {
			members = append(members, member{name: "h", hard: "b/c", mode: 0o200}, member{name: "h2", hard: "large"})
		}
		data := pack(t, members...)
		for _, stopped := range []bool{true, false} {
			l := newLocal(t)
			for n, done := 1, false; !done; n++ {
				ctx, stop := context.WithCancelCause(t.Context())
				var mu sync.Mutex
				calls := 0
				step := func() error {
					mu.Lock()
					defer mu.Unlock()
					if calls++; calls != n {
						return nil
					}
					if stopped {
						stop(broken)
						return nil
					}
					return broken
				}
				f := file("a"+ending, data)
				a, err := Read(ctx, f, withToy)
				must(t, err)
				f.before = step
				made, err := a.Unpack(ctx, &fakeTarget{Local: l, before: func(string, string) error { return step() }}, "x", UnpackOptions{})
				stop(nil)
				if done = calls < n; done {
					must(t, err)
					if n < 15 {
						t.Errorf("%s: only %d places to stop at", ending, n)
					}
					_ = os.Chmod(filepath.Join(l.root.Name(), "x/closed"), 0o700)
					_ = os.Chmod(filepath.Join(l.root.Name(), "x/closed/deep"), 0o700)
					continue
				}
				// A stop during the last call comes too late, and that is a success.
				if err == nil && made.Name == "x" && stopped {
					must(t, os.Chmod(filepath.Join(l.root.Name(), "x/closed"), 0o700))
					must(t, os.Chmod(filepath.Join(l.root.Name(), "x/closed/deep"), 0o700))
					must(t, os.RemoveAll(filepath.Join(l.root.Name(), "x")))
					continue
				}
				is(t, err, broken)
				if made.Leftover != nil {
					t.Errorf("%s, call %d: %v", ending, n, made.Leftover)
				}
				wantOnly(t, l)
			}
		}
	}
}

// TestLinkPutInMeanwhile has another program put a link where the next entry goes through.
func TestLinkPutInMeanwhile(t *testing.T) {
	needLinks(t)
	for _, op := range []string{"create", "mkdir", "link", "time", "restrict"} {
		outside, l := t.TempDir(), newLocal(t)
		must(t, os.MkdirAll(filepath.Join(outside, "e"), 0o755))
		must(t, os.WriteFile(filepath.Join(outside, "f"), []byte("theirs"), 0o644))
		was, err := os.Stat(filepath.Join(outside, "e"))
		must(t, err)
		swapped := false
		target := &fakeTarget{Local: l, before: func(now, name string) error {
			if now != op || !strings.HasPrefix(name, "d/") || swapped {
				return nil
			}
			swapped = true
			found, err := filepath.Glob(filepath.Join(l.root.Name(), DefaultTempPrefix+"*", stageFolder))
			if err != nil || len(found) != 1 {
				t.Fatalf("the stage is %q, %v", found, err)
			}
			must(t, os.Rename(filepath.Join(found[0], "d"), filepath.Join(found[0], "away")))
			return os.Symlink(outside, filepath.Join(found[0], "d"))
		}}
		_, err = readArchive(t, "a", tarOf(t, member{name: "d/"}, member{name: "d/e/", mode: 0o500}, member{name: "d/f", content: "ours"}, member{name: "d/l", link: "f"})).
			Unpack(t.Context(), target, "x", UnpackOptions{})
		if !swapped || err == nil {
			t.Errorf("%s: swapped %v, error %v", op, swapped, err)
		}
		wantHolds(t, outside, map[string]string{"e": "folder", "f": "theirs"})
		if now, err := os.Stat(filepath.Join(outside, "e")); err != nil || now.Mode() != was.Mode() || !now.ModTime().Equal(was.ModTime()) {
			t.Errorf("%s: the folder outside is %v, %v", op, now, err)
		}
		wantOnly(t, l)
	}
}

// TestErrorsAreQuoted has names that would control a terminal in every error.
func TestErrorsAreQuoted(t *testing.T) {
	name := "\x1b[2J\a"
	l := newLocal(t)
	_, stat := l.Lstat(t.Context(), name)
	_, open := l.Open(t.Context(), name)
	_, list := l.List(t.Context(), name)
	s, err := l.Stage(t.Context())
	must(t, err)
	defer func() { must(t, s.Discard(t.Context())) }()
	made := s.Create(t.Context(), name+"/x", 0o644, strings.NewReader(""))
	for _, err := range []error{stat, open, list, made, s.Mkdir(t.Context(), "../"+name, 0o755), s.Publish(t.Context(), "../"+name),
		s.PublishFile(t.Context(), name, name), s.PublishFile(t.Context(), "../"+name, "x")} {
		if err == nil || strings.ContainsFunc(err.Error(), func(r rune) bool { return r < ' ' }) {
			t.Errorf("error %q", err)
		}
	}
	for _, prefix := range []string{"a/b", "../", "x\x00", "a:", "what?"} {
		if _, err := OpenLocal(t.TempDir(), LocalOptions{TempPrefix: prefix}); err == nil {
			t.Errorf("the prefix %q is taken", prefix)
		}
	}
}

// TestLeftover tells of a temporary folder that cannot go, after a success and after an error.
func TestLeftover(t *testing.T) {
	stuck := errors.New("stuck")
	for _, err := range []error{nil, fs.ErrPermission} {
		target := &fakeTarget{Local: newLocal(t), stuck: stuck, before: func(op, _ string) error {
			if op == "create" {
				return err
			}
			return nil
		}}
		made, got := readArchive(t, "a", tarOf(t, member{name: "a"})).Unpack(t.Context(), target, "x", UnpackOptions{})
		if !errors.Is(got, err) || (made.Name == "x") != (err == nil) || made.Leftover != stuck {
			t.Errorf("%+v, %v", made, got)
		}
	}
}

// TestWithoutLinks unpacks the rest where the system lets the user make no links.
func TestWithoutLinks(t *testing.T) {
	target := &fakeTarget{Local: newLocal(t), before: func(op, name string) error {
		if op == "link" {
			return named(name, errors.ErrUnsupported)
		}
		return nil
	}}
	made, err := readArchive(t, "a", tarOf(t, member{name: "a", content: "1"}, member{name: "l", link: "a"})).Unpack(t.Context(), target, "x", UnpackOptions{})
	if err != nil || len(made.Left) != 1 || made.Left[0].Name != "l" {
		t.Errorf("%+v, %v", made, err)
	}
	wantHolds(t, target.root.Name(), map[string]string{"x": "folder", "x/a": "1"})
}

func TestLocalSource(t *testing.T) {
	needLinks(t)
	l := newLocal(t)
	must(t, os.MkdirAll(filepath.Join(l.root.Name(), "d/e"), 0o755))
	must(t, os.WriteFile(filepath.Join(l.root.Name(), "d/f"), []byte("content"), 0o600))
	must(t, os.Symlink(filepath.Join("e", "x"), filepath.Join(l.root.Name(), "d/l")))
	must(t, os.Symlink(t.TempDir(), filepath.Join(l.root.Name(), "out")))
	info, err := l.Lstat(t.Context(), "out")
	must(t, err)
	wantTree(t, l, map[string]string{"d": "folder", "d/e": "folder", "d/f": "content", "d/l": "-> e/x", "out": "-> " + info.Link})
	for _, name := range []string{"d", "out", "d/l"} {
		_, err := l.Open(t.Context(), name)
		is(t, err, errors.ErrUnsupported)
	}
	for _, name := range []string{"../x", "/etc", "", "d/../../x", "a\x00"} {
		_, err := l.Open(t.Context(), name)
		is(t, err, fs.ErrInvalid)
	}
	if _, err := l.List(t.Context(), "out"); err == nil {
		t.Error("a link leads out of the folder")
	}
	_, err = l.Lstat(t.Context(), "none")
	is(t, err, fs.ErrNotExist)
}

// FuzzUnpack unpacks any names, files or links, to a folder of this device. Nothing may be made beside it, and no link
// may lead out of it.
func FuzzUnpack(f *testing.F) {
	f.Add("a/b\na\n../x\n/y\n\n.\n..")
	f.Add("d/up>..\ny>d/up/..\nd/up/x\nz>d/up/d/../../x")
	f.Add("a>b\nb>a/..\nc/d>../a/../..\nA>..\na/x")
	f.Add("a/b/c>../../..\nx>a/b/c/../y\nx/y\nx")
	f.Fuzz(func(t *testing.T, names string) {
		var members []member
		for _, line := range strings.Split(names, "\n") {
			name, link, _ := strings.Cut(line, ">")
			if len(line) > 100 || len(members) > 30 || strings.ContainsRune(line, 0) {
				return
			}
			if strings.HasSuffix(name, "/") {
				members = append(members, member{name: name})
			} else {
				members = append(members, member{name: name, link: link, content: "x"})
			}
		}
		l := newLocal(t)
		_, err := readArchive(t, "a.zip", zipOf(t, zip.Store, members...)).Unpack(t.Context(), l, "x", UnpackOptions{})
		if err != nil {
			wantOnly(t, l) // such as for a name the file system does not take
			return
		}
		wantOnly(t, l, "x")
		top, err := filepath.EvalSymlinks(filepath.Join(l.root.Name(), "x"))
		must(t, err)
		for name, what := range holds(t, top) {
			at, err := filepath.EvalSymlinks(filepath.Join(top, name))
			if err == nil && at != top && !strings.HasPrefix(at, top+string(filepath.Separator)) {
				t.Errorf("%q %s leads to %s", name, what, at)
			}
		}
	})
}

// TestFolderSwappedMeanwhile has another program put a link in place of the temporary folder before the last step.
func TestFolderSwappedMeanwhile(t *testing.T) {
	needLinks(t)
	for _, folder := range []bool{true, false} {
		l := newLocal(t)
		put(t, l, map[string]string{"theirs/out/f": "theirs"})
		s, err := l.Stage(t.Context())
		must(t, err)
		must(t, s.Create(t.Context(), "f", 0o600, strings.NewReader("ours")))
		stage := s.(*localStage)
		want := map[string]string{"theirs": "folder", "theirs/out": "folder", "theirs/out/f": "theirs"}
		publish := func() error { return s.PublishFile(t.Context(), "f", "x") }
		want["x"] = "ours"
		if folder {
			publish = func() error { return s.Publish(t.Context(), "x") }
			want["x"], want["x/f"] = "folder", "ours"
			must(t, stage.root.Close()) // as Publish does, since it keeps Windows from the swap
		}
		at := filepath.Join(l.root.Name(), stage.outer)
		if err := os.Rename(at, at+"-away"); err == nil {
			must(t, os.Symlink("theirs", at))
		} else if !onWindows {
			t.Fatal(err)
		} else {
			t.Logf("folder %v: Windows keeps the temporary folder in its place: %v", folder, err)
		}
		must(t, publish())
		must(t, s.Discard(t.Context()))
		must(t, os.RemoveAll(at+"-away"))
		wantHolds(t, l.root.Name(), want)
	}
}
