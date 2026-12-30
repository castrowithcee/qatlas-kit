package archive

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// packable are the endings of all formats that can be written.
var packable = []string{".zip", ".tar.gz", ".tar.toy"}

// put makes files in the folder of l, a folder for a name that ends with "/" and a link for content that begins with
// "-> ", and dates all of them.
func put(t testing.TB, l *Local, files map[string]string) {
	t.Helper()
	names := slices.Sorted(maps.Keys(files))
	for _, name := range names {
		at := filepath.Join(l.root.Name(), filepath.FromSlash(name))
		must(t, os.MkdirAll(filepath.Dir(at), 0o755))
		if link, ok := strings.CutPrefix(files[name], "-> "); ok {
			must(t, os.Symlink(filepath.FromSlash(link), at))
		} else if strings.HasSuffix(name, "/") {
			must(t, os.MkdirAll(at, 0o755))
		} else {
			must(t, os.WriteFile(at, []byte(files[name]), 0o640))
		}
	}
	for _, name := range slices.Backward(names) {
		if !strings.HasPrefix(files[name], "-> ") {
			must(t, os.Chtimes(filepath.Join(l.root.Name(), filepath.FromSlash(name)), longAgo, longAgo))
		}
	}
}

func openPacked(t testing.TB, l *Local, name string) *Archive {
	t.Helper()
	f, err := l.Open(t.Context(), name)
	must(t, err)
	t.Cleanup(func() { _ = f.Close() })
	a, err := Read(t.Context(), f, withToy)
	must(t, err)
	return a
}

var packToy = PackOptions{Compressions: []Compression{toy}}

// TestThereAndBack packs and unpacks with nothing but the defaults.
func TestThereAndBack(t *testing.T) {
	needLinks(t)
	for _, ending := range packable {
		t.Run(ending, func(t *testing.T) {
			l := newLocal(t)
			files := map[string]string{"in/a b/": "", "in/a b/é.txt": "one", "in/日本/e\u0301": "accent", "in/run.sh": "#!", "in/-x": "option", "in/closed/": "",
				"in/closed/in": "x", "in/closed/below/": "", "in/empty/": "", "in/nothing": "", "in/large": strings.Repeat("0123456789", 300_000),
				"in/run": "-> run.sh", "in/a b/up": "-> ../run.sh", "in/broken": "-> none/at/all", "other": "stays out"}
			if !onWindows {
				files["in/back\\n*?[a]'\""], files["in/a\nb"], files["in/ "] = "odd", "break", "space"
			}
			put(t, l, files)
			for name, perm := range map[string]fs.FileMode{"run.sh": 0o755, "-x": 0o600, "closed/in": 0o400, "closed/below": 0o500, "closed": 0o555, "a b": 0o750} {
				must(t, os.Chmod(filepath.Join(l.root.Name(), "in", name), perm))
			}
			t.Cleanup(func() {
				_ = os.Chmod(filepath.Join(l.root.Name(), "in/closed"), 0o700)
				_ = os.Chmod(filepath.Join(l.root.Name(), "x/closed"), 0o700)
			})
			opts, last := packToy, Progress{}
			opts.Progress = func(p Progress) { last = p }
			made, err := Pack(t.Context(), l, []string{"in"}, l, "out"+ending, opts)
			must(t, err)
			if made.Name != "out"+ending || len(made.Left) > 0 || len(made.Unread) > 0 || made.Leftover != nil {
				t.Errorf("made %+v", made)
			}
			if last.Files != last.TotalFiles || last.Files < 10 || last.Bytes != last.TotalBytes || last.TotalBytes < 3_000_000 || last.Entry == "" {
				t.Errorf("the progress ends at %+v", last)
			}
			wantOnly(t, l, "in", "other", "out"+ending)
			a := openPacked(t, l, "out"+ending)
			if "."+a.Format() != ending {
				t.Errorf("the format is %q", a.Format())
			}
			back, err := a.Unpack(t.Context(), l, "x", UnpackOptions{})
			if err != nil || len(back.Left) > 0 {
				t.Fatalf("%+v, %v", back, err)
			}
			wantHolds(t, filepath.Join(l.root.Name(), "x/in"), holds(t, filepath.Join(l.root.Name(), "in")))
			checkRights(t, filepath.Join(l.root.Name(), "x/in"))
			for name := range files {
				was, err := os.Lstat(filepath.Join(l.root.Name(), filepath.FromSlash(name)))
				must(t, err)
				now, err := os.Lstat(filepath.Join(l.root.Name(), "x", filepath.FromSlash(name)))
				if name == "other" {
					is(t, err, fs.ErrNotExist)
					continue
				}
				must(t, err)
				// Windows has no such rights for a folder.
				if was.Mode() != now.Mode() && !(onWindows && was.IsDir()) || was.Mode().Type() != fs.ModeSymlink && !was.ModTime().Equal(now.ModTime()) {
					t.Errorf("%q is %v of %v, was %v of %v", name, now.Mode(), now.ModTime(), was.Mode(), was.ModTime())
				}
			}
			_ = os.Chmod(filepath.Join(l.root.Name(), "x/in/closed"), 0o700)
		})
	}
}

