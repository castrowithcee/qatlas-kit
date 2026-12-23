//go:build linux || darwin || windows

package vaultproc

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/background"
	"github.com/castrowithcee/qatlas-kit/vault"
)

// serveChanged is serve with a change to the server before it serves.
func serveChanged(t *testing.T, cfg Config, change func(*Server)) running {
	t.Helper()
	server, err := NewServer(cfg, State{Identity: newIdentity(t), Document: []byte(testDocument)}, false)
	if err != nil {
		t.Fatal(err)
	}
	change(server)
	return serveWith(t, server, cfg, server.key, false)
}

// served waits for the end of Serve and returns its error.
func served(t *testing.T, r running) error {
	t.Helper()
	err := await(t, "the end of Serve", r.done)
	r.done <- err
	return err
}

// setIdle restarts the idle period with a new length.
func setIdle(s *Server, idle time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cfg.IdleTimeout = idle
	s.touch()
}

func TestLockWaitsForLongOperationsOnlyForTheGrace(t *testing.T) {
	if longGrace != 5*time.Second || endLimit <= longGrace {
		t.Fatalf("a lock waits %v for operations and the client %v for the end", longGrace, endLimit)
	}
	command := func(t *testing.T, r running) {
		if err := r.client.Lock(testContext(t)); err != nil {
			t.Fatalf("Lock() = %v", err)
		}
		r.server.mu.Lock()
		defer r.server.mu.Unlock()
		if !r.server.locked || r.server.doc != nil || r.server.key != nil {
			t.Error("Lock returned before Serve was done with the vault")
		}
	}
	maximum := func(_ *testing.T, r running) {
		r.server.mu.Lock()
		defer r.server.mu.Unlock()
		r.server.hardAt = time.Now()
		r.server.touch()
	}
	for name, test := range map[string]struct {
		lock   func(*testing.T, running)
		reason LockReason
	}{"command": {command, LockCommand}, "maximum unlock time": {maximum, LockMaxUnlock}} {
		t.Run(name, func(t *testing.T) {
			started, release := make(chan struct{}, 1), make(chan struct{})
			reached := make(chan error, 1)
			cfg := longConfig(t, LongGroup{MaxDuration: time.Hour}, map[string]LongFunc{
				"ignores": func(ctx context.Context, session *LongSession, _ []byte) error {
					started <- struct{}{}
					<-release
					if ctx.Err() == nil {
						t.Error("the lock did not end the context")
					}
					reached <- session.Vault(func(*Held) error { return nil })
					return nil
				}})
			log := attachHooks(&cfg)
			r := serveChanged(t, cfg, func(s *Server) { s.grace = 50 * time.Millisecond })
			doc := r.server.doc
			callLong(t, r, "ignores", nil)
			await(t, "the operation", started)
			test.lock(t, r)
			if err := served(t, r); err != nil {
				t.Errorf("Serve() = %v", err)
			}
			if event := log.lockEvent(t); event.Reason != test.reason || !log.held.Load() {
				t.Errorf("OnLock = %+v, reached the vault: %v", event, log.held.Load())
			}
			if doc.bytes() != nil {
				t.Error("the document was not overwritten")
			}
			close(release)
			if err := await(t, "the section after Serve", reached); !errors.Is(err, vault.ErrLocked) {
				t.Errorf("a section after Serve = %v", err)
			}
			r.server.handlers.Wait()
		})
	}
}

// The document stays as long as a section may read it, but nothing reaches the vault anew.
func TestLockGivesUpOnASectionOfTheVault(t *testing.T) {
	for name, withHook := range map[string]bool{"with OnLock": true, "without OnLock": false} {
		t.Run(name, func(t *testing.T) {
			started, release := make(chan struct{}, 1), make(chan struct{})
			cfg := longConfig(t, LongGroup{MaxDuration: time.Hour}, map[string]LongFunc{
				"ignores": func(_ context.Context, session *LongSession, _ []byte) error {
					return session.Vault(func(held *Held) error {
						doc := held.Document()
						started <- struct{}{}
						<-release
						if string(doc) != testDocument {
							t.Error("the document changed while a section read it")
						}
						held.Touch()
						held.Replace([]byte("example-late"))
						if held.Identity() != nil || held.Document() != nil {
							t.Error("the section still reached the vault after Serve")
						}
						return nil
					})
				}})
			log := attachHooks(&cfg)
			var wantErr error
			if withHook {
				wantErr = ErrHook
			} else {
				cfg.OnLock = nil
			}
			r := serveChanged(t, cfg, func(s *Server) { s.grace = 50 * time.Millisecond })
			doc := r.server.doc
			callLong(t, r, "ignores", nil)
			await(t, "the section", started)
			if _, err := r.client.Status(testContext(t)); err != nil {
				t.Errorf("status during a section = %v", err)
			}
			if err := r.client.Lock(testContext(t)); err != nil {
				t.Errorf("Lock() = %v", err)
			}
			if err := served(t, r); !errors.Is(err, wantErr) {
				t.Errorf("Serve() = %v, want %v", err, wantErr)
			}
			close(release)
			r.server.handlers.Wait()
			eventually(t, "the end of the document", func() bool {
				r.server.vault.Lock()
				defer r.server.vault.Unlock()
				return doc.bytes() == nil
			})
			if len(log.locks) != 0 {
				t.Error("OnLock ran although the vault was in use")
			}
		})
	}
}

