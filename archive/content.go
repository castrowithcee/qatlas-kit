package archive

import (
	"archive/zip"
	"compress/flate"
	"context"
	"errors"
	"fmt"
	"hash"
	"hash/crc32"
	"io"
	"io/fs"
	"sync"
)

// content reads one entry from its start and checks it at its end.
type content struct {
	src  *source
	in   io.Reader
	left int64
	// sum is nil for an entry without a checksum.
	sum  hash.Hash32
	want uint32
	// tar is the stream in comes from, if any.
	tar *tarStream
	// bad is what finish has found. Who asks for no more than the entry holds does not see it as the error of a Read.
	bad error
}

func (c *content) Read(p []byte) (int, error) {
	if c.left == 0 {
		return 0, io.EOF
	}
	if err := c.src.check(); err != nil {
		return 0, err
	}
	n, err := c.in.Read(p[:min(int64(len(p)), c.left)])
	c.left -= int64(n)
	if c.sum != nil {
		_, _ = c.sum.Write(p[:n])
	}
	switch {
	case c.left > 0 && err == io.EOF:
		return n, io.ErrUnexpectedEOF
	case c.left == 0 && c.sum != nil:
		c.bad = c.finish()
		return n, c.bad
	case err == io.EOF:
		err = nil
	}
	return n, err
}

func (c *content) finish() error {
	if n, err := io.CopyN(io.Discard, c.in, 1); n != 0 {
		return errors.New("more data than the entry says")
	} else if err != io.EOF {
		return err
	}
	if c.sum.Sum32() != c.want {
		return zip.ErrChecksum
	}
	return nil
}

// zipContent starts reading the entry n of a zip archive.
func (cat *catalog) zipContent(src *source, n *node) (*content, error) {
	if n.zip.Flags&1 != 0 {
		return nil, ErrEncrypted
	}
	if n.zip.Method != zip.Store && n.zip.Method != zip.Deflate {
		return nil, fmt.Errorf("%w: compression method %d", errors.ErrUnsupported, n.zip.Method)
	}
	off, err := cat.zipOffset(src, n)
	if err != nil {
		return nil, err
	}
	var in io.Reader = io.NewSectionReader(src, off, int64(n.zip.CompressedSize64))
	if n.zip.Method == zip.Deflate {
		in = flate.NewReader(in)
	}
	return &content{src: src, in: in, left: n.info.Size, sum: crc32.NewIEEE(), want: n.zip.CRC32}, nil
}

// zipOffset is where the data of n starts, which the header before it tells.
func (cat *catalog) zipOffset(src *source, n *node) (int64, error) {
	cat.zips.Lock()
	defer cat.zips.Unlock()
	cat.via.src, cat.via.left = src, maxZipDirectory
	defer func() { cat.via.src = nil }()
	return n.zip.DataOffset()
}

func tarContent(t *tarStream, n *node) (*content, error) {
	for t.next <= n.index {
		if _, err := t.header(); err != nil {
			if err == io.EOF {
				err = io.ErrUnexpectedEOF
			}
			return nil, err
		}
	}
	return &content{src: t.src, in: t.tar, left: n.info.Size, tar: t}, nil
}

// maxTarget is longer than the target any system takes.
const maxTarget = 4 << 10

// info describes n. The target of a link in a zip archive is the content of an entry and is read once.
func (v *view) info(n *node) (Info, error) {
	if n.zip == nil || n.info.Mode.Type() != fs.ModeSymlink {
		return n.info, nil
	}
	v.cat.links.Lock()
	defer v.cat.links.Unlock()
	if n.info.Link != "" || n.noLink {
		return n.info, nil
	}
	target, err := v.target(n)
	if v.src.err != nil {
		return Info{}, v.src.fail(v.name, err)
	}
	// Only the link itself is of no use when its target cannot be read.
	n.info.Link, n.noLink = target, err != nil || target == ""
	return n.info, nil
}

func (v *view) target(n *node) (string, error) {
	if n.info.Size > maxTarget {
		return "", errors.New("the target is too long")
	}
	c, err := v.cat.zipContent(v.src, n)
	if err != nil {
		return "", err
	}
	data, err := io.ReadAll(c)
	return string(data), err
}

