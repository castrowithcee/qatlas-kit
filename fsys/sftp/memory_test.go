package sftp

import (
	"encoding/binary"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/fsys/fsystest"
)

// memory is a host of Unix in memory behind the protocol, so that the contract is checked wherever the client runs.
// It answers as the sftp-server of OpenSSH does, as far as the contract asks. All entries belong to one user, who is
// not root.
type memory struct {
	mu      sync.Mutex
	root    *node
	nodes   uint64
	room    int64 // bytes left for content
	handles map[string]*handle
	opened  int
}

type node struct {
	id           uint64
	mode         uint32 // type and permissions as stat has them
	atime, mtime uint32
	data         []byte
	target       string
	children     map[string]*node
	links        int
}

type handle struct {
	n           *node
	read, write bool
	names       []string // what a directory has not listed yet
}

const (
	memoryUser = 1000
	memoryHome = "/home"
	memoryDir  = "/test"

	typeMask, typeDir, typeFile, typeLink = 0o170000, 0o040000, 0o100000, 0o120000
)

func newMemory() *memory {
	m := &memory{room: 1 << 30, handles: map[string]*handle{}}
	m.root = m.node(typeDir | 0o755)
	for _, dir := range []string{memoryHome, memoryDir} {
		m.root.children[dir[1:]] = m.node(typeDir | 0o755)
	}
	return m
}

func (m *memory) node(mode uint32) *node {
	m.nodes++
	now := uint32(time.Now().Unix())
	n := &node{id: m.nodes, mode: mode, atime: now, mtime: now, links: 1}
	if mode&typeMask == typeDir {
		n.children = map[string]*node{}
	}
	return n
}

// place is an entry and the directory that holds it, n nil where the directory has no such name.
type place struct {
	dir  *node
	name string
	n    *node
}

// find walks path as the kernel does and returns a status code. A directory on the way needs the right x.
func (m *memory) find(path string, follow bool) (place, uint32) {
	stack := []*node{m.root}
	at := place{n: m.root}
	parts := strings.Split(path, "/")
	for links := 0; len(parts) > 0; {
		name := parts[0]
		parts = parts[1:]
		dir := stack[len(stack)-1]
		switch {
		case name == "" || name == ".":
			continue
		case len(name) > 255:
			return place{}, codeBadMessage
		case dir.mode&0o100 == 0:
			return place{}, codePermission
		case name == "..":
			stack = stack[:max(len(stack)-1, 1)]
			at = place{n: stack[len(stack)-1]}
			continue
		}
		n := dir.children[name]
		at = place{dir, name, n}
		last := !slices.ContainsFunc(parts, func(p string) bool { return p != "" })
		switch {
		case n == nil && last:
			return at, 0
		case n == nil:
			return place{}, codeNotExist
		case n.mode&typeMask == typeLink && (follow || !last):
			if links++; links > 40 {
				return place{}, codeNotExist
			}
			if strings.HasPrefix(n.target, "/") {
				stack = stack[:1]
			}
			parts = append(strings.Split(n.target, "/"), parts...)
		case n.mode&typeMask == typeDir:
			stack = append(stack, n)
		case !last:
			return place{}, codeNotExist
		}
	}
	return at, 0
}

// existing is find for an entry that has to be there.
func (m *memory) existing(path string, follow bool) (place, uint32) {
	at, code := m.find(path, follow)
	if code == 0 && at.n == nil {
		code = codeNotExist
	}
	return at, code
}

// changeable says whether the entry of at may be made, removed or renamed.
func changeable(at place) uint32 {
	switch {
	case at.dir == nil:
		return codeFailure
	case at.dir.mode&0o300 != 0o300:
		return codePermission
	}
	return 0
}

// add makes a new entry, which must not exist yet.
func (m *memory) add(path string, mode uint32) (*node, uint32) {
	at, code := m.find(path, false)
	if code == 0 && at.n != nil {
		code = codeFailure
	}
	if code == 0 {
		code = changeable(at)
	}
	if code != 0 {
		return nil, code
	}
	at.dir.children[at.name] = m.node(mode)
	return at.dir.children[at.name], 0
}

func (m *memory) unlink(at place) {
	delete(at.dir.children, at.name)
	if at.n.links--; at.n.links == 0 {
		m.room += int64(len(at.n.data))
	}
}

