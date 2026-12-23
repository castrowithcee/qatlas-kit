package vaultproc

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/castrowithcee/qatlas-kit/vault"
)

// The limits of what a vault process that handed the vault over and its successor tell each other.
const (
	// MaxSuccessorData is the most LongSession.TellSuccessor sends at once.
	MaxSuccessorData = 64 << 10
	// MaxBusyName is the longest name LongSession.PredecessorBusy asks for, in bytes.
	MaxBusyName = 1 << 10
)

// The kinds of a frame between both processes, in the form of the frames of a long operation.
const (
	linkData     byte = iota + 1 // predecessor: data of the application
	linkAsk                      // successor: is the predecessor busy with this name
	linkAnswer                   // the code that answers either of them
	linkHandover                 // successor: it is about to hand over itself, so the predecessor ends
)

// The answers to linkAsk. Any other code means that the predecessor cannot tell.
const (
	answerBusy = "busy"
	answerFree = "free"
)

// link connects a process that handed the vault over with its successor; only these two hold it. The kernel closes
// it with either process. The predecessor never closes its side, so its end proves to the successor that the
// predecessor ended. The successor ends its side as soon as it locks, which locks the predecessor too.
type link struct {
	conn *net.UnixConn

	writing sync.Mutex
	// turn is taken while a call of this side is under way, asked while its answer is due.
	turn    chan struct{}
	asked   atomic.Bool
	answers chan string
	// handling is set while a request of the other side is carried out; working counts what goes on for it.
	handling atomic.Bool
	working  sync.WaitGroup

	gone    chan struct{} // closed when the other side ended
	settled chan struct{} // successor: closed when also everything the predecessor sent was carried out
}

func newLink(conn *net.UnixConn) *link {
	return &link{conn: conn, turn: make(chan struct{}, 1), answers: make(chan string, 1),
		gone: make(chan struct{}), settled: make(chan struct{})}
}

func (l *link) send(kind byte, payload []byte) error {
	l.writing.Lock()
	defer l.writing.Unlock()
	return writeFrame(l.conn, kind, payload)
}

