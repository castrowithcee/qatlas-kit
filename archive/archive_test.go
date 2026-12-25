package archive

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func wantTree(t testing.TB, a Source, want map[string]string) {
	t.Helper()
	if got := tree(t, a, "."); !maps.Equal(got, want) {
		t.Errorf("the archive holds\n%.3000q, want\n%.3000q", got, want)
	}
}

func TestFormats(t *testing.T) {
	for ending, pack := range packers {
		// The name of the file must not matter.
		for _, name := range []string{"a" + ending, "data"} {
			t.Run(name+ending, func(t *testing.T) {
				data := pack(t,
					member{name: "./docs/"}, member{name: "docs/a.txt", content: "first"}, member{name: "no/folder/entry", content: "deep"},
					member{name: "docs/a.txt", content: "second"}, member{name: "link", link: "docs/a.txt"}, member{name: "up", link: "no/../docs"},
					member{name: "out", link: "../../x"}, member{name: "abs", link: "/etc/passwd"}, member{name: "loop", link: "loop"},
					member{name: "bad\xff", content: "1"}, member{name: "bad\xfe", content: "2"}, member{name: "last"})
				a := readArchive(t, name, data)
				if found, err := Detect(t.Context(), file(name, data), withToy); err != nil || "."+found != ending || a.Format() != found {
					t.Errorf("Detect says %q, %v, and Format %q", found, err, a.Format())
				}
				wantTree(t, a, map[string]string{
					"docs": "folder", "docs/a.txt": "second", "no": "folder", "no/folder": "folder", "no/folder/entry": "deep",
					"link": "-> docs/a.txt", "up": "-> no/../docs", "out": "-> ../../x", "abs": "-> /etc/passwd", "loop": "-> loop",
					"bad\xff": "1", "bad\xfe": "2", "last": "",
				})
				for _, name := range []string{"link", "up/a.txt"} {
					if got, err := contentOf(t, a, name); err != nil || got != "second" {
						t.Errorf("%s holds %q, %v", name, got, err)
					}
				}
				for _, name := range []string{"out", "abs", "loop", "none", "docs/a.txt/x", "../x", "docs/../../x"} {
					_, err := a.Stat(t.Context(), name)
					is(t, err, fs.ErrNotExist)
					_, err = a.Open(t.Context(), name)
					is(t, err, fs.ErrNotExist)
				}
				_, err := a.Open(t.Context(), "docs")
				is(t, err, errors.ErrUnsupported)
				_, err = a.List(t.Context(), "last")
				is(t, err, fs.ErrNotExist)
			})
		}
	}
}

// TestJumps reads an entry that is too large to be kept in no order.
func TestJumps(t *testing.T) {
	want := make([]byte, 17<<20)
	for i := range want {
		want[i] = byte(i/1000*7 + i/256_000)
	}
	for ending, pack := range packers {
		a := readArchive(t, "a", pack(t, member{name: "first"}, member{name: "large", content: string(want)}))
		f, err := a.Open(t.Context(), "large")
		must(t, err)
		for _, off := range []int{5 << 20, 5<<20 + 1000, 16 << 20, 3, len(want) - 10} {
			p := make([]byte, 1000)
			n, err := f.ReadAt(t.Context(), p, int64(off))
			if rest := len(want) - off; n != min(len(p), rest) || rest < len(p) && err != io.EOF || rest >= len(p) && err != nil {
				t.Errorf("%s: ReadAt %d = %d, %v", ending, off, n, err)
			}
			if !bytes.Equal(p[:n], want[off:off+n]) {
				t.Errorf("%s: ReadAt %d returned other bytes", ending, off)
			}
		}
		must(t, f.Close())
		_, err = f.ReadAt(t.Context(), make([]byte, 1), 0)
		is(t, err, fs.ErrClosed)
	}
}

