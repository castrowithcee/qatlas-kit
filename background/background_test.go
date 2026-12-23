package background

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/localipc"
)

const helperLimit = 1024

// helperCommand runs this test binary as the background process in the given mode.
func helperCommand(mode string, e localipc.Endpoint) Command {
	return Command{
		Args: []string{"-test.run=^TestBackgroundHelper$", "--", mode, e.SocketBase},
		Env:  append(os.Environ(), "BACKGROUND_HELPER=1"),
	}
}

func endpointFromBase(base string) localipc.Endpoint {
	e := testEndpointFixed
	e.SocketBase = base
	return e
}

// testEndpointFixed carries the platform-independent part of the endpoint into the helper process.
var testEndpointFixed = localipc.Endpoint{RuntimeDirName: "session", PipePrefix: "example-", ErrorName: "example"}

// TestBackgroundHelper is the background process the tests start.
func TestBackgroundHelper(t *testing.T) {
	if os.Getenv("BACKGROUND_HELPER") != "1" {
		return
	}
	time.AfterFunc(2*time.Minute, func() { os.Exit(3) }) // never outlives a test run that lost track of it
	args := os.Args
	for i, a := range args {
		if a == "--" {
			args = args[i+1:]
			break
		}
	}
	mode, base := args[0], args[1]
	if mode == "exit" {
		os.Exit(0) // returning would print PASS, which is a report on Windows
	}
	if mode == "earlier" {
		earlierChild()
		os.Exit(2)
	}
	child, ok := Inherit()
	if !ok {
		os.Exit(2)
	}
	defer child.Close()
	if mode == "silent" {
		time.Sleep(time.Minute)
		return
	}
	if mode == "fail" {
		child.Fail("synthetic\nfailure")
		return
	}
	if mode == "check" {
		if data, err := child.ReadHandover(helperLimit); err != nil || string(data) != base {
			child.Fail("unexpected handover")
			return
		}
		child.Ready()
		return
	}
	data, err := child.ReadHandover(helperLimit)
	if err != nil {
		child.Fail(err.Error())
		return
	}
	e := endpointFromBase(base)
	if dir := os.Getenv("XDG_RUNTIME_DIR"); dir != "" {
		e.FallbackDir = dir
	}
	l, err := e.Listen()
	if errors.Is(err, localipc.ErrRunning) {
		child.Running()
		return
	}
	if err != nil {
		child.Fail(err.Error())
		return
	}
	child.Ready()
	for {
		conn, err := l.Accept()
		if err != nil {
			continue
		}
		handOut(conn, data)
	}
}

// handOut keeps the connection until the client has read data: macOS cannot
// read peer credentials once this side has closed, and the client checks them
// right after connecting.
func handOut(conn net.Conn, data []byte) {
	defer conn.Close()
	_, _ = conn.Write(data)
	half, ok := conn.(interface{ CloseWrite() error })
	if !ok || half.CloseWrite() != nil {
		return // Windows pipes have no half-close and check the peer by handle
	}
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, _ = io.Copy(io.Discard, conn)
}

// TestStarterHelper starts the background process and exits at once, as a short-lived command would.
func TestStarterHelper(t *testing.T) {
	if os.Getenv("BACKGROUND_STARTER") != "1" {
		return
	}
	base := os.Getenv("BACKGROUND_BASE")
	e := endpointFromBase(base)
	res, err := Start(context.Background(), helperCommand("serve", e), []byte("payload"), Options{})
	if err != nil {
		os.Stderr.WriteString(err.Error())
		os.Exit(1)
	}
	os.Stdout.WriteString(res.Report + " " + strconv.Itoa(res.PID) + "\n")
	os.Exit(0)
}

func killOnCleanup(t *testing.T, pid int) {
	t.Helper()
	t.Cleanup(func() {
		if p, err := os.FindProcess(pid); err == nil {
			_ = p.Kill()
		}
	})
}

