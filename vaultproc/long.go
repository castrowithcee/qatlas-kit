package vaultproc

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"time"

	"github.com/castrowithcee/qatlas-kit/vault"
)

// The defaults of a LongGroup and a LongOperation.
const (
	DefaultLongSlots    = 4
	DefaultLongDuration = time.Minute
	DefaultLongWaiting  = 64
	DefaultLongRequest  = 64 << 10
)

// LongGroup bounds the long operations that name it together.
type LongGroup struct {
	// Slots is how many operations of the group run at once. Zero means DefaultLongSlots.
	Slots int
	// MaxDuration bounds one operation, counted from the moment it got its slot, so it covers the transfer of
	// the request as well. It also bounds the wait for a slot. Zero means DefaultLongDuration.
	MaxDuration time.Duration
	// MaxWaiting is how many callers may wait for a slot; the process refuses further ones with ErrBusy. Zero
	// means DefaultLongWaiting.
	MaxWaiting int
}

// LongOperation is one long operation of an application.
type LongOperation struct {
	// Group names the entry of Config.LongGroups that bounds the operation. Required.
	Group string
	// MaxRequest is the largest request in bytes. Zero means DefaultLongRequest.
	MaxRequest int
	// Handler runs the operation. Required.
	Handler LongFunc
}

// LongFunc runs a long operation, next to other ones and without holding up any request. request is what the
// client sent, untrusted; the process overwrites it once the handler returned. ctx ends when the client
// cancels or is gone, when the time of the operation ends and when the process locks. The handler must return
// then: its slot stays taken until it does, and a process that locks waits 5 s for it and then ends without it. Its
// error answers as a HandlerFunc's does.
//
// A panic of the handler ends only its operation. A goroutine the handler starts is its own: a panic there
// ends the process, and it must end before the handler returns.
type LongFunc func(ctx context.Context, session *LongSession, request []byte) error

// LongSession connects a running long operation with its client and with the held vault. It is valid only
// while the handler runs. One goroutine may read while another one writes.
type LongSession struct {
	s     *Server
	data  *stream
	ended bool // guarded by s.vault
}

// Read reads the data the client sends while the operation runs. It returns io.EOF only once the client ended
// its data with LongCall.CloseWrite. If the client is gone or the operation's context ended, it returns
// io.ErrUnexpectedEOF or the error of the context.
func (l *LongSession) Read(p []byte) (int, error) { return l.data.Read(p) }

// Write sends data to the client. It waits while the client does not read, until the operation's context ends.
func (l *LongSession) Write(p []byte) (int, error) { return l.data.Write(p) }

// Vault runs fn with the held vault. No handler and no other section runs meanwhile, so fn must be
// short, must not wait for anything and must not call Vault. held and the bytes of its document are valid only
// while fn runs; what the operation needs longer it copies, and overwrites itself. Vault still works after
// the operation's context ended, but returns vault.ErrLocked without calling fn once the process locks.
func (l *LongSession) Vault(fn func(held *Held) error) error {
	// Checked before the lock too, so an operation that goes on after a lock is not in the way of its end.
	if l.s.stopping() {
		return vault.ErrLocked
	}
	l.s.vault.Lock()
	defer l.s.vault.Unlock()
	if l.ended || l.s.stopping() {
		return vault.ErrLocked
	}
	held := &Held{s: l.s}
	defer func() { held.s = nil }() // a Held kept past the section must not reach the vault
	return fn(held)
}

func (l *LongSession) end() {
	l.s.vault.Lock()
	defer l.s.vault.Unlock()
	l.ended = true
}