// TestPackMeta keeps the bits and the owner, which Unpack does not take over, and moves a time that a zip file has no
// number for.
func TestPackMeta(t *testing.T) {
	for _, ending := range packable {
		for at, inZip := range map[int64]int64{-100: 0, 1 << 33: 1<<32 - 1, 1 << 31: 1 << 31, 0: 0} {
			from := &fakeSource{Source: readArchive(t, "a", tarOf(t, member{name: "a", content: "1", mode: 0o7755}))}
			from.info = func(i Info) Info { i.ModTime = time.Unix(at, 999); return i }
			l := newLocal(t)
			_, err := Pack(t.Context(), from, []string{"a"}, l, "x"+ending, packToy)
			must(t, err)
			info, err := openPacked(t, l, "x"+ending).Lstat(t.Context(), "a")
			must(t, err)
			want := at
			if ending == ".zip" {
				want = inZip
			} else if info.User != "ann" || info.Group != "staff" || info.UID != 7 || info.GID != 8 {
				t.Errorf("%s: the owner is %+v", ending, info)
			}
			if info.ModTime.Unix() != want || info.Mode != 0o755|fs.ModeSetuid|fs.ModeSetgid|fs.ModeSticky {
				t.Errorf("%s: %+v of %d, want %d", ending, info, info.ModTime.Unix(), want)
			}
		}
	}
}

func TestPackFormat(t *testing.T) {
	l := newLocal(t)
	put(t, l, map[string]string{"a": "1"})
	readOnly := toy
	readOnly.NewWriter = nil
	for i, c := range []struct {
		name, format string
		more         []Compression
		want         string
	}{
		{"x.zip", "", nil, "zip"}, {"x.TGZ", "", nil, "tar.gz"}, {"x.ttoy", "", []Compression{toy}, "tar.toy"}, {"plain", "tar.gz", nil, "tar.gz"},
		{"y.zip", "tar.toy", []Compression{toy}, "tar.toy"}, {"x", "", nil, ""}, {".zip", "", nil, ""}, {"x.tar", "", nil, ""}, {"x.zip", "tar", nil, ""},
		{"x.zip", "rar", nil, ""}, {"x.ttoy", "", nil, ""}, {"x.ttoy", "", []Compression{readOnly}, ""},
	} {
		made, err := Pack(t.Context(), l, []string{"a"}, l, c.name, PackOptions{Format: c.format, Compressions: c.more})
		if c.want == "" {
			is(t, err, errors.ErrUnsupported)
			continue
		}
		if err != nil || openPacked(t, l, made.Name).Format() != c.want {
			t.Errorf("%d: %+v, %v", i, made, err)
		}
	}
	for _, opts := range []PackOptions{{MaxEntries: -1}, {MaxBytes: -1}, {Compressions: []Compression{{Format: "x"}}}} {
		if _, err := Pack(t.Context(), l, []string{"a"}, l, "z.zip", opts); err == nil {
			t.Errorf("%+v is taken", opts)
		}
	}
	broken := errors.New("broken")
	bad := toy
	bad.NewWriter = func(io.Writer) (io.WriteCloser, error) { return nil, broken }
	_, err := Pack(t.Context(), l, []string{"a"}, l, "z.ttoy", PackOptions{Compressions: []Compression{bad}})
	is(t, err, broken)
	wantOnly(t, l, "a", "plain", "x.TGZ", "x.ttoy", "x.zip", "y.zip")
}