func read(t *testing.T, e localipc.Endpoint) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := e.Dial(ctx)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()
	data, err := io.ReadAll(conn)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestStartReportsReadyAndHandsOver(t *testing.T) {
	e := testEndpoint(t)
	res, err := Start(context.Background(), helperCommand("serve", e), []byte("payload"), Options{})
	if err != nil {
		t.Fatal(err)
	}
	killOnCleanup(t, res.PID)
	if res.Report != ReportReady || res.PID <= 0 {
		t.Fatalf("Start() = %+v", res)
	}
	if got := read(t, e); got != "payload" {
		t.Fatalf("handover = %q", got)
	}
	if !processAlive(res.PID) {
		t.Fatal("process is not alive")
	}
	if !ownSession(res.PID) {
		t.Fatal("process does not lead its own session")
	}

	// The same endpoint again: the second process reports that one already runs and ends.
	second, err := Start(context.Background(), helperCommand("serve", e), nil, Options{})
	if err != nil {
		t.Fatal(err)
	}
	killOnCleanup(t, second.PID)
	if second.Report != ReportRunning {
		t.Fatalf("second Start() = %+v, want running", second)
	}
	if got := read(t, e); got != "payload" {
		t.Fatalf("first process lost its handover: %q", got)
	}
}

func TestProcessHandleSignalsTheEnd(t *testing.T) {
	e := testEndpoint(t)
	res, err := Start(context.Background(), helperCommand("serve", e), nil, Options{})
	if err != nil {
		t.Fatal(err)
	}
	killOnCleanup(t, res.PID)
	p := res.Process
	if p == nil || p.PID() != res.PID {
		t.Fatalf("Start() = %+v, want a handle of process %d", res, res.PID)
	}
	select {
	case <-p.Done():
		t.Fatal("Done is closed while the process runs")
	default:
	}
	if err := p.Kill(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-p.Done():
	case <-time.After(10 * time.Second):
		t.Fatal("Done is not closed after Kill")
	}
	if err := p.Kill(); err != nil {
		t.Fatalf("Kill() of an ended process = %v", err)
	}
}

func TestStartFailureAndTimeout(t *testing.T) {
	e := testEndpoint(t)
	_, err := Start(context.Background(), helperCommand("fail", e), nil, Options{})
	var re *ReportError
	if !errors.As(err, &re) || re.Reason != "synthetic failure" {
		t.Fatalf("Start() = %v, want the reported reason on one line", err)
	}

	started := time.Now()
	_, err = Start(context.Background(), helperCommand("silent", e), nil, Options{Timeout: 700 * time.Millisecond})
	if err == nil || !strings.Contains(err.Error(), "in time") || time.Since(started) > 8*time.Second {
		t.Fatalf("Start() of a silent process = %v after %v", err, time.Since(started))
	}

	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(300*time.Millisecond, cancel)
	_, err = Start(ctx, helperCommand("silent", e), nil, Options{})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Start() with a canceled context = %v", err)
	}

	_, err = Start(context.Background(), Command{Program: filepath.Join(t.TempDir(), "missing-program")}, nil, Options{})
	if !errors.Is(err, ErrStartFailed) || !strings.HasPrefix(err.Error(), "cannot start the background process: ") {
		t.Fatalf("Start() of a missing program = %v", err)
	}
	if !errors.Is(err, os.ErrNotExist) && !errors.Is(err, exec.ErrNotFound) {
		t.Fatalf("Start() of a missing program lost its cause: %v", err)
	}
	if cause := errors.Unwrap(err); cause == nil || err.Error() != "cannot start the background process: "+cause.Error() {
		t.Fatalf("errors.Unwrap(%v) = %v, want the cause", err, cause)
	}
}

func TestStartReportsAHandoverNobodyTook(t *testing.T) {
	// The process ends at once without reading the handover.
	_, err := Start(context.Background(), helperCommand("exit", testEndpoint(t)), bytes.Repeat([]byte("x"), 4<<20), Options{})
	if !errors.Is(err, ErrHandoverNotTaken) || err.Error() != "the background process did not take the handover" {
		t.Fatalf("Start() = %v, want ErrHandoverNotTaken", err)
	}
}

