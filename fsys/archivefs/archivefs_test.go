package archivefs_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"
	"sync"
	"testing"

	kit "github.com/castrowithcee/qatlas-kit/archive"
	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/archivefs"
	"github.com/castrowithcee/qatlas-kit/fsys/fsystest"
	"github.com/castrowithcee/qatlas-kit/fsys/local"
	"github.com/castrowithcee/qatlas-kit/fsys/memfs"
)

var withToy = archivefs.Options{Compressions: []kit.Compression{toy}}

func open(t testing.TB, files fsys.FS, o archivefs.Options) *archivefs.FS {
	t.Helper()
	out, err := archivefs.New(files, o)
	must(t, err)
	return out
}

// host is a host in memory with one archive.
type host struct {
	testing.TB
	mem   *memfs.FS
	files *archivefs.FS
	path  string
}

func newHost(t testing.TB, name string, data []byte) *host {
	t.Helper()
	h := &host{TB: t, mem: memfs.New(), path: memfs.HomeDir + "/" + name}
	h.files = open(t, h.mem, withToy)
	must(t, h.mem.Create(t.Context(), h.path, 0o644, bytes.NewReader(data)))
	return h
}

func (h *host) content(name string) (string, error) {
	f, err := h.files.Open(h.Context(), h.path+name)
	if err != nil {
		return "", err
	}
	defer f.Close()
	info, err := f.Stat(h.Context())
	must(h, err)
	data, err := io.ReadAll(io.NewSectionReader(fsys.ReaderAt(h.Context(), f), 0, info.Size))
	return string(data), err
}

func (h *host) holds(name, want string) {
	h.Helper()
	if got, err := h.content(name); err != nil || got != want {
		h.Errorf("%s holds %.40q, %v, want %.40q", name, got, err, want)
	}
}

// tree describes everything below dir.
func (h *host) tree(dir string) map[string]string {
	h.Helper()
	out := map[string]string{}
	entries, err := fsys.Entries(h.Context(), h.files, h.path+dir)
	must(h, err)
	for name, info := range entries {
		alone, err := h.files.Lstat(h.Context(), h.path+dir+"/"+name)
		must(h, err)
		if alone != info {
			h.Errorf("the list says %+v, Lstat %+v", info, alone)
		}
		at := dir + "/" + name
		switch {
		case info.Mode.IsDir():
			out[at] = "folder"
			for k, v := range h.tree(at) {
				out[k] = v
			}
		case info.Mode.Type() == fs.ModeSymlink:
			out[at] = "-> " + info.Link
		case info.Mode.Type() == fs.ModeIrregular:
			out[at] = "unsafe"
			_, err := h.files.Open(h.Context(), h.path+at)
			h.is(err, archivefs.ErrUnsafe)
		default:
			content, err := h.content(at)
			must(h, err)
			out[at] = content
		}
	}
	return out
}

func (h *host) is(err error, want ...error) {
	h.Helper()
	var e *fsys.Error
	for _, w := range want {
		if !errors.Is(err, w) || !errors.As(err, &e) {
			h.Errorf("error %v (%T), want an *fsys.Error that is %q", err, err, w)
		}
	}
}

func (h *host) want(want map[string]string) {
	h.Helper()
	got := h.tree("")
	if fmt.Sprint(got) != fmt.Sprint(want) {
		h.Errorf("the archive holds\n%v, want\n%v", got, want)
	}
}

// TestContract proves that paths outside of archives work as without this package.
func TestContract(t *testing.T) {
	fsystest.Run(t, func(t *testing.T) fsystest.Target {
		f := memfs.New()
		f.Lacks = map[fsys.Capability]bool{fsys.CanRun: true}
		return fsystest.Target{FS: open(t, f, archivefs.Options{}), Dir: memfs.HomeDir, Link: f.Link, Inode: f.Inode, SetFree: f.SetFree}
	})
}