func (c Config) validateLong() error {
	for name, group := range c.LongGroups {
		if !wordPattern.MatchString(name) {
			return fmt.Errorf("vaultproc: %q is not a name for a group of long operations", name)
		}
		if group.Slots < 0 || group.MaxDuration < 0 || group.MaxWaiting < 0 {
			return fmt.Errorf("vaultproc: a limit of the group %q is negative", name)
		}
	}
	for name, op := range c.LongOperations {
		if !validOperation(name) {
			return fmt.Errorf("vaultproc: %q is not an operation name an application can register", name)
		}
		if _, ok := c.Handlers[name]; ok {
			return fmt.Errorf("vaultproc: operation %q is registered twice", name)
		}
		if op.Handler == nil {
			return fmt.Errorf("vaultproc: operation %q has no handler", name)
		}
		if op.MaxRequest < 0 {
			return fmt.Errorf("vaultproc: the request limit of operation %q is negative", name)
		}
		if _, ok := c.LongGroups[op.Group]; !ok {
			return fmt.Errorf("vaultproc: operation %q names no group of LongGroups", name)
		}
	}
	return nil
}

func orDefault[T int | time.Duration](value, byDefault T) T {
	if value == 0 {
		return byDefault
	}
	return value
}

// longGroup is a LongGroup at work: one element in slots for each operation that has its slot, one in waiting
// for each caller that waits for one.
type longGroup struct {
	slots, waiting chan struct{}
	maxDuration    time.Duration
}

func newLongGroups(groups map[string]LongGroup) map[string]*longGroup {
	made := make(map[string]*longGroup, len(groups))
	for name, group := range groups {
		made[name] = &longGroup{
			slots:       make(chan struct{}, orDefault(group.Slots, DefaultLongSlots)),
			waiting:     make(chan struct{}, orDefault(group.MaxWaiting, DefaultLongWaiting)),
			maxDuration: orDefault(group.MaxDuration, DefaultLongDuration),
		}
	}
	return made
}

// serveLong takes over the connection of an announced long operation. Until it sent frameBegun, everything it
// answers means that the handler did not run and will not run for this connection.
func (s *Server) serveLong(conn net.Conn, req request) {
	received := time.Now()
	_ = conn.SetDeadline(time.Time{})
	size, remaining := req.Long.Size, req.Long.Remaining
	op, ok := s.cfg.LongOperations[req.Op]
	code := ""
	switch {
	case !ok:
		code = codeUnknownOp
	case size < 0 || remaining < 0:
		code = codeBadRequest
	case size > int64(orDefault(op.MaxRequest, DefaultLongRequest)):
		code = codeLongTooLarge
	}
	group := s.groups[op.Group]
	if code == "" {
		code = s.acquire(conn, group, shorter(group.maxDuration, remaining))
	}
	s.boundWrite(conn)
	if code != "" {
		_ = writeMessage(conn, s.answer(code, nil))
		return
	}
	defer func() { <-group.slots }()

	limit := group.maxDuration
	if remaining > 0 {
		limit = min(limit, remaining-time.Since(received))
	}
	ctx, cancel := context.WithTimeout(s.longCtx, limit)
	defer cancel()
	if writeMessage(conn, s.answer("", nil)) != nil {
		return
	}
	body := make([]byte, size)
	defer clear(body)
	code = s.receiveRequest(ctx, conn, body)
	if code == "" {
		code = s.beginLong(ctx)
	}
	s.boundWrite(conn)
	if code != "" {
		_ = writeFrame(conn, frameEnd, []byte(code))
		return
	}
	defer s.finishLong()
	if writeFrame(conn, frameBegun, nil) != nil {
		return
	}
	s.runLong(ctx, cancel, conn, op.Handler, body)
}

func (s *Server) boundWrite(conn net.Conn) {
	_ = conn.SetWriteDeadline(time.Now().Add(s.requestTimeout()))
}

