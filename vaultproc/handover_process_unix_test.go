//go:build linux || darwin

package vaultproc

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-kit/background"
	"github.com/castrowithcee/qatlas-kit/localipc"
	"github.com/castrowithcee/qatlas-kit/selfupdate"
	"github.com/castrowithcee/qatlas-kit/vault"
)

// The files through which a test steers the processes of TestHandoverProcessHelper, all in one directory.
const (
	helperKey     = "key"     // the key that signs releases
	helperProgram = "tool"    // stands for the installed program; the processes run the test binary
	helperRelease = "release" // lets the operation "wait" return
	helperHold    = "hold-%d" // keeps a process after Run
	helperRan     = "ran-%d"  // Run returned
)

const helperEnv = "VAULT_PROCESS_HANDOVER"

// TestHandoverProcessHelper is a vault process that hands the vault over to another one of its kind.
func TestHandoverProcessHelper(t *testing.T) {
	dir := os.Getenv(helperEnv)
	if dir == "" {
		return
	}
	time.AfterFunc(2*time.Minute, func() { os.Exit(3) }) // never outlives a test run that lost track of it
	at := func(name string) string { return filepath.Join(dir, name) }
	data, err := os.ReadFile(at(helperKey))
	if err != nil {
		os.Exit(2)
	}
	key, _, _, _, err := ssh.ParseAuthorizedKey(data)
	if err != nil {
		os.Exit(2)
	}
	installed, err := os.Stat(at(helperProgram))
	if err != nil {
		os.Exit(2)
	}
	args := os.Args[len(os.Args)-3:]
	e := localipc.Endpoint{RuntimeDirName: "session", ErrorName: "example", SocketBase: args[1], FallbackDir: args[2]}
	pid := os.Getpid()
	begin := func(session *LongSession) error {
		_, err := fmt.Fprintf(session, "%08d", pid)
		return err
	}
	// wait ends when the test lets it. An update tells it to stop earlier, and it then saves what it has.
	wait := func(ctx context.Context, session *LongSession, _ []byte) error {
		if err := begin(session); err != nil {
			return err
		}
		for !exists(at(helperRelease)) {
			select {
			case <-ctx.Done():
				if errors.Is(context.Cause(ctx), ErrHandedOver) {
					return errors.Join(ctx.Err(), session.TellSuccessor(context.Background(), []byte("saved at the end")))
				}
				return ctx.Err()
			case <-time.After(5 * time.Millisecond):
			}
		}
		_, err := io.WriteString(session, "result")
		return err
	}
	opts := RunOptions{Successor: args[0] == "successor", Config: Config{Endpoint: e, Version: 1, ProofLabel: testLabel,
		IdleTimeout: time.Hour, MaxUnlock: time.Hour, Handlers: testHandlers(),
		LongGroups: map[string]LongGroup{"patient": {Drain: time.Minute}, "short": {Drain: 50 * time.Millisecond}, "none": {}},
		LongOperations: map[string]LongOperation{
			"wait": {Group: "patient", Handler: wait},
			"stop": {Group: "none", Handler: wait},
			"stubborn": {Group: "short", Handler: func(_ context.Context, session *LongSession, _ []byte) error {
				_ = begin(session)
				select {}
			}},
			"busy": {Group: "none", Handler: func(ctx context.Context, session *LongSession, _ []byte) error {
				busy, err := session.PredecessorBusy(ctx, "account")
				if err != nil {
					return err
				}
				_, err = fmt.Fprint(session, busy)
				return err
			}}},
		Busy:              func(name string) (bool, error) { return name == "account", nil },
		OnPredecessorData: func(held *Held, data []byte) error { held.Replace(data); return nil },
		Handover: &HandoverConfig{Namespace: testNamespace, TrustedKeys: []ssh.PublicKey{key}, ProgramName: "tool",
			SuccessorArgs: handoverHelperArgs("successor", e),
			HandsOver:     func(*vault.Key) bool { return true }, Older: func(string) (bool, error) { return false, nil }}},
		adjust: func(s *Server) {
			s.program = func() (string, bool, error) {
				now, err := os.Stat(at(helperProgram))
				return at(helperProgram), err == nil && !os.SameFile(installed, now), err
			}
			s.start = func(ctx context.Context, _ string, state []byte) (int, func(), error) {
				program, err := os.Executable()
				if err != nil {
					return 0, nil, err
				}
				return s.startSuccessor(ctx, program, state)
			}
		}}
	noteRun(&opts)
	err = Run(context.Background(), opts)
	station("Run returned")
	_ = os.WriteFile(at(fmt.Sprintf(helperRan, pid)), nil, 0o600)
	for exists(at(fmt.Sprintf(helperHold, pid))) {
		time.Sleep(5 * time.Millisecond)
	}
	if err != nil {
		os.Exit(1)
	}
	os.Exit(0)
}

func handoverHelperArgs(mode string, e localipc.Endpoint) []string {
	return []string{"-test.run=^TestHandoverProcessHelper$", "--", mode, e.SocketBase, e.FallbackDir}
}