func TestFormats(t *testing.T) {
	for ending, pack := range formats {
		// The name of the file must not matter.
		for _, name := range []string{"a" + ending, "data"} {
			t.Run(name+ending, func(t *testing.T) {
				h := newHost(t, name, pack(t,
					entry{name: "./docs/"}, entry{name: "docs/a.txt", content: "first"}, entry{name: "no/folder/entry", content: "deep"},
					entry{name: "docs/a.txt", content: "second"}, entry{name: "link", link: "docs/a.txt"}, entry{name: "up", link: "no/../docs"},
					entry{name: "out", link: "../../x"}, entry{name: "abs", link: "/etc/passwd"}, entry{name: "loop", link: "loop"},
					entry{name: "bad\xff", content: "1"}, entry{name: "bad\xfe", content: "2"},
					entry{name: "last"},
				))
				must(t, h.mem.Create(t.Context(), memfs.HomeDir+"/x", 0o644, strings.NewReader("outside")))
				h.want(map[string]string{
					"/docs": "folder", "/docs/a.txt": "second", "/no": "folder", "/no/folder": "folder", "/no/folder/entry": "deep",
					"/link": "-> docs/a.txt", "/up": "-> no/../docs", "/out": "-> ../../x", "/abs": "-> /etc/passwd", "/loop": "-> loop",
					"/bad\xff": "1", "/bad\xfe": "2", "/last": "",
				})
				h.holds("/link", "second")
				h.holds("/up/a.txt", "second")
				for _, name := range []string{"/out", "/abs", "/loop", "/none", "/docs/a.txt/x", "/../x", "/docs/../../x", "//etc/passwd"} {
					_, err := h.files.Stat(t.Context(), h.path+name)
					h.is(err, fsys.ErrNotExist)
					_, err = h.files.Open(t.Context(), h.path+name)
					h.is(err, fsys.ErrNotExist)
				}
				_, err := h.files.Open(t.Context(), h.path+"/docs")
				h.is(err, fsys.ErrUnsupported)
				_, err = h.files.List(t.Context(), h.path+"/last")
				h.is(err, fsys.ErrNotExist)
			})
		}
	}
}

func TestInfo(t *testing.T) {
	for ending, pack := range formats {
		t.Run(ending, func(t *testing.T) {
			h := newHost(t, "a"+ending, pack(t, entry{name: "dir/"}, entry{name: "dir/file", content: "12345"}))
			archiveItself, err := h.files.Stat(t.Context(), h.path)
			must(t, err)
			if !archiveItself.Mode.IsRegular() {
				t.Errorf("the archive is %v", archiveItself.Mode)
			}
			top, err := h.files.Stat(t.Context(), h.path+"/")
			must(t, err)
			if !top.Mode.IsDir() || top.Name != "a"+ending {
				t.Errorf("the top folder is %+v", top)
			}
			dir, err := h.files.Stat(t.Context(), h.path+"/dir")
			must(t, err)
			if dir.Mode != fs.ModeDir|0o750 {
				t.Errorf("the folder is %+v", dir)
			}
			info, err := h.files.Stat(t.Context(), h.path+"/dir/file")
			must(t, err)
			want := fsys.Info{Name: "file", Size: 5, Mode: 0o640, ModTime: info.ModTime, UID: 7, GID: 8, User: "ann", Group: "staff"}
			if ending == ".zip" {
				want.UID, want.GID, want.User, want.Group = memfs.UID, memfs.GID, "user", "user"
			}
			if info != want || !info.ModTime.Equal(changed) {
				t.Errorf("the file is %+v, want %+v of %v", info, want, changed)
			}
		})
	}
}

func TestEmpty(t *testing.T) {
	for ending, pack := range formats {
		newHost(t, "a"+ending, pack(t)).want(map[string]string{})
	}
}

