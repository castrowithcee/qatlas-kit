package sftp

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"sync"

	"github.com/pkg/sftp"
)

// The packet types this package sends or reads itself.
const (
	typeVersion   = 2
	typeOpen      = 3
	typeClose     = 4
	typeOpendir   = 11
	typeReaddir   = 12
	typeMkdir     = 14
	typeStatus    = 101
	typeHandle    = 102
	typeName      = 104
	maxPacket     = 256 << 10
	packetHeader  = 9 // length, type and request number
	permissionBit = 0x4
)

// ownRequest is set in the number of every request of this package. The library counts up from 1, so both share one
// service without a second login, and an answer finds its way by its number alone.
const ownRequest = 1 << 31

// maxOwn is how many requests of this package may wait. One directory needs few more than window.
const maxOwn = 100 * window

var errProtocol = errors.New("the host does not keep to the SFTP protocol")

// conn is one running SFTP service.
//
// The library does everything with files. It can neither ask for several parts of a directory at once nor hand over
// the first ones early, so directories go past it.
type conn struct {
	stream io.ReadWriteCloser
	client *sftp.Client
	toLib  *io.PipeWriter

	writing sync.Mutex
	// own are the requests of this package in their order. They wait here, so that a host that takes nothing more
	// does not hold up who asks.
	own chan []byte
	// modes are the permissions for the next file or directory made under a path, which the library cannot send.
	modes sync.Map

	mu    sync.Mutex
	calls map[uint32]chan reply
	last  uint32
	// ended closes when the service is gone, and err says why.
	ended chan struct{}
	err   error

	names names
}

type reply struct {
	kind byte
	body []byte // after the request number
}

// newConn speaks to the service behind stream. When ctx ends first, it closes stream.
func newConn(ctx context.Context, stream io.ReadWriteCloser) (*conn, error) {
	fromService, toLib := io.Pipe()
	c := &conn{stream: stream, toLib: toLib, calls: map[uint32]chan reply{}, own: make(chan []byte, maxOwn), ended: make(chan struct{})}
	go func() { c.end(c.read()) }()
	go c.sendOwn()
	defer context.AfterFunc(ctx, func() { c.end(context.Cause(ctx)) })()
	client, err := sftp.NewClientPipe(fromService, &outgoing{conn: c},
		sftp.UseConcurrentWrites(true), sftp.UseConcurrentReads(true))
	if err != nil {
		c.end(err)
		return nil, c.err
	}
	c.client = client
	if err := ctx.Err(); err != nil {
		c.end(err)
		return nil, err
	}
	return c, nil
}

// end closes the service. Only the first reason counts.
func (c *conn) end(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	select {
	case <-c.ended:
		return
	default:
	}
	if err == nil {
		err = io.EOF
	}
	c.err = err
	close(c.ended)
	_ = c.stream.Close()
	_ = c.toLib.CloseWithError(io.EOF)
}

func (c *conn) alive() bool {
	select {
	case <-c.ended:
		return false
	default:
		return true
	}
}

// read hands every answer to who asked until the service ends.
func (c *conn) read() error {
	head := make([]byte, 4)
	for {
		if _, err := io.ReadFull(c.stream, head); err != nil {
			return err
		}
		size := binary.BigEndian.Uint32(head)
		if size < 5 || size > maxPacket {
			return errProtocol
		}
		packet := make([]byte, 4+size)
		copy(packet, head)
		if _, err := io.ReadFull(c.stream, packet[4:]); err != nil {
			return err
		}
		id := binary.BigEndian.Uint32(packet[5:])
		if packet[4] == typeVersion || id&ownRequest == 0 {
			if _, err := c.toLib.Write(packet); err != nil {
				return err
			}
			continue
		}
		c.mu.Lock()
		waiting := c.calls[id]
		delete(c.calls, id)
		c.mu.Unlock()
		if waiting != nil {
			waiting <- reply{packet[4], packet[packetHeader:]}
		}
	}
}

// send starts a request of its own; the answer comes on the channel.
func (c *conn) send(kind byte, fields ...string) <-chan reply {
	got := make(chan reply, 1)
	c.mu.Lock()
	c.last++
	id := c.last | ownRequest
	c.calls[id] = got
	c.mu.Unlock()
	packet := make([]byte, 4, 64)
	packet = append(packet, kind)
	packet = binary.BigEndian.AppendUint32(packet, id)
	for _, f := range fields {
		packet = binary.BigEndian.AppendUint32(packet, uint32(len(f)))
		packet = append(packet, f...)
	}
	binary.BigEndian.PutUint32(packet, uint32(len(packet)-4))
	select {
	case c.own <- packet:
	default:
		c.end(errors.New("the host takes no more requests"))
	}
	return got
}