// TestPackNames counts from the deepest folder that holds all entries.
func TestPackNames(t *testing.T) {
	l := newLocal(t)
	put(t, l, map[string]string{"a/b/c": "1", "a/b/d/e": "2", "a/b!": "3", "a/bc": "4"})
	for i, c := range []struct{ names, want []string }{
		{[]string{"a/b/c", "a/b/d"}, []string{"c", "d", "d/e"}}, {[]string{"a/b/d/e", "a/bc"}, []string{"b", "b/d", "b/d/e", "bc"}},
		{[]string{"a/b/d/e"}, []string{"e"}}, {[]string{"a/b", "a/b/d/e", "a/b", "a/b!"}, []string{"b", "b!", "b/c", "b/d", "b/d/e"}},
		{[]string{"a/b/c", "."}, []string{"a", "a/b", "a/b!", "a/b/c", "a/b/d", "a/b/d/e", "a/bc"}},
	} {
		to := newLocal(t)
		_, err := Pack(t.Context(), l, c.names, to, "x.zip", PackOptions{})
		must(t, err)
		if got := slices.Sorted(maps.Keys(tree(t, openPacked(t, to, "x.zip"), "."))); !slices.Equal(got, c.want) {
			t.Errorf("%d: the archive holds %q, want %q", i, got, c.want)
		}
	}
	for _, name := range []string{"", "/", "/a", "..", "../a", "a/../a", "a//b", "./a", "a/", "a\x00"} {
		_, err := Pack(t.Context(), l, []string{"a", name}, l, "x.zip", PackOptions{})
		is(t, err, fs.ErrInvalid)
	}
	for _, name := range []string{"../x.zip", "d/x.zip", "/x.zip", "x\x00.zip"} {
		_, err := Pack(t.Context(), l, []string{"a"}, l, name, PackOptions{})
		is(t, err, fs.ErrInvalid)
	}
	_, err := Pack(t.Context(), l, []string{"a"}, &fakeTarget{Local: l, windows: true}, "aux.zip", PackOptions{})
	is(t, err, ErrName)
	made, err := Pack(t.Context(), l, nil, l, "x.zip", PackOptions{})
	is(t, err, ErrNothing)
	_, err = Pack(t.Context(), newLocal(t), []string{"."}, l, "x.zip", PackOptions{})
	is(t, err, ErrNothing)
	_, err = Pack(t.Context(), l, []string{"none"}, l, "x.zip", PackOptions{})
	is(t, err, ErrIncomplete, fs.ErrNotExist)
	if made.Name != "" {
		t.Errorf("made %+v", made)
	}
	wantOnly(t, l, "a")
}

// TestPackIntoItself makes the archive in the folder it packs.
func TestPackIntoItself(t *testing.T) {
	for _, ending := range packable {
		l := newLocal(t)
		put(t, l, map[string]string{"a": "1", "b/c": "2"})
		_, err := Pack(t.Context(), l, []string{"."}, l, "all"+ending, packToy)
		must(t, err)
		wantTree(t, openPacked(t, l, "all"+ending), map[string]string{"a": "1", "b": "folder", "b/c": "2"})
	}
}