// TestNoArchive gives the errors of the host for files that only look a little like an archive.
func TestNoArchive(t *testing.T) {
	for name, data := range map[string][]byte{
		"text": []byte("hello"), "empty": nil, "log.gz": packed(t, func(out io.Writer) io.WriteCloser { return gzip.NewWriter(out) }, []byte("a log")), "log.toy": packed(t, func(out io.Writer) io.WriteCloser { return zlib.NewWriter(out) }, []byte("a log")),
		"zeros": make([]byte, 4096), "cut": {0x1f, 0x8b},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHost(t, name, data)
			_, err := h.files.List(t.Context(), h.path)
			h.is(err, fsys.ErrNotExist)
			_, err = h.files.Stat(t.Context(), h.path+"/x")
			h.is(err, fsys.ErrNotExist)
			h.is(h.files.Mkdir(t.Context(), h.path+"/x", 0o755), fsys.ErrNotExist)
		})
	}
}

func TestUnsafeNames(t *testing.T) {
	for ending, pack := range formats {
		t.Run(ending, func(t *testing.T) {
			h := newHost(t, "a"+ending, pack(t,
				entry{name: "../up", content: "1"}, entry{name: "/etc/passwd", content: "2"}, entry{name: "a/../../up", content: "3"},
				entry{name: "/etc/passwd", content: "4"}, entry{name: `..\up`, content: "fine"}, entry{name: ".."},
				entry{name: "to", link: "/etc"}, entry{name: "to/passwd", content: "5"}, entry{name: "to", content: "6"},
			))
			h.want(map[string]string{
				`/..\up`: "fine", `/(..\up)`: "unsafe", `/\etc\passwd`: "unsafe", `/a\..\..\up`: "unsafe", `/\etc\passwd (4)`: "unsafe",
				"/(..)": "unsafe", "/to": "folder", "/to/passwd": "5", "/to (6)": "unsafe", "/to (7)": "unsafe",
			})
		})
	}
}

func TestHardLinks(t *testing.T) {
	for _, ending := range []string{".tar", ".tar.gz"} {
		h := newHost(t, "a"+ending, formats[ending](t, entry{name: "one", content: "same"}, entry{name: "two", hard: "one"},
			entry{name: "one", content: "new"}, entry{name: "none", hard: "../one"}, entry{name: "self", hard: "self"}))
		h.want(map[string]string{"/one": "new", "/two": "same", "/none": "unsafe", "/self": "unsafe"})
	}
}

// TestEntries gives folders first, then the rest as it is in the archive.
func TestEntries(t *testing.T) {
	for ending, make := range formats {
		entries := []entry{{name: "z", content: "1"}, {name: "d/", content: ""}, {name: "d/y", content: "2"}, {name: "c/x", content: "3"}, {name: "../up", content: "4"}, {name: "l", link: "z"}, {name: "z", content: "5"}}
		want := "c+ d d/y c/x (..\\up)! l z*"
		if ending != ".zip" {
			entries = append(entries, entry{name: "h", hard: "d/y"})
			want = "c+ d d/y h=d/y c/x (..\\up)! l z*"
		}
		h := newHost(t, "a"+ending, make(t, entries...))
		found, err := h.files.Entries(t.Context(), h.path)
		must(t, err)
		var got []string
		for _, e := range found {
			for sign, is := range map[string]bool{"+": e.Implied, "*": e.Odd, "!": errors.Is(e.Err, archivefs.ErrUnsafe), "=" + e.Same: e.Same != ""} {
				if is {
					e.Name += sign
				}
			}
			got = append(got, e.Name)
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%s: %q, want %q", ending, got, want)
		}
	}
}

// TestSpecialFiles lists devices and pipes, which cannot be opened.
func TestSpecialFiles(t *testing.T) {
	want := map[string]fs.FileMode{"char": fs.ModeDevice | fs.ModeCharDevice, "block": fs.ModeDevice, "fifo": fs.ModeNamedPipe}
	data := tarOf(t, entry{name: "char", kind: tar.TypeChar}, entry{name: "block", kind: tar.TypeBlock}, entry{name: "fifo", kind: tar.TypeFifo})
	h := newHost(t, "a.tar", data)
	entries, err := fsys.Entries(t.Context(), h.files, h.path)
	must(t, err)
	for name, mode := range want {
		if got := entries[name].Mode; got != mode|fs.ModeSetuid|0o600 {
			t.Errorf("%s is %v", name, got)
		}
		_, err = h.files.Open(t.Context(), h.path+"/"+name)
		h.is(err, fsys.ErrUnsupported)
	}
}