// entryFile is an entry open for reading.
type entryFile struct {
	cat   *catalog
	cache *Cache
	node  *node
	info  Info
	// name is what the caller asked for.
	name string
	// packed is the archive, which stays open.
	packed File

	mu     sync.Mutex
	closed bool
	// data is the whole content once it is kept.
	data []byte
	// direct is where the content starts in the packed file if it is there as it is, or -1.
	direct int64
	// in reads on at pos.
	in  *content
	pos int64
}

// open starts with the content, so that what is wrong with it comes up here where it can.
func (v *view) open(n *node, cache *Cache) (File, error) {
	info, err := v.info(n)
	if err != nil {
		return nil, err
	}
	f := &entryFile{cat: v.cat, cache: cache, node: n, info: info, name: v.name, packed: v.src.file, direct: -1}
	if n.zip == nil {
		f.direct = n.data
	}
	if f.data = cache.content(n); f.data != nil || f.direct >= 0 {
		return f, nil
	}
	if err := f.start(v.src.ctx); err != nil {
		return nil, err
	}
	return f, nil
}

func (f *entryFile) start(ctx context.Context) (err error) {
	src := newSource(ctx, f.packed, f.cat.archive.Size)
	f.pos = 0
	if f.node.zip != nil {
		f.in, err = f.cat.zipContent(src, f.node)
	} else {
		t := f.cache.resume(f.cat, f.node, src)
		if t == nil {
			t = newTarStream(f.cat, src)
		}
		src = t.src
		f.in, err = tarContent(t, f.node)
	}
	if err != nil {
		f.in = nil
		return src.fail(f.name, err)
	}
	return nil
}

func (f *entryFile) ReadAt(ctx context.Context, p []byte, off int64) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch err := ctx.Err(); {
	case err != nil:
		return 0, named(f.name, err)
	case f.closed:
		return 0, named(f.name, fs.ErrClosed)
	case off < 0:
		return 0, named(f.name, fs.ErrInvalid)
	case off >= f.info.Size:
		return 0, io.EOF
	}
	want := p[:min(int64(len(p)), f.info.Size-off)]
	n, err := f.readAt(ctx, want, off)
	if err != nil {
		f.in = nil
		return n, err
	}
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}

// readAt fills p, which does not go beyond the end.
func (f *entryFile) readAt(ctx context.Context, p []byte, off int64) (int, error) {
	if f.data == nil && f.direct >= 0 {
		n, err := f.packed.ReadAt(ctx, p, f.direct+off)
		switch {
		case n == len(p):
			return n, nil
		case err == nil, errors.Is(err, io.EOF):
			err = damage{io.ErrUnexpectedEOF}
		}
		return n, named(f.name, err)
	}
	if f.data == nil && (f.in == nil || f.info.Size > keepOne && off < f.pos) {
		if err := f.start(ctx); err != nil {
			return 0, err
		}
	}
	if f.data == nil {
		f.in.src.ctx = ctx
		if f.info.Size > keepOne {
			n, err := f.stream(p, off)
			if err != nil {
				err = f.in.src.fail(f.name, err)
			}
			return n, err
		}
		if err := f.load(); err != nil {
			return 0, f.in.src.fail(f.name, err)
		}
	}
	return copy(p, f.data[off:]), nil
}

// stream reads on to off and then fills p.
func (f *entryFile) stream(p []byte, off int64) (int, error) {
	skipped, err := io.CopyN(io.Discard, f.in, off-f.pos)
	f.pos += skipped
	if err != nil {
		return 0, err
	}
	n, err := io.ReadFull(f.in, p)
	f.pos += int64(n)
	if err == nil {
		err = f.in.bad
	}
	return n, err
}

// load keeps the whole content, so that the packed file is no longer needed.
func (f *entryFile) load() error {
	data, err := io.ReadAll(f.in)
	if err != nil {
		return err
	}
	f.data = data
	f.cache.keep(f.node, data)
	f.release()
	return nil
}

// release leaves the stream for the entry after this one.
func (f *entryFile) release() {
	if f.in != nil && f.in.tar != nil && f.in.src.err == nil {
		f.cache.park(f.in.tar)
	}
	f.in = nil
}

func (f *entryFile) Stat(ctx context.Context) (Info, error) { return f.info, ctx.Err() }

func (f *entryFile) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.release()
	f.closed = true
	return nil
}