func TestPackTaken(t *testing.T) {
	for about, take := range map[string]func(at string) error{
		"a file": func(at string) error { return os.WriteFile(at, []byte("theirs"), 0o600) }, "an empty folder": func(at string) error { return os.Mkdir(at, 0o700) },
		"a link": func(at string) error { return os.Symlink("nowhere", at) },
	} {
		if about == "a link" {
			needLinks(t)
		}
		l := newLocal(t)
		put(t, l, map[string]string{"a": "1"})
		must(t, take(filepath.Join(l.root.Name(), "x.zip")))
		before := holds(t, l.root.Name())
		_, err := Pack(t.Context(), l, []string{"a"}, l, "x.zip", PackOptions{})
		is(t, err, fs.ErrExist)
		wantHolds(t, l.root.Name(), before)
		must(t, os.Remove(filepath.Join(l.root.Name(), "x.zip")))

		// Something may take the name at the last moment.
		late := &fakeTarget{Local: l, before: func(op, _ string) error {
			if op == "publish" {
				return take(filepath.Join(l.root.Name(), "x.zip"))
			}
			return nil
		}}
		_, err = Pack(t.Context(), l, []string{"a"}, late, "x.zip", PackOptions{})
		is(t, err, fs.ErrExist)
		wantHolds(t, l.root.Name(), before)
	}
}

// fakeSource is a Source that lets a test look into every call and change what it says.
type fakeSource struct {
	Source
	// before, where not nil, runs before every call. Its error is that of the call.
	before func(op, name string) error
	// info changes what Lstat, List and Stat say, and list replaces List.
	info func(Info) Info
	list func(name string) []Info

	mu sync.Mutex
}

type fakeSourceFile struct {
	File
	s    *fakeSource
	name string
}

func (s *fakeSource) call(op, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.before == nil {
		return nil
	}
	return s.before(op, name)
}

func (s *fakeSource) say(i Info, err error) (Info, error) {
	if s.info != nil && i.Mode.IsRegular() {
		i = s.info(i)
	}
	return i, err
}

func (s *fakeSource) Lstat(ctx context.Context, name string) (Info, error) {
	if err := s.call("lstat", name); err != nil {
		return Info{}, err
	}
	return s.say(s.Source.Lstat(ctx, name))
}

func (s *fakeSource) List(ctx context.Context, name string) ([]Info, error) {
	if err := s.call("list", name); err != nil {
		return nil, err
	}
	if s.list != nil {
		return s.list(name), nil
	}
	out, err := s.Source.List(ctx, name)
	for i := range out {
		out[i], _ = s.say(out[i], nil)
	}
	return out, err
}

func (s *fakeSource) Open(ctx context.Context, name string) (File, error) {
	if err := s.call("open", name); err != nil {
		return nil, err
	}
	f, err := s.Source.Open(ctx, name)
	return fakeSourceFile{f, s, name}, err
}

func (f fakeSourceFile) ReadAt(ctx context.Context, p []byte, off int64) (int, error) {
	if err := f.s.call("read", f.name); err != nil {
		return 0, err
	}
	return f.File.ReadAt(ctx, p, off)
}

func (f fakeSourceFile) Stat(ctx context.Context) (Info, error) {
	if err := f.s.call("stat", f.name); err != nil {
		return Info{}, err
	}
	return f.s.say(f.File.Stat(ctx))
}

// TestUnreadable names all that cannot be read and makes no archive.
func TestUnreadable(t *testing.T) {
	for _, op := range []string{"list", "open", "stat", "read"} {
		for _, ending := range packable {
			l := newLocal(t)
			put(t, l, map[string]string{"in/a/x": "1", "in/b/x": "2", "in/c/x": "3", "in/d/x": "4"})
			from := &fakeSource{Source: l, before: func(now, name string) error {
				if now == op && (strings.HasPrefix(name, "in/b") || strings.HasPrefix(name, "in/d")) {
					return named(name, fs.ErrPermission)
				}
				return nil
			}}
			made, err := Pack(t.Context(), from, []string{"in"}, l, "x"+ending, packToy)
			is(t, err, ErrIncomplete, fs.ErrPermission)
			var names []string
			for _, one := range made.Unread {
				is(t, one.Err, fs.ErrPermission)
				names = append(names, one.Name)
			}
			want := map[string][]string{"list": {"in/b", "in/d"}, "open": {"in/b/x", "in/d/x"}, "stat": {"in/b/x"}, "read": {"in/b/x"}}[op]
			if !slices.Equal(names, want) || made.Name != "" {
				t.Errorf("%s %s: %+v, want %q", op, ending, made, want)
			}
			wantOnly(t, l, "in")
		}
	}
}

