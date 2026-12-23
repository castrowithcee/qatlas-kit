package background

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
	"time"
)

// The words a started process reports with. Any other report is the reason it did not start.
const (
	ReportReady   = "ready"
	ReportRunning = "running"
)

// DefaultTimeout bounds how long Start waits for the report if Options.Timeout is zero.
const DefaultTimeout = 10 * time.Second

const maxReport = 4096

// askLine asks the starter for the handover. No reason can equal it, because cleanReason leaves no leading
// space.
const askLine = " handover\n"

// ErrUnsupported means the platform cannot run detached background processes.
var ErrUnsupported = fmt.Errorf("background processes are unsupported on this platform: %w", errors.ErrUnsupported)

var (
	// ErrTimeout means the started process did not report before the timeout passed.
	ErrTimeout = errors.New("the background process did not report in time")

	// ErrEnded means the started process ended before it reported.
	ErrEnded = errors.New("the background process ended before it reported")

	// ErrHandoverNotTaken means the started process ended or reported ReportReady without taking the
	// handover, or stopped reading it.
	ErrHandoverNotTaken = errors.New("the background process did not take the handover")

	// ErrStartFailed means the system could not start the process. It is followed by the cause, which
	// errors.Is and errors.As still reach.
	ErrStartFailed = errors.New("cannot start the background process")

	// ErrProgramNotFound means the running program could not be found to start it again. It is followed by
	// the cause, which errors.Is and errors.As still reach.
	ErrProgramNotFound = errors.New("cannot find this program to start it in the background")
)

// causeError is kind followed by its cause. Unwrap returns the cause, as before the kinds existed, and
// errors.Is also matches kind.
type causeError struct{ kind, cause error }

func (e *causeError) Error() string        { return e.kind.Error() + ": " + e.cause.Error() }
func (e *causeError) Unwrap() error        { return e.cause }
func (e *causeError) Is(target error) bool { return target == e.kind }

// Command describes the process to start. The zero value starts the running program without arguments.
type Command struct {
	// Program is the file to run. Empty means the running program (os.Executable).
	Program string
	// Args are the arguments after the program name.
	Args []string
	// Env is the environment as key=value pairs. Nil means the environment of the starter.
	Env []string
}

// Options tune Start. The zero value is valid.
type Options struct {
	// Timeout bounds the wait for the report; zero means DefaultTimeout. The context can end it sooner.
	Timeout time.Duration
	// Link connects both processes with a socket pair of their own, for the time after the start: Result.Link and
	// Child.Link. Only Linux and macOS have it; Start fails elsewhere.
	Link bool
}

// Result describes a started process.
type Result struct {
	// Report is ReportReady, or ReportRunning if another instance already runs and the process ended.
	Report string
	// PID is the process id of the started process.
	PID int
	// Process is the handle of the started process.
	Process *Process
	// Link is this side of the connection Options.Link asked for, otherwise nil. The caller closes it.
	Link *net.UnixConn
}

// Process is a started background process as its starter sees it. The process keeps running
// independently of the handle.
type Process struct {
	pid  int
	done chan struct{}
	kill func() error
}

// PID returns the process id.
func (p *Process) PID() int { return p.pid }

// Done is closed once the process ended.
func (p *Process) Done() <-chan struct{} { return p.done }

// Kill ends the process at once. It returns nil if the process already ended.
func (p *Process) Kill() error {
	select {
	case <-p.done:
		return nil
	default:
	}
	if err := p.kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return err
	}
	return nil
}

// ReportError means the started process reported a reason instead of ReportReady or ReportRunning.
type ReportError struct{ Reason string }

func (e *ReportError) Error() string { return "the background process did not start: " + e.Reason }

// outcome turns the report line read from the process into an error unless it is a success word. ctxErr
// is why the wait ended early, if it did.
func outcome(report string, ctxErr error) error {
	report = strings.TrimSpace(report)
	switch {
	case report == ReportReady, report == ReportRunning:
		return nil
	case report != "":
		return &ReportError{Reason: report}
	case errors.Is(ctxErr, context.DeadlineExceeded):
		return ErrTimeout
	case ctxErr != nil:
		return fmt.Errorf("the background process did not report: %w", ctxErr)
	default:
		return ErrEnded
	}
}

// cleanReason makes reason fit a single report line and bounded in size.
func cleanReason(reason string) string {
	reason = strings.Join(strings.Fields(reason), " ")
	if reason == "" {
		return "failed"
	}
	if len(reason) > 512 {
		reason = strings.ToValidUTF8(reason[:512], "")
	}
	return reason
}

func trimReport(report string) string { return strings.TrimSpace(report) }