func TestNoChanges(t *testing.T) {
	for ending, pack := range formats {
		t.Run(ending, func(t *testing.T) {
			h := newHost(t, "a"+ending, pack(t, entry{name: "dir/file", content: "x"}))
			ctx, in, out := t.Context(), h.path+"/dir/file", memfs.HomeDir+"/new"
			must(t, h.mem.Create(ctx, memfs.HomeDir+"/old", 0o644, strings.NewReader("")))
			_, replace := h.files.Replace(ctx, in, strings.NewReader("y"), fsys.Version{})
			_, space := h.files.Space(ctx, in)
			h.mem.Command = func(_ context.Context, c fsys.Command) (int, error) {
				return 0, &fsys.Error{Op: fsys.OpRun, Path: c.Dir, Kind: fsys.ErrNotExist}
			}
			_, run := h.files.Run(ctx, fsys.Command{Args: []string{"ls"}, Dir: h.path + "/dir"})
			_, top := h.files.Run(ctx, fsys.Command{Args: []string{"ls"}, Dir: h.path})
			for name, err := range map[string]error{
				"Create": h.files.Create(ctx, h.path+"/new", 0o644, strings.NewReader("")), "Replace": replace, "Space": space,
				"Rename": h.files.Rename(ctx, in, out), "Rename into": h.files.Rename(ctx, memfs.HomeDir+"/old", h.path+"/old"),
				"RenameOver": h.files.RenameOver(ctx, in, out), "Remove": h.files.Remove(ctx, in), "Mkdir": h.files.Mkdir(ctx, h.path+"/new", 0o755),
				"Symlink": h.files.Symlink(ctx, "x", h.path+"/new"), "Chmod": h.files.Chmod(ctx, in, 0o600), "Chown": h.files.Chown(ctx, in, 1, 1),
				"SetModTime": h.files.SetModTime(ctx, in, changed), "Run": run, "Run at the top": top,
				"Create at the top": h.files.Create(ctx, h.path+"/", 0o644, strings.NewReader("")), "Remove the top": h.files.Remove(ctx, h.path+"/"),
			} {
				if !errors.Is(err, fsys.ErrUnsupported) {
					t.Errorf("%s: error %v", name, err)
				}
			}
			h.mem.Windows = true
			was, err := h.mem.Security(ctx, h.path)
			must(t, err)
			_, read := h.files.Security(ctx, in)
			for name, err := range map[string]error{"Security": read, "SetSecurity": h.files.SetSecurity(ctx, in, was, was)} {
				if !errors.Is(err, fsys.ErrUnsupported) {
					t.Errorf("%s: error %v", name, err)
				}
			}
			h.want(map[string]string{"/dir": "folder", "/dir/file": "x"})
		})
	}
}

// TestReplaced reads the archive again only after a change, and an open entry stays as it was.
func TestReplaced(t *testing.T) {
	for ending, pack := range formats {
		t.Run(ending, func(t *testing.T) {
			h := newHost(t, "a"+ending, pack(t, entry{name: "old", content: "1"}))
			h.want(map[string]string{"/old": "1"})
			must(t, h.mem.Remove(t.Context(), h.path))
			_, err := h.files.Stat(t.Context(), h.path+"/old")
			h.is(err, fsys.ErrNotExist)
			must(t, h.mem.Create(t.Context(), h.path, 0o644, bytes.NewReader(pack(t, entry{name: "new", content: "2"}))))
			h.want(map[string]string{"/new": "2"})
			must(t, h.mem.Remove(t.Context(), h.path))
			must(t, h.mem.Mkdir(t.Context(), h.path, 0o755))
			must(t, h.mem.Mkdir(t.Context(), h.path+"/real", 0o755))
			h.want(map[string]string{"/real": "folder"})
		})
	}
}