// TestPackSpecial leaves out what is no file, folder or link, and packs the rest.
func TestPackSpecial(t *testing.T) {
	kinds := map[string]fs.FileMode{"pipe": fs.ModeNamedPipe, "socket": fs.ModeSocket, "disk": fs.ModeDevice, "tty": fs.ModeDevice | fs.ModeCharDevice, "odd": fs.ModeIrregular}
	l := newLocal(t)
	put(t, l, map[string]string{"in/a": "1", "in/disk": "", "in/odd": "", "in/pipe": "", "in/socket": "", "in/tty": ""})
	from := &fakeSource{Source: l, info: func(i Info) Info { i.Mode |= kinds[i.Name]; return i }}
	for _, ending := range packable {
		made, err := Pack(t.Context(), from, []string{"in"}, l, "x"+ending, packToy)
		must(t, err)
		var names []string
		for _, one := range made.Left {
			is(t, one.Err, ErrSpecial)
			names = append(names, one.Name)
		}
		if !slices.Equal(names, []string{"in/disk", "in/odd", "in/pipe", "in/socket", "in/tty"}) {
			t.Errorf("out are %q", names)
		}
		wantTree(t, openPacked(t, l, "x"+ending), map[string]string{"in": "folder", "in/a": "1"})
	}
	made, err := Pack(t.Context(), from, []string{"in/pipe"}, l, "none.zip", PackOptions{})
	is(t, err, ErrNothing)
	if len(made.Left) != 1 {
		t.Errorf("made %+v", made)
	}
}

// TestChangedWhilePacking fails for a file that got shorter or other content, and takes one that grew as it was.
func TestChangedWhilePacking(t *testing.T) {
	const size = 3 << 20
	for about, change := range map[string]func(at string) error{
		"shorter": func(at string) error { return os.Truncate(at, 1<<20) }, "grown": func(at string) error { return os.Truncate(at, size+1) },
		"touched": func(at string) error { return os.Chtimes(at, time.Time{}, longAgo.Add(time.Minute)) },
	} {
		for _, when := range []string{"lstat", "open", "read"} {
			for _, ending := range packable {
				l := newLocal(t)
				put(t, l, map[string]string{"a": strings.Repeat("x", size), "b": "2"})
				changed := false
				from := &fakeSource{Source: l, before: func(op, name string) error {
					// After the look at a, before its opening, or after its first block.
					if changed || name != map[string]string{"lstat": "b", "open": "a", "read": "a"}[when] || op != when {
						return nil
					}
					changed = true
					return change(filepath.Join(l.root.Name(), "a"))
				}}
				var last Progress
				opts := packToy
				opts.Progress = func(p Progress) { last = p }
				made, err := Pack(t.Context(), from, []string{"a", "b"}, l, "x"+ending, opts)
				if when == "read" && about != "grown" {
					is(t, err, ErrIncomplete, ErrChanged)
					if len(made.Unread) != 1 || made.Unread[0].Name != "a" {
						t.Errorf("%s %s: %+v", about, ending, made)
					}
					wantOnly(t, l, "a", "b")
					continue
				}
				must(t, err)
				want := size
				if when != "read" {
					want = map[string]int{"shorter": 1 << 20, "grown": size + 1, "touched": size}[about]
				}
				a := openPacked(t, l, "x"+ending)
				if content, err := contentOf(t, a, "a"); err != nil || len(content) != want {
					t.Errorf("%s %s %s: %d bytes, want %d, %v", about, when, ending, len(content), want, err)
				}
				if last.Bytes != last.TotalBytes || last.Bytes != int64(want)+1 {
					t.Errorf("%s %s %s: the progress ends at %+v", about, when, ending, last)
				}
			}
		}
	}
}