// starterEnd is the starter's end of a synthetic process: Read returns one line of the process at a time, and
// Write fails the test if the process did not ask before.
type starterEnd struct {
	t      *testing.T
	lines  []string
	last   string
	sent   []byte
	closed bool
}

func (s *starterEnd) Read(p []byte) (int, error) {
	if len(s.lines) == 0 {
		return 0, io.EOF
	}
	s.last, s.lines = s.lines[0], s.lines[1:]
	return copy(p, s.last), nil
}

func (s *starterEnd) Write(p []byte) (int, error) {
	if s.last != askLine || s.closed {
		s.t.Errorf("sent %d bytes after %q, closed %v", len(p), s.last, s.closed)
	}
	s.sent = append(s.sent, p...)
	return len(p), nil
}

func (s *starterEnd) closeOut() error {
	s.closed = true
	return nil
}

func TestHandoverIsSentOnlyOnRequest(t *testing.T) {
	ended, cancel := context.WithCancel(context.Background())
	cancel()
	for name, c := range map[string]struct {
		ctx      context.Context
		handover string
		lines    []string
		sent     string
		report   string
		err      error
	}{
		"asks":                   {handover: "payload", lines: []string{askLine, "ready\n"}, sent: "payload", report: ReportReady},
		"asks, nothing to send":  {lines: []string{askLine, "ready\n"}, report: ReportReady},
		"nothing to send":        {lines: []string{"ready\n"}, report: ReportReady},
		"another runs":           {handover: "payload", lines: []string{"running\n"}, report: ReportRunning},
		"ready without asking":   {handover: "payload", lines: []string{"ready\n"}, err: ErrHandoverNotTaken},
		"ended without asking":   {handover: "payload", err: ErrHandoverNotTaken},
		"ended after asking":     {handover: "payload", lines: []string{askLine}, sent: "payload", err: ErrEnded},
		"time up without asking": {ctx: ended, handover: "payload", err: context.Canceled},
		"late without asking":    {ctx: ended, handover: "payload", lines: []string{"ready\n"}, err: context.Canceled},
	} {
		t.Run(name, func(t *testing.T) {
			if c.ctx == nil {
				c.ctx = context.Background()
			}
			end := &starterEnd{t: t, lines: c.lines}
			report, err := converse(c.ctx, end, end, end.closeOut, []byte(c.handover))
			if !errors.Is(err, c.err) || err == nil && report != c.report {
				t.Errorf("converse() = %q, %v; want %q, %v", report, err, c.report, c.err)
			}
			if string(end.sent) != c.sent {
				t.Errorf("sent %q, want %q", end.sent, c.sent)
			}
		})
	}
	end := &starterEnd{t: t, lines: []string{"synthetic failure\n"}}
	_, err := converse(context.Background(), end, end, end.closeOut, []byte("payload"))
	var re *ReportError
	if !errors.As(err, &re) || re.Reason != "synthetic failure" || len(end.sent) != 0 {
		t.Errorf("converse() of a failure = %v, sent %q", err, end.sent)
	}
	if askLine == cleanReason(askLine)+"\n" {
		t.Error("a failure reason can equal the request")
	}
}

func TestProcessThatNeverAsksEndsAtTheTimeout(t *testing.T) {
	e := testEndpoint(t)
	_, err := Start(context.Background(), helperCommand("silent", e), []byte("payload"), Options{Timeout: 700 * time.Millisecond})
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("Start() = %v, want ErrTimeout", err)
	}
}

// TestProcessTakesTheHandoverOfAnEarlierStarter starts the process as earlier versions did: with two pipes,
// sending at once and reading the first line as the result. The lengths surround that of the Windows offer.
func TestProcessTakesTheHandoverOfAnEarlierStarter(t *testing.T) {
	for _, handover := range []string{"", "payload", strings.Repeat("long payload ", 20)} {
		handoverRead, handoverWrite, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		defer handoverWrite.Close()
		reportRead, reportWrite, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		defer reportRead.Close()
		cmd := exec.Command(os.Args[0], "-test.run=^TestBackgroundHelper$", "--", "check", handover)
		cmd.Env = append(os.Environ(), "BACKGROUND_HELPER=1")
		passPipes(cmd, handoverRead, reportWrite)
		err = cmd.Start()
		_ = handoverRead.Close()
		_ = reportWrite.Close()
		if err != nil {
			t.Fatal(err)
		}
		killOnCleanup(t, cmd.Process.Pid)
		if _, err := handoverWrite.WriteString(handover); err != nil {
			t.Error(err)
		}
		_ = handoverWrite.Close()
		line, err := bufio.NewReader(reportRead).ReadString('\n')
		if err != nil || line != "ready\n" {
			t.Errorf("first line for %d bytes = %q, %v; want ready", len(handover), line, err)
		}
		_ = cmd.Wait()
	}
}

