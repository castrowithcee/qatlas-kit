package vaultproc

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"sync"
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

// longEndTimeout is how long the connection of an operation whose context ended may take for the frame that was
// begun and the one with the outcome. It leaves a lock time within longGrace.
const longEndTimeout = 2 * time.Second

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
	// Drain is how long an operation that runs when the process hands the vault over may go on, still within
	// MaxDuration and the maximum unlock time. Then its context ends with the cause ErrHandedOver. Zero ends it with
	// the handover. This process ends once its last operation ended, and at the latest 5 s after all of them had
	// their time.
	Drain time.Duration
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
// cancels or is gone, when the time of the operation ends, when the process locks and, after LongGroup.Drain, when
// it handed the vault over; context.Cause is vault.ErrLocked or ErrHandedOver in the last two cases. The handler must
// return then: its slot stays taken until it does, and a process that locks waits 5 s for it and then ends without
// it. Its error answers as a HandlerFunc's does.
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
// the operation's context ended, but returns vault.ErrLocked without calling fn once the process locks, and
// ErrHandedOver once a handover took the vault for the successor. What a section changed before is part of it.
func (l *LongSession) Vault(fn func(held *Held) error) error {
	// Checked before the lock too, so an operation that goes on after a lock is not in the way of its end.
	if err := l.s.vaultClosed(); err != nil {
		return err
	}
	l.s.vault.Lock()
	defer l.s.vault.Unlock()
	if l.ended {
		return vault.ErrLocked
	}
	if err := l.s.vaultClosed(); err != nil {
		return err
	}
	held := &Held{s: l.s}
	defer func() { held.s = nil }() // a Held kept past the section must not reach the vault
	return fn(held)
}

// vaultClosed says why no section of a long operation reaches the vault any longer, or nothing.
func (s *Server) vaultClosed() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case s.given:
		return ErrHandedOver
	case s.stopping():
		return vault.ErrLocked
	}
	return nil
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
		if group.Slots < 0 || group.MaxDuration < 0 || group.MaxWaiting < 0 || group.Drain < 0 {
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
// for each caller that waits for one. ctx is the parent of the contexts of its operations.
type longGroup struct {
	slots, waiting     chan struct{}
	maxDuration, drain time.Duration
	ctx                context.Context
	end                context.CancelCauseFunc
}

func newLongGroups(ctx context.Context, groups map[string]LongGroup) map[string]*longGroup {
	made := make(map[string]*longGroup, len(groups))
	for name, group := range groups {
		g := &longGroup{
			slots:       make(chan struct{}, orDefault(group.Slots, DefaultLongSlots)),
			waiting:     make(chan struct{}, orDefault(group.MaxWaiting, DefaultLongWaiting)),
			maxDuration: orDefault(group.MaxDuration, DefaultLongDuration),
			drain:       group.Drain,
		}
		g.ctx, g.end = context.WithCancelCause(ctx)
		made[name] = g
	}
	return made
}

// drainLong gives the running operations of each group the time it has after a handover, and none if no link lets
// the successor end them. The caller holds s.mu.
func (s *Server) drainLong() {
	s.draining = true
	for _, group := range s.groups {
		if s.successor == nil || group.drain == 0 {
			group.end(ErrHandedOver)
			continue
		}
		time.AfterFunc(group.drain, func() {
			group.end(ErrHandedOver)
			s.endDrained()
		})
	}
	if !s.hardAt.IsZero() {
		time.AfterFunc(time.Until(s.hardAt), func() { s.endLong(vault.ErrLocked) })
	}
}

// endDrained ends longCtx, which starts the grace, once every operation left after a handover had its time.
func (s *Server) endDrained() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.draining {
		return
	}
	for _, group := range s.groups {
		if len(group.slots) > 0 && group.ctx.Err() == nil {
			return
		}
	}
	s.endLong(ErrHandedOver)
}

// serveLong takes over the connection of an announced long operation. Until it sent frameBegun, everything it
// answers means that the handler did not run and will not run for this connection. It calls returned once the
// handler returned.
func (s *Server) serveLong(conn net.Conn, req request, returned func()) {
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
	defer func() {
		<-group.slots
		s.endDrained()
	}()

	limit := group.maxDuration
	if remaining > 0 {
		limit = min(limit, remaining-time.Since(received))
	}
	ctx, cancel := context.WithTimeout(group.ctx, limit)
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
	finish := sync.OnceFunc(s.finishLong)
	defer finish()
	if writeFrame(conn, frameBegun, nil) != nil {
		return
	}
	s.runLong(ctx, cancel, conn, op.Handler, body, func() {
		finish()
		returned()
	})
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
	case <-s.entry.Done():
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.refusesLong()
	}
}

// receiveRequest reads the announced request into body, and then the frame that says to run it. Each frame
// must arrive within one request's time, so a client that stalls does not keep its slot.
func (s *Server) receiveRequest(ctx context.Context, conn net.Conn, body []byte) (code string) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer context.AfterFunc(s.entry, cancel)()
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

// runLong runs the handler, calls returned and answers how it ended.
func (s *Server) runLong(ctx context.Context, cancel func(), conn net.Conn, handler LongFunc, body []byte, returned func()) {
	_ = conn.SetDeadline(time.Time{})
	data := newStream(ctx, conn, true)
	boundEnd := func() { _ = conn.SetWriteDeadline(time.Now().Add(longEndTimeout)) }
	stop := interrupt(ctx, boundEnd)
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
	// A caller that reads slowly holds up only its connection, not the lock of the vault.
	s.answers.Add(1)
	defer s.answers.Done()
	returned()
	stop()
	if ctx.Err() != nil {
		boundEnd()
	} else {
		s.boundWrite(conn)
	}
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
	cause := context.Cause(ctx)
	switch {
	case code != codeFailed:
	case errors.Is(cause, ErrHandedOver), errors.Is(err, ErrHandedOver):
		code = codeLongHandedOver
	case errors.Is(cause, vault.ErrLocked):
		code = codeLocked
	case errors.Is(cause, context.DeadlineExceeded):
		code = codeLongTimeLimit
	}
	return code
}