// acquire waits for a slot of group, at most for limit and only as long as the client stays.
func (s *Server) acquire(conn net.Conn, group *longGroup, limit time.Duration) (code string) {
	select {
	case group.slots <- struct{}{}:
		return ""
	default:
	}
	select {
	case group.waiting <- struct{}{}:
		defer func() { <-group.waiting }()
	default:
		return codeLongBusy
	}
	// The client sends nothing before the answer, so a read that returns means that it is gone.
	quiet := false
	gone := make(chan struct{})
	go func() {
		defer close(gone)
		var b [1]byte
		n, err := conn.Read(b[:])
		quiet = n == 0 && errors.Is(err, os.ErrDeadlineExceeded)
	}()
	defer func() {
		_ = conn.SetReadDeadline(past)
		<-gone
		if code == "" && !quiet {
			<-group.slots
			code = codeBadRequest
		}
	}()
	timer := time.NewTimer(limit)
	defer timer.Stop()
	select {
	case group.slots <- struct{}{}:
		return ""
	case <-timer.C:
		return codeLongBusy
	case <-gone:
		return codeBadRequest
	case <-s.stopped:
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.refusesLong()
	}
}

// receiveRequest reads the announced request into body, and then the frame that says to run it. Each frame
// must arrive within one request's time, so a client that stalls does not keep its slot.
func (s *Server) receiveRequest(ctx context.Context, conn net.Conn, body []byte) (code string) {
	stop := interrupt(ctx, func() { _ = conn.SetReadDeadline(past) })
	err := func() error {
		for {
			_ = conn.SetReadDeadline(time.Now().Add(s.requestTimeout()))
			// In this order, an end of ctx is either seen here or replaces the deadline just set.
			if ctx.Err() != nil {
				return os.ErrDeadlineExceeded
			}
			kind, size, err := readHeader(conn)
			switch {
			case err != nil:
				return err
			case len(body) == 0 && kind == frameRun && size == 0:
				return nil
			case kind != frameRequest || size == 0 || size > len(body):
				return errFrame
			}
			if _, err := io.ReadFull(conn, body[:size]); err != nil {
				return err
			}
			body = body[size:]
		}
	}()
	stop()
	if err == nil {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if code := s.refusesLong(); code != "" {
		return code
	}
	if errors.Is(err, os.ErrDeadlineExceeded) {
		return codeLongTimeLimit
	}
	return codeBadRequest
}

// refusesLong says why no long operation begins now, or nothing. The caller holds s.mu.
func (s *Server) refusesLong() string {
	switch {
	case s.handingOver:
		return codeReplaced
	case s.locked || s.stopping():
		return codeLocked
	}
	return ""
}

// beginLong counts the operation as running, which holds the idle period up, or says why it does not begin. A lock
// after it finds the operation through its context. finishLong counts it as over.
func (s *Server) beginLong(ctx context.Context) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if code := s.refusesLong(); code != "" {
		return code
	}
	if ctx.Err() != nil {
		return codeLongTimeLimit
	}
	s.inFlight++
	s.running++
	s.touch()
	return ""
}

func (s *Server) finishLong() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.inFlight--
	s.running--
	s.touch()
}

// runLong runs the handler and answers how it ended.
func (s *Server) runLong(ctx context.Context, cancel func(), conn net.Conn, handler LongFunc, body []byte) {
	_ = conn.SetDeadline(time.Time{})
	data := newStream(ctx, conn, true)
	stop := interrupt(ctx, func() { _ = conn.SetWriteDeadline(past) })
	go func() {
		defer cancel()
		data.receive(func(string, error) error { return io.ErrUnexpectedEOF })
	}()
	defer func() {
		_ = conn.Close()
		<-data.done
		clear(data.rest)
		data.discard()
	}()
	code := s.callLong(ctx, handler, &LongSession{s: s, data: data}, body)
	stop()
	s.boundWrite(conn)
	_ = data.write(frameEnd, []byte(code))
}

func (s *Server) callLong(ctx context.Context, handler LongFunc, session *LongSession, body []byte) (code string) {
	defer func() {
		if recover() != nil {
			code = codeFailed
		}
	}()
	defer session.end()
	err := handler(ctx, session, body)
	if err == nil {
		return ""
	}
	code = errorCode(err)
	switch {
	case code != codeFailed:
	case s.stopping():
		code = codeLocked
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		code = codeLongTimeLimit
	}
	return code
}
