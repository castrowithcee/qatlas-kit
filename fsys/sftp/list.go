package sftp

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

const (
	// window is how many parts of a directory are on their way at once. OpenSSH puts up to 100 entries into one.
	window = 32
	// partSize is how many entries Next collects at most from parts that have come already.
	partSize = 1000
	// maxEntries ends a list that has no end.
	maxEntries = 5_000_000
)

func (f *FS) List(ctx context.Context, name string) (fsys.Listing, error) {
	c, err := f.begin(ctx, fsys.OpList, name)
	if err != nil {
		return nil, err
	}
	l, err := f.list(ctx, c, name)
	if err != nil {
		return nil, c.fail(fsys.OpList, name, err)
	}
	return l, nil
}

func (f *FS) list(ctx context.Context, c *conn, name string) (*listing, error) {
	opened := c.send(typeOpendir, name)
	body, err := c.wait(ctx, opened, typeHandle)
	if err != nil {
		if ctx.Err() != nil {
			go func() { c.closeLate(opened) }()
		}
		return nil, err
	}
	handle, ok := body.string()
	if !ok {
		return nil, errProtocol
	}
	l := &listing{fs: f, conn: c, path: name, handle: handle}
	for range window {
		l.ask()
	}
	return l, nil
}

// closeLate closes a directory that opens after its caller has gone.
func (c *conn) closeLate(opened <-chan reply) {
	if body, err := c.wait(context.Background(), opened, typeHandle); err == nil {
		if handle, ok := body.string(); ok {
			c.send(typeClose, handle)
		}
	}
}

type listing struct {
	fs     *FS
	conn   *conn
	path   string
	handle string

	mu sync.Mutex
	// asked are the parts on their way; they come in this order.
	asked  []<-chan reply
	done   bool
	closed bool
	count  int
}

func (l *listing) ask() { l.asked = append(l.asked, l.conn.send(typeReaddir, l.handle)) }

func (l *listing) Next(ctx context.Context) ([]fsys.Info, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, l.conn.fail(fsys.OpList, l.path, err)
	}
	if err := l.fs.allowed(ctx, fsys.OpList, l.path); err != nil {
		return nil, err
	}
	var part []fsys.Info
	// Wait for the first part only, then take what is there.
	for len(part) == 0 || len(part) < partSize && len(l.asked[0]) > 0 {
		if l.done {
			break
		}
		body, err := l.conn.wait(ctx, l.asked[0], typeName)
		if err == nil {
			l.asked = l.asked[1:]
			l.ask()
			part, err = l.entries(part, body)
		}
		if errors.Is(err, io.EOF) && l.conn.alive() {
			l.done = true
		} else if err != nil {
			return nil, l.conn.fail(fsys.OpList, l.path, err)
		}
	}
	if len(part) == 0 {
		return nil, io.EOF
	}
	l.complete(ctx, part)
	return part, nil
}

// entries adds those of one answer. A name with a slash would lead out of the directory, so no honest host sends it.
func (l *listing) entries(part []fsys.Info, body fields) ([]fsys.Info, error) {
	n, ok := body.uint32()
	if l.count += int(n); l.count > maxEntries {
		return nil, errors.New("the host lists too many entries")
	}
	for range n {
		name, _ := body.string()
		_, _ = body.string() // the line of ls
		var info fsys.Info
		if info, ok = attributes(&body); !ok || name == "" || strings.ContainsAny(name, "/\x00") {
			return nil, errProtocol
		}
		if info.Name = name; name != "." && name != ".." {
			part = append(part, info)
		}
	}
	if !ok {
		return nil, errProtocol
	}
	return part, nil
}

// attributes reads what the protocol says about a file.
func attributes(body *fields) (fsys.Info, bool) {
	const (
		hasSize, hasOwner, hasMode, hasTimes = 1, 2, 4, 8
		hasMore                              = 1 << 31
	)
	var info fsys.Info
	flags, ok := body.uint32()
	if flags&hasSize != 0 {
		var size uint64
		size, ok = body.uint64()
		info.Size = max(int64(size), 0)
	}
	if flags&hasOwner != 0 {
		uid, _ := body.uint32()
		gid, _ := body.uint32()
		info.UID, info.GID = int(uid), int(gid)
	}
	info.NameOnly = flags&hasMode == 0
	if !info.NameOnly {
		var mode uint32
		mode, ok = body.uint32()
		info.Mode = fileMode(mode)
	}
	if flags&hasTimes != 0 {
		_, _ = body.uint32()
		var changed uint32
		changed, ok = body.uint32()
		info.ModTime = time.Unix(int64(changed), 0)
	}
	if flags&hasMore != 0 {
		var n uint32
		n, ok = body.uint32()
		for i := uint32(0); i < n && ok; i++ {
			_, _ = body.string()
			_, ok = body.string()
		}
	}
	return info, ok
}

func fileMode(mode uint32) fs.FileMode {
	out := fs.FileMode(mode & 0o777)
	switch mode & 0o170000 {
	case 0o040000:
		out |= fs.ModeDir
	case 0o120000:
		out |= fs.ModeSymlink
	case 0o060000:
		out |= fs.ModeDevice
	case 0o020000:
		out |= fs.ModeDevice | fs.ModeCharDevice
	case 0o010000:
		out |= fs.ModeNamedPipe
	case 0o140000:
		out |= fs.ModeSocket
	}
	for bit, special := range map[uint32]fs.FileMode{0o4000: fs.ModeSetuid, 0o2000: fs.ModeSetgid, 0o1000: fs.ModeSticky} {
		if mode&bit != 0 {
			out |= special
		}
	}
	return out
}

// complete adds the targets of symlinks and the names of owners, all at once.
func (l *listing) complete(ctx context.Context, part []fsys.Info) {
	var all sync.WaitGroup
	all.Go(func() { l.fs.learnNames(ctx, l.conn, part) })
	room := make(chan struct{}, 64)
	for i := range part {
		if part[i].Mode&fs.ModeSymlink == 0 {
			continue
		}
		room <- struct{}{}
		all.Go(func() {
			defer func() { <-room }()
			// A link that has gone meanwhile stays without a target.
			part[i].Link, _ = await(ctx, l.conn, func() (string, error) { return l.conn.client.ReadLink(path.Join(l.path, part[i].Name)) }, nil)
		})
	}
	all.Wait()
	l.conn.names.fill(part)
}

func (l *listing) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.closed {
		l.closed = true
		l.conn.send(typeClose, l.handle)
	}
	return nil
}