// TestStrangeSource has a Source that says what cannot be, or never ends.
func TestStrangeSource(t *testing.T) {
	l := newLocal(t)
	put(t, l, map[string]string{"in/a": "1"})
	good := Info{Name: "a", Size: 1, Mode: 0o644, ModTime: longAgo}
	for _, name := range []string{"", ".", "..", "/", "a/b", "../a", "/a", "a\x00", "\x1b[2J/"} {
		bad := good
		bad.Name = name
		from := &fakeSource{Source: l, list: func(string) []Info { return []Info{good, bad} }}
		made, err := Pack(t.Context(), from, []string{"in"}, l, "x.zip", PackOptions{})
		is(t, err, ErrIncomplete, fs.ErrInvalid)
		if len(made.Unread) != 1 || strings.ContainsFunc(err.Error(), func(r rune) bool { return r < ' ' }) {
			t.Errorf("%q: %+v, %q", name, made, err)
		}
	}
	for about, bad := range map[string]Info{
		"size": {Name: "b", Size: -1}, "no target": {Name: "b", Mode: fs.ModeSymlink}, "long target": {Name: "b", Mode: fs.ModeSymlink, Link: strings.Repeat("x", maxTarget+1)},
		"target": {Name: "b", Mode: fs.ModeSymlink, Link: "a\x00"},
	} {
		_, err := Pack(t.Context(), &fakeSource{Source: l, list: func(string) []Info { return []Info{good, bad} }}, []string{"in"}, l, "x.zip", PackOptions{})
		if !errors.Is(err, fs.ErrInvalid) {
			t.Errorf("%s: %v", about, err)
		}
	}
	folder := Info{Mode: fs.ModeDir | 0o755}
	for about, c := range map[string]struct {
		list func(name string) []Info
		want error
	}{
		"deep":    {func(string) []Info { folder := folder; folder.Name = "d"; return []Info{folder} }, errLongPath},
		"wide":    {func(string) []Info { return nameless(folder, 20) }, ErrTooLarge},
		"sockets": {func(string) []Info { return append(nameless(Info{Mode: fs.ModeSocket}, 20), nameless(folder, 21)[20]) }, ErrTooLarge},
	} {
		_, err := Pack(t.Context(), &fakeSource{Source: l, list: c.list}, []string{"in"}, l, "x.zip", PackOptions{MaxEntries: 5000})
		if !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", about, err, c.want)
		}
	}
	// A folder that changes while it is read may name one entry twice.
	from := &fakeSource{Source: l, list: func(string) []Info { return []Info{good, {Name: "a", Mode: fs.ModeDir}, good} }}
	_, err := Pack(t.Context(), from, []string{"in"}, l, "x.zip", PackOptions{})
	must(t, err)
	wantTree(t, openPacked(t, l, "x.zip"), map[string]string{"in": "folder", "in/a": "1"})
	from = &fakeSource{Source: l, info: func(i Info) Info { i.User = "\x1b\x00"; return i }}
	if _, err := Pack(t.Context(), from, []string{"in"}, l, "y.tgz", PackOptions{}); err == nil || strings.ContainsRune(err.Error(), 0x1b) {
		t.Errorf("error %q", err)
	}
	wantOnly(t, l, "in", "x.zip")
}

// nameless are n entries like info with names of their own.
func nameless(info Info, n int) []Info {
	out := make([]Info, n)
	for i := range out {
		out[i] = info
		out[i].Name = fmt.Sprint(i)
	}
	return out
}

