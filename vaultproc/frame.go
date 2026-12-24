package vaultproc

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"sync"
	"time"
)

// MaxFrame bounds one frame of a long operation, header included.
const MaxFrame = 256 << 10

const (
	frameHeader = 5 // the kind and the length of the payload
	maxPayload  = MaxFrame - frameHeader
	// frameWindow is how many data frames a side may send ahead of the other side's reads. Each side can
	// therefore always read its connection, and notices at once when the other one is gone.
	frameWindow = 4
	// maxCode is the longest code wordPattern matches.
	maxCode = 64
)

// The kinds of a frame.
const (
	frameRequest byte = iota + 1 // client: a part of the announced request
	frameRun                     // client: the request is complete, run it
	frameBegun                   // server: the handler runs now
	frameData                    // a part of the data of a running operation
	frameMore                    // one data frame was consumed, another one may follow
	frameEOF                     // client: no more data follows
	frameEnd                     // server: the last frame, with an error code or nothing
)

var errFrame = errors.New("a vault process frame is not valid")

// past is a deadline that ends a read or a write at once.
var past = time.Unix(1, 0)

func writeFrame(w io.Writer, kind byte, payload []byte) error {
	header := [frameHeader]byte{kind}
	binary.BigEndian.PutUint32(header[1:], uint32(len(payload)))
	if _, err := w.Write(header[:]); err != nil {
		return err
	}
	if len(payload) == 0 {
		return nil
	}
	_, err := w.Write(payload)
	return err
}

// readHeader reads the header of a frame and refuses a length over the limit, so nobody allocates it.
func readHeader(r io.Reader) (kind byte, size int, err error) {
	var header [frameHeader]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return 0, 0, err
	}
	length := binary.BigEndian.Uint32(header[1:])
	if length > maxPayload {
		return 0, 0, errFrame
	}
	return header[0], int(length), nil
}

// readCode reads the payload of a frameEnd.
func readCode(r io.Reader, size int) (string, error) {
	if size > maxCode {
		return "", errFrame
	}
	code := make([]byte, size)
	_, err := io.ReadFull(r, code)
	return string(code), err
}

// stream carries the data of a running operation in both directions. One goroutine may read while another
// one writes.
type stream struct {
	ctx    context.Context // ends Read and Write
	conn   net.Conn
	server bool

	writeMu sync.Mutex
	broken  bool // a frame was cut off, or the last one was sent
	eof     bool // frameEOF was sent

	credit chan struct{} // the data frames the other side still takes
	in     chan []byte   // data frames not read yet; closed after readErr was set
	rest   []byte        // what is left of the frame being read
	out    []byte        // the data frame being sent
	// readErr is what Read returns once in is empty. Only receive uses inEnded.
	readErr error
	inEnded bool
	done    chan struct{} // closed when receive returned
}

func newStream(ctx context.Context, conn net.Conn, server bool) *stream {
	s := &stream{ctx: ctx, conn: conn, server: server, credit: make(chan struct{}, frameWindow),
		in: make(chan []byte, frameWindow), done: make(chan struct{})}
	for range frameWindow {
		s.credit <- struct{}{}
	}
	return s
}

// receive reads the connection until it ends or the last frame arrived. outcome turns how it ended into the
// error Read returns after the data.
func (s *stream) receive(outcome func(code string, err error) error) {
	defer close(s.done)
	code, err := s.frames()
	s.endInput(outcome(code, err))
}

func (s *stream) endInput(err error) {
	if !s.inEnded {
		s.inEnded, s.readErr = true, err
		close(s.in)
	}
}

func (s *stream) frames() (code string, err error) {
	for {
		kind, size, err := readHeader(s.conn)
		if err != nil {
			return "", err
		}
		switch {
		case kind == frameData && size > 0 && !s.inEnded && len(s.in) < cap(s.in):
			frame := make([]byte, size)
			if _, err := io.ReadFull(s.conn, frame); err != nil {
				clear(frame)
				return "", err
			}
			s.in <- frame // never blocks: only this goroutine sends, and there was room
		case kind == frameMore && size == 0 && len(s.credit) < cap(s.credit):
			s.credit <- struct{}{}
		case kind == frameEOF && size == 0 && s.server && !s.inEnded:
			s.endInput(io.EOF)
		case kind == frameEnd && !s.server:
			return readCode(s.conn, size)
		default:
			return "", errFrame
		}
	}
}

func (s *stream) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if len(s.rest) == 0 {
		select {
		case frame, ok := <-s.in:
			if !ok {
				return 0, s.readErr
			}
			s.rest = frame
		case <-s.ctx.Done():
			return 0, s.ctx.Err()
		}
	}
	n := copy(p, s.rest)
	clear(s.rest[:n])
	s.rest = s.rest[n:]
	if len(s.rest) == 0 {
		_ = s.send(frameMore, nil) // if the connection is gone, receive finds out as well
	}
	return n, nil
}

func (s *stream) Write(p []byte) (int, error) {
	written := 0
	for written < len(p) {
		// A frame the end of the context left behind may still use out.
		if s.ctx.Err() != nil {
			return written, s.ctx.Err()
		}
		select {
		case <-s.credit:
		case <-s.done:
			return written, io.ErrClosedPipe
		case <-s.ctx.Done():
			return written, s.ctx.Err()
		}
		part := p[written:min(len(p), written+maxPayload)]
		s.out = append(s.out[:0], part...)
		if err := s.send(frameData, s.out); err != nil {
			if s.ctx.Err() != nil {
				err = s.ctx.Err()
			}
			return written, err
		}
		written += len(part)
	}
	return written, nil
}

// send is write for Read and Write, which return with the context. A frame begun by then goes on, up to the
// deadline of the connection, since nothing can follow one that was cut off. It overwrites payload.
func (s *stream) send(kind byte, payload []byte) error {
	sent := make(chan error, 1)
	go func() {
		err := s.write(kind, payload)
		clear(payload)
		sent <- err
	}()
	select {
	case err := <-sent:
		return err
	case <-s.ctx.Done():
		return s.ctx.Err()
	}
}

// write sends one frame as a whole. After a frame that was cut off nothing more is sent, and no data once the
// context ended.
func (s *stream) write(kind byte, payload []byte) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if s.broken || kind == frameData && (s.eof || s.ctx.Err() != nil) {
		return io.ErrClosedPipe
	}
	if kind == frameEOF {
		if s.eof {
			return nil
		}
		s.eof = true
	}
	if writeFrame(s.conn, kind, payload) != nil {
		s.broken = true
		return io.ErrClosedPipe
	}
	s.broken = kind == frameEnd
	return nil
}

// discard overwrites the frames nobody read. receive must have returned.
func (s *stream) discard() {
	for frame := range s.in {
		clear(frame)
	}
}

// interrupt calls f once ctx ends. The returned function, called once, ends that and waits for a call under
// way, so what f sets does not overwrite what the caller sets next.
func interrupt(ctx context.Context, f func()) (stop func()) {
	ran := make(chan struct{})
	end := context.AfterFunc(ctx, func() {
		defer close(ran)
		f()
	})
	return func() {
		if !end() {
			<-ran
		}
	}
}