// The grace bounds long operations only: a short request is still answered before the vault is overwritten.
func TestLockStillWaitsForAShortRequest(t *testing.T) {
	started, release := make(chan struct{}, 1), make(chan struct{})
	cfg := testConfig(t)
	cfg.Handlers["slow"] = func(_ context.Context, held *Held, _ json.RawMessage) (any, error) {
		started <- struct{}{}
		<-release
		return string(held.Document()), nil
	}
	r := serveChanged(t, cfg, func(s *Server) { s.grace = time.Millisecond })
	answered := make(chan error, 1)
	go func() {
		var got string
		err := r.client.Call(testContext(t), "slow", nil, &got)
		if err == nil && got != testDocument {
			err = errors.New("another document")
		}
		answered <- err
	}()
	await(t, "the request", started)
	_ = r.server.Close()
	select {
	case <-r.server.served:
		t.Error("Serve did not wait for the request")
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	if err := await(t, "the answer", answered); err != nil {
		t.Errorf("the request = %v", err)
	}
	if err := served(t, r); err != nil {
		t.Errorf("Serve() = %v", err)
	}
}

// startHelper starts a real vault process that stays after Run until the returned gate has a file "end".
func startHelper(t *testing.T, mode string) (*Client, *background.Process, string) {
	t.Helper()
	e, id, gate := testEndpoint(t), newIdentity(t), t.TempDir()
	state, err := encodeState(State{Identity: id, Document: []byte(testDocument)})
	if err != nil {
		t.Fatal(err)
	}
	cmd := helperCommand(mode, e)
	cmd.Env = append(cmd.Env, "VAULT_PROCESS_GATE="+gate)
	result, err := background.Start(testContext(t), cmd, state, background.Options{Timeout: eventLimit})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = result.Process.Kill()
		await(t, "the end of the process", result.Process.Done())
	})
	return &Client{Endpoint: e, Recipient: id.Recipient().String(), Version: 1, ProofLabel: testLabel}, result.Process, gate
}

