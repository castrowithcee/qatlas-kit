//go:build linux || darwin

package vaultproc

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/vault"
)

// linkPair returns both ends of a link: the predecessor's and the successor's.
func linkPair(t *testing.T) (predecessor, successor *link) {
	t.Helper()
	syscall.ForkLock.RLock()
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
	if err == nil {
		syscall.CloseOnExec(fds[0])
		syscall.CloseOnExec(fds[1])
	}
	syscall.ForkLock.RUnlock()
	if err != nil {
		t.Fatal(err)
	}
	end := func(fd int) *link {
		f := os.NewFile(uintptr(fd), "link")
		defer f.Close()
		conn, err := net.FileConn(f)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		return newLink(conn.(*net.UnixConn))
	}
	return end(fds[0]), end(fds[1])
}

// drainer is a long operation that reports its session and waits to be released.
type drainer struct {
	sessions chan *LongSession
	release  chan struct{}
	ended    chan error // the cause of the end of its context
}

func newDrainer(t *testing.T) *drainer {
	d := &drainer{sessions: make(chan *LongSession, 4), release: make(chan struct{}), ended: make(chan error, 4)}
	t.Cleanup(func() {
		select {
		case <-d.release:
		default:
			close(d.release)
		}
	})
	return d
}

func (d *drainer) run(ctx context.Context, session *LongSession, _ []byte) error {
	d.sessions <- session
	select {
	case <-d.release:
		_, err := io.WriteString(session, "result")
		return err
	case <-ctx.Done():
		d.ended <- context.Cause(ctx)
		return ctx.Err()
	}
}

// newDrain is a linked handover of a server with the operations ops, in a group with the given Drain.
func newDrain(t *testing.T, drain time.Duration, ops map[string]LongFunc, change func(*handoverSetup)) *handoverSetup {
	t.Helper()
	return newHandover(t, func(h *handoverSetup) {
		h.linked = true
		h.cfg.LongGroups = map[string]LongGroup{"remote": {MaxDuration: time.Hour, Drain: drain}}
		h.cfg.LongOperations = map[string]LongOperation{}
		for name, handler := range ops {
			h.cfg.LongOperations[name] = LongOperation{Group: "remote", Handler: handler}
		}
		if change != nil {
			change(h)
		}
	})
}

// handOver lets the server hand over and returns the error of the commit.
func (h *handoverSetup) handOver(t *testing.T) error {
	t.Helper()
	handover, err := h.client.PrepareHandover(testContext(t), h.files)
	if err != nil || handover == nil {
		t.Fatalf("PrepareHandover = %v, %v", handover, err)
	}
	h.replace(t, newProgramBody)
	_, err = handover.Commit(testContext(t))
	return err
}

func (h *handoverSetup) peek(t *testing.T) string {
	t.Helper()
	var got string
	if err := h.client.Call(testContext(t), "peek", nil, &got); err != nil {
		t.Fatalf("peek at the successor = %v", err)
	}
	return got
}

func TestHandoverLetsRunningOperationsFinish(t *testing.T) {
	op := newDrainer(t)
	var log *hookLog
	h := newDrain(t, time.Hour, map[string]LongFunc{"op": op.run}, func(h *handoverSetup) { log = attachHooks(&h.cfg) })
	doc := h.server.doc
	call := callLong(t, h.running, "op", nil)
	session := await(t, "the operation", op.sessions)
	if err := session.Vault(func(held *Held) error { held.Replace([]byte("changed")); return nil }); err != nil {
		t.Fatal(err)
	}
	if err := session.TellSuccessor(testContext(t), []byte("x")); err == nil {
		t.Error("TellSuccessor succeeded without a handover")
	}
	if err := h.handOver(t); err != nil {
		t.Fatalf("Commit = %v", err)
	}
	next := await(t, "the successor", h.successor)
	if got := h.peek(t); got != "changed" {
		t.Errorf("the successor holds %q", got)
	}
	h.server.mu.Lock()
	if h.server.key != nil || h.server.doc != nil || doc.bytes() != nil {
		t.Error("the predecessor still holds the vault")
	}
	h.server.mu.Unlock()
	called := false
	if err := session.Vault(func(*Held) error { called = true; return nil }); !errors.Is(err, ErrHandedOver) || called {
		t.Errorf("a section after the handover = %v, called %v", err, called)
	}
	select {
	case <-h.server.served:
		t.Error("the predecessor ended while its operation ran")
	default:
	}
	if len(log.locks) != 0 {
		t.Error("OnLock ran while the operation may use the state it overwrites")
	}
	close(op.release)
	if got, err := outcome(call); err != nil || got != "result" {
		t.Errorf("the operation = %q, %v", got, err)
	}
	awaitStopped(t, h.running)
	if event := log.lockEvent(t); event != (LockEvent{Reason: LockHandedOver}) || log.held.Load() {
		t.Errorf("OnLock = %+v, reached the vault: %v", event, log.held.Load())
	}
	await(t, "the successor's view of the end", next.predecessor.gone)
	if next.stopping() {
		t.Error("the successor ended with its predecessor")
	}
}