// processes are a vault process and its successors as a test sees them.
type processes struct {
	running // only the client
	id      *vault.Key
	dir     string
	files   selfupdate.ReleaseFiles
	first   *background.Process
}

// newProcesses prepares what the processes need and starts none.
func newProcesses(t *testing.T) *processes {
	t.Helper()
	files, key := testRelease(t, newProgramBody)
	p := &processes{dir: t.TempDir(), files: files}
	p.write(t, helperKey, string(ssh.MarshalAuthorizedKey(key)))
	p.write(t, helperProgram, "old program")
	p.id = newIdentity(t)
	p.client = &Client{Endpoint: testEndpoint(t), Recipient: p.id.Recipient().String(), Version: 1, ProofLabel: testLabel}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), eventLimit)
		defer cancel()
		_ = p.client.Lock(ctx)
	})
	return p
}

func (p *processes) env() []string { return append(os.Environ(), helperEnv+"="+p.dir) }

func startProcesses(t *testing.T) *processes {
	t.Helper()
	p := newProcesses(t)
	state, err := encodeState(State{Identity: p.id, Document: []byte(testDocument)})
	if err != nil {
		t.Fatal(err)
	}
	result, err := background.Start(testContext(t), background.Command{Args: handoverHelperArgs("serve", p.client.Endpoint),
		Env: p.env()}, state, background.Options{Timeout: eventLimit})
	if err != nil {
		t.Fatal(err)
	}
	p.first = result.Process
	t.Cleanup(func() {
		_ = result.Process.Kill()
		await(t, "the end of the process", result.Process.Done())
	})
	return p
}

