package background

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
)

// Start runs cmd as a detached background process, sends it handover (which may be empty) once it asks for
// it with Child.ReadHandover, and waits until the process reports ReportReady or ReportRunning, ctx ends, or
// the timeout passes. Any other result ends the process before Start returns an error, and so does
// ReportReady from a process that did not ask for a handover that is not empty. After a success the process
// keeps running independently of the caller.
func Start(ctx context.Context, cmd Command, handover []byte, opts Options) (Result, error) {
	if cmd.Program == "" {
		program, err := os.Executable()
		if err != nil {
			return Result{}, &causeError{kind: ErrProgramNotFound, cause: err}
		}
		cmd.Program = program
	}
	timeout := opts.Timeout
	if timeout < 0 {
		return Result{}, errors.New("negative timeout")
	}
	if timeout == 0 {
		timeout = DefaultTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return startProcess(ctx, cmd, handover, opts.Link)
}

type traceKey struct{}

// converse sends handover to the process once it asked for it, never before, and returns its report or why
// there is none. closeOut ends what the process reads from out. The caller ends in and out when ctx ends.
func converse(ctx context.Context, in io.Reader, out io.Writer, closeOut func() error, handover []byte) (string, error) {
	lines := bufio.NewReader(io.LimitReader(in, maxReport))
	taken := len(handover) == 0
	if taken {
		_ = closeOut()
	}
	note, _ := ctx.Value(traceKey{}).(func(string))
	if note == nil {
		note = func(string) {}
	}
	report, err := lines.ReadString('\n')
	note(fmt.Sprintf("starter: first line %d bytes, ask %v, %v", len(report), report == askLine, err))
	if report == askLine {
		report = ""
		if !taken {
			var n int
			n, err = out.Write(handover)
			note(fmt.Sprintf("starter: wrote %d, %v", n, err))
			closed := closeOut()
			note(fmt.Sprintf("starter: closed, %v", closed))
			taken = err == nil
		}
		if taken {
			report, err = lines.ReadString('\n')
			note(fmt.Sprintf("starter: report %d bytes, %v", len(report), err))
		}
	} else if word := trimReport(report); word != "" && word != ReportReady {
		taken = true // a failure or another running instance needs no handover
	}
	ended := ctx.Err()
	if ended == nil && errors.Is(err, os.ErrDeadlineExceeded) {
		ended = context.DeadlineExceeded // a deadline of in or out can fire just before the context's own timer
	}
	if !taken {
		if ended == nil {
			return "", ErrHandoverNotTaken
		}
		report = ""
	}
	return trimReport(report), outcome(report, ended)
}