func TestStartOfAnEarlierProcessEnds(t *testing.T) {
	e := testEndpoint(t)
	_, err := Start(context.Background(), helperCommand("earlier", e), []byte("payload"), Options{Timeout: earlierTimeout})
	if !errors.Is(err, errEarlierChild) {
		t.Fatalf("Start() = %v, want %v", err, errEarlierChild)
	}
}

func TestStartWaitErrorsAreSentinels(t *testing.T) {
	e := testEndpoint(t)
	_, err := Start(context.Background(), helperCommand("silent", e), nil, Options{Timeout: 700 * time.Millisecond})
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("Start() of a silent process = %v, want ErrTimeout", err)
	}
}

func TestStartRejectsOversizeHandover(t *testing.T) {
	e := testEndpoint(t)
	_, err := Start(context.Background(), helperCommand("serve", e), bytes.Repeat([]byte("x"), helperLimit+1), Options{})
	var re *ReportError
	if !errors.As(err, &re) || !strings.Contains(re.Reason, "larger") {
		t.Fatalf("Start() = %v, want the size refusal", err)
	}
}

func TestBackgroundProcessSurvivesTheStarter(t *testing.T) {
	e := testEndpoint(t)
	cmd := exec.Command(os.Args[0], "-test.run=^TestStarterHelper$")
	cmd.Env = append(os.Environ(), "BACKGROUND_HELPER=1", "BACKGROUND_STARTER=1", "BACKGROUND_BASE="+e.SocketBase)
	// Output waits for the end of the pipe: it returns only if the background process holds none of the
	// starter's standard streams.
	done := make(chan struct{})
	var out []byte
	var runErr error
	go func() { out, runErr = cmd.Output(); close(done) }()
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("the starter did not end")
	}
	fields := strings.Fields(string(out))
	if runErr != nil || len(fields) != 2 || fields[0] != ReportReady {
		t.Fatalf("starter: %q, %v", out, runErr)
	}
	pid, err := strconv.Atoi(fields[1])
	if err != nil {
		t.Fatal(err)
	}
	killOnCleanup(t, pid)
	time.Sleep(300 * time.Millisecond)
	if !processAlive(pid) {
		t.Fatal("the background process ended with its starter")
	}
	if got := read(t, e); got != "payload" {
		t.Fatalf("answer after the starter ended = %q", got)
	}
}

func TestOutcomeAndReason(t *testing.T) {
	if outcome("ready\n", nil) != nil || outcome(" running ", nil) != nil {
		t.Fatal("success words rejected")
	}
	if err := outcome("", context.DeadlineExceeded); !errors.Is(err, ErrTimeout) ||
		err.Error() != "the background process did not report in time" {
		t.Fatalf("outcome() = %v", err)
	}
	if err := outcome("", nil); !errors.Is(err, ErrEnded) ||
		err.Error() != "the background process ended before it reported" {
		t.Fatalf("outcome() of an empty report = %v", err)
	}
	if got := cleanReason("a\r\nb\tc"); got != "a b c" {
		t.Fatalf("cleanReason() = %q", got)
	}
	if got := cleanReason(" \n"); got != "failed" {
		t.Fatalf("cleanReason() = %q", got)
	}
	if got := cleanReason(strings.Repeat("é", 600)); len(got) > 512 || !strings.HasPrefix(got, "é") {
		t.Fatalf("cleanReason() length %d", len(got))
	}
}