func TestInfo(t *testing.T) {
	for ending, pack := range packers {
		a := readArchive(t, "a"+ending, pack(t, member{name: "dir/"}, member{name: "dir/file", content: "12345", mode: 0o4755}))
		dir, err := a.Stat(t.Context(), "dir")
		must(t, err)
		if dir.Mode != fs.ModeDir|0o750 {
			t.Errorf("%s: the folder is %+v", ending, dir)
		}
		info, err := a.Stat(t.Context(), "dir/file")
		must(t, err)
		want := Info{Name: "file", Size: 5, Mode: fs.ModeSetuid | 0o755, ModTime: info.ModTime, UID: 7, GID: 8, User: "ann", Group: "staff"}
		if ending == ".zip" { // which names no owner
			want.UID, want.GID, want.User, want.Group = 1, 2, "user", "user"
		}
		if info != want || !info.ModTime.Equal(longAgo) {
			t.Errorf("%s: the file is %+v, want %+v of %v", ending, info, want, longAgo)
		}
	}
}

func TestEmpty(t *testing.T) {
	for ending, pack := range packers {
		wantTree(t, readArchive(t, "a"+ending, pack(t)), map[string]string{})
	}
}

// TestNoArchive has files that only look a little like an archive.
func TestNoArchive(t *testing.T) {
	gzipped := packed(t, func(out io.Writer) io.WriteCloser { return gzip.NewWriter(out) }, []byte("a log"))
	for name, data := range map[string][]byte{"text": []byte("hello"), "empty": nil, "log.gz": gzipped, "zeros": make([]byte, 4096), "cut": {0x1f, 0x8b}} {
		_, err := Read(t.Context(), file(name, data), withToy)
		is(t, err, ErrNoArchive)
		if found, err := Detect(t.Context(), file(name, data), withToy); found != "" || err != nil {
			t.Errorf("%s: %q, %v", name, found, err)
		}
	}
	// Without its compression the format is unknown.
	data := packers[".tar.toy"](t, member{name: "a"})
	_, err := Read(t.Context(), file("a.tar.toy", data), Options{})
	is(t, err, ErrNoArchive)
	for _, bad := range []Compression{{Format: "x", Match: toy.Match}, {Format: "x", NewReader: toy.NewReader}, {Match: toy.Match, NewReader: toy.NewReader}} {
		if _, err := Read(t.Context(), file("a", data), Options{Compressions: []Compression{bad}}); err == nil {
			t.Errorf("%+v is taken", bad)
		}
	}
}

func TestUnsafeNames(t *testing.T) {
	for ending, pack := range packers {
		wantTree(t, readArchive(t, "a"+ending, pack(t,
			member{name: "../up", content: "1"}, member{name: "/etc/passwd", content: "2"}, member{name: "a/../../up", content: "3"},
			member{name: "/etc/passwd", content: "4"}, member{name: `..\up`, content: "fine"}, member{name: ".."},
			member{name: "to", link: "/etc"}, member{name: "to/passwd", content: "5"}, member{name: "to", content: "6"},
		)), map[string]string{
			`..\up`: "fine", `(..\up)`: "unsafe", `\etc\passwd`: "unsafe", `a\..\..\up`: "unsafe", `\etc\passwd (4)`: "unsafe",
			"(..)": "unsafe", "to": "folder", "to/passwd": "5", "to (6)": "unsafe", "to (7)": "unsafe",
		})
	}
}

func TestHardLinks(t *testing.T) {
	for _, ending := range []string{".tar", ".tar.gz"} {
		wantTree(t, readArchive(t, "a"+ending, packers[ending](t, member{name: "one", content: "same"}, member{name: "two", hard: "one"},
			member{name: "one", content: "new"}, member{name: "none", hard: "../one"}, member{name: "self", hard: "self"})),
			map[string]string{"one": "new", "two": "same", "none": "unsafe", "self": "unsafe"})
	}
}

// TestEntries gives folders first, then the rest as it is in the archive.
func TestEntries(t *testing.T) {
	for ending, pack := range packers {
		members := []member{{name: "z", content: "1"}, {name: "d/"}, {name: "d/y", content: "2"}, {name: "c/x", content: "3"}, {name: "../up", content: "4"}, {name: "l", link: "z"}, {name: "z", content: "5"}}
		want := "c+ d d/y c/x (..\\up)! l z*"
		if ending != ".zip" {
			members = append(members, member{name: "h", hard: "d/y"})
			want = "c+ d d/y h=d/y c/x (..\\up)! l z*"
		}
		a := readArchive(t, "a"+ending, pack(t, members...))
		found, err := a.Entries(t.Context())
		must(t, err)
		var got []string
		for _, e := range found {
			for sign, is := range map[string]bool{"+": e.Implied, "*": e.Odd, "!": errors.Is(e.Err, ErrUnsafe), "=" + e.Same: e.Same != ""} {
				if is {
					e.Name += sign
				}
			}
			got = append(got, e.Name)
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%s: %q, want %q", ending, got, want)
		}
		inOrder := a.Sequence(t.Context(), []string{"z", "c/x", "d/y"})
		if packs := ending != ".zip" && ending != ".tar"; packs != slices.Equal(inOrder, []string{"d/y", "c/x", "z"}) || !packs && inOrder != nil {
			t.Errorf("%s: the order is %q", ending, inOrder)
		}
	}
}

