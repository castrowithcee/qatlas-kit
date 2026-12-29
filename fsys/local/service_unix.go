//go:build unix

package local

import (
	"io"
	"os/exec"
	"sync"
	"syscall"
	"time"
)

// Start runs a program and returns its input and output, for a service the caller speaks a protocol with. Its error
// output goes to said, and all of that has come when Read fails. Close closes the input and kills what this user may
// kill; a program with other rights has to end with its input.
func Start(args []string, said io.Writer) (io.ReadWriteCloser, error) {
	s := &service{cmd: exec.Command(args[0], args[1:]...), gone: make(chan struct{})}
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

type service struct {
	cmd        *exec.Cmd
	in         io.WriteCloser
	out        io.Reader
	gone       chan struct{}
	wait, stop func()
}

func (s *service) Read(p []byte) (int, error) {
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

func (s *service) Write(p []byte) (int, error) { return s.in.Write(p) }
func (s *service) Close() error                { s.stop(); return nil }