// call sends one request and returns the code that answers it. It returns io.EOF if the other side ended before.
func (l *link) call(ctx context.Context, kind byte, payload []byte) (string, error) {
	select {
	case l.turn <- struct{}{}:
	case <-l.gone:
		return "", io.EOF
	case <-ctx.Done():
		return "", ctx.Err()
	}
	// The exchange goes on without a caller that gave up, so the next call never gets a late answer.
	answered := make(chan string, 1)
	go func(payload []byte) {
		defer func() { <-l.turn }()
		defer close(answered)
		l.asked.Store(true)
		_ = l.send(kind, payload) // if it fails, the other side is gone or this one is locking
		clear(payload)
		select {
		case code := <-l.answers:
			answered <- code
		case <-l.gone:
			select {
			case code := <-l.answers:
				answered <- code
			default:
			}
		}
	}(bytes.Clone(payload))
	select {
	case code, ok := <-answered:
		if !ok {
			return "", io.EOF
		}
		return code, nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

// receive reads the link until it ends or breaks the rules, which is errFrame. Requests of the kind request, at
// most limit bytes long and one at a time, go to handle, which gets the bytes only for the call; its code is the
// answer. handover, if set, is called for linkHandover.
func (l *link) receive(request byte, limit int, handle func([]byte) string, handover func()) error {
	for {
		kind, size, err := readHeader(l.conn)
		switch {
		case err != nil:
			return err
		case kind == linkAnswer && size <= maxCode && l.asked.CompareAndSwap(true, false):
			code, err := readCode(l.conn, size)
			if err != nil {
				return err
			}
			l.answers <- code // never blocks: only one answer is due at a time
		case kind == request && size > 0 && size <= limit && l.handling.CompareAndSwap(false, true):
			body := make([]byte, size)
			if _, err := io.ReadFull(l.conn, body); err != nil {
				clear(body)
				return err
			}
			l.working.Go(func() {
				code := handle(body)
				clear(body)
				l.handling.Store(false)
				_ = l.send(linkAnswer, []byte(code))
			})
		case kind == linkHandover && size == 0 && handover != nil:
			handover()
		default:
			return errFrame
		}
	}
}

// followSuccessor serves the link of a process that handed the vault over. The end of the successor, a lock or
// anything it must not send ends the long operations, and with them this process.
func (s *Server) followSuccessor(l *link) {
	_ = l.receive(linkAsk, MaxBusyName, s.answerBusy, func() { s.endLong(ErrHandedOver) })
	s.endLong(vault.ErrLocked)
	close(l.gone)
	// Only the end of this process may close the link, not the garbage collector.
	var never chan struct{}
	<-never
	runtime.KeepAlive(l.conn)
}

// followPredecessor serves the link of a successor until its predecessor ended.
func (s *Server) followPredecessor(l *link) {
	if err := l.receive(linkData, MaxSuccessorData, s.takeData, nil); errors.Is(err, errFrame) {
		// It cannot be trusted any longer. The end of this side locks it, and its own end is still awaited.
		_ = l.conn.CloseWrite()
		_, _ = io.Copy(io.Discard, l.conn)
	}
	close(l.gone)
	l.working.Wait()
	close(l.settled)
	_ = l.conn.Close()
}

// answerBusy answers the successor. It runs beside everything else, since the vault is not here any longer.
func (s *Server) answerBusy(name []byte) (code string) {
	if s.cfg.Busy == nil {
		return codeUnknownOp
	}
	defer func() {
		if recover() != nil {
			code = codeFailed
		}
	}()
	busy, err := s.cfg.Busy(string(name))
	switch {
	case err != nil:
		return codeFailed
	case busy:
		return answerBusy
	}
	return answerFree
}

// takeData gives data of the predecessor to the application, as a handler runs.
func (s *Server) takeData(data []byte) (code string) {
	if s.cfg.OnPredecessorData == nil {
		return codeUnknownOp
	}
	s.vault.Lock()
	defer s.vault.Unlock()
	if s.stopping() {
		return codeLocked
	}
	defer func() {
		if recover() != nil {
			code = codeFailed
		}
	}()
	if err := s.cfg.OnPredecessorData(&Held{s: s}, data); err != nil {
		return errorCode(err)
	}
	return ""
}

// endPredecessor ends the predecessor before this process prepares a handover of its own, so there are never more
// than two processes. What the predecessor still sends is in the document afterwards.
func (s *Server) endPredecessor() bool {
	l := s.predecessor
	if l == nil {
		return true
	}
	// The link stays open, so operations that end now can still tell what they changed.
	go func() { _ = l.send(linkHandover, nil) }()
	select {
	case <-l.settled:
		return true
	case <-s.stopped:
	case <-time.After(endLimit):
	}
	return false
}

// TellSuccessor hands data of the application to the process that took the vault over, for example a changed
// secret that this process can no longer store. It returns nil only after Config.OnPredecessorData took the data
// there without an error; after any other result it is open whether it did. An operation calls it after Vault
// returned ErrHandedOver, or after its context ended with that cause; ctx must then be another context than the
// operation's.
//
// data holds 1 to MaxSuccessorData bytes and stays the caller's. If the handover fails, or this process locks
// before, the error is vault.ErrLocked, and ErrNotRunning if the successor ended.
func (l *LongSession) TellSuccessor(ctx context.Context, data []byte) error {
	if len(data) == 0 || len(data) > MaxSuccessorData {
		return fmt.Errorf("vaultproc: data for a successor must be 1 to %d bytes long", MaxSuccessorData)
	}
	s := l.s
	s.mu.Lock()
	given := s.given || s.stopping()
	s.mu.Unlock()
	if !given {
		return errors.New("vaultproc: the vault was not handed over")
	}
	select {
	case <-s.stopped: // the handover is complete, or failed
	case <-ctx.Done():
		return ctx.Err()
	}
	s.mu.Lock()
	successor := s.successor
	given = s.given
	s.mu.Unlock()
	if !given || successor == nil {
		return vault.ErrLocked
	}
	code, err := successor.call(ctx, linkData, data)
	switch {
	case errors.Is(err, io.EOF):
		return ErrNotRunning
	case err != nil:
		return err
	case code != "":
		return answerError(code)
	}
	return nil
}

// PredecessorBusy asks the process this one took the vault over from whether it is still busy with name, which
// Config.Busy decides there. It returns false without an error only if that process said so or ended, or if there
// never was one; whatever it told this process before with TellSuccessor was then carried out. Every error means
// that it is unknown, and the result is then true.
//
// The answer must come within the time of one request and before the end of ctx. name holds 1 to MaxBusyName bytes.
// It must not be called within Vault.
func (l *LongSession) PredecessorBusy(ctx context.Context, name string) (bool, error) {
	if name == "" || len(name) > MaxBusyName {
		return true, fmt.Errorf("vaultproc: a name to ask the predecessor for must be 1 to %d bytes long", MaxBusyName)
	}
	predecessor := l.s.predecessor
	if predecessor == nil {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(ctx, l.s.requestTimeout())
	defer cancel()
	code, err := predecessor.call(ctx, linkAsk, []byte(name))
	switch {
	case errors.Is(err, io.EOF):
		select {
		case <-predecessor.settled:
			return false, nil
		case <-ctx.Done():
			return true, ctx.Err()
		}
	case err != nil:
		return true, err
	case code == answerFree:
		return false, nil
	case code == answerBusy:
		return true, nil
	}
	return true, answerError(code)
}
