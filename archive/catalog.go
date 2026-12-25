package archive

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"io/fs"
	"math"
	"strconv"
	"strings"
	"sync"
)

// catalog is the directory of one state of an archive. Only the targets of links change once it is there.
type catalog struct {
	archive Info
	format  format
	opts    Options
	root    *node
	// replaced are the names of the entries that a later one replaces.
	replaced []string

	links sync.Mutex
	// zips guards via, which the entries of a zip archive read through.
	zips sync.Mutex
	via  *switchable
}

// format is a kind of archive. The zero value stands for none.
type format struct {
	name    string
	endings []string
	match   func(head []byte) bool
	// unpack gives the tar archive in a packed one, and is nil for the others.
	unpack func(io.Reader) (io.Reader, error)
	// trailing is Compression.Trailing.
	trailing error
	// pack is Compression.NewWriter.
	pack func(io.Writer) (io.WriteCloser, error)
}

const zipped = "zip"

// formats are all that can be told apart, in the order they are tried.
func formats(more []Compression) []format {
	all := []format{
		{name: zipped, endings: []string{".zip"}, match: func(head []byte) bool {
			return bytes.HasPrefix(head, []byte("PK\x03\x04")) || bytes.HasPrefix(head, []byte("PK\x05\x06"))
		}},
		{name: "tar", endings: []string{".tar"}, match: isTar},
		{name: "tar.gz", endings: []string{".tar.gz", ".tgz"}, trailing: gzip.ErrHeader,
			match:  func(head []byte) bool { return bytes.HasPrefix(head, []byte("\x1f\x8b")) },
			unpack: func(in io.Reader) (io.Reader, error) { return gzip.NewReader(in) },
			pack:   func(out io.Writer) (io.WriteCloser, error) { return gzip.NewWriter(out), nil }},
	}
	for _, c := range more {
		all = append(all, format{name: c.Format, endings: c.Endings, match: c.Match, unpack: c.NewReader, trailing: c.Trailing, pack: c.NewWriter})
	}
	return all
}

// load reads the directory of the archive that file has open.
func load(ctx context.Context, file File, info Info, opts Options) (*catalog, error) {
	cat := &catalog{archive: info, opts: opts}
	src := newSource(ctx, file, info.Size)
	var err error
	if cat.format, err = detect(src, info.Name, formats(opts.Compressions)); err != nil {
		return nil, src.fail("", err)
	}
	if cat.format.name == "" {
		return nil, ErrNoArchive
	}
	b := newBuilder(info, opts.MaxEntries)
	if cat.format.name == zipped {
		cat.via, err = readZip(src, b)
	} else {
		src.report = opts.Progress
		err = readTar(newTarStream(cat, src), b)
	}
	if err != nil {
		return nil, src.fail("", err)
	}
	cat.root = b.finish()
	cat.replaced = b.replaced
	return cat, nil
}

const tarBlock = 512

// detect tells the format by the content. Only where that says nothing, as for an empty or damaged archive, the ending
// of the name counts.
func detect(src *source, name string, known []format) (format, error) {
	head, err := start(src)
	if err != nil {
		return format{}, err
	}
	var found, byName format
	for _, f := range known {
		if found.name == "" && f.match(head) {
			found = f
		}
		for _, ending := range f.endings {
			if byName.name == "" && strings.HasSuffix(strings.ToLower(name), strings.ToLower(ending)) {
				byName = f
			}
		}
	}
	if found.name == "" {
		return byName, nil
	}
	if found.unpack == nil {
		return found, nil
	}
	// A packed file still has to turn out to be a tar archive.
	_, _ = src.Seek(0, io.SeekStart)
	if r, err := found.unpack(src); err == nil {
		if head, err = start(r); err == nil && isTar(head) {
			return found, nil
		}
	}
	if src.err != nil {
		return format{}, src.err
	}
	if byName.name == "" || byName.name == zipped {
		return format{}, nil
	}
	return found, nil
}

// start reads the first block or what there is of it.
func start(r io.Reader) ([]byte, error) {
	head := make([]byte, tarBlock)
	n, err := io.ReadFull(r, head)
	if err == io.EOF || err == io.ErrUnexpectedEOF {
		err = nil
	}
	return head[:n], err
}

// isTar checks the sum in the header, which every kind of tar has.
func isTar(head []byte) bool {
	if len(head) < tarBlock {
		return false
	}
	want, err := strconv.ParseInt(strings.Trim(string(head[148:156]), " \x00"), 8, 32)
	if err != nil {
		return false
	}
	var unsigned, signed int64
	for i, c := range head {
		if i >= 148 && i < 156 {
			c = ' '
		}
		unsigned += int64(c)
		signed += int64(int8(c))
	}
	return want == unsigned || want == signed
}

// tarStream reads the entries of a tar archive in order.
type tarStream struct {
	cat *catalog
	src *source
	// in is the archive unpacked.
	in   io.Reader
	tar  *tar.Reader
	next int
}

// newTarStream starts at the beginning of the packed file. What is wrong with that comes up at the first header.
func newTarStream(cat *catalog, src *source) *tarStream {
	_, _ = src.Seek(0, io.SeekStart)
	t := &tarStream{cat: cat, src: src, in: src}
	if cat.format.unpack != nil {
		in, err := cat.format.unpack(src)
		if err != nil {
			in = failing{err}
		}
		t.in = &checked{src: src, in: in, left: cat.opts.MaxBytes}
	}
	t.tar = tar.NewReader(t.in)
	return t
}

type failing struct{ err error }

func (f failing) Read([]byte) (int, error) { return 0, f.err }

