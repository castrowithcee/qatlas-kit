//go:build windows

package background

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"

	"golang.org/x/sys/windows"
)

// offer precedes a handover that is not empty and tells the process to ask for the rest. A starter of an
// earlier version sends the handover at once without it.
const offer = "\x00background: ask for the handover\n"

// The handover is the standard input of the started process and the report its standard output, two
// anonymous pipes; its standard error is the null device and it inherits no other handle.
func startProcess(ctx context.Context, c Command, handover []byte, link bool) (Result, error) {
	if link {
		return Result{}, fmt.Errorf("a link between both processes is unsupported on this platform: %w", errors.ErrUnsupported)
	}
	handoverRead, handoverWrite, err := os.Pipe()
	if err != nil {
		return Result{}, err
	}
	defer handoverWrite.Close()
	reportRead, reportWrite, err := os.Pipe()
	if err != nil {
		_ = handoverRead.Close()
		return Result{}, err
	}
	defer reportRead.Close()

	dir, err := windows.GetSystemDirectory()
	if err != nil {
		dir = filepath.VolumeName(c.Program) + `\`
	}
	start := func(flags uint32) (*exec.Cmd, error) {
		cmd := exec.Command(c.Program, c.Args...)
		cmd.Env = c.Env
		cmd.Dir = dir
		cmd.Stdin = handoverRead
		cmd.Stdout = reportWrite
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: flags}
		return cmd, cmd.Start()
	}
	flags := uint32(windows.DETACHED_PROCESS | windows.CREATE_NEW_PROCESS_GROUP)
	cmd, err := start(flags | windows.CREATE_BREAKAWAY_FROM_JOB)
	if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		// The job this process runs in lets no process leave it.
		cmd, err = start(flags)
	}
	_ = handoverRead.Close()
	_ = reportWrite.Close()
	if err != nil {
		return Result{}, &causeError{kind: ErrStartFailed, cause: err}
	}
	pid := cmd.Process.Pid

	done := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(done)
	}()

	// An anonymous pipe takes no deadline. A process that neither took the handover nor reported when ctx
	// ends is killed instead, which ends both pipes. Once the start is decided, ctx no longer matters.
	var mu sync.Mutex
	decided := false
	stop := context.AfterFunc(ctx, func() {
		mu.Lock()
		defer mu.Unlock()
		if !decided {
			_ = cmd.Process.Kill()
		}
	})
	release := func(kill bool) {
		stop()
		mu.Lock()
		defer mu.Unlock()
		decided = true
		if kill {
			_ = cmd.Process.Kill()
			<-done
		}
	}

	if len(handover) > 0 {
		// Fails only if the process already ended, which converse finds out as well.
		_, _ = handoverWrite.WriteString(offer)
	}
	report, err := converse(ctx, reportRead, handoverWrite, handoverWrite.Close, handover)
	if err != nil {
		release(true)
		return Result{}, err
	}
	release(false)
	return Result{Report: report, PID: pid,
		Process: &Process{pid: pid, done: done, kill: cmd.Process.Kill}}, nil
}

// inherited returns the standard input and output Start passed, or false unless both are pipes.
func inherited() (handover, report, link *os.File, ok bool) {
	if !isPipe(os.Stdin) || !isPipe(os.Stdout) {
		return nil, nil, nil, false
	}
	return os.Stdin, os.Stdout, nil, true
}

func isPipe(f *os.File) bool {
	if f == nil {
		return false
	}
	kind, err := windows.GetFileType(windows.Handle(f.Fd()))
	return err == nil && kind == windows.FILE_TYPE_PIPE
}

// request asks the starter for the handover if it offered one. Otherwise the starter is one of an earlier
// version, or the handover is empty, and what was read is the start of the handover.
func (c *Child) request() ([]byte, error) {
	head := make([]byte, len(offer))
	n, err := io.ReadFull(c.handover, head)
	switch {
	case err == io.EOF, err == io.ErrUnexpectedEOF:
		return head[:n], nil
	case err != nil:
		clear(head)
		return nil, err
	case string(head) == offer:
		return nil, c.ask()
	}
	return head, nil
}

func untilEnd(file *os.File) io.Reader { return file }
