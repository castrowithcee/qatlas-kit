//go:build linux || darwin

package background

import (
	"context"
	"io"
	"net"
	"os"
	"os/exec"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// The descriptors the started process inherits: the same socket twice, or the read end and the write end of
// two pipes if a starter of an earlier version started it.
const (
	handoverFD = 3
	reportFD   = 4
)

// With a link the process inherits the null device first, which moves the two descriptors up by one, and the link
// after them. The null device tells a link apart from any other descriptor the process may have.
const (
	markFD = 3
	linkFD = 6
)

func startProcess(ctx context.Context, c Command, handover []byte, withLink bool) (Result, error) {
	conn, inherit, err := socketPair()
	if err != nil {
		return Result{}, err
	}
	defer conn.Close()
	files := []*os.File{inherit, inherit} // handoverFD and reportFD
	var link *net.UnixConn
	started := false
	if withLink {
		mark, err := os.Open(os.DevNull)
		if err != nil {
			_ = inherit.Close()
			return Result{}, err
		}
		defer mark.Close()
		own, other, err := socketPair()
		if err != nil {
			_ = inherit.Close()
			return Result{}, err
		}
		link = own
		defer func() {
			if !started {
				_ = own.Close()
			}
		}()
		files = []*os.File{mark, inherit, inherit, other}
	}

	cmd := exec.Command(c.Program, c.Args...)
	cmd.Env = c.Env
	cmd.Dir = "/"
	cmd.ExtraFiles = files
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	err = cmd.Start()
	// The process holds its own end now; closing ours makes its end an end of file.
	_ = inherit.Close()
	if withLink {
		_ = files[len(files)-1].Close()
	}
	if err != nil {
		return Result{}, &causeError{kind: ErrStartFailed, cause: err}
	}
	// Reaps the process should it end while the caller still runs.
	done := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(done)
	}()
	fail := func(err error) (Result, error) {
		_ = cmd.Process.Kill()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
		}
		return Result{}, err
	}

	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Unix(1, 0)) })
	defer stop()

	report, err := converse(ctx, conn, conn, conn.CloseWrite, handover)
	if err != nil {
		return fail(err)
	}
	started = true
	pid := cmd.Process.Pid
	return Result{Report: report, PID: pid, Link: link,
		Process: &Process{pid: pid, done: done, kill: cmd.Process.Kill}}, nil
}

// socketPair returns the starter's end and the end the process inherits. It is a socket and not a pipe
// because Linux lets no other process open a socket through /proc/<pid>/fd.
func socketPair() (*net.UnixConn, *os.File, error) {
	// macOS cannot create a socket close-on-exec, so no process may start in between.
	syscall.ForkLock.RLock()
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
	if err == nil {
		syscall.CloseOnExec(fds[0])
		syscall.CloseOnExec(fds[1])
	}
	syscall.ForkLock.RUnlock()
	if err != nil {
		return nil, nil, os.NewSyscallError("socketpair", err)
	}
	own, inherit := os.NewFile(uintptr(fds[0]), "starter"), os.NewFile(uintptr(fds[1]), "handover")
	defer own.Close() // FileConn duplicates it
	conn, err := net.FileConn(own)
	if err != nil {
		_ = inherit.Close()
		return nil, nil, err
	}
	return conn.(*net.UnixConn), inherit, nil
}

// inherited returns the descriptors Start passed, or false unless both are sockets or both are pipes.
func inherited() (handover, report, link *os.File, ok bool) {
	first := handoverFD
	if fileType(markFD) == syscall.S_IFCHR {
		first++
		if fileType(first) != syscall.S_IFSOCK || fileType(linkFD) != syscall.S_IFSOCK {
			return nil, nil, nil, false
		}
	}
	kind := fileType(first)
	if kind != syscall.S_IFSOCK && kind != syscall.S_IFIFO || fileType(first+1) != kind {
		return nil, nil, nil, false
	}
	// Processes the caller starts later must not inherit them.
	syscall.CloseOnExec(first)
	syscall.CloseOnExec(first + 1)
	if first != handoverFD {
		syscall.CloseOnExec(linkFD)
		_ = syscall.Close(markFD)
		link = os.NewFile(linkFD, "link")
	}
	return os.NewFile(uintptr(first), "handover"), os.NewFile(uintptr(first+1), "report"), link, true
}

func fileType(fd int) uint32 {
	var stat syscall.Stat_t
	if err := syscall.Fstat(fd, &stat); err != nil {
		return 0
	}
	return uint32(stat.Mode) & syscall.S_IFMT
}

// request asks the starter for the handover, unless it is one of an earlier version: that one passes pipes,
// sends at once and would take the request for a failure.
func (c *Child) request() ([]byte, error) {
	info, err := c.handover.Stat()
	if err != nil || info.Mode()&os.ModeNamedPipe != 0 {
		return nil, err
	}
	return nil, c.ask()
}

// pollStep bounds one wait of endReader, so a wake-up the kernel loses costs no more than that.
const pollStep = 100 * time.Millisecond

// endReader reads from a socket or a pipe without ever blocking in read. On macOS a read that is about to block can miss
// that the other end was shut down at that moment, and then never returns although the end is there to be read.
type endReader struct{ file *os.File }

func untilEnd(file *os.File) io.Reader {
	if os.Getenv("STRESS_OLD") != "" {
		return file
	}
	return endReader{file}
}

func (r endReader) Read(p []byte) (int, error) {
	fds := []unix.PollFd{{Fd: int32(r.file.Fd()), Events: unix.POLLIN}}
	for {
		n, err := unix.Poll(fds, int(pollStep/time.Millisecond))
		if n > 0 {
			return r.file.Read(p)
		}
		if err != nil && err != unix.EINTR {
			return 0, os.NewSyscallError("poll", err)
		}
	}
}