// TestPackLimits finds that Read and Unpack take what was packed within the same limits, and that a little less is too
// much.
func TestPackLimits(t *testing.T) {
	l := newLocal(t)
	put(t, l, map[string]string{"a/b/c": strings.Repeat("x", 1000), "a/d/": "", "e": "1"})
	names := []string{"a/b/c", "a/d", "e"} // the folders a and a/b are only implied
	for _, ending := range packable {
		pack := func(entries int, size int64) (*Local, error) {
			to := newLocal(t)
			opts := packToy
			opts.MaxEntries, opts.MaxBytes = entries, size
			_, err := Pack(t.Context(), l, names, to, "x"+ending, opts)
			if err != nil {
				is(t, err, ErrTooLarge)
				wantOnly(t, to)
			}
			return to, err
		}
		size := int64(1001)
		if ending != ".zip" { // the headers and blocks of a tar archive count as well
			for size = tarBlock; size < 20_000; size += tarBlock {
				if _, err := pack(5, size); err == nil {
					break
				}
			}
		}
		for _, less := range []struct {
			entries int
			size    int64
		}{{4, size}, {5, size - 1}, {5, 1}} {
			if _, err := pack(less.entries, less.size); err == nil {
				t.Errorf("%s: %+v is enough", ending, less)
			}
		}
		to, err := pack(5, size)
		must(t, err)
		data, err := os.ReadFile(filepath.Join(to.root.Name(), "x"+ending))
		must(t, err)
		opts := withToy
		opts.MaxEntries, opts.MaxBytes = 5, size
		a, err := Read(t.Context(), file("x", data), opts)
		must(t, err)
		_, err = a.Unpack(t.Context(), to, "x", UnpackOptions{})
		must(t, err)
		opts.MaxBytes--
		if a, err = Read(t.Context(), file("x", data), opts); err == nil {
			_, err = a.Unpack(t.Context(), to, "y", UnpackOptions{})
		}
		is(t, err, ErrTooLarge)
	}

	// The directory of a zip file has a limit as well.
	var out bytes.Buffer
	all := &limited{&out, 1 << 20}
	z := zipPacker{zip.NewWriter(all), all, 10}
	must(t, z.add(toPack{inner: "a", info: Info{ModTime: longAgo}}, strings.NewReader("")))
	is(t, z.Close(), ErrTooLarge)
}

