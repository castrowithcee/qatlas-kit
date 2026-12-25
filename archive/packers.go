package archive

import (
	"archive/tar"
	"archive/zip"
	"io"
	"io/fs"
	"math"
	"strings"
	"time"
)

// packer writes one format.
type packer interface {
	// add takes the next entry. content holds as many bytes as its size says.
	add(e toPack, content io.Reader) error
	Close() error
}

func newPacker(f format, out io.Writer, maxBytes int64) (packer, error) {
	if f.name == zipped {
		all := &limited{out, math.MaxInt64}
		return zipPacker{zip.NewWriter(all), all, maxZipDirectory - zipReserve}, nil
	}
	packed, err := f.pack(out)
	if err != nil {
		return nil, err
	}
	// Read counts the headers as well.
	return tarPacker{tar.NewWriter(&limited{packed, maxBytes}), packed}, nil
}

// limited fails when more than left bytes are written.
type limited struct {
	out  io.Writer
	left int64
}

func (l *limited) Write(p []byte) (int, error) {
	if l.left -= int64(len(p)); l.left < 0 {
		return 0, ErrTooLarge
	}
	return l.out.Write(p)
}

// zipReserve is for what Read takes of a zip file beside its directory, and for the rest of the last entry.
const zipReserve = 1 << 20

type zipPacker struct {
	*zip.Writer
	out *limited
	// directory is how large the end of the file may be, which names all entries.
	directory int64
}

func (z zipPacker) Close() error {
	if err := z.Flush(); err != nil {
		return err
	}
	z.out.left = z.directory
	return z.Writer.Close()
}

func (z zipPacker) add(e toPack, content io.Reader) error {
	h := &zip.FileHeader{Name: e.inner, Modified: e.info.ModTime, Method: zip.Deflate}
	// The format has no number for any other time.
	if at := h.Modified.Unix(); at < 0 || at > math.MaxUint32 {
		h.Modified = time.Unix(min(max(at, 0), math.MaxUint32), 0)
	}
	h.SetMode(e.info.Mode)
	switch e.info.Mode.Type() {
	case fs.ModeDir:
		h.Name += "/"
		h.Method = zip.Store
	case fs.ModeSymlink:
		h.Method = zip.Store
		content = strings.NewReader(e.info.Link)
	}
	w, err := z.CreateHeader(h)
	if err == nil && !e.info.Mode.IsDir() {
		_, err = io.Copy(w, content)
	}
	return err
}

type tarPacker struct {
	*tar.Writer
	packed io.Closer
}

func (t tarPacker) Close() error {
	if err := t.Writer.Close(); err != nil {
		return err
	}
	return t.packed.Close()
}

func (t tarPacker) add(e toPack, content io.Reader) error {
	i := e.info
	h := &tar.Header{Typeflag: tar.TypeReg, Name: e.inner, Size: i.Size, Mode: int64(i.Mode.Perm()), ModTime: i.ModTime.Truncate(time.Second),
		Uid: max(i.UID, 0), Gid: max(i.GID, 0), Uname: i.User, Gname: i.Group}
	for _, special := range []struct {
		mode fs.FileMode
		bit  int64
	}{{fs.ModeSetuid, 0o4000}, {fs.ModeSetgid, 0o2000}, {fs.ModeSticky, 0o1000}} {
		if i.Mode&special.mode != 0 {
			h.Mode |= special.bit
		}
	}
	switch i.Mode.Type() {
	case fs.ModeDir:
		h.Typeflag, h.Size = tar.TypeDir, 0
		h.Name += "/"
	case fs.ModeSymlink:
		h.Typeflag, h.Size, h.Linkname = tar.TypeSymlink, 0, i.Link
	}
	if err := t.WriteHeader(h); err != nil {
		return named(e.name, err)
	}
	_, err := io.Copy(t.Writer, content)
	return err
}
