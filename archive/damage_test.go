package archive

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"
	"testing"
	"time"
)

// walk reads everything the archive holds and returns the first error.
func walk(t testing.TB, name string, data []byte) error {
	a, err := Read(t.Context(), file(name, data), withToy)
	if err != nil {
		return err
	}
	entries, err := a.Entries(t.Context())
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.Err != nil {
			return e.Err
		}
		if e.Info.Mode.IsRegular() {
			if _, err := contentOf(t, a, e.Name); err != nil {
				return err
			}
		}
	}
	return nil
}

func TestTruncated(t *testing.T) {
	for ending, pack := range packers {
		data := pack(t, member{name: "a", content: strings.Repeat("0123456789", 100)}, member{name: "b", content: "b"})
		for _, n := range []int{1, 100, len(data) / 4, len(data) / 2} {
			is(t, walk(t, "a"+ending, data[:n]), ErrDamaged)
		}
	}
}

// TestChangedBytes has no archive that ends the program or gives wrong content without an error where the format has a
// checksum.
func TestChangedBytes(t *testing.T) {
	content := strings.Repeat("0123456789", 20)
	for ending, pack := range packers {
		data := pack(t, member{name: "a", content: content}, member{name: "l", link: "a"})
		for i := 0; i < len(data); i += 1 + len(data)/400 {
			bad := bytes.Clone(data)
			bad[i] ^= 0x55
			err := walk(t, "a"+ending, bad)
			if err != nil && strings.ContainsFunc(err.Error(), func(r rune) bool { return r < ' ' }) {
				t.Errorf("%s, byte %d: the error %q could control a terminal", ending, i, err)
			}
			a, err := Read(t.Context(), file("a"+ending, bad), withToy)
			if err != nil {
				continue
			}
			if got, err := contentOf(t, a, "a"); ending != ".tar" && err == nil && got != content {
				t.Errorf("%s, byte %d: wrong content without an error", ending, i)
			}
		}
	}
}

// TestChecksumAtTheEnd finds a wrong byte also when the last read asks for no more than there is.
func TestChecksumAtTheEnd(t *testing.T) {
	large := strings.Repeat("x", 17<<20)
	data := zipOf(t, zip.Store, member{name: "a", content: large})
	data[1000] = 'y'
	f, err := readArchive(t, "a.zip", data).Open(t.Context(), "a")
	must(t, err)
	_, err = f.ReadAt(t.Context(), make([]byte, len(large)), 0)
	is(t, err, ErrDamaged)
}

// locked marks every entry of a zip archive as protected by a password.
func locked(data []byte) []byte {
	data = bytes.Clone(data)
	for magic, flag := range map[string]int{"PK\x03\x04": 6, "PK\x01\x02": 8} {
		for at := 0; ; {
			i := bytes.Index(data[at:], []byte(magic))
			if i < 0 {
				break
			}
			at += i
			data[at+flag] |= 1
			at += len(magic)
		}
	}
	return data
}

func TestPassword(t *testing.T) {
	a := readArchive(t, "a.zip", locked(zipOf(t, zip.Deflate, member{name: "a", content: "secret"}, member{name: "l", link: "a"})))
	entries, err := a.List(t.Context(), ".")
	must(t, err)
	if len(entries) != 2 || entries[1].Link != "" {
		t.Errorf("entries %+v", entries)
	}
	_, err = a.Open(t.Context(), "a")
	is(t, err, ErrEncrypted)
}

func TestUnknownMethod(t *testing.T) {
	data := zipOf(t, zip.Store, member{name: "a", content: "x"})
	data[8], data[bytes.Index(data, []byte("PK\x01\x02"))+10] = 93, 93
	_, err := readArchive(t, "a.zip", data).Open(t.Context(), "a")
	is(t, err, errors.ErrUnsupported)
}

// TestManyEntries refuses directories that would take the memory of the device, also with folders nobody described.
func TestManyEntries(t *testing.T) {
	deep := strings.Repeat("a/", 60_000)
	_, err := Read(t.Context(), file("a", packers[".tar.gz"](t, member{name: "1/" + deep}, member{name: "2/" + deep})), Options{})
	is(t, err, ErrTooLarge)
	for ending, pack := range packers {
		data := pack(t, member{name: "a"}, member{name: "b/c"})
		_, err := Read(t.Context(), file("a"+ending, data), Options{MaxEntries: 2, Compressions: withToy.Compressions})
		is(t, err, ErrTooLarge)
		_, err = Read(t.Context(), file("a"+ending, data), Options{MaxEntries: 3, Compressions: withToy.Compressions})
		must(t, err)
	}
	for _, bad := range []Options{{MaxEntries: -1}, {MaxBytes: -1}} {
		if _, err := Read(t.Context(), file("a", packers[".tar"](t)), bad); err == nil {
			t.Errorf("%+v is taken", bad)
		}
	}
}