func TestHandoverEndsAGroupWithoutDrain(t *testing.T) {
	now, later := newDrainer(t), newDrainer(t)
	h := newDrain(t, 0, map[string]LongFunc{"now": now.run}, func(h *handoverSetup) {
		h.cfg.LongGroups["patient"] = LongGroup{Drain: time.Hour}
		h.cfg.LongOperations["later"] = LongOperation{Group: "patient", Handler: later.run}
	})
	call, patient := callLong(t, h.running, "now", nil), callLong(t, h.running, "later", nil)
	await(t, "the operation", now.sessions)
	await(t, "the patient operation", later.sessions)
	if err := h.handOver(t); err != nil {
		t.Fatalf("Commit = %v", err)
	}
	_, err := outcome(call)
	if !errors.Is(err, ErrOutcomeUnknown) || !errors.Is(err, ErrHandedOver) || errors.Is(err, ErrNotRunning) {
		t.Errorf("the operation = %v, want ErrHandedOver as ErrOutcomeUnknown", err)
	}
	if cause := await(t, "the end of the context", now.ended); !errors.Is(cause, ErrHandedOver) {
		t.Errorf("cause = %v", cause)
	}
	close(later.release)
	if got, err := outcome(patient); err != nil || got != "result" {
		t.Errorf("the patient operation = %q, %v", got, err)
	}
	awaitStopped(t, h.running)
}

func TestDrainEndsAnOperationThatTakesLonger(t *testing.T) {
	op := newDrainer(t)
	h := newDrain(t, 100*time.Millisecond, map[string]LongFunc{"op": op.run}, nil)
	call := callLong(t, h.running, "op", nil)
	await(t, "the operation", op.sessions)
	if err := h.handOver(t); err != nil {
		t.Fatalf("Commit = %v", err)
	}
	if _, err := outcome(call); !errors.Is(err, ErrOutcomeUnknown) || !errors.Is(err, ErrHandedOver) {
		t.Errorf("the operation = %v, want ErrHandedOver as ErrOutcomeUnknown", err)
	}
	awaitStopped(t, h.running)
}

// A process that has no link to its successor could not be reached by a lock, so nothing runs on in it.
func TestHandoverWithoutALinkEndsEveryOperation(t *testing.T) {
	op := newDrainer(t)
	h := newDrain(t, time.Hour, map[string]LongFunc{"op": op.run}, func(h *handoverSetup) { h.linked = false })
	call := callLong(t, h.running, "op", nil)
	await(t, "the operation", op.sessions)
	if err := h.handOver(t); err != nil {
		t.Fatalf("Commit = %v", err)
	}
	if _, err := outcome(call); !errors.Is(err, ErrHandedOver) {
		t.Errorf("the operation = %v", err)
	}
	awaitStopped(t, h.running)
}

