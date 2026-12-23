//go:build linux || darwin || windows

package vaultproc

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"io"
	"math/rand/v2"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/localipc"
	"github.com/castrowithcee/qatlas-kit/vault"
)

// eventLimit bounds the wait for an event that must come; only a failing test waits for it.
const eventLimit = 30 * time.Second

func await[T any](t *testing.T, what string, events <-chan T) T {
	t.Helper()
	select {
	case event := <-events:
		return event
	case <-time.After(eventLimit):
		t.Fatalf("%s did not happen", what)
		panic("unreachable")
	}
}

func eventually(t *testing.T, what string, done func() bool) {
	t.Helper()
	for end := time.Now().Add(eventLimit); !done(); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("%s did not happen", what)
		}
	}
}

// longConfig registers ops in one group.
func longConfig(t *testing.T, group LongGroup, ops map[string]LongFunc) Config {
	t.Helper()
	cfg := testConfig(t)
	cfg.LongGroups = map[string]LongGroup{"remote": group}
	cfg.LongOperations = map[string]LongOperation{}
	for name, handler := range ops {
		cfg.LongOperations[name] = LongOperation{Group: "remote", MaxRequest: 16 << 20, Handler: handler}
	}
	return cfg
}

func serveLongs(t *testing.T, group LongGroup, ops map[string]LongFunc) running {
	t.Helper()
	return serve(t, longConfig(t, group, ops), State{Identity: newIdentity(t), Document: []byte(testDocument)})
}

func testContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*eventLimit)
	t.Cleanup(cancel)
	return ctx
}

func callLong(t *testing.T, r running, op string, request []byte) *LongCall {
	t.Helper()
	call, err := r.client.CallLong(testContext(t), op, request)
	if err != nil {
		t.Fatalf("%s = %v", op, err)
	}
	t.Cleanup(func() { _ = call.Close() })
	return call
}

// outcome reads call to its end.
func outcome(call *LongCall) (string, error) {
	data, err := io.ReadAll(call)
	return string(data), err
}

// quick answers with its request.
func quick(_ context.Context, session *LongSession, request []byte) error {
	_, err := session.Write(append([]byte("ran "), request...))
	return err
}

// expectQuick shows that a slot is free and that nothing the operations before left disturbs a new one.
func expectQuick(t *testing.T, r running) {
	t.Helper()
	if got, err := outcome(callLong(t, r, "quick", []byte("example"))); err != nil || got != "ran example" {
		t.Fatalf("quick = %q, %v", got, err)
	}
}

func TestLongOperationsRunTogether(t *testing.T) {
	started, release := make(chan struct{}, 2), make(chan struct{})
	r := serveLongs(t, LongGroup{Slots: 2}, map[string]LongFunc{
		"hold": func(ctx context.Context, session *LongSession, request []byte) error {
			var note string
			if err := session.Vault(func(held *Held) error { note = string(held.Document()); return nil }); err != nil {
				return err
			}
			started <- struct{}{}
			select {
			case <-release:
			case <-ctx.Done():
				return ctx.Err()
			}
			_, err := session.Write(append(request, note...))
			return err
		}})
	first, second := callLong(t, r, "hold", []byte("a ")), callLong(t, r, "hold", []byte("b "))
	await(t, "the first operation", started)
	await(t, "the second operation", started)

	ctx := testContext(t)
	if _, err := r.client.Status(ctx); err != nil {
		t.Errorf("status during long operations = %v", err)
	}
	var got string
	if err := r.client.Call(ctx, "peek", nil, &got); err != nil || got != testDocument {
		t.Errorf("peek during long operations = %q, %v", got, err)
	}
	close(release)
	for want, call := range map[string]*LongCall{"a ": first, "b ": second} {
		if got, err := outcome(call); err != nil || got != want+testDocument {
			t.Errorf("hold = %q, %v", got, err)
		}
	}
}

func TestLongCarriesLargeData(t *testing.T) {
	const requestSize, answerSize = 8 << 20, 64 << 20
	source := func() io.Reader { return rand.NewChaCha8([32]byte{7}) }
	r := serveLongs(t, LongGroup{}, map[string]LongFunc{
		"load": func(_ context.Context, session *LongSession, request []byte) error {
			sum := sha256.Sum256(request)
			if _, err := session.Write(sum[:]); err != nil {
				return err
			}
			_, err := io.Copy(session, io.LimitReader(source(), answerSize))
			return err
		}})
	request := make([]byte, requestSize)
	_, _ = io.ReadFull(source(), request)
	call := callLong(t, r, "load", request)
	var sum [sha256.Size]byte
	if _, err := io.ReadFull(call, sum[:]); err != nil || sum != sha256.Sum256(request) {
		t.Fatalf("the request did not arrive as it was sent: %v", err)
	}
	got, want := sha256.New(), sha256.New()
	n, err := io.Copy(got, call)
	if err != nil || n != answerSize {
		t.Fatalf("the answer = %d bytes, %v", n, err)
	}
	_, _ = io.Copy(want, io.LimitReader(source(), answerSize))
	if !bytes.Equal(got.Sum(nil), want.Sum(nil)) {
		t.Fatal("the answer did not arrive as it was sent")
	}
}