// checked looks at the context before every step and counts what is unpacked.
type checked struct {
	src *source
	in  io.Reader
	// left is how much more may come.
	left int64
}

func (c *checked) Read(p []byte) (int, error) {
	if err := c.src.check(); err != nil {
		return 0, err
	}
	n, err := c.in.Read(p)
	if c.left -= int64(n); c.left < 0 {
		return 0, ErrTooLarge
	}
	return n, err
}

func (t *tarStream) header() (*tar.Header, error) {
	if err := t.src.check(); err != nil {
		return nil, err
	}
	h, err := t.tar.Next()
	if h != nil && errors.Is(err, tar.ErrInsecurePath) {
		err = nil
	}
	if err == nil {
		t.next++
	}
	return h, err
}

func readTar(t *tarStream, b *builder) error {
	for {
		h, err := t.header()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if h.Typeflag == tar.TypeXGlobalHeader || h.Typeflag == 'V' { // the name of a volume
			if err := b.take(""); err != nil {
				return err
			}
			continue
		}
		n := &node{info: tarInfo(h), index: t.next - 1, data: -1}
		if t.cat.format.unpack == nil && !sparse(h) {
			n.data = t.src.pos
		}
		if h.Typeflag == tar.TypeLink {
			n = hardLink(b, h, n)
		}
		if err := b.add(strings.Clone(h.Name), n); err != nil {
			return err
		}
	}
	// The rest holds the checksum of the packed data.
	_, err := io.Copy(io.Discard, t.in)
	if trailing := t.cat.format.trailing; trailing != nil && errors.Is(err, trailing) {
		return nil // something else after the archive, which the programs ignore as well
	}
	return err
}

// hardLink is the entry that h names again, or n as an unsafe one when that is missing.
func hardLink(b *builder, h *tar.Header, n *node) *node {
	to := b.lookup(h.Linkname)
	if to == nil || to.info.Mode.IsDir() {
		n.info.Mode |= fs.ModeIrregular
		n.unsafe = true
		return n
	}
	same := *to
	return &same
}

func sparse(h *tar.Header) bool {
	if h.Typeflag == tar.TypeGNUSparse {
		return true
	}
	for key := range h.PAXRecords {
		if strings.HasPrefix(key, "GNU.sparse.") {
			return true
		}
	}
	return false
}

func tarInfo(h *tar.Header) Info {
	info := Info{
		Size: h.Size, Mode: fs.FileMode(h.Mode).Perm(), ModTime: h.ModTime, UID: h.Uid, GID: h.Gid,
		User: strings.Clone(h.Uname), Group: strings.Clone(h.Gname),
	}
	if h.Mode&0o4000 != 0 {
		info.Mode |= fs.ModeSetuid
	}
	if h.Mode&0o2000 != 0 {
		info.Mode |= fs.ModeSetgid
	}
	if h.Mode&0o1000 != 0 {
		info.Mode |= fs.ModeSticky
	}
	switch h.Typeflag {
	case tar.TypeDir:
		info.Mode |= fs.ModeDir
	case tar.TypeSymlink:
		info.Mode |= fs.ModeSymlink
		info.Link = strings.Clone(h.Linkname)
	case tar.TypeChar:
		info.Mode |= fs.ModeDevice | fs.ModeCharDevice
	case tar.TypeBlock:
		info.Mode |= fs.ModeDevice
	case tar.TypeFifo:
		info.Mode |= fs.ModeNamedPipe
	}
	return info
}

// maxZipDirectory limits the part of a zip file that names its entries.
const maxZipDirectory = 64 << 20

// switchable is what a zip.Reader reads from, so that its entries can be read through another open file later.
type switchable struct {
	src *source
	// left is how much may still be read while the directory is.
	left int
	// entries is how many there may be.
	entries int
}

func (s *switchable) ReadAt(p []byte, off int64) (int, error) {
	if s.left -= len(p); s.left < 0 {
		return 0, ErrTooLarge
	}
	n, err := s.src.ReadAt(p, off)
	// archive/zip reserves memory for as many entries as this record claims.
	const recordLen, count = 56, 32
	if n == recordLen && bytes.HasPrefix(p, []byte("PK\x06\x06")) && binary.LittleEndian.Uint64(p[count:]) > uint64(s.entries) {
		return 0, ErrTooLarge
	}
	return n, err
}

func readZip(src *source, b *builder) (*switchable, error) {
	via := &switchable{src: src, left: maxZipDirectory, entries: b.maxEntries}
	r, err := zip.NewReader(via, src.size)
	if err != nil && (r == nil || !errors.Is(err, zip.ErrInsecurePath)) {
		return nil, err
	}
	for i, f := range r.File {
		n := &node{info: zipInfo(f, b.archive), zip: f, index: i}
		if f.UncompressedSize64 > math.MaxInt64 || f.CompressedSize64 > math.MaxInt64 {
			return nil, errors.New("impossible size")
		}
		if err := b.add(f.Name, n); err != nil {
			return nil, err
		}
	}
	via.src = nil
	return via, nil
}

// zipInfo takes the owner from the archive, since a zip file names none.
func zipInfo(f *zip.File, archive Info) Info {
	info := archive
	info.Name, info.Size, info.Mode, info.ModTime = "", int64(f.UncompressedSize64), f.Mode(), f.Modified
	folder := strings.HasSuffix(f.Name, "/")
	if folder {
		info.Mode = info.Mode&^fs.ModeType | fs.ModeDir
	}
	if f.ExternalAttrs == 0 {
		info.Mode |= 0o644
		if folder {
			info.Mode |= 0o755
		}
	}
	return info
}