func (m *memory) resize(n *node, size int) uint32 {
	more := int64(size - len(n.data))
	if more > m.room {
		return codeFailure
	}
	m.room -= more
	if more > 0 {
		n.data = append(n.data, make([]byte, more)...)
	}
	n.data, n.mtime = n.data[:size], uint32(time.Now().Unix())
	return 0
}

// rename moves as rename(2) does with replace, and as the plain rename of OpenSSH, which takes a free name only,
// without it.
func (m *memory) rename(from, to string, replace bool) uint32 {
	a, code := m.existing(from, false)
	if code != 0 {
		return code
	}
	b, code := m.find(to, false)
	switch {
	case code != 0:
		return code
	case changeable(a) != 0:
		return changeable(a)
	case changeable(b) != 0:
		return changeable(b)
	case a.n == b.n:
		if replace {
			return 0
		}
		return codeFailure
	case b.n != nil && (!replace || (a.n.mode&typeMask == typeDir) != (b.n.mode&typeMask == typeDir) || len(b.n.children) > 0):
		return codeFailure
	case within(a.n, b.dir):
		return codeBadMessage
	}
	if b.n != nil {
		m.unlink(b)
	}
	delete(a.dir.children, a.name)
	b.dir.children[b.name] = a.n
	return 0
}

// within reports whether dir is top or lies below it.
func within(top, dir *node) bool {
	if top == dir {
		return true
	}
	for _, child := range top.children {
		if within(child, dir) {
			return true
		}
	}
	return false
}

// attrs reads the attributes of a request.
type attrs struct {
	flags                     uint32
	size                      uint64
	uid, gid, mode, atime, mt uint32
}

func readAttrs(f *fields) (a attrs) {
	a.flags, _ = f.uint32()
	if a.flags&1 != 0 {
		a.size, _ = f.uint64()
	}
	if a.flags&2 != 0 {
		a.uid, _ = f.uint32()
		a.gid, _ = f.uint32()
	}
	if a.flags&permissionBit != 0 {
		a.mode, _ = f.uint32()
	}
	if a.flags&8 != 0 {
		a.atime, _ = f.uint32()
		a.mt, _ = f.uint32()
	}
	return a
}

func (m *memory) set(n *node, a attrs) uint32 {
	// The user may keep its numbers, also by -1, and take no others.
	if a.flags&2 != 0 && (a.uid != memoryUser && a.uid != ^uint32(0) || a.gid != memoryUser && a.gid != ^uint32(0)) {
		return codePermission
	}
	if a.flags&1 != 0 {
		if code := m.resize(n, int(a.size)); code != 0 {
			return code
		}
	}
	if a.flags&permissionBit != 0 {
		n.mode = n.mode&typeMask | a.mode&0o7777
	}
	if a.flags&8 != 0 {
		n.atime, n.mtime = a.atime, a.mt
	}
	return 0
}

func (n *node) attributes() []byte {
	size := len(n.data) + len(n.target)
	out := binary.BigEndian.AppendUint32(nil, 1|2|permissionBit|8)
	out = binary.BigEndian.AppendUint64(out, uint64(size))
	for _, v := range []uint32{memoryUser, memoryUser, n.mode, n.atime, n.mtime} {
		out = binary.BigEndian.AppendUint32(out, v)
	}
	return out
}

func status(code uint32) (byte, []byte) {
	return typeStatus, append(append(binary.BigEndian.AppendUint32(nil, code), text("")...), text("")...)
}

// names answers with one name without attributes.
func oneName(name string) (byte, []byte) {
	out := append(binary.BigEndian.AppendUint32(nil, 1), text(name)...)
	return typeName, append(append(out, text("")...), 0, 0, 0, 0)
}

func (m *memory) open(h *handle) (byte, []byte) {
	m.opened++
	id := strconv.Itoa(m.opened)
	m.handles[id] = h
	return typeHandle, text(id)
}