func TestLongCarriesDataBothWaysWhileItRuns(t *testing.T) {
	r := serveLongs(t, LongGroup{}, map[string]LongFunc{
		"echo": func(_ context.Context, session *LongSession, _ []byte) error {
			_, err := io.Copy(session, session)
			return err
		}})
	call := callLong(t, r, "echo", nil)
	// One piece at a time: the second is sent only after the first came back.
	for _, piece := range []string{"first", "second"} {
		if _, err := io.WriteString(call, piece); err != nil {
			t.Fatal(err)
		}
		got := make([]byte, len(piece))
		if _, err := io.ReadFull(call, got); err != nil || string(got) != piece {
			t.Fatalf("echo = %q, %v", got, err)
		}
	}
	large := make([]byte, 3*frameWindow*MaxFrame)
	_, _ = rand.NewChaCha8([32]byte{9}).Read(large)
	sent := make(chan error, 1)
	go func() {
		_, err := call.Write(large)
		sent <- errors.Join(err, call.CloseWrite())
	}()
	got, err := outcome(call)
	if err != nil || got != string(large) {
		t.Fatalf("echo = %d bytes, %v", len(got), err)
	}
	if err := await(t, "the end of the write", sent); err != nil {
		t.Fatal(err)
	}
	if _, err := call.Write([]byte("x")); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("a write after CloseWrite = %v", err)
	}
}

