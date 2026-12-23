//go:build unix

package sudosftp

import (
	"context"
	"io"
	"os/exec"
	"sync"
	"syscall"
	"time"
)

// killDelay is how long the error output may stay open after the script.
const killDelay = time.Second

// Start implements Starter. Close kills what this user may kill; a program with other rights has to end with
// its input.
func (Device) Start(_ context.Context, script string, said io.Writer) (io.ReadWriteCloser, error) {
	s := &process{cmd: exec.Command("/bin/sh", "-c", script), gone: make(chan struct{})}
	s.cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	s.cmd.Stderr, s.cmd.WaitDelay = said, killDelay
	var err error
	if s.in, err = s.cmd.StdinPipe(); err != nil {
		return nil, err
	}
	if s.out, err = s.cmd.StdoutPipe(); err != nil {
		return nil, err
	}
	if err := s.cmd.Start(); err != nil {
		return nil, err
	}
	// Only who has read everything or wants nothing more may wait, because that closes the output.
	s.wait = sync.OnceFunc(func() { go func() { _ = s.cmd.Wait(); close(s.gone) }() })
	s.stop = sync.OnceFunc(func() {
		_ = s.in.Close()
		_ = syscall.Kill(-s.cmd.Process.Pid, syscall.SIGKILL)
		s.wait()
	})
	return s, nil
}

type process struct {
	cmd        *exec.Cmd
	in         io.WriteCloser
	out        io.Reader
	gone       chan struct{}
	wait, stop func()
}

func (s *process) Read(p []byte) (int, error) {
	n, err := s.out.Read(p)
	if err != nil {
		s.wait()
		select {
		case <-s.gone:
		case <-time.After(2 * killDelay):
		}
	}
	return n, err
}

func (s *process) Write(p []byte) (int, error) { return s.in.Write(p) }

func (s *process) Close() error { s.stop(); return nil }