// hollow is a huge file that holds only its end.
type hollow struct {
	size int64
	end  []byte
}

func (h *hollow) Close() error                       { return nil }
func (h *hollow) Stat(context.Context) (Info, error) { return Info{Name: "a.zip", Size: h.size}, nil }

func (h *hollow) ReadAt(_ context.Context, p []byte, off int64) (int, error) {
	clear(p)
	if at := h.size - int64(len(h.end)); off+int64(len(p)) > at {
		copy(p[max(0, at-off):], h.end[max(0, off-at):])
	}
	if off+int64(len(p)) > h.size {
		return int(h.size - off), io.EOF
	}
	return len(p), nil
}

// TestClaimedEntries has a zip file that claims more entries than memory can hold.
func TestClaimedEntries(t *testing.T) {
	const size = 1 << 44
	le := binary.LittleEndian
	end := []byte("PK\x06\x06")
	end = le.AppendUint64(end, 44)
	end = append(end, make([]byte, 12)...)
	end = le.AppendUint64(end, size/40)
	end = le.AppendUint64(end, size/40)
	end = le.AppendUint64(end, 46) // size and place of the directory
	end = le.AppendUint64(end, 0)
	end = append(end, "PK\x06\x07\x00\x00\x00\x00"...)
	end = le.AppendUint64(end, size-98)
	end = le.AppendUint32(end, 1)
	end = append(end, "PK\x05\x06\x00\x00\x00\x00"...)
	end = append(end, bytes.Repeat([]byte{0xff}, 12)...)
	end = append(end, 0, 0)
	_, err := Read(t.Context(), &hollow{size: size, end: end}, Options{})
	is(t, err, ErrTooLarge)
}

// TestHugePackedTar ends at the limit, also for data behind the last entry, and soon after the context.
func TestHugePackedTar(t *testing.T) {
	zeros := string(make([]byte, 32<<20))
	gz := func(data []byte) []byte {
		return packed(t, func(out io.Writer) io.WriteCloser { return gzip.NewWriter(out) }, data)
	}
	inside := gz(tarOf(t, member{name: "a", content: zeros}, member{name: "b", content: zeros}))
	behind := gz(append(tarOf(t, member{name: "a"}), zeros...))
	for about, data := range map[string][]byte{"inside": inside, "behind": behind} {
		_, err := Read(t.Context(), file("a", data), Options{MaxBytes: 1 << 20})
		is(t, err, ErrTooLarge)
		ctx, cancel := context.WithTimeout(t.Context(), time.Millisecond)
		_, err = Read(ctx, file("a", data), Options{})
		cancel()
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("%s: error %v", about, err)
		}
	}
}

// FuzzNames puts any names into a directory. Nothing may lead out of it, and everything has to have a place.
func FuzzNames(f *testing.F) {
	f.Add("a/b\na\n../x\n/y\n\n.\n..", true)
	f.Add("a\na/\na/b/../c\n./a//b/", false)
	f.Add("x\nx (1)\n/x\n\\x\n\\x (3)", true)
	f.Fuzz(func(t *testing.T, names string, stored bool) {
		method := zip.Deflate
		if stored {
			method = zip.Store
		}
		var members []member
		for _, name := range strings.Split(names, "\n") {
			if len(name) > 200 || len(members) > 100 {
				return
			}
			members = append(members, member{name: name})
		}
		a := readArchive(t, "a.zip", zipOf(t, method, members...))
		found := tree(t, a, ".")
		for name := range found {
			if name != "." && (!fs.ValidPath(strings.ToValidUTF8(name, "?")) || strings.ContainsRune(name, 0) || path.Clean(name) != name) {
				t.Errorf("%q is no path in a folder", name)
			}
		}
		entries, err := a.Entries(t.Context())
		must(t, err)
		if len(entries) != len(found) {
			t.Errorf("%d entries, and %d in the tree", len(entries), len(found))
		}
	})
}

func TestQuotedNames(t *testing.T) {
	a := readArchive(t, "a", tarOf(t, member{name: "a\x1b]0;x\a"}, member{name: "/\x1b[2J"}))
	entries, err := a.Entries(t.Context())
	must(t, err)
	_, err = a.Open(t.Context(), "\x1b[2J")
	for _, err := range []error{err, entries[1].Err, fmt.Errorf("%w", ErrDamaged)} {
		if err == nil || strings.ContainsFunc(err.Error(), func(r rune) bool { return r < ' ' }) {
			t.Errorf("error %q", err)
		}
	}
}