// announce opens a checked connection and announces op; the process accepted it unless code is set.
func announce(t *testing.T, r running, op string, long longRequest) (conn net.Conn, code string) {
	t.Helper()
	conn, err := r.client.dial(testContext(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	_ = conn.SetDeadline(time.Now().Add(eventLimit))
	if err := writeMessage(conn, request{V: ProtocolVersion, App: r.client.Version, Op: op, Long: &long}); err != nil {
		t.Fatal(err)
	}
	var resp response
	if err := readMessage(byteConn{conn}, &resp); err != nil {
		t.Fatal(err)
	}
	return conn, resp.Error
}

func TestLongRunsOnlyACompleteRequest(t *testing.T) {
	part := func(size int) []byte {
		var b bytes.Buffer
		_ = writeFrame(&b, frameRequest, make([]byte, size))
		return b.Bytes()
	}
	run := []byte{frameRun, 0, 0, 0, 0}
	tooLong := binary.BigEndian.AppendUint32([]byte{frameRequest}, maxPayload+1)
	for name, test := range map[string]struct {
		send []byte
		want string // the answer; without one the client breaks off
	}{
		"break before the request":    {send: nil},
		"break within a frame":        {send: part(10)[:9]},
		"break within the request":    {send: part(9)},
		"break before the run":        {send: part(10)},
		"break within the run":        {send: append(part(10), run[:4]...)},
		"run before the request":      {send: run, want: codeBadRequest},
		"run within the request":      {send: append(part(9), run...), want: codeBadRequest},
		"more than announced":         {send: part(11), want: codeBadRequest},
		"more after the announced":    {send: append(part(10), part(1)...), want: codeBadRequest},
		"empty frame":                 {send: part(0), want: codeBadRequest},
		"frame over the limit":        {send: tooLong, want: codeBadRequest},
		"unknown frame":               {send: []byte{99, 0, 0, 0, 0}, want: codeBadRequest},
		"data instead of the request": {send: []byte{frameData, 0, 0, 0, 1}, want: codeBadRequest},
	} {
		t.Run(name, func(t *testing.T) {
			var ran atomic.Bool
			r := serveLongs(t, LongGroup{Slots: 1}, map[string]LongFunc{"quick": quick,
				"watched": func(context.Context, *LongSession, []byte) error { ran.Store(true); return nil }})
			conn, code := announce(t, r, "watched", longRequest{Size: 10})
			if code != "" {
				t.Fatalf("announcement = %q", code)
			}
			if len(test.send) > 0 {
				if _, err := conn.Write(test.send); err != nil {
					t.Fatal(err)
				}
			}
			if test.want != "" {
				kind, size, err := readHeader(conn)
				if err != nil || kind != frameEnd {
					t.Fatalf("answer = kind %d, %v", kind, err)
				}
				if code, err := readCode(conn, size); err != nil || code != test.want {
					t.Fatalf("answer = %q, %v; want %q", code, err, test.want)
				}
			}
			_ = conn.Close()
			// The only slot is free once the first operation is over.
			expectQuick(t, r)
			if ran.Load() {
				t.Fatal("an incomplete request ran")
			}
		})
	}
}

func TestLongAnnouncementIsChecked(t *testing.T) {
	cfg := longConfig(t, LongGroup{}, map[string]LongFunc{"quick": quick})
	op := cfg.LongOperations["quick"]
	op.MaxRequest = 10
	cfg.LongOperations["quick"] = op
	cfg.LongOperations["default"] = LongOperation{Group: "remote", Handler: quick}
	r := serve(t, cfg, State{Identity: newIdentity(t)})
	for name, test := range map[string]struct {
		op   string
		long longRequest
		want string
	}{
		"at the limit":         {"quick", longRequest{Size: 10}, ""},
		"over the limit":       {"quick", longRequest{Size: 11}, codeLongTooLarge},
		"at the default limit": {"default", longRequest{Size: DefaultLongRequest}, ""},
		"over the default":     {"default", longRequest{Size: DefaultLongRequest + 1}, codeLongTooLarge},
		"negative size":        {"quick", longRequest{Size: -1}, codeBadRequest},
		"negative time":        {"quick", longRequest{Remaining: -1}, codeBadRequest},
		"unknown operation":    {"missing", longRequest{}, codeUnknownOp},
		"short operation":      {"peek", longRequest{}, codeUnknownOp},
		"operation of the kit": {OpLock, longRequest{}, codeUnknownOp},
	} {
		if _, code := announce(t, r, test.op, test.long); code != test.want {
			t.Errorf("%s: %q, want %q", name, code, test.want)
		}
	}
	ctx := testContext(t)
	if _, err := r.client.CallLong(ctx, "quick", make([]byte, 11)); !errors.Is(err, ErrNotBegun) || !errors.Is(err, ErrRequestTooLarge) {
		t.Errorf("a request over the limit = %v", err)
	}
	if _, err := r.client.CallLong(ctx, "missing", nil); !errors.Is(err, ErrNotBegun) || !errors.Is(err, ErrUnknownOperation) {
		t.Errorf("an unknown operation = %v", err)
	}
	if _, err := r.client.CallLong(ctx, OpLock, nil); !errors.Is(err, ErrNotBegun) {
		t.Errorf("an operation of the kit = %v", err)
	}
	if err := r.client.Call(ctx, "quick", nil, nil); !errors.Is(err, ErrUnknownOperation) {
		t.Errorf("a long operation as a short one = %v", err)
	}
}

func TestLongNeedsTheProofsFirst(t *testing.T) {
	var ran atomic.Bool
	r := serveLongs(t, LongGroup{}, map[string]LongFunc{
		"watched": func(context.Context, *LongSession, []byte) error { ran.Store(true); return nil }})
	other := *r.client
	other.Recipient = newIdentity(t).Recipient().String()
	if _, err := other.CallLong(testContext(t), "watched", nil); !errors.Is(err, ErrNotBegun) || !errors.Is(err, ErrUnproven) {
		t.Errorf("a process that cannot prove the key = %v", err)
	}
	// The announcement without a challenge before it is not served.
	conn, err := r.client.Endpoint.DialWith(testContext(t), localipc.DialOptions{Server: localipc.CheckHardened,
		Challenge: func(context.Context, net.Conn) error { return nil }})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(eventLimit))
	_ = writeMessage(conn, request{V: ProtocolVersion, App: 1, Op: "watched", Long: &longRequest{}})
	var resp response
	if err := readMessage(conn, &resp); err != nil || resp.Error != codeChallenge {
		t.Errorf("an announcement without a challenge = %q, %v", resp.Error, err)
	}
	if ran.Load() {
		t.Error("an operation ran without the proof")
	}
}

func TestLongStalledRequestLosesItsSlot(t *testing.T) {
	cfg := longConfig(t, LongGroup{Slots: 1}, map[string]LongFunc{"quick": quick})
	cfg.RequestTimeout = time.Second
	r := serve(t, cfg, State{Identity: newIdentity(t)})
	conn, code := announce(t, r, "quick", longRequest{Size: 10})
	if code != "" {
		t.Fatalf("announcement = %q", code)
	}
	expectQuick(t, r) // while the stalled connection stays open
	kind, size, err := readHeader(conn)
	if err != nil || kind != frameEnd {
		t.Fatalf("answer = kind %d, %v", kind, err)
	}
	if code, err := readCode(conn, size); err != nil || code != codeLongTimeLimit {
		t.Fatalf("answer = %q, %v", code, err)
	}
}

// longFake is a process that proves the key and then answers with script. It counts the connections.
func longFake(t *testing.T, script func(conn net.Conn, connection int32)) (*Client, *atomic.Int32) {
	t.Helper()
	id, e := newIdentity(t), testEndpoint(t)
	var connections atomic.Int32
	fakeServer(t, e, func(conn net.Conn) {
		n := connections.Add(1)
		var h hello
		var req request
		_ = readMessage(conn, &h)
		proof, _ := solveChallenge(testLabel, id, h.Challenge)
		_ = writeMessage(conn, response{V: ProtocolVersion, App: 1, Proof: proof})
		_ = readMessage(conn, &req)
		script(conn, n)
	})
	return &Client{Endpoint: e, Recipient: id.Recipient().String(), Version: 1, ProofLabel: testLabel}, &connections
}

func TestLongClientTellsWhatBegan(t *testing.T) {
	accept := func(conn net.Conn) { _ = writeMessage(conn, response{V: ProtocolVersion, App: 1}) }
	takeRequest := func(conn net.Conn) {
		_, _ = io.ReadFull(conn, make([]byte, frameHeader+4)) // the request
		_, _ = io.ReadFull(conn, make([]byte, frameHeader))   // the run
	}
	for name, test := range map[string]struct {
		script      func(net.Conn)
		kind, cause error
	}{
		"break before the acceptance": {func(net.Conn) {}, ErrNotBegun, ErrNotRunning},
		"break after the run": {func(conn net.Conn) { accept(conn); takeRequest(conn) },
			ErrOutcomeUnknown, ErrNotRunning},
		"answer that is no frame of a start": {func(conn net.Conn) {
			accept(conn)
			takeRequest(conn)
			_ = writeFrame(conn, frameMore, nil)
		}, ErrOutcomeUnknown, errFrame},
		"end without a reason": {func(conn net.Conn) {
			accept(conn)
			takeRequest(conn)
			_ = writeFrame(conn, frameEnd, nil)
		}, ErrOutcomeUnknown, errFrame},
		"refusal after the run": {func(conn net.Conn) {
			accept(conn)
			takeRequest(conn)
			_ = writeFrame(conn, frameEnd, []byte(codeLocked))
		}, ErrNotBegun, ErrNotRunning},
	} {
		t.Run(name, func(t *testing.T) {
			client, connections := longFake(t, func(conn net.Conn, _ int32) { test.script(conn) })
			_, err := client.CallLong(testContext(t), "work", []byte("body"))
			other := ErrNotBegun
			if test.kind == ErrNotBegun {
				other = ErrOutcomeUnknown
			}
			if !errors.Is(err, test.kind) || !errors.Is(err, test.cause) || errors.Is(err, other) {
				t.Fatalf("CallLong = %v, want %v after %v", err, test.kind, test.cause)
			}
			if n := connections.Load(); n != 1 {
				t.Fatalf("the client asked %d times", n)
			}
		})
	}
}

func TestLongBreakWithinTheRequestHasNotBegun(t *testing.T) {
	client, connections := longFake(t, func(conn net.Conn, _ int32) {
		_ = writeMessage(conn, response{V: ProtocolVersion, App: 1})
	})
	// More than any buffer of the connection takes, so the break always comes before the end of the request.
	_, err := client.CallLong(testContext(t), "work", make([]byte, 16<<20))
	if !errors.Is(err, ErrNotBegun) || errors.Is(err, ErrOutcomeUnknown) || connections.Load() != 1 {
		t.Fatalf("CallLong = %v after %d connections", err, connections.Load())
	}
}

func TestLongBreakAfterTheStartIsNotRepeated(t *testing.T) {
	client, connections := longFake(t, func(conn net.Conn, _ int32) {
		_ = writeMessage(conn, response{V: ProtocolVersion, App: 1})
		_, _ = io.ReadFull(conn, make([]byte, frameHeader))
		_ = writeFrame(conn, frameBegun, nil)
		_ = writeFrame(conn, frameData, []byte("part"))
	})
	call, err := client.CallLong(testContext(t), "work", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer call.Close()
	got, err := outcome(call)
	if got != "part" || !errors.Is(err, ErrOutcomeUnknown) || errors.Is(err, ErrNotBegun) || connections.Load() != 1 {
		t.Fatalf("outcome = %q, %v after %d connections", got, err, connections.Load())
	}
}

func TestLongAsksTheSuccessorAgain(t *testing.T) {
	client, connections := longFake(t, func(conn net.Conn, connection int32) {
		if connection == 1 {
			_ = writeMessage(conn, response{V: ProtocolVersion, App: 1, Error: codeReplaced})
			return
		}
		_ = writeMessage(conn, response{V: ProtocolVersion, App: 1})
		_, _ = io.ReadFull(conn, make([]byte, frameHeader))
		_ = writeFrame(conn, frameBegun, nil)
		_ = writeFrame(conn, frameEnd, nil)
	})
	call, err := client.CallLong(testContext(t), "work", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer call.Close()
	if _, err := outcome(call); err != nil || connections.Load() != 2 {
		t.Fatalf("outcome = %v after %d connections", err, connections.Load())
	}
}

// holder is an operation that runs until it is released, even past the end of its context.
type holder struct {
	runs             atomic.Int32
	started, release chan struct{}
	once             sync.Once
}

func (h *holder) open() { h.once.Do(func() { close(h.release) }) }

func (h *holder) run(context.Context, *LongSession, []byte) error {
	h.runs.Add(1)
	h.started <- struct{}{}
	<-h.release
	return nil
}

func TestLongWaitForASlotEndsAsNotBegun(t *testing.T) {
	r, h := holdOneSlot(t, LongGroup{Slots: 1, MaxWaiting: 1, MaxDuration: time.Hour})
	group := r.server.groups["remote"]

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	if _, err := r.client.CallLong(ctx, "hold", nil); !errors.Is(err, ErrNotBegun) || !errors.Is(err, context.DeadlineExceeded) &&
		!errors.Is(err, ErrBusy) {
		t.Errorf("a wait past the caller's time = %v", err)
	}
	eventually(t, "the end of the wait in the process", func() bool { return len(group.waiting) == 0 })

	// A caller that gives up leaves the queue, and one beyond the queue is refused at once.
	ctx, cancel = context.WithCancel(context.Background())
	waited := make(chan error, 1)
	go func() {
		_, err := r.client.CallLong(ctx, "hold", nil)
		waited <- err
	}()
	eventually(t, "the wait", func() bool { return len(group.waiting) == 1 })
	if _, err := r.client.CallLong(testContext(t), "hold", nil); !errors.Is(err, ErrNotBegun) || !errors.Is(err, ErrBusy) {
		t.Errorf("a caller beyond the queue = %v", err)
	}
	cancel()
	if err := await(t, "the end of the canceled call", waited); !errors.Is(err, ErrNotBegun) || !errors.Is(err, context.Canceled) {
		t.Errorf("a canceled wait = %v", err)
	}
	eventually(t, "the end of the canceled wait in the process", func() bool { return len(group.waiting) == 0 })
	if n := h.runs.Load(); n != 1 {
		t.Errorf("%d operations ran, want only the first", n)
	}
}

func TestLongWaitForASlotIsBoundedByTheGroup(t *testing.T) {
	r, h := holdOneSlot(t, LongGroup{Slots: 1, MaxDuration: time.Second})
	if _, err := r.client.CallLong(context.Background(), "hold", nil); !errors.Is(err, ErrNotBegun) || !errors.Is(err, ErrBusy) {
		t.Errorf("a wait past the group's time = %v", err)
	}
	// The slot is still taken although the time of its operation ended: its goroutine runs on.
	if h.runs.Load() != 1 || len(r.server.groups["remote"].slots) != 1 {
		t.Error("the slot was free before its operation ended")
	}
}

// holdOneSlot runs a server whose operation "hold" has taken one slot.
func holdOneSlot(t *testing.T, group LongGroup) (running, *holder) {
	t.Helper()
	h := &holder{started: make(chan struct{}, 8), release: make(chan struct{})}
	r := serveLongs(t, group, map[string]LongFunc{"hold": h.run, "quick": quick})
	t.Cleanup(h.open) // before the server is awaited
	callLong(t, r, "hold", nil)
	await(t, "the operation", h.started)
	return r, h
}

func TestLongWaitingCallerGetsTheFreeSlot(t *testing.T) {
	r, h := holdOneSlot(t, LongGroup{Slots: 1})
	done := make(chan error, 1)
	go func() {
		call, err := r.client.CallLong(testContext(t), "quick", nil)
		if err == nil {
			_, err = outcome(call)
			_ = call.Close()
		}
		done <- err
	}()
	eventually(t, "the wait", func() bool { return len(r.server.groups["remote"].waiting) == 1 })
	h.open()
	if err := await(t, "the operation that waited", done); err != nil {
		t.Fatal(err)
	}
}

// untilEnd reports how its context ended.
func untilEnd(ended chan<- error) LongFunc {
	return func(ctx context.Context, _ *LongSession, _ []byte) error {
		<-ctx.Done()
		ended <- ctx.Err()
		return ctx.Err()
	}
}

func TestLongContextEndsWithTheCaller(t *testing.T) {
	for name, end := range map[string]func(cancel func(), call *LongCall){
		"cancel":                func(cancel func(), _ *LongCall) { cancel() },
		"end of the connection": func(_ func(), call *LongCall) { _ = call.Close() },
		"cancel behind data nobody reads": func(cancel func(), call *LongCall) {
			_, _ = call.Write(make([]byte, frameWindow*maxPayload))
			cancel()
		},
	} {
		t.Run(name, func(t *testing.T) {
			ended := make(chan error, 1)
			r := serveLongs(t, LongGroup{Slots: 1, MaxDuration: time.Hour}, map[string]LongFunc{"wait": untilEnd(ended), "quick": quick})
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			call, err := r.client.CallLong(ctx, "wait", nil)
			if err != nil {
				t.Fatal(err)
			}
			defer call.Close()
			end(cancel, call)
			if err := await(t, "the end of the context", ended); !errors.Is(err, context.Canceled) {
				t.Fatalf("the context ended with %v", err)
			}
			if _, err := outcome(call); !errors.Is(err, ErrOutcomeUnknown) {
				t.Fatalf("outcome = %v", err)
			}
			expectQuick(t, r)
		})
	}
}

func TestLongTimeIsTheShorterOne(t *testing.T) {
	for name, test := range map[string]struct {
		group, caller time.Duration
	}{
		"group":  {group: time.Minute, caller: time.Hour},
		"caller": {group: time.Hour, caller: time.Minute},
	} {
		t.Run(name, func(t *testing.T) {
			left := make(chan time.Duration, 1)
			r := serveLongs(t, LongGroup{MaxDuration: test.group}, map[string]LongFunc{
				"left": func(ctx context.Context, _ *LongSession, _ []byte) error {
					deadline, _ := ctx.Deadline()
					left <- time.Until(deadline)
					return nil
				}})
			ctx, cancel := context.WithTimeout(context.Background(), test.caller)
			defer cancel()
			call, err := r.client.CallLong(ctx, "left", nil)
			if err != nil {
				t.Fatal(err)
			}
			defer call.Close()
			if got := await(t, "the operation", left); got <= 0 || got > time.Minute {
				t.Fatalf("the operation has %v", got)
			}
		})
	}
}

func TestLongEndsAtItsTimeLimit(t *testing.T) {
	ended := make(chan error, 1)
	r := serveLongs(t, LongGroup{Slots: 1, MaxDuration: 2 * time.Second}, map[string]LongFunc{"wait": untilEnd(ended), "quick": quick})
	call, err := r.client.CallLong(context.Background(), "wait", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer call.Close()
	if err := await(t, "the end of the context", ended); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("the context ended with %v", err)
	}
	if _, err := outcome(call); !errors.Is(err, ErrOutcomeUnknown) || !errors.Is(err, ErrTimeLimit) {
		t.Fatalf("outcome = %v", err)
	}
	expectQuick(t, r)
}

// A client that stops reading holds up the writes of its operation only until the time of that ends.
func TestLongWriteEndsWithTheContext(t *testing.T) {
	ended := make(chan error, 1)
	r := serveLongs(t, LongGroup{Slots: 1, MaxDuration: 2 * time.Second}, map[string]LongFunc{"quick": quick,
		"flood": func(_ context.Context, session *LongSession, _ []byte) error {
			for {
				if _, err := session.Write(make([]byte, MaxFrame)); err != nil {
					ended <- err
					return err
				}
			}
		}})
	call, err := r.client.CallLong(context.Background(), "flood", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer call.Close()
	if err := await(t, "the end of the write", ended); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("the write ended with %v", err)
	}
	expectQuick(t, r)
}

func TestLongPanicEndsOnlyItsOperation(t *testing.T) {
	const quoted = "example-panic-value"
	r := serveLongs(t, LongGroup{Slots: 2}, map[string]LongFunc{"quick": quick,
		"echo": func(_ context.Context, session *LongSession, _ []byte) error {
			_, err := io.Copy(session, session)
			return err
		},
		"breaks": func(_ context.Context, _ *LongSession, request []byte) error { panic(quoted + string(request)) },
		"breaks-at-the-vault": func(_ context.Context, session *LongSession, _ []byte) error {
			return session.Vault(func(*Held) error { panic(quoted) })
		},
		"keeps-the-vault": func(_ context.Context, session *LongSession, _ []byte) error {
			var kept *Held
			_ = session.Vault(func(held *Held) error { kept = held; return nil })
			kept.Touch()
			return nil
		},
		"fails":            func(context.Context, *LongSession, []byte) error { return errors.New(quoted) },
		"answers-kit-code": func(context.Context, *LongSession, []byte) error { return &Error{Code: codeLongBusy} },
		"own-error":        func(context.Context, *LongSession, []byte) error { return &Error{Code: "example-refused"} },
	})
	other := callLong(t, r, "echo", nil)
	for _, op := range []string{"breaks", "breaks-at-the-vault", "keeps-the-vault", "fails", "answers-kit-code"} {
		_, err := outcome(callLong(t, r, op, []byte("example-request")))
		if !errors.Is(err, ErrFailed) || !errors.Is(err, ErrOutcomeUnknown) || strings.Contains(err.Error(), "example") {
			t.Errorf("%s = %v, want ErrFailed without any text of the operation", op, err)
		}
		expectQuick(t, r) // the slot beside "echo" is free again
		if _, err := r.client.Status(testContext(t)); err != nil {
			t.Fatalf("status after %s = %v", op, err)
		}
	}
	_, err := outcome(callLong(t, r, "own-error", nil))
	var own *Error
	if !errors.As(err, &own) || own.Code != "example-refused" || errors.Is(err, ErrOutcomeUnknown) {
		t.Errorf("own-error = %v", err)
	}
	if _, err := io.WriteString(other, "still here"); err != nil {
		t.Fatal(err)
	}
	_ = other.CloseWrite()
	if got, err := outcome(other); err != nil || got != "still here" {
		t.Fatalf("the operation beside the panics = %q, %v", got, err)
	}
}

func TestLongRequestIsOverwritten(t *testing.T) {
	kept := make(chan []byte, 1)
	r := serveLongs(t, LongGroup{Slots: 1}, map[string]LongFunc{"quick": quick,
		"keep":   func(_ context.Context, _ *LongSession, request []byte) error { kept <- request; return nil },
		"breaks": func(_ context.Context, _ *LongSession, request []byte) error { kept <- request; panic("example") },
	})
	for _, op := range []string{"keep", "breaks"} {
		request := bytes.Repeat([]byte{7}, 1000)
		_, _ = outcome(callLong(t, r, op, request))
		expectQuick(t, r) // the only slot is free only after the request was overwritten
		if got := <-kept; len(got) != 1000 || !bytes.Equal(got, make([]byte, 1000)) {
			t.Errorf("%s: the request was not overwritten", op)
		}
		if request[0] != 7 {
			t.Errorf("%s: the caller's request was changed", op)
		}
	}
}

func TestLongLockEndsRunningOperations(t *testing.T) {
	for name, lock := range map[string]func(r running) error{
		"command": func(r running) error { return r.client.Lock(context.Background()) },
		"close":   func(r running) error { return r.server.Close() },
	} {
		t.Run(name, func(t *testing.T) {
			ended, reached := make(chan error, 1), make(chan error, 1)
			var returned atomic.Bool
			cfg := longConfig(t, LongGroup{Slots: 1, MaxDuration: time.Hour}, map[string]LongFunc{"quick": quick,
				"wait": func(ctx context.Context, session *LongSession, _ []byte) error {
					<-ctx.Done()
					ended <- ctx.Err()
					reached <- session.Vault(func(*Held) error { return nil })
					returned.Store(true)
					return ctx.Err()
				}})
			log := attachHooks(&cfg)
			onLock := cfg.OnLock
			cfg.OnLock = func(held *Held, event LockEvent) error {
				if !returned.Load() {
					t.Error("OnLock ran before the operation returned")
				}
				return onLock(held, event)
			}
			r := serve(t, cfg, State{Identity: newIdentity(t), Document: []byte(testDocument)})
			call := callLong(t, r, "wait", nil)
			waited := make(chan error, 1)
			go func() {
				_, err := r.client.CallLong(testContext(t), "quick", nil)
				waited <- err
			}()
			eventually(t, "the wait", func() bool { return len(r.server.groups["remote"].waiting) == 1 })
			if err := lock(r); err != nil {
				t.Fatal(err)
			}
			if err := await(t, "the end of the context", ended); !errors.Is(err, context.Canceled) {
				t.Errorf("the context ended with %v", err)
			}
			if err := await(t, "the section after the lock", reached); !errors.Is(err, vault.ErrLocked) {
				t.Errorf("a section after the lock = %v", err)
			}
			if _, err := outcome(call); !errors.Is(err, ErrOutcomeUnknown) || !errors.Is(err, ErrNotRunning) {
				t.Errorf("the operation that ran = %v", err)
			}
			if err := await(t, "the end of the wait", waited); !errors.Is(err, ErrNotBegun) || !errors.Is(err, ErrNotRunning) {
				t.Errorf("the operation that waited = %v", err)
			}
			awaitStopped(t, r)
			log.lockEvent(t)
		})
	}
}

// A lock ends the transfer of a request at once, not only at the end of the time for one frame.
func TestLongLockEndsATransfer(t *testing.T) {
	cfg := longConfig(t, LongGroup{MaxDuration: time.Hour}, map[string]LongFunc{"quick": quick})
	cfg.RequestTimeout = time.Hour
	r := serve(t, cfg, State{Identity: newIdentity(t)})
	conn, code := announce(t, r, "quick", longRequest{Size: 10})
	if code != "" {
		t.Fatalf("announcement = %q", code)
	}
	_ = r.server.Close()
	kind, size, err := readHeader(conn)
	if err != nil || kind != frameEnd {
		t.Fatalf("answer = kind %d, %v", kind, err)
	}
	if code, err := readCode(conn, size); err != nil || code != codeLocked {
		t.Fatalf("answer = %q, %v", code, err)
	}
	awaitStopped(t, r)
}

// A committed handover waits for operations that run and begins none, so none is lost to the successor.
func TestLongBeginsNothingDuringAHandover(t *testing.T) {
	r, h := holdOneSlot(t, LongGroup{Slots: 2})
	conn, code := announce(t, r, "quick", longRequest{})
	if code != "" {
		t.Fatalf("announcement = %q", code)
	}
	r.server.mu.Lock()
	inFlight := r.server.inFlight
	r.server.handingOver = true
	r.server.mu.Unlock()
	if inFlight != 1 {
		t.Errorf("%d operations in flight, want the one that runs", inFlight)
	}
	if err := writeFrame(conn, frameRun, nil); err != nil {
		t.Fatal(err)
	}
	kind, size, err := readHeader(conn)
	if err != nil || kind != frameEnd {
		t.Fatalf("answer = kind %d, %v", kind, err)
	}
	if code, err := readCode(conn, size); err != nil || code != codeReplaced {
		t.Fatalf("answer = %q, %v", code, err)
	}
	h.open()
	if !r.server.drain() {
		t.Error("the handover did not wait for the operation")
	}
}

// A handler reaches the vault only within a section and only while it runs.
func TestLongSectionReplacesAndEndsWithTheHandler(t *testing.T) {
	sessions := make(chan *LongSession, 1)
	r := serveLongs(t, LongGroup{Slots: 1}, map[string]LongFunc{"quick": quick,
		"store": func(_ context.Context, session *LongSession, request []byte) error {
			sessions <- session
			return session.Vault(func(held *Held) error { held.Replace(request); held.Touch(); return nil })
		}})
	if _, err := outcome(callLong(t, r, "store", []byte("example-new"))); err != nil {
		t.Fatal(err)
	}
	var got string
	if err := r.client.Call(testContext(t), "peek", nil, &got); err != nil || got != "example-new" {
		t.Fatalf("peek = %q, %v", got, err)
	}
	expectQuick(t, r)
	if err := (<-sessions).Vault(func(*Held) error { return nil }); !errors.Is(err, vault.ErrLocked) {
		t.Fatalf("a section after the handler returned = %v", err)
	}
}

func TestStreamRefusesInvalidFrames(t *testing.T) {
	data := []byte{frameData, 0, 0, 0, 1, 'x'}
	for name, test := range map[string]struct {
		frames []byte
		server bool
	}{
		"more data than the window":  {bytes.Repeat(data, frameWindow+1), true},
		"more room than the window":  {[]byte{frameMore, 0, 0, 0, 0}, true},
		"empty data":                 {[]byte{frameData, 0, 0, 0, 0}, true},
		"data over the limit":        {binary.BigEndian.AppendUint32([]byte{frameData}, maxPayload+1), true},
		"data after its end":         {append([]byte{frameEOF, 0, 0, 0, 0}, data...), true},
		"the last frame by a client": {[]byte{frameEnd, 0, 0, 0, 0}, true},
		"end of data by the process": {[]byte{frameEOF, 0, 0, 0, 0}, false},
		"a code over the limit":      {[]byte{frameEnd, 0, 0, 0, maxCode + 1}, false},
		"a request that runs":        {[]byte{frameRequest, 0, 0, 0, 1, 'x'}, true},
	} {
		t.Run(name, func(t *testing.T) {
			a, b := net.Pipe()
			defer a.Close()
			defer b.Close()
			go func() { _, _ = a.Write(test.frames) }()
			s := newStream(context.Background(), b, test.server)
			result := make(chan error, 1)
			go s.receive(func(_ string, err error) error { result <- err; return err })
			if err := await(t, "the refusal", result); !errors.Is(err, errFrame) {
				t.Fatalf("receive = %v, want errFrame", err)
			}
		})
	}
}

func TestLongConfigIsChecked(t *testing.T) {
	change := func(name string, f func(*LongOperation)) func(*Config) {
		return func(c *Config) {
			op := c.LongOperations["quick"]
			f(&op)
			c.LongOperations[name] = op
		}
	}
	for name, change := range map[string]func(*Config){
		"negative slots":    func(c *Config) { c.LongGroups["remote"] = LongGroup{Slots: -1} },
		"negative duration": func(c *Config) { c.LongGroups["remote"] = LongGroup{MaxDuration: -1} },
		"negative waiting":  func(c *Config) { c.LongGroups["remote"] = LongGroup{MaxWaiting: -1} },
		"bad group name":    func(c *Config) { c.LongGroups["Remote"] = LongGroup{} },
		"reserved name":     change(OpStatus, func(*LongOperation) {}),
		"bad name":          change("Quick", func(*LongOperation) {}),
		"name of a handler": change("peek", func(*LongOperation) {}),
		"no handler":        change("other", func(op *LongOperation) { op.Handler = nil }),
		"no group":          change("other", func(op *LongOperation) { op.Group = "" }),
		"unknown group":     change("other", func(op *LongOperation) { op.Group = "missing" }),
		"negative request":  change("other", func(op *LongOperation) { op.MaxRequest = -1 }),
	} {
		cfg := longConfig(t, LongGroup{}, map[string]LongFunc{"quick": quick})
		if err := cfg.validate(); err != nil {
			t.Fatal(err)
		}
		change(&cfg)
		if _, err := NewServer(cfg, State{Identity: newIdentity(t)}, false); err == nil {
			t.Errorf("%s: NewServer accepted the config", name)
		}
	}
}