func TestHandoverWaitsForASectionOfTheVault(t *testing.T) {
	inside, leave := make(chan struct{}, 1), make(chan struct{})
	h := newDrain(t, time.Hour, map[string]LongFunc{"op": func(_ context.Context, session *LongSession, _ []byte) error {
		return session.Vault(func(held *Held) error {
			held.Replace([]byte("half"))
			inside <- struct{}{}
			<-leave
			held.Replace([]byte("whole"))
			return nil
		})
	}}, nil)
	call := callLong(t, h.running, "op", nil)
	await(t, "the section", inside)
	committed := make(chan error, 1)
	go func() { committed <- h.handOver(t) }()
	eventually(t, "the commit", func() bool {
		h.server.mu.Lock()
		defer h.server.mu.Unlock()
		return h.server.handingOver
	})
	select {
	case err := <-committed:
		t.Fatalf("the handover did not wait for the section: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	close(leave)
	if err := await(t, "the handover", committed); err != nil {
		t.Fatalf("Commit = %v", err)
	}
	if _, err := outcome(call); err != nil {
		t.Errorf("the operation = %v", err)
	}
	if got := h.peek(t); got != "whole" {
		t.Errorf("the successor holds %q", got)
	}
}

func TestHandoverFailsOnASectionThatStays(t *testing.T) {
	inside, leave := make(chan struct{}, 1), make(chan struct{})
	op := newDrainer(t)
	h := newDrain(t, 0, map[string]LongFunc{"op": op.run, "stays": func(_ context.Context, session *LongSession, _ []byte) error {
		return session.Vault(func(*Held) error {
			inside <- struct{}{}
			<-leave
			return nil
		})
	}}, func(h *handoverSetup) { h.cfg.RequestTimeout = 2 * time.Second })
	h.server.grace = 50 * time.Millisecond
	h.server.start = func(context.Context, string, []byte) (int, func(), error) {
		t.Error("a successor started")
		return 0, nil, errors.New("example failure")
	}
	call := callLong(t, h.running, "op", nil)
	callLong(t, h.running, "stays", nil)
	await(t, "the operation", op.sessions)
	await(t, "the section", inside)
	var refused *HandoverError
	if err := h.handOver(t); !errors.As(err, &refused) || refused.Reason != HandoverNoSuccessor {
		t.Errorf("Commit = %v, want %q", err, HandoverNoSuccessor)
	}
	awaitStopped(t, h.running)
	close(leave) // a real process would end now
	// The operation ended with the lock, not with a handover that did not happen.
	if _, err := outcome(call); !errors.Is(err, ErrOutcomeUnknown) || !errors.Is(err, ErrNotRunning) || errors.Is(err, ErrHandedOver) {
		t.Errorf("the operation = %v, want the lock", err)
	}
}

func TestFailedHandoverEndsOperationsOnlyWithTheLock(t *testing.T) {
	op := newDrainer(t)
	h := newDrain(t, 0, map[string]LongFunc{"op": op.run}, nil)
	h.server.start = func(context.Context, string, []byte) (int, func(), error) {
		select {
		case cause := <-op.ended:
			t.Errorf("the operation ended before the handover was certain: %v", cause)
		case <-time.After(50 * time.Millisecond):
		}
		return 0, nil, errors.New("example failure")
	}
	call := callLong(t, h.running, "op", nil)
	session := await(t, "the operation", op.sessions)
	if err := h.handOver(t); !errors.Is(err, ErrHandover) {
		t.Errorf("Commit = %v", err)
	}
	if _, err := outcome(call); !errors.Is(err, ErrNotRunning) || errors.Is(err, ErrHandedOver) {
		t.Errorf("the operation = %v, want the lock", err)
	}
	if err := session.TellSuccessor(testContext(t), []byte("x")); !errors.Is(err, vault.ErrLocked) {
		t.Errorf("TellSuccessor after a failed handover = %v", err)
	}
	awaitStopped(t, h.running)
}

// A caller that waits for a slot when the handover begins runs its operation at the successor.
func TestHandoverSendsWaitingCallersToTheSuccessor(t *testing.T) {
	op := newDrainer(t)
	h := newDrain(t, time.Hour, map[string]LongFunc{"op": op.run, "quick": quick}, func(h *handoverSetup) {
		group := h.cfg.LongGroups["remote"]
		group.Slots = 1
		h.cfg.LongGroups["remote"] = group
	})
	callLong(t, h.running, "op", nil)
	await(t, "the operation", op.sessions)
	type result struct {
		got string
		err error
	}
	waited := make(chan result, 1)
	go func() {
		call, err := h.client.CallLong(testContext(t), "quick", []byte("example"))
		if err != nil {
			waited <- result{err: err}
			return
		}
		defer call.Close()
		got, err := outcome(call)
		waited <- result{got, err}
	}()
	group := h.server.groups["remote"]
	eventually(t, "the waiting caller", func() bool { return len(group.waiting) == 1 })
	if err := h.handOver(t); err != nil {
		t.Fatalf("Commit = %v", err)
	}
	if r := await(t, "the waiting caller's result", waited); r.err != nil || r.got != "ran example" {
		t.Errorf("the waiting caller = %q, %v", r.got, r.err)
	}
}

// The idle period stands still during an operation, so a successor must not lock because the operation took longer.
func TestHandoverStateCountsTheIdlePeriodFromNow(t *testing.T) {
	s, err := NewServer(testConfig(t), State{Identity: newIdentity(t)}, false)
	if err != nil {
		t.Fatal(err)
	}
	defer s.wipe()
	defer s.Close()
	_ = s.beginLong(context.Background())
	s.locksAt = time.Now().Add(-time.Minute)
	before := time.Now()
	data, _ := s.snapshot()
	state, err := decodeState(data)
	if err != nil || state.LocksAt.Before(before.Add(time.Hour)) || state.LocksAt.After(time.Now().Add(time.Hour)) {
		t.Errorf("the successor locks at %v, %v", state.LocksAt, err)
	}
}

func TestTheSuccessorsEndEndsItsPredecessor(t *testing.T) {
	for name, end := range map[string]func(*testing.T, *handoverSetup, *Server){
		"lock": func(t *testing.T, h *handoverSetup, _ *Server) {
			if err := h.client.Lock(testContext(t)); err != nil {
				t.Fatalf("Lock = %v", err)
			}
			select {
			case <-h.server.served:
			default:
				t.Error("Lock returned before the predecessor ended")
			}
		},
		"idle": func(_ *testing.T, _ *handoverSetup, next *Server) { setIdle(next, time.Millisecond) },
		"maximum unlock time": func(_ *testing.T, _ *handoverSetup, next *Server) {
			next.mu.Lock()
			defer next.mu.Unlock()
			next.hardAt = time.Now()
			next.touch()
		},
		"a frame it must not send": func(_ *testing.T, _ *handoverSetup, next *Server) {
			_ = next.predecessor.send(linkData, []byte("x"))
		},
	} {
		t.Run(name, func(t *testing.T) {
			op := newDrainer(t)
			h := newDrain(t, time.Hour, map[string]LongFunc{"op": op.run}, nil)
			call := callLong(t, h.running, "op", nil)
			await(t, "the operation", op.sessions)
			if err := h.handOver(t); err != nil {
				t.Fatalf("Commit = %v", err)
			}
			end(t, h, await(t, "the successor", h.successor))
			if _, err := outcome(call); !errors.Is(err, ErrOutcomeUnknown) || !errors.Is(err, ErrNotRunning) {
				t.Errorf("the operation = %v, want the lock", err)
			}
			if cause := await(t, "the end of the context", op.ended); !errors.Is(cause, vault.ErrLocked) {
				t.Errorf("cause = %v", cause)
			}
			awaitStopped(t, h.running)
		})
	}
}

// Without its successor's help too, nothing runs in the predecessor after the maximum unlock time or a stop signal.
func TestDrainingProcessKeepsItsOwnLimits(t *testing.T) {
	for name, end := range map[string]func(*Server){
		"maximum unlock time": func(s *Server) { s.hardAt = time.Now().Add(500 * time.Millisecond) },
		"close":               func(s *Server) { time.AfterFunc(500*time.Millisecond, func() { _ = s.Close() }) },
	} {
		t.Run(name, func(t *testing.T) {
			cfg := longConfig(t, LongGroup{Drain: time.Hour}, map[string]LongFunc{"quick": quick})
			s, err := NewServer(cfg, State{Identity: newIdentity(t)}, false)
			if err != nil {
				t.Fatal(err)
			}
			defer s.wipe()
			s.successor, _ = linkPair(t)
			end(s)
			s.mu.Lock()
			s.handingOver = true
			s.groups["remote"].slots <- struct{}{} // an operation runs
			s.drainLong()
			s.stopLocked(LockEvent{Reason: LockHandedOver})
			s.mu.Unlock()
			s.endDrained()
			if s.longCtx.Err() != nil {
				t.Fatal("the operations ended with the handover")
			}
			ctx := s.groups["remote"].ctx
			await(t, "the end of the operations", ctx.Done())
			if cause := context.Cause(ctx); !errors.Is(cause, vault.ErrLocked) {
				t.Errorf("cause = %v", cause)
			}
		})
	}
}

// drained is a handover whose predecessor runs one operation, with a session at each side.
func drained(t *testing.T, change func(*handoverSetup)) (h *handoverSetup, next *Server, old, fresh *LongSession) {
	t.Helper()
	op := newDrainer(t)
	h = newDrain(t, time.Hour, map[string]LongFunc{"op": op.run}, change)
	callLong(t, h.running, "op", nil)
	old = await(t, "the operation", op.sessions)
	if err := h.handOver(t); err != nil {
		t.Fatalf("Commit = %v", err)
	}
	next = await(t, "the successor", h.successor)
	callLong(t, h.running, "op", nil)
	return h, next, old, await(t, "the operation at the successor", op.sessions)
}

func TestPredecessorTellsItsSuccessor(t *testing.T) {
	kept := make(chan []byte, 1)
	h, next, old, fresh := drained(t, func(h *handoverSetup) {
		h.cfg.OnPredecessorData = func(held *Held, data []byte) error {
			switch string(data) {
			case "refuse":
				return &Error{Code: "example-refusal"}
			case "fail":
				return errors.New("example-secret")
			case "panic":
				panic("example-secret")
			}
			held.Replace(data)
			kept <- data
			return nil
		}
	})
	ctx := testContext(t)
	if err := old.TellSuccessor(ctx, []byte("refreshed")); err != nil {
		t.Fatalf("TellSuccessor = %v", err)
	}
	if got := h.peek(t); got != "refreshed" {
		t.Errorf("the successor holds %q", got)
	}
	if data := <-kept; strings.Trim(string(data), "\x00") != "" {
		t.Errorf("the data was not overwritten: %q", data)
	}
	var own *Error
	if err := old.TellSuccessor(ctx, []byte("refuse")); !errors.As(err, &own) || own.Code != "example-refusal" {
		t.Errorf("a refusal = %v", err)
	}
	for _, data := range []string{"fail", "panic"} {
		if err := old.TellSuccessor(ctx, []byte(data)); !errors.Is(err, ErrFailed) || strings.Contains(err.Error(), "example-secret") {
			t.Errorf("%s = %v, want ErrFailed", data, err)
		}
	}
	for _, size := range []int{0, MaxSuccessorData + 1} {
		if err := old.TellSuccessor(ctx, make([]byte, size)); err == nil {
			t.Errorf("%d bytes were sent", size)
		}
	}
	large := strings.Repeat("x", MaxSuccessorData)
	if err := old.TellSuccessor(ctx, []byte(large)); err != nil {
		t.Errorf("%d bytes = %v", len(large), err)
	}
	<-kept
	if err := fresh.TellSuccessor(ctx, []byte("x")); err == nil {
		t.Error("a process that did not hand over told a successor")
	}
	_ = next.Close()
	if err := old.TellSuccessor(ctx, []byte("late")); !errors.Is(err, ErrNotRunning) && !errors.Is(err, vault.ErrLocked) {
		t.Errorf("TellSuccessor after the successor locked = %v", err)
	}
}

func TestSuccessorAsksWhetherItsPredecessorIsBusy(t *testing.T) {
	stuck := make(chan struct{})
	defer close(stuck)
	h, next, _, fresh := drained(t, func(h *handoverSetup) {
		h.cfg.Busy = func(name string) (bool, error) {
			switch name {
			case "fail":
				return false, errors.New("example-secret")
			case "panic":
				panic("example-secret")
			case "stuck":
				<-stuck
			}
			return name == "account", nil
		}
	})
	ctx := testContext(t)
	ask := func(ctx context.Context, name string, wantBusy bool, wantErr error) {
		t.Helper()
		if busy, err := fresh.PredecessorBusy(ctx, name); busy != wantBusy || !errors.Is(err, wantErr) {
			t.Errorf("busy with %.10q = %v, %v; want %v, %v", name, busy, err, wantBusy, wantErr)
		}
	}
	ask(ctx, "account", true, nil)
	ask(ctx, "other", false, nil)
	ask(ctx, "fail", true, ErrFailed)
	ask(ctx, "panic", true, ErrFailed)
	for _, name := range []string{"", strings.Repeat("x", MaxBusyName+1)} {
		if busy, err := fresh.PredecessorBusy(ctx, name); !busy || err == nil {
			t.Errorf("a name of %d bytes = %v, %v", len(name), busy, err)
		}
	}
	// An answer that is late stays unknown and does not answer the next question.
	short, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	ask(short, "stuck", true, context.DeadlineExceeded)
	again, cancelAgain := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancelAgain()
	ask(again, "other", true, context.DeadlineExceeded)
	stuck <- struct{}{}
	ask(ctx, "account", true, nil)

	_ = h.server.Close()
	awaitStopped(t, h.running)
	await(t, "the end of the predecessor", next.predecessor.gone)
	ask(ctx, "account", false, nil)
}

func TestHandoverPartnersWithoutHooks(t *testing.T) {
	_, _, old, fresh := drained(t, nil)
	if err := old.TellSuccessor(testContext(t), []byte("x")); !errors.Is(err, ErrUnknownOperation) {
		t.Errorf("TellSuccessor = %v", err)
	}
	if busy, err := fresh.PredecessorBusy(testContext(t), "account"); !busy || !errors.Is(err, ErrUnknownOperation) {
		t.Errorf("PredecessorBusy = %v, %v", busy, err)
	}
	if busy, err := old.PredecessorBusy(testContext(t), "account"); busy || err != nil {
		t.Errorf("PredecessorBusy without a predecessor = %v, %v", busy, err)
	}
}

// What a predecessor sent as its last word is carried out before its end counts as not busy.
func TestPredecessorIsBusyUntilItsLastWordWasTaken(t *testing.T) {
	entered, release := make(chan struct{}, 1), make(chan struct{})
	cfg := testConfig(t)
	cfg.OnPredecessorData = func(held *Held, data []byte) error {
		entered <- struct{}{}
		<-release
		held.Replace(data)
		return nil
	}
	s, err := NewServer(cfg, State{Identity: newIdentity(t)}, false)
	if err != nil {
		t.Fatal(err)
	}
	defer s.wipe()
	old, own := linkPair(t)
	s.predecessor = own
	go s.followPredecessor(own)
	if err := old.send(linkData, []byte("last word")); err != nil {
		t.Fatal(err)
	}
	_ = old.conn.Close()
	await(t, "the data", entered)
	session := &LongSession{s: s}
	short, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if busy, err := session.PredecessorBusy(short, "account"); !busy || !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("while the last word is carried out = %v, %v", busy, err)
	}
	close(release)
	if busy, err := session.PredecessorBusy(testContext(t), "account"); busy || err != nil {
		t.Errorf("after it = %v, %v", busy, err)
	}
	if got := string(s.doc.bytes()); got != "last word" {
		t.Errorf("the document = %q", got)
	}
}

func TestLinkRefusesBadFrames(t *testing.T) {
	frame := func(kind byte, size int) []byte {
		var b strings.Builder
		_ = writeFrame(&b, kind, make([]byte, size))
		return []byte(b.String())
	}
	for name, raw := range map[string][]byte{
		"unknown kind": frame(99, 0), "answer without a question": frame(linkAnswer, 0),
		"data the other way": frame(linkData, 1), "no name": frame(linkAsk, 0),
		"name too long": frame(linkAsk, MaxBusyName+1), "handover with a payload": frame(linkHandover, 1),
		"over the frame limit": {linkAsk, 0xff, 0xff, 0xff, 0xff},
		"two at once":          append(frame(linkAsk, 1), frame(linkAsk, 1)...),
	} {
		t.Run(name, func(t *testing.T) {
			hold := make(chan struct{})
			defer close(hold)
			var handovers atomic.Int32
			l, other := linkPair(t)
			if _, err := other.conn.Write(raw); err != nil {
				t.Fatal(err)
			}
			err := l.receive(linkAsk, MaxBusyName, func([]byte) string { <-hold; return "" }, func() { handovers.Add(1) })
			if !errors.Is(err, errFrame) || handovers.Load() != 0 {
				t.Errorf("receive = %v, %d handovers", err, handovers.Load())
			}
		})
	}
}

// A successor does not take a bad frame, or the half-closed link after it, for the end of its predecessor.
func TestSuccessorAwaitsTheEndOfAPredecessorItRefused(t *testing.T) {
	s, err := NewServer(testConfig(t), State{Identity: newIdentity(t)}, false)
	if err != nil {
		t.Fatal(err)
	}
	defer s.wipe()
	old, own := linkPair(t)
	s.predecessor = own
	go s.followPredecessor(own)
	if err := old.send(linkHandover, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := old.conn.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
		t.Fatalf("the predecessor reads %v, want the end that locks it", err)
	}
	_ = old.send(linkData, []byte("x"))
	select {
	case <-own.gone:
		t.Fatal("the predecessor counts as ended")
	case <-time.After(50 * time.Millisecond):
	}
	_ = old.conn.Close()
	await(t, "the end of the predecessor", own.gone)
}

// The kit answers the codes of a handover itself, so an application cannot pass its own error off as one.
func TestHandedOverIsACodeOfTheKit(t *testing.T) {
	if !isKitCode(codeLongHandedOver) || !errors.Is(answerError(codeLongHandedOver), ErrHandedOver) {
		t.Error("the code of ErrHandedOver is not the kit's")
	}
}