func TestLockReturnsOnlyAfterTheProcessEnded(t *testing.T) {
	for name, op := range map[string]string{"idle": "", "an operation that ignores its end": "stubborn",
		"an operation that stays at the vault": "stubborn-at-the-vault"} {
		t.Run(name, func(t *testing.T) {
			client, process, gate := startHelper(t, "serve-stubborn")
			if op != "" {
				callLong(t, running{client: client}, op, nil)
			}
			var ended atomic.Bool
			locked := make(chan error, 1)
			go func() {
				err := client.Lock(testContext(t))
				if err == nil && !ended.Load() {
					err = errors.New("Lock returned before the process ended")
				}
				locked <- err
			}()
			eventually(t, "the end of Run", func() bool { return exists(filepath.Join(gate, "served")) })
			// A named pipe stays as long as one of its connections: a status would wait there for its whole
			// timeout, and the time of Lock runs meanwhile.
			if socketFile {
				if _, err := client.Status(testContext(t)); !errors.Is(err, ErrNotRunning) {
					t.Errorf("status after Run = %v", err)
				}
			}
			time.Sleep(100 * time.Millisecond) // for a Lock that takes the end of the channel for the end
			ended.Store(true)
			if err := os.WriteFile(filepath.Join(gate, "end"), nil, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := await(t, "the end of Lock", locked); err != nil {
				t.Fatal(err)
			}
			await(t, "the end of the process", process.Done())
		})
	}
}

func TestLockFailsWithoutTheEndOfTheProcess(t *testing.T) {
	client, process, gate := startHelper(t, "serve")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	locked := make(chan error, 1)
	go func() { locked <- client.Lock(ctx) }()
	eventually(t, "the end of Run", func() bool { return exists(filepath.Join(gate, "served")) })
	cancel()
	if err := await(t, "the end of Lock", locked); !errors.Is(err, context.Canceled) || errors.Is(err, ErrNotRunning) {
		t.Errorf("Lock() = %v, want the end of the context", err)
	}
	select {
	case <-process.Done():
		t.Error("the process ended before the test let it")
	default:
	}
}

func TestLockLimitsTheWaitForTheEnd(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	if err := awaitEnd(context.Background(), a, 20*time.Millisecond); !errors.Is(err, ErrNotEnded) ||
		!errors.Is(err, os.ErrDeadlineExceeded) {
		t.Errorf("a process that stays = %v, want ErrNotEnded", err)
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if err := awaitEnd(canceled, a, eventLimit); !errors.Is(err, ErrNotEnded) || !errors.Is(err, context.Canceled) {
		t.Errorf("a caller that gave up = %v, want ErrNotEnded", err)
	}
	_ = b.Close()
	if err := awaitEnd(context.Background(), a, eventLimit); err != nil {
		t.Errorf("a process that ended = %v", err)
	}
}

func TestIdlePeriodWaitsForLongOperations(t *testing.T) {
	const idle = 100 * time.Millisecond
	first := &holder{started: make(chan struct{}, 1), release: make(chan struct{})}
	second := &holder{started: make(chan struct{}, 1), release: make(chan struct{})}
	cfg := longConfig(t, LongGroup{Slots: 2, MaxDuration: time.Hour}, map[string]LongFunc{"first": first.run, "second": second.run})
	log := attachHooks(&cfg)
	r := serve(t, cfg, State{Identity: newIdentity(t), Document: []byte(testDocument)})
	t.Cleanup(first.open)
	t.Cleanup(second.open)
	call := callLong(t, r, "first", nil)
	await(t, "the first operation", first.started)
	callLong(t, r, "second", nil)
	await(t, "the second operation", second.started)
	setIdle(r.server, idle)

	stays := func(when string) {
		t.Helper()
		time.Sleep(3 * idle)
		asked := time.Now()
		status, err := r.client.Status(testContext(t))
		if err != nil {
			t.Fatalf("status %s = %v", when, err)
		}
		if status.LocksAt.Before(asked.Add(idle)) || status.LocksAt.After(time.Now().Add(idle)) {
			t.Errorf("%s the process says it locks at %v, asked at %v", when, status.LocksAt, asked)
		}
	}
	stays("while two operations run")
	first.open()
	if _, err := outcome(call); err != nil {
		t.Fatal(err)
	}
	stays("while one still runs")
	last := time.Now()
	second.open()
	awaitStopped(t, r)
	if since := time.Since(last); since < idle {
		t.Errorf("the process locked %v after the last operation", since)
	}
	if event := log.lockEvent(t); event.Reason != LockIdle {
		t.Errorf("OnLock = %+v", event)
	}
}

// A timer that fired but came too late must not end an operation that began meanwhile, nor cut the period after it.
func TestIdleTimerThatFiredTooLateDoesNothing(t *testing.T) {
	s, err := NewServer(testConfig(t), State{Identity: newIdentity(t)}, false)
	if err != nil {
		t.Fatal(err)
	}
	defer s.wipe()
	defer s.Close()
	s.touch()
	late := s.armed
	if code := s.beginLong(context.Background()); code != "" {
		t.Fatalf("beginLong = %q", code)
	}
	s.expire(late, LockIdle)
	if s.stopping() {
		t.Fatal("the idle timer locked although an operation runs")
	}
	late = s.armed
	s.finishLong()
	s.expire(late, LockMaxUnlock)
	if s.stopping() {
		t.Fatal("a timer from before the end of the operation locked")
	}
	s.expire(s.armed, LockIdle)
	if !s.stopping() || s.lock.Reason != LockIdle {
		t.Fatal("the current timer did not lock")
	}
	if code := s.beginLong(context.Background()); code != codeLocked {
		t.Fatalf("beginLong after the lock = %q", code)
	}
}

// The maximum unlock time caps what status reports and the state of a handover says while operations run and after.
func TestLongOperationsKeepTheMaximumUnlockTime(t *testing.T) {
	cfg := testConfig(t)
	cfg.MaxUnlock = time.Minute
	s, err := NewServer(cfg, State{Identity: newIdentity(t)}, false)
	if err != nil {
		t.Fatal(err)
	}
	defer s.wipe()
	defer s.Close()
	check := func(when string) {
		t.Helper()
		var status statusResult
		if err := json.Unmarshal(s.status().Result, &status); err != nil || !status.LocksAt.Equal(s.hardAt) {
			t.Errorf("%s: status = %+v, %v; want %v", when, status, err, s.hardAt)
		}
		data, _ := s.snapshot()
		if state, err := decodeState(data); err != nil || !state.LocksAt.Equal(s.hardAt) || state.MaxUnlock != time.Minute {
			t.Errorf("%s: the state of a handover = %+v, %v", when, state, err)
		}
	}
	_ = s.beginLong(context.Background())
	check("while an operation runs")
	s.finishLong()
	check("after it")
}

// A committed handover waits for operations; their end must not start the idle timer again.
func TestIdleTimerStaysOffDuringAHandover(t *testing.T) {
	s, err := NewServer(testConfig(t), State{Identity: newIdentity(t)}, false)
	if err != nil {
		t.Fatal(err)
	}
	defer s.wipe()
	defer s.Close()
	_ = s.beginLong(context.Background())
	s.mu.Lock()
	s.handingOver = true
	s.arm()
	s.mu.Unlock()
	setIdle(s, time.Millisecond)
	s.finishLong()
	time.Sleep(50 * time.Millisecond)
	if s.stopping() {
		t.Fatal("the idle timer locked during a handover")
	}
}
