package archive

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"context"
	"errors"
	"io"
	"io/fs"
	"path"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// member is what a test puts into an archive. A name with "/" at its end is a folder, link makes a symlink, hard a hard
// link, and kind anything else of a tar archive.
type member struct {
	name, content, link, hard string
	mode                      int64
	kind                      byte
}

var longAgo = time.Date(2025, 3, 4, 5, 6, 8, 0, time.UTC)

// toy is a compression that an application brings.
var toy = Compression{
	Format:    "tar.toy",
	Endings:   []string{".tar.toy", ".ttoy"},
	Match:     func(head []byte) bool { return bytes.HasPrefix(head, []byte{0x78}) },
	NewReader: func(in io.Reader) (io.Reader, error) { return zlib.NewReader(in) },
	NewWriter: func(out io.Writer) (io.WriteCloser, error) { return zlib.NewWriter(out), nil },
}

var withToy = Options{Compressions: []Compression{toy}}

// packers pack members in each format, by the ending of the file.
var packers = map[string]func(t testing.TB, members ...member) []byte{
	".zip": func(t testing.TB, members ...member) []byte { return zipOf(t, zip.Deflate, members...) },
	".tar": tarOf,
	".tar.gz": func(t testing.TB, members ...member) []byte {
		return packed(t, func(out io.Writer) io.WriteCloser { return gzip.NewWriter(out) }, tarOf(t, members...))
	},
	".tar.toy": func(t testing.TB, members ...member) []byte {
		return packed(t, func(out io.Writer) io.WriteCloser { return zlib.NewWriter(out) }, tarOf(t, members...))
	},
}

func must(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func is(t testing.TB, err error, want ...error) {
	t.Helper()
	for _, w := range want {
		if !errors.Is(err, w) {
			t.Errorf("error %v (%T), want one that is %q", err, err, w)
		}
	}
}

func (m member) rights(usual int64) fs.FileMode {
	if m.mode != 0 {
		usual = m.mode
	}
	return fs.FileMode(usual & 0o777)
}

func zipOf(t testing.TB, method uint16, members ...member) []byte {
	t.Helper()
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	for _, m := range members {
		h := &zip.FileHeader{Name: m.name, Method: method, Modified: longAgo}
		h.SetMode(m.rights(0o640))
		switch {
		case m.link != "":
			h.SetMode(fs.ModeSymlink | 0o777)
			m.content = m.link
		case strings.HasSuffix(m.name, "/"):
			h.SetMode(fs.ModeDir | m.rights(0o750))
			h.Method = zip.Store
		case m.mode&0o4000 != 0:
			h.SetMode(h.Mode() | fs.ModeSetuid)
		}
		f, err := w.CreateHeader(h)
		must(t, err)
		_, err = io.WriteString(f, m.content)
		must(t, err)
	}
	must(t, w.Close())
	return out.Bytes()
}

func tarOf(t testing.TB, members ...member) []byte {
	t.Helper()
	var out bytes.Buffer
	w := tar.NewWriter(&out)
	for _, m := range members {
		h := &tar.Header{Name: m.name, Typeflag: tar.TypeReg, Mode: int64(m.rights(0o640)) | m.mode&0o7000, Size: int64(len(m.content)),
			ModTime: longAgo, Uid: 7, Gid: 8, Uname: "ann", Gname: "staff"}
		switch {
		case m.kind != 0:
			h.Typeflag = m.kind
		case m.link != "":
			h.Typeflag, h.Linkname = tar.TypeSymlink, m.link
		case m.hard != "":
			h.Typeflag, h.Linkname = tar.TypeLink, m.hard
		case strings.HasSuffix(m.name, "/"):
			h.Typeflag, h.Mode = tar.TypeDir, int64(m.rights(0o750))
		}
		must(t, w.WriteHeader(h))
		_, err := io.WriteString(w, m.content)
		must(t, err)
	}
	must(t, w.Close())
	return out.Bytes()
}

func packed(t testing.TB, with func(io.Writer) io.WriteCloser, data []byte) []byte {
	t.Helper()
	var out bytes.Buffer
	w := with(&out)
	_, err := w.Write(data)
	must(t, err)
	must(t, w.Close())
	return out.Bytes()
}

// memFile is a File in memory.
type memFile struct {
	name string
	data []byte
	mod  time.Time
	// read counts the bytes read, and before, where not nil, runs before every read.
	read   atomic.Int64
	before func() error
}

func (f *memFile) ReadAt(ctx context.Context, p []byte, off int64) (int, error) {
	if f.before != nil {
		if err := f.before(); err != nil {
			return 0, err
		}
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	n, err := bytes.NewReader(f.data).ReadAt(p, off)
	f.read.Add(int64(n))
	return n, err
}

func (f *memFile) Stat(context.Context) (Info, error) {
	return Info{Name: f.name, Size: int64(len(f.data)), Mode: 0o644, ModTime: f.mod, UID: 1, GID: 2, User: "user", Group: "user"}, nil
}

func (f *memFile) Close() error { return nil }

func file(name string, data []byte) *memFile { return &memFile{name: name, data: data, mod: longAgo} }

func readArchive(t testing.TB, name string, data []byte) *Archive {
	t.Helper()
	a, err := Read(t.Context(), file(name, data), withToy)
	must(t, err)
	return a
}

func contentOf(t testing.TB, a Source, name string) (string, error) {
	t.Helper()
	f, err := a.Open(t.Context(), name)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat(t.Context())
	must(t, err)
	data, err := io.ReadAll(io.NewSectionReader(readerAt{t.Context(), f}, 0, info.Size))
	return string(data), err
}

// tree describes everything below dir.
func tree(t testing.TB, a Source, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	entries, err := a.List(t.Context(), dir)
	must(t, err)
	for _, info := range entries {
		at := path.Join(dir, info.Name)
		alone, err := a.Lstat(t.Context(), at)
		must(t, err)
		if alone != info {
			t.Errorf("the list says %+v, Lstat %+v", info, alone)
		}
		switch info.Mode.Type() {
		case fs.ModeDir:
			out[at] = "folder"
			for k, v := range tree(t, a, at) {
				out[k] = v
			}
		case fs.ModeSymlink:
			out[at] = "-> " + info.Link
		case fs.ModeIrregular:
			out[at] = "unsafe"
			_, err := a.Open(t.Context(), at)
			is(t, err, ErrUnsafe)
		default:
			content, err := contentOf(t, a, at)
			must(t, err)
			out[at] = content
		}
	}
	return out
}