// TestChangedWhileRead tells a reader that what it got belongs to no state of the archive.
func TestChangedWhileRead(t *testing.T) {
	for ending, pack := range formats {
		t.Run(ending, func(t *testing.T) {
			before, after := pack(t, entry{name: "a", content: "first"}), pack(t, entry{name: "a", content: "other"}, entry{name: "b"})
			change := func(h *host) {
				info, err := h.mem.Stat(t.Context(), h.path)
				must(t, err)
				_, err = h.mem.Replace(t.Context(), h.path, bytes.NewReader(after), info.Version())
				must(t, err)
			}

			h := newHost(t, "a"+ending, before)
			f, err := h.files.Open(t.Context(), h.path+"/a")
			must(t, err)
			defer func() { _ = f.Close() }()
			change(h)
			_, err = f.ReadAt(t.Context(), make([]byte, 5), 0)
			h.is(err, fsys.ErrChanged)
			h.holds("/a", "other")

			h = newHost(t, "a"+ending, before)
			done := false
			h.mem.Before = func(_ context.Context, op fsys.Op, _ string) error {
				if op == fsys.OpRead && !done {
					done = true
					change(h)
				}
				return nil
			}
			_, err = h.files.List(t.Context(), h.path)
			h.is(err, fsys.ErrChanged)
			h.holds("/a", "other")
		})
	}
}

// TestLimits refuses what goes beyond the options and takes what just fits.
func TestLimits(t *testing.T) {
	for ending, pack := range formats {
		t.Run(ending, func(t *testing.T) {
			h := newHost(t, "a"+ending, pack(t, entry{name: "a", content: strings.Repeat("x", 100)}, entry{name: "b/c"}))
			o := withToy
			o.MaxEntries = 2
			h.files = open(t, h.mem, o)
			_, err := h.files.List(t.Context(), h.path)
			h.is(err, fsys.ErrUnsupported, archivefs.ErrTooLarge)
			o.MaxEntries = 3
			h.files = open(t, h.mem, o)
			h.holds("/a", strings.Repeat("x", 100))

			o.MaxBytes = 99
			h.files = open(t, h.mem, o)
			_, err = h.files.Open(t.Context(), h.path+"/a")
			h.is(err, fsys.ErrUnsupported, archivefs.ErrTooLarge)
		})
	}
}

// TestDefaultLimit holds a zero value of the options to a finite number of entries.
func TestDefaultLimit(t *testing.T) {
	deep := strings.Repeat("a/", 1000)
	var entries []entry
	for i := range kit.DefaultMaxEntries/1000 + 1 {
		entries = append(entries, entry{name: fmt.Sprintf("%d/%sx", i, deep)})
	}
	h := newHost(t, "a.tar.gz", formats[".tar.gz"](t, entries...))
	h.files = open(t, h.mem, archivefs.Options{})
	_, err := h.files.List(t.Context(), h.path)
	h.is(err, fsys.ErrUnsupported, archivefs.ErrTooLarge)
}

func TestBadOptions(t *testing.T) {
	for _, o := range []archivefs.Options{{MaxEntries: -1}, {MaxBytes: -1}, {Compressions: []kit.Compression{{Format: "x"}}}} {
		if _, err := archivefs.New(memfs.New(), o); !errors.Is(err, fsys.ErrInvalid) {
			t.Errorf("%+v: error %v", o, err)
		}
	}
}

// TestRights asks the host for the archive at every call, also when its directory is known.
func TestRights(t *testing.T) {
	h := newHost(t, "a.tar.gz", formats[".tar.gz"](t, entry{name: "a", content: "1"}))
	h.want(map[string]string{"/a": "1"})
	must(t, h.mem.Chmod(t.Context(), h.path, 0))
	_, err := h.files.List(t.Context(), h.path)
	h.is(err, fsys.ErrPermission)
	_, err = h.files.Open(t.Context(), h.path+"/a")
	h.is(err, fsys.ErrPermission)
}