func TestStem(t *testing.T) {
	for name, want := range map[string]string{"a.zip": "a", "a.b.TAR.GZ": "a.b", "a.tgz": "a", "a.tar": "a", "a.tar.toy": "a", "a.gz": "", ".zip": "", "zip": ""} {
		if got, ok := Stem(name, toy); ok != (want != "") || ok && got != want {
			t.Errorf("%s: %q, %v", name, got, ok)
		}
	}
	if got, ok := Stem("a.tar.toy"); ok {
		t.Errorf("an unknown ending gives %q", got)
	}
}

// TestStored has entries without compression, and a program in front of the archive that unpacks it.
func TestStored(t *testing.T) {
	data := zipOf(t, zip.Store, member{name: "a", content: "content"})
	wantTree(t, readArchive(t, "a.zip", data), map[string]string{"a": "content"})
	wantTree(t, readArchive(t, "a.zip", append([]byte("#!/bin/sh\n"), data...)), map[string]string{"a": "content"})
}

// TestOver keeps the directory of an archive for another open file.
func TestOver(t *testing.T) {
	for ending, pack := range packers {
		data := pack(t, member{name: "a", content: "1"}, member{name: "b", content: "2"})
		a := readArchive(t, "a"+ending, data)
		must(t, func() error { _, err := contentOf(t, a, "a"); return err }())
		again := file("moved", data)
		b, err := a.Over(t.Context(), again)
		must(t, err)
		if got, err := contentOf(t, b, "b"); err != nil || got != "2" || a.cat.format.unpack == nil && again.read.Load() == 0 {
			t.Errorf("%s: %q, %v after %d bytes", ending, got, err, again.read.Load())
		}
		again.mod = again.mod.Add(time.Minute)
		_, err = a.Over(t.Context(), again)
		is(t, err, ErrChanged)
	}
}

// TestOnePass opens many entries in order without beginning at the start each time.
func TestOnePass(t *testing.T) {
	var members []member
	random := rand.New(rand.NewPCG(1, 2))
	for i := range 50 {
		content := make([]byte, 10_000)
		for i := range content {
			content[i] = byte(random.Uint32())
		}
		members = append(members, member{name: fmt.Sprintf("%02d", i), content: string(content)})
	}
	f := file("a.tar.gz", packers[".tar.gz"](t, members...))
	a, err := Read(t.Context(), f, Options{})
	must(t, err)
	f.read.Store(0)
	for _, m := range members {
		if got, err := contentOf(t, a, m.name); err != nil || got != m.content {
			t.Fatalf("%s: %v", m.name, err)
		}
	}
	if n := f.read.Load(); n > int64(len(f.data)) {
		t.Errorf("%d bytes read of %d", n, len(f.data))
	}
}

func TestManyAtOnce(t *testing.T) {
	for ending, pack := range packers {
		var members []member
		for i := range 20 {
			members = append(members, member{name: fmt.Sprint(i), content: strings.Repeat(fmt.Sprint(i), 1000)}, member{name: fmt.Sprint("l", i), link: fmt.Sprint(i)})
		}
		a := readArchive(t, "a"+ending, pack(t, members...))
		var all sync.WaitGroup
		for i := range 20 {
			all.Go(func() {
				if got, err := contentOf(t, a, fmt.Sprint("l", 19-i)); err != nil || got != strings.Repeat(fmt.Sprint(19-i), 1000) {
					t.Errorf("%s: %.20q, %v", ending, got, err)
				}
			})
		}
		all.Wait()
	}
}