func (m *memory) answer(kind byte, f fields) (byte, []byte) {
	const (
		read, write, lstat, fstat, setstat, fsetstat = 5, 6, 7, 8, 9, 10
		remove, rmdir, realpath, stat, rename        = 13, 15, 16, 17, 18
		readlink, symlink, extended                  = 19, 20, 200
		data, attributes, extendedReply              = 103, 105, 201
	)
	m.mu.Lock()
	defer m.mu.Unlock()
	first, _ := f.string() // a path, a handle or the name of an extension
	switch kind {
	case typeOpen:
		flags, _ := f.uint32()
		a := readAttrs(&f)
		h := &handle{read: flags&1 != 0, write: flags&2 != 0}
		if flags&0x28 == 0x28 { // create a new file only
			mode := uint32(0o666)
			if a.flags&permissionBit != 0 {
				mode = a.mode & 0o7777
			}
			n, code := m.add(first, typeFile|mode&^0o022)
			if code != 0 {
				return status(code)
			}
			h.n = n
			return m.open(h)
		}
		at, code := m.existing(first, true)
		switch {
		case code != 0:
			return status(code)
		case h.read && at.n.mode&0o400 == 0 || h.write && at.n.mode&0o200 == 0:
			return status(codePermission)
		}
		h.n = at.n
		return m.open(h)
	case typeOpendir:
		at, code := m.existing(first, true)
		switch {
		case code != 0:
			return status(code)
		case at.n.mode&typeMask != typeDir:
			return status(codeNotExist)
		case at.n.mode&0o400 == 0:
			return status(codePermission)
		}
		return m.open(&handle{n: at.n, names: slices.Collect(maps.Keys(at.n.children))})
	case typeClose, typeReaddir, read, write, fstat, fsetstat:
		h := m.handles[first]
		if h == nil {
			return status(codeFailure)
		}
		switch kind {
		case typeClose:
			delete(m.handles, first)
		case fstat:
			return attributes, h.n.attributes()
		case fsetstat:
			return status(m.set(h.n, readAttrs(&f)))
		case typeReaddir:
			if len(h.names) == 0 {
				return status(codeEOF)
			}
			part := h.names[:min(100, len(h.names))]
			h.names = h.names[len(part):]
			var out []byte
			count := uint32(0)
			for _, name := range part {
				n := h.n.children[name]
				if n == nil {
					continue
				}
				count++
				out = append(append(out, text(name)...), text("")...)
				if h.n.mode&0o100 == 0 {
					out = append(out, 0, 0, 0, 0)
				} else {
					out = append(out, n.attributes()...)
				}
			}
			return typeName, append(binary.BigEndian.AppendUint32(nil, count), out...)
		case read:
			off, _ := f.uint64()
			size, _ := f.uint32()
			if !h.read {
				return status(codeFailure)
			}
			if off >= uint64(len(h.n.data)) {
				return status(codeEOF)
			}
			return data, text(string(h.n.data[off:min(off+uint64(size), uint64(len(h.n.data)))]))
		case write:
			off, _ := f.uint64()
			p, _ := f.string()
			if !h.write {
				return status(codeFailure)
			}
			if end := int(off) + len(p); end > len(h.n.data) {
				if code := m.resize(h.n, end); code != 0 {
					return status(code)
				}
			}
			copy(h.n.data[off:], p)
			h.n.mtime = uint32(time.Now().Unix())
		}
		return status(0)
	case stat, lstat, setstat:
		at, code := m.existing(first, kind != lstat)
		switch {
		case code != 0:
			return status(code)
		case kind == setstat:
			return status(m.set(at.n, readAttrs(&f)))
		}
		return attributes, at.n.attributes()
	case typeMkdir:
		mode := uint32(0o777)
		if a := readAttrs(&f); a.flags&permissionBit != 0 {
			mode = a.mode & 0o7777
		}
		_, code := m.add(first, typeDir|mode&^0o022)
		return status(code)
	case symlink:
		// OpenSSH takes the target first, against the protocol.
		name, _ := f.string()
		n, code := m.add(name, typeLink|0o777)
		if code == 0 {
			n.target = first
		}
		return status(code)
	case readlink:
		at, code := m.existing(first, false)
		switch {
		case code != 0:
			return status(code)
		case at.n.mode&typeMask != typeLink:
			return status(codeBadMessage)
		}
		return oneName(at.n.target)
	case realpath:
		if first == "." {
			return oneName(memoryHome)
		}
		return status(codeUnsupported)
	case remove, rmdir:
		at, code := m.existing(first, false)
		if code == 0 {
			code = changeable(at)
		}
		if code == 0 && ((at.n.mode&typeMask == typeDir) != (kind == rmdir) || len(at.n.children) > 0) {
			code = codeFailure
		}
		if code == 0 {
			m.unlink(at)
		}
		return status(code)
	case rename:
		to, _ := f.string()
		return status(m.rename(first, to, false))
	case extended:
		path, _ := f.string()
		extension, _, _ := strings.Cut(first, "@") // the rest names its vendor
		switch extension {
		case "posix-rename":
			to, _ := f.string()
			return status(m.rename(path, to, true))
		case "statvfs":
			if _, code := m.existing(path, true); code != 0 {
				return status(code)
			}
			const total = 1 << 30
			var out []byte
			// bsize, frsize, blocks, bfree, bavail, files, ffree, favail, fsid, flag, namemax
			for _, v := range []uint64{1, 1, total, uint64(m.room), uint64(m.room), 0, 0, 0, 1, 0, 255} {
				out = binary.BigEndian.AppendUint64(out, v)
			}
			return extendedReply, out
		}
	}
	return status(codeUnsupported)
}