func TestLostConnection(t *testing.T) {
	for ending, pack := range formats {
		t.Run(ending, func(t *testing.T) {
			h := newHost(t, "a"+ending, pack(t, entry{name: "a", content: "1"}))
			h.mem.Before = func(_ context.Context, op fsys.Op, _ string) error {
				if op == fsys.OpRead {
					return fsys.ErrDisconnected
				}
				return nil
			}
			_, err := h.files.List(t.Context(), h.path)
			h.is(err, fsys.ErrDisconnected)
			if errors.Is(err, archivefs.ErrDamaged) {
				t.Errorf("error %v blames the archive", err)
			}
		})
	}
}

func TestProgressAndCancel(t *testing.T) {
	// Random, so that the packed file is read in several steps.
	random := make([]byte, 256<<10)
	_, _ = rand.Read(random)
	h := newHost(t, "a.tar.gz", formats[".tar.gz"](t, entry{name: "a", content: string(random)}))
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	steps := 0
	_, err := h.files.List(archivefs.WithProgress(ctx, func(_, _ int64) {
		steps++
		cancel()
	}), h.path)
	h.is(err, context.Canceled)
	if steps == 0 {
		t.Error("no report of progress")
	}
	h.want(map[string]string{"/a": string(random)})
}

// TestKindAndOrder asks for what the archive is, which archive holds an entry and in which order to read entries.
func TestKindAndOrder(t *testing.T) {
	for ending, pack := range formats {
		h := newHost(t, "data", pack(t, entry{name: "a", content: "1"}, entry{name: "b", content: "2"}))
		kind, err := h.files.Kind(t.Context(), h.path)
		must(t, err)
		if kind != ending[1:] {
			t.Errorf("%s: kind %q", ending, kind)
		}
		if got := fsys.ArchiveOf(t.Context(), h.files, h.path+"/a"); got != h.path {
			t.Errorf("%s: %q holds the entry", ending, got)
		}
		if got := fsys.ArchiveOf(t.Context(), h.files, h.path); got != "" {
			t.Errorf("%s: %q holds the archive", ending, got)
		}
		order := fsys.Sequence(t.Context(), h.files, h.path, []string{h.path + "/b", h.path + "/a"})
		var want []string
		if strings.HasPrefix(ending, ".tar.") {
			want = []string{h.path + "/a", h.path + "/b"}
		}
		if fmt.Sprint(order) != fmt.Sprint(want) {
			t.Errorf("%s: order %q, want %q", ending, order, want)
		}
	}
}

type rooted struct{ fsys.FS }

func (rooted) Root() bool { return true }

func TestRoot(t *testing.T) {
	for _, c := range []struct {
		below fsys.FS
		want  bool
	}{{memfs.New(), false}, {rooted{memfs.New()}, true}} {
		if got := open(t, c.below, archivefs.Options{}).Root(); got != c.want {
			t.Errorf("Root = %v, want %v", got, c.want)
		}
	}
}

// TestTogether reads entries of one archive at the same time, which share its directory and its stream.
type summer struct{ fsys.FS }

func (s summer) Sums(ctx context.Context, paths []string) ([]fsys.Sum, error) {
	var out []fsys.Sum
	for _, name := range paths {
		_, err := s.Stat(ctx, name)
		out = append(out, fsys.Sum{Path: name, SHA256: "of " + name, Err: err})
	}
	return out, nil
}