func (p *processes) write(t *testing.T, name, content string) {
	t.Helper()
	next := filepath.Join(p.dir, "next")
	if err := os.WriteFile(next, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(next, filepath.Join(p.dir, name)); err != nil {
		t.Fatal(err)
	}
}

// begin calls a long operation and returns the process that runs it.
func (p *processes) begin(t *testing.T, op string) (*LongCall, int) {
	t.Helper()
	call := callLong(t, p.running, op, nil)
	digits := make([]byte, 8)
	if _, err := io.ReadFull(call, digits); err != nil {
		t.Fatalf("%s = %v", op, err)
	}
	pid, err := strconv.Atoi(string(digits))
	if err != nil {
		t.Fatal(err)
	}
	return call, pid
}

// update installs the next program and returns the process that took the vault over.
func (p *processes) update(t *testing.T) int {
	t.Helper()
	replacement := NewReplacement(p.client)
	if err := replacement.BeforeReplace(testContext(t), p.files); err != nil {
		t.Fatal(err)
	}
	p.write(t, helperProgram, newProgramBody)
	replacement.AfterReplace(testContext(t), p.files)
	result := replacement.Finish()
	if result.Outcome != OutcomeHandedOver {
		t.Fatalf("the update = %+v", result)
	}
	status, err := p.client.Status(testContext(t))
	if err != nil || status.PID != result.PID {
		t.Fatalf("status = %+v, %v; want process %d", status, err, result.PID)
	}
	return result.PID
}

func (p *processes) busy(t *testing.T) string {
	t.Helper()
	got, err := outcome(callLong(t, p.running, "busy", nil))
	if err != nil {
		t.Fatalf("busy = %v", err)
	}
	return got
}

func TestProcessFinishesALongOperationAfterItsHandover(t *testing.T) {
	p := startProcesses(t)
	before, err := p.client.Status(testContext(t))
	if err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	call, first := p.begin(t, "wait")
	stopped, _ := p.begin(t, "stop")
	next := p.update(t)
	if next == first || first != p.first.PID() {
		t.Fatalf("processes %d and %d", first, next)
	}
	if _, err := outcome(stopped); !errors.Is(err, ErrOutcomeUnknown) || !errors.Is(err, ErrHandedOver) {
		t.Errorf("the operation of a group without a drain = %v", err)
	}
	// Longer than the time of one request, which bounded a handover before.
	time.Sleep(time.Until(started.Add(DefaultRequestTimeout + 500*time.Millisecond)))
	if got := p.busy(t); got != "true" {
		t.Errorf("while the predecessor drains, busy = %s", got)
	}
	after, err := p.client.Status(testContext(t))
	if err != nil || !after.UnlockEndsAt.Equal(before.UnlockEndsAt) {
		t.Errorf("status = %+v, %v; want the end %v", after, err, before.UnlockEndsAt)
	}
	p.write(t, helperRelease, "")
	if got, err := outcome(call); err != nil || got != "result" {
		t.Errorf("the operation = %q, %v", got, err)
	}
	await(t, "the end of the first process", p.first.Done())
	eventually(t, "the successor's view of that end", func() bool { return p.busy(t) == "false" })
	// Its predecessor ended; the successor goes on.
	if status, err := p.client.Status(testContext(t)); err != nil || status.PID != next {
		t.Errorf("status = %+v, %v", status, err)
	}
	if err := p.client.Lock(testContext(t)); err != nil {
		t.Errorf("Lock = %v", err)
	}
}

func TestLockDuringADrainWaitsForBothProcesses(t *testing.T) {
	p := startProcesses(t)
	call, first := p.begin(t, "wait")
	next := p.update(t)
	hold := filepath.Join(p.dir, fmt.Sprintf(helperHold, first))
	p.write(t, filepath.Base(hold), "")
	locked := make(chan error, 1)
	go func() { locked <- p.client.Lock(testContext(t)) }()
	eventually(t, "the end of Run", func() bool { return exists(filepath.Join(p.dir, fmt.Sprintf(helperRan, first))) })
	if _, err := outcome(call); !errors.Is(err, ErrOutcomeUnknown) || !errors.Is(err, ErrNotRunning) {
		t.Errorf("the operation = %v, want the lock", err)
	}
	select {
	case err := <-locked:
		t.Errorf("Lock = %v before the predecessor ended", err)
	case <-time.After(100 * time.Millisecond):
	}
	if exists(filepath.Join(p.dir, fmt.Sprintf(helperRan, next))) {
		t.Error("Run of the successor returned before the predecessor ended")
	}
	if err := os.Remove(hold); err != nil {
		t.Fatal(err)
	}
	if err := await(t, "the end of Lock", locked); err != nil {
		t.Errorf("Lock = %v", err)
	}
	await(t, "the end of the first process", p.first.Done())
}

func TestCrashOfOneOfTwoProcesses(t *testing.T) {
	kill := func(t *testing.T, pid int) {
		t.Helper()
		if err := syscall.Kill(pid, syscall.SIGKILL); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("successor", func(t *testing.T) {
		p := startProcesses(t)
		call, _ := p.begin(t, "wait")
		kill(t, p.update(t))
		if _, err := outcome(call); !errors.Is(err, ErrOutcomeUnknown) || !errors.Is(err, ErrNotRunning) {
			t.Errorf("the operation = %v, want the lock", err)
		}
		await(t, "the end of the first process", p.first.Done())
	})
	t.Run("predecessor", func(t *testing.T) {
		p := startProcesses(t)
		call, first := p.begin(t, "wait")
		next := p.update(t)
		kill(t, first)
		if _, err := outcome(call); !errors.Is(err, ErrOutcomeUnknown) {
			t.Errorf("the operation = %v", err)
		}
		eventually(t, "the successor's view of the crash", func() bool { return p.busy(t) == "false" })
		if status, err := p.client.Status(testContext(t)); err != nil || status.PID != next {
			t.Errorf("status = %+v, %v", status, err)
		}
	})
}

func TestProcessEndsDespiteAnOperationThatIgnoresTheDrain(t *testing.T) {
	p := startProcesses(t)
	call, _ := p.begin(t, "stubborn")
	next := p.update(t)
	await(t, "the end of the first process", p.first.Done())
	if _, err := outcome(call); !errors.Is(err, ErrOutcomeUnknown) {
		t.Errorf("the operation = %v", err)
	}
	if status, err := p.client.Status(testContext(t)); err != nil || status.PID != next {
		t.Errorf("status = %+v, %v", status, err)
	}
}

// A second update ends the process that still drains before it hands over, and takes along what that process saves.
func TestSecondUpdateEndsTheDrainOfTheFirst(t *testing.T) {
	p := startProcesses(t)
	before, err := p.client.Status(testContext(t))
	if err != nil {
		t.Fatal(err)
	}
	call, first := p.begin(t, "wait")
	second := p.update(t)
	again, pid := p.begin(t, "wait")
	if pid != second {
		t.Fatalf("process %d runs the operation, want %d", pid, second)
	}
	third := p.update(t)
	if third == first || third == second {
		t.Fatalf("processes %d, %d and %d", first, second, third)
	}
	select {
	case <-p.first.Done():
	case <-time.After(eventLimit):
		t.Fatal("the first process outlived the second handover")
	}
	if _, err := outcome(call); !errors.Is(err, ErrHandedOver) {
		t.Errorf("the operation of the first process = %v", err)
	}
	var got string
	if err := p.client.Call(testContext(t), "peek", nil, &got); err != nil || got != "saved at the end" {
		t.Errorf("the third process holds %q, %v", got, err)
	}
	if after, err := p.client.Status(testContext(t)); err != nil || !after.UnlockEndsAt.Equal(before.UnlockEndsAt) ||
		after.LocksAt.After(before.UnlockEndsAt) {
		t.Errorf("status = %+v, %v; want the end %v", after, err, before.UnlockEndsAt)
	}
	if err := p.client.Lock(testContext(t)); err != nil {
		t.Errorf("Lock = %v", err)
	}
	if _, err := outcome(again); !errors.Is(err, ErrNotRunning) {
		t.Errorf("the operation of the second process = %v", err)
	}
	if !exists(filepath.Join(p.dir, fmt.Sprintf(helperRan, second))) {
		t.Error("the second process still runs after Lock")
	}
}