func (c *conn) sendOwn() {
	for {
		select {
		case packet := <-c.own:
			if err := c.write(packet); err != nil {
				c.end(err)
				return
			}
		case <-c.ended:
			return
		}
	}
}

func (c *conn) write(packet []byte) error {
	c.writing.Lock()
	defer c.writing.Unlock()
	_, err := c.stream.Write(packet)
	return err
}

// wait returns the body of an answer of the kind want.
func (c *conn) wait(ctx context.Context, got <-chan reply, want byte) (fields, error) {
	var r reply
	select {
	case r = <-got:
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-c.ended:
		return nil, c.err
	}
	body := fields(r.body)
	switch r.kind {
	case want:
		return body, nil
	case typeStatus:
		code, ok := body.uint32()
		if !ok {
			return nil, errProtocol
		}
		switch code {
		case 0:
			return nil, fmt.Errorf("%w: no answer but success", errProtocol)
		case codeEOF:
			return nil, io.EOF
		}
		return nil, &sftp.StatusError{Code: code}
	}
	return nil, errProtocol
}

// outgoing takes what the library sends and passes it on packet by packet.
type outgoing struct {
	conn *conn
	buf  []byte
}

func (o *outgoing) Write(p []byte) (int, error) {
	o.buf = append(o.buf, p...)
	for len(o.buf) >= 4 {
		size := 4 + int(binary.BigEndian.Uint32(o.buf))
		if len(o.buf) < size {
			break
		}
		if err := o.conn.write(o.conn.withMode(o.buf[:size:size])); err != nil {
			o.conn.end(err)
			return 0, err
		}
		o.buf = o.buf[:copy(o.buf, o.buf[size:])]
	}
	return len(p), nil
}

func (o *outgoing) Close() error { o.conn.end(io.EOF); return nil }

// withMode puts the permissions kept in modes into a request that makes a file or directory. The host takes its
// umask off them, and nobody can open the file before they hold.
func (c *conn) withMode(packet []byte) []byte {
	if len(packet) < packetHeader || packet[4] != typeOpen && packet[4] != typeMkdir {
		return packet
	}
	body := fields(packet[packetHeader:])
	path, ok := body.string()
	if !ok {
		return packet
	}
	mode, ok := c.modes.LoadAndDelete(path)
	if !ok {
		return packet
	}
	// The library ends both requests with the flags for attributes, of which it sends none.
	binary.BigEndian.PutUint32(packet[len(packet)-4:], permissionBit)
	packet = binary.BigEndian.AppendUint32(packet, mode.(uint32))
	binary.BigEndian.PutUint32(packet, uint32(len(packet)-4))
	return packet
}

// fields reads the content of a packet from its start. Every read checks the length.
type fields []byte

func (f *fields) uint32() (uint32, bool) {
	if len(*f) < 4 {
		return 0, false
	}
	v := binary.BigEndian.Uint32(*f)
	*f = (*f)[4:]
	return v, true
}

func (f *fields) uint64() (uint64, bool) {
	high, _ := f.uint32()
	low, ok := f.uint32()
	return uint64(high)<<32 | uint64(low), ok
}

func (f *fields) string() (string, bool) {
	n, ok := f.uint32()
	if !ok || uint64(n) > uint64(len(*f)) {
		return "", false
	}
	s := string((*f)[:n])
	*f = (*f)[n:]
	return s, true
}

// await runs a call of the library, which takes no context. When ctx ends first, the caller goes on at once and late
// gets a result that still comes.
func await[T any](ctx context.Context, c *conn, call func() (T, error), late func(T)) (T, error) {
	type result struct {
		value T
		err   error
	}
	got := make(chan result, 1)
	go func() {
		v, err := call()
		got <- result{v, err}
	}()
	var none T
	abandon := func() {
		if late != nil {
			go func() {
				if r := <-got; r.err == nil {
					late(r.value)
				}
			}()
		}
	}
	finish := func(r result) (T, error) {
		if r.err != nil && r.err != io.EOF && !c.alive() {
			return r.value, c.err
		}
		return r.value, r.err
	}
	select {
	case r := <-got:
		return finish(r)
	case <-ctx.Done():
		abandon()
		return none, ctx.Err()
	case <-c.ended:
		// A call that is stuck in a write to a service that is gone does not hold up the caller.
		select {
		case r := <-got:
			return finish(r)
		default:
		}
		abandon()
		return none, c.err
	}
}

// do is await for a call without a result.
func do(ctx context.Context, c *conn, call func() error) error {
	_, err := await(ctx, c, func() (struct{}, error) { return struct{}{}, call() }, nil)
	return err
}