// TestSums asks the way below for checksums and leaves the entries of an archive to be read.
func TestSums(t *testing.T) {
	h := newHost(t, "x.zip", zipOf(t, entry{name: "a", content: "1"}))
	if _, err := open(t, h.mem, archivefs.Options{}).Sums(t.Context(), []string{h.path}); !errors.Is(err, fsys.ErrUnsupported) {
		t.Errorf("a way without checksums gives %v", err)
	}
	missing := memfs.HomeDir + "/none"
	got, err := open(t, summer{h.mem}, archivefs.Options{}).Sums(t.Context(), []string{h.path, h.path + "/a", missing})
	must(t, err)
	if len(got) != 3 || got[0].Err != nil || got[0].SHA256 != "of "+h.path || !errors.Is(got[1].Err, fsys.ErrUnsupported) || !errors.Is(got[2].Err, fsys.ErrNotExist) {
		t.Errorf("got %+v", got)
	}
}

func TestTogether(t *testing.T) {
	var entries []entry
	for i := range 12 {
		entries = append(entries, entry{name: fmt.Sprintf("dir/%d", i), content: strings.Repeat(fmt.Sprint(i), 100*i)}, entry{name: fmt.Sprintf("link%d", i), link: "dir/1"})
	}
	for _, ending := range []string{".zip", ".tar", ".tar.gz", ".tar.toy"} {
		h := newHost(t, "a"+ending, formats[ending](t, entries...))
		var readers sync.WaitGroup
		for i := range 4 {
			readers.Go(func() {
				for j := range 12 {
					k := (j*(2*i+1) + i) % 12
					if got, err := h.content(fmt.Sprintf("/dir/%d", k)); err != nil || got != entries[2*k].content {
						t.Errorf("%s: entry %d holds %.20q, %v", ending, k, got, err)
					}
				}
				if infos, err := fsys.Entries(t.Context(), h.files, h.path); err != nil || infos["link3"].Link != "dir/1" {
					t.Errorf("%s: %v, %v", ending, infos["link3"], err)
				}
			})
		}
		readers.Wait()
	}
}

// TestLocal reads over the way to this device, which refuses every change in the archive as well.
func TestLocal(t *testing.T) {
	below, err := local.New(local.Options{})
	must(t, err)
	files := open(t, below, withToy)
	for ending, pack := range formats {
		ctx, dir := t.Context(), fsys.ParsePath(t.TempDir())
		name, data := dir+"/a"+ending, pack(t, entry{name: "dir/file", content: "x"})
		must(t, below.Create(ctx, name, 0o600, bytes.NewReader(data)))
		h := &host{TB: t, files: files, path: name}
		h.want(map[string]string{"/dir": "folder", "/dir/file": "x"})
		top, err := files.Stat(ctx, name+"/")
		must(t, err)
		if !top.Mode.IsDir() {
			t.Errorf("%s: the top folder is %v", ending, top.Mode)
		}
		in := name + "/dir/file"
		info, err := below.Stat(ctx, name)
		must(t, err)
		_, replace := files.Replace(ctx, in, strings.NewReader("y"), info.Version())
		for call, err := range map[string]error{
			"Create": files.Create(ctx, name+"/new", 0o600, strings.NewReader("")), "Replace": replace,
			"Rename": files.Rename(ctx, in, dir+"/out"), "Rename the top": files.Rename(ctx, name+"/", dir+"/out"),
			"RenameOver": files.RenameOver(ctx, in, dir+"/out"), "Remove": files.Remove(ctx, in),
			"Remove the top": files.Remove(ctx, name+"/"), "Mkdir": files.Mkdir(ctx, name+"/new", 0o700),
			"Symlink": files.Symlink(ctx, "x", name+"/new"), "Chmod": files.Chmod(ctx, in, 0o600),
			"Chown": files.Chown(ctx, in, -1, -1), "SetModTime": files.SetModTime(ctx, in, changed),
		} {
			if err == nil {
				t.Errorf("%s: %s succeeds", ending, call)
			}
		}
		after, err := below.Stat(ctx, name)
		must(t, err)
		entries, err := fsys.Entries(ctx, below, dir)
		must(t, err)
		if after.Version() != info.Version() || len(entries) != 1 {
			t.Errorf("%s: a call changed %v", ending, entries)
		}
	}
}