// TestPackStoppedAnywhere ends a packing at every call, by a stop and by an error, and finds nothing of it in the
// target.
func TestPackStoppedAnywhere(t *testing.T) {
	broken := errors.New("broken")
	files := newLocal(t)
	put(t, files, map[string]string{"in/a/b": "1", "in/a/deep/": "", "in/c": "2", "in/large": strings.Repeat("0123456789", 250_000), "one": "3"})
	for _, ending := range packable {
		for _, stopped := range []bool{true, false} {
			l := newLocal(t)
			for n, done := 1, false; !done; n++ {
				ctx, stop := context.WithCancelCause(t.Context())
				var mu sync.Mutex
				calls := 0
				step := func(string, string) error {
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
				made, err := Pack(ctx, &fakeSource{Source: files, before: step}, []string{"in", "one"}, &fakeTarget{Local: l, before: step}, "x"+ending, packToy)
				stop(nil)
				if done = calls < n; done {
					must(t, err)
					if n < 25 {
						t.Errorf("%s: only %d places to stop at", ending, n)
					}
					continue
				}
				// A stop during the last call comes too late, and that is a success.
				if err == nil && made.Name != "" && stopped {
					must(t, os.Remove(filepath.Join(l.root.Name(), made.Name)))
					continue
				}
				is(t, err, broken)
				if made.Name != "" || made.Leftover != nil {
					t.Errorf("%s, call %d: %+v", ending, n, made)
				}
				wantOnly(t, l)
			}
		}
	}
}

// cutTarget is a target whose stage ends Create after some bytes, with or without an error.
type cutTarget struct {
	*Local
	after int64
	err   error
}

type cutStage struct {
	Stage
	t cutTarget
}

func (c cutTarget) Stage(ctx context.Context) (Stage, error) {
	s, err := c.Local.Stage(ctx)
	return cutStage{s, c}, err
}

func (c cutStage) Create(ctx context.Context, name string, perm fs.FileMode, content io.Reader) error {
	return cmpErr(c.Stage.Create(ctx, name, perm, io.LimitReader(content, c.t.after)), func() error { return c.t.err })
}

// TestCutTarget has a disk that is full, and a target that takes only a part and says nothing.
func TestCutTarget(t *testing.T) {
	full := errors.New("the disk is full")
	files := newLocal(t)
	put(t, files, map[string]string{"a": strings.Repeat("0123456789", 250_000), "b": "2"})
	for _, ending := range packable {
		for _, err := range []error{full, nil} {
			for _, after := range []int64{0, 10, 200} {
				l := newLocal(t)
				made, got := Pack(t.Context(), files, []string{"a", "b"}, cutTarget{l, after, err}, "x"+ending, packToy)
				if want := map[bool]error{true: errCut, false: full}[err == nil]; !errors.Is(got, want) || made.Name != "" || len(made.Unread) > 0 {
					t.Errorf("%s after %d: %+v, %v, want %v", ending, after, made, got, want)
				}
				wantOnly(t, l)
			}
		}
	}
}

func TestPackLeftover(t *testing.T) {
	stuck := errors.New("stuck")
	for _, err := range []error{nil, fs.ErrPermission} {
		l := newLocal(t)
		put(t, l, map[string]string{"a": "1"})
		target := &fakeTarget{Local: l, stuck: stuck, before: func(op, _ string) error {
			if op == "publish" {
				return err
			}
			return nil
		}}
		made, got := Pack(t.Context(), l, []string{"a"}, target, "x.zip", PackOptions{})
		if !errors.Is(got, err) || (made.Name != "") != (err == nil) || made.Leftover != stuck {
			t.Errorf("%+v, %v", made, got)
		}
	}
}

// TestPackArchive packs what another archive holds, also in another format.
func TestPackArchive(t *testing.T) {
	members := []member{{name: "a/b", content: "1"}, {name: "a/l", link: "b"}, {name: "c/", mode: 0o755}, {name: "bad\xff", content: "2"}}
	for _, ending := range packable {
		l := newLocal(t)
		a := readArchive(t, "a", tarOf(t, members...))
		_, err := Pack(t.Context(), a, []string{"."}, l, "x"+ending, packToy)
		must(t, err)
		wantTree(t, openPacked(t, l, "x"+ending), tree(t, a, "."))
		made, err := Pack(t.Context(), readArchive(t, "a", tarOf(t, append(members, member{name: "../up", content: "x"})...)), []string{"."}, l, "y"+ending, packToy)
		must(t, err)
		if len(made.Left) != 1 || !errors.Is(made.Left[0].Err, ErrSpecial) {
			t.Errorf("%s: %+v", ending, made)
		}
	}
	_, err := Pack(t.Context(), readArchive(t, "a.zip", locked(zipOf(t, zip.Deflate, member{name: "a", content: "1"}))), []string{"a"}, newLocal(t), "x.zip", PackOptions{})
	is(t, err, ErrIncomplete, ErrEncrypted)
}

// TestPublishFile gives a file its name without replacing anything, and lets the caller try another one.
func TestPublishFile(t *testing.T) {
	l := newLocal(t)
	put(t, l, map[string]string{"taken": "theirs"})
	s, err := l.Stage(t.Context())
	must(t, err)
	must(t, s.Create(t.Context(), "f", 0o600, strings.NewReader("ours")))
	is(t, s.PublishFile(t.Context(), "f", "taken"), fs.ErrExist)
	is(t, s.PublishFile(t.Context(), "f", path.Join("d", "x")), fs.ErrInvalid)
	is(t, s.PublishFile(t.Context(), "none", "x"), fs.ErrNotExist)
	must(t, s.PublishFile(t.Context(), "f", "free"))
	must(t, s.Discard(t.Context()))
	wantHolds(t, l.root.Name(), map[string]string{"taken": "theirs", "free": "ours"})
}
