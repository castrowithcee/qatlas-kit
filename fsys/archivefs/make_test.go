package archivefs_test

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"io"
	"io/fs"
	"strings"
	"testing"
	"time"

	kit "github.com/castrowithcee/qatlas-kit/archive"
)

// entry is what a test puts into an archive. A name with "/" at its end is a folder, link makes a symlink, hard a hard
// link, and kind anything else of a tar archive.
type entry struct {
	name, content, link, hard string
	kind                      byte
}

var changed = time.Date(2025, 3, 4, 5, 6, 8, 0, time.UTC)

// toy is a compression that an application brings.
var toy = kit.Compression{
	Format:    "tar.toy",
	Endings:   []string{".tar.toy"},
	Match:     func(head []byte) bool { return bytes.HasPrefix(head, []byte{0x78}) },
	NewReader: func(in io.Reader) (io.Reader, error) { return zlib.NewReader(in) },
}

// formats packs entries in each format, by the ending of the file.
var formats = map[string]func(t testing.TB, entries ...entry) []byte{
	".zip": zipOf,
	".tar": tarOf,
	".tar.gz": func(t testing.TB, entries ...entry) []byte {
		return packed(t, func(out io.Writer) io.WriteCloser { return gzip.NewWriter(out) }, tarOf(t, entries...))
	},
	".tar.toy": func(t testing.TB, entries ...entry) []byte {
		return packed(t, func(out io.Writer) io.WriteCloser { return zlib.NewWriter(out) }, tarOf(t, entries...))
	},
}

func must(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func zipOf(t testing.TB, entries ...entry) []byte {
	t.Helper()
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	for _, e := range entries {
		h := &zip.FileHeader{Name: e.name, Method: zip.Deflate, Modified: changed}
		h.SetMode(0o640)
		content := e.content
		switch {
		case e.link != "":
			h.SetMode(fs.ModeSymlink | 0o777)
			content = e.link
		case strings.HasSuffix(e.name, "/"):
			h.SetMode(fs.ModeDir | 0o750)
			h.Method = zip.Store
		}
		f, err := w.CreateHeader(h)
		must(t, err)
		_, err = io.WriteString(f, content)
		must(t, err)
	}
	must(t, w.Close())
	return out.Bytes()
}

func tarOf(t testing.TB, entries ...entry) []byte {
	t.Helper()
	var out bytes.Buffer
	w := tar.NewWriter(&out)
	for _, e := range entries {
		h := &tar.Header{Name: e.name, Typeflag: tar.TypeReg, Mode: 0o640, Size: int64(len(e.content)), ModTime: changed,
			Uid: 7, Gid: 8, Uname: "ann", Gname: "staff"}
		switch {
		case e.kind != 0:
			h.Typeflag, h.Mode = e.kind, 0o4600
		case e.link != "":
			h.Typeflag, h.Linkname = tar.TypeSymlink, e.link
		case e.hard != "":
			h.Typeflag, h.Linkname = tar.TypeLink, e.hard
		case strings.HasSuffix(e.name, "/"):
			h.Typeflag, h.Mode = tar.TypeDir, 0o750
		}
		must(t, w.WriteHeader(h))
		_, err := io.WriteString(w, e.content)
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