// serve returns the stream of a service of the host.
func (m *memory) serve() io.ReadWriteCloser {
	in, requests := io.Pipe()
	answers, out := io.Pipe()
	// Answers wait here, so that the client can go on sending while it has not read them.
	send := make(chan []byte, maxOwn)
	go func() {
		defer out.Close()
		for packet := range send {
			if _, err := out.Write(packet); err != nil {
				_ = in.CloseWithError(err)
			}
		}
	}()
	go func() {
		defer close(send)
		head := make([]byte, 4)
		for {
			if _, err := io.ReadFull(in, head); err != nil {
				return
			}
			packet := make([]byte, binary.BigEndian.Uint32(head))
			if _, err := io.ReadFull(in, packet); err != nil {
				return
			}
			kind, body := byte(typeVersion), binary.BigEndian.AppendUint32(nil, 3)
			if packet[0] != 1 { // anything but the greeting has a request number
				kind, body = m.answer(packet[0], fields(packet[5:]))
				body = append(slices.Clone(packet[1:5]), body...)
			}
			reply := binary.BigEndian.AppendUint32(nil, uint32(1+len(body)))
			send <- append(append(reply, kind), body...)
		}
	}()
	return &stream{Reader: answers, in: requests, stop: func() { _ = out.Close(); _ = in.Close() }}
}

func (m *memory) target() fsystest.Target {
	locked := func(f func() uint32) error {
		m.mu.Lock()
		defer m.mu.Unlock()
		if code := f(); code != 0 {
			return fmt.Errorf("status %d", code)
		}
		return nil
	}
	return fsystest.Target{
		Dir: memoryDir,
		Link: func(from, to string) error {
			return locked(func() uint32 {
				a, code := m.existing(from, false)
				if code != 0 {
					return code
				}
				b, code := m.find(to, false)
				if code != 0 || b.n != nil {
					return max(code, codeFailure)
				}
				a.n.links++
				b.dir.children[b.name] = a.n
				return 0
			})
		},
		Inode: func(path string) (id uint64, err error) {
			err = locked(func() uint32 {
				at, code := m.existing(path, true)
				if code == 0 {
					id = at.n.id
				}
				return code
			})
			return id, err
		},
		Fill: func(dir string, n int) error {
			return locked(func() uint32 {
				at, code := m.existing(dir, true)
				if code != 0 {
					return code
				}
				for i := range n {
					at.n.children[fmt.Sprintf("file-%06d", i)] = m.node(typeFile | 0o644)
				}
				return 0
			})
		},
		SetFree: func(n int64) {
			m.mu.Lock()
			defer m.mu.Unlock()
			m.room = n
		},
	}
}

// TestContractInMemory runs on every system; TestContract is the proof against OpenSSH.
func TestContractInMemory(t *testing.T) {
	fsystest.Run(t, func(t *testing.T) fsystest.Target {
		m := newMemory()
		f := open(t, Options{Stream: m.serve()})
		t.Cleanup(f.Close)
		out := m.target()
		out.FS = f
		return out
	})
}
