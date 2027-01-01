package local

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/internal/lowpriority"
)

// killDelay is how long a cancelled command may clean up, and then how long its output may stay open.
const killDelay = 2 * time.Second

func (f *FS) Run(ctx context.Context, c fsys.Command) (int, error) {
	if len(c.Args) == 0 {
		return 0, &fsys.Error{Op: fsys.OpRun, Kind: fsys.ErrInvalid}
	}
	name := c.Args[0]
	dir := c.Dir
	if dir == "" {
		home, err := f.Home(ctx)
		if err != nil {
			return 0, err
		}
		dir = home
	}
	if err := begin(ctx, fsys.OpRun, dir); err != nil {
		return 0, err
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	cmd, err := program(c.Args, dir)
	if err != nil {
		return 0, startError(name, err)
	}
	p := process{cmd: cmd, cancel: cancel}
	if err := p.start(c); err != nil {
		if _, derr := os.Stat(cmd.Dir); derr != nil {
			return 0, fail(fsys.OpRun, dir, derr)
		}
		return 0, startError(name, err)
	}
	code := p.wait(ctx)
	if err := context.Cause(ctx); err != nil {
		var own callerError
		if errors.As(err, &own) {
			return 0, own.error
		}
		return 0, fail(fsys.OpRun, name, ctx.Err())
	}
	switch code {
	case 126:
		return code, &fsys.Error{Op: fsys.OpRun, Path: name, Kind: fsys.ErrPermission}
	case 127:
		return code, &fsys.Error{Op: fsys.OpRun, Path: name, Kind: fsys.ErrNotExist}
	}
	return code, nil
}

func startError(name string, err error) error {
	if errors.Is(err, exec.ErrNotFound) {
		return &fsys.Error{Op: fsys.OpRun, Path: name, Kind: fsys.ErrNotExist, Err: exec.ErrNotFound}
	}
	var e *exec.Error
	if errors.As(err, &e) {
		err = e.Err
	}
	if errors.Is(err, os.ErrPermission) && kindOf(err) == nil {
		return &fsys.Error{Op: fsys.OpRun, Path: name, Kind: fsys.ErrPermission}
	}
	return fail(fsys.OpRun, name, err)
}

// process owns its pipes instead of leaving them to exec.Cmd, whose WaitDelay would cut off the output of a
// finished command that the caller reads slowly.
type process struct {
	cmd     *exec.Cmd
	family  family
	cancel  context.CancelCauseFunc
	stdin   *os.File
	outputs []*os.File
	copies  sync.WaitGroup
}

func (p *process) start(c fsys.Command) (err error) {
	var childEnds []*os.File
	defer func() {
		closeAll(childEnds)
		if err != nil {
			closeAll(p.outputs)
			if p.stdin != nil {
				_ = p.stdin.Close()
			}
		}
	}()
	if c.Stdin != nil {
		r, w, err := os.Pipe()
		if err != nil {
			return err
		}
		p.stdin, p.cmd.Stdin, childEnds = w, r, append(childEnds, r)
	}
	var sinks []io.Writer
	for _, out := range []struct {
		to    io.Writer
		child *io.Writer
	}{{c.Stdout, &p.cmd.Stdout}, {c.Stderr, &p.cmd.Stderr}} {
		if out.to == nil {
			continue
		}
		r, w, err := os.Pipe()
		if err != nil {
			return err
		}
		*out.child, childEnds = w, append(childEnds, w)
		p.outputs, sinks = append(p.outputs, r), append(sinks, out.to)
	}
	if p.family, err = startFamily(p.cmd, c.LowPriority); err != nil {
		return err
	}
	for i, r := range p.outputs {
		p.copies.Go(func() {
			if c.LowPriority {
				// What takes the output may read files.
				lowpriority.Thread()
			}
			p.drain(sinks[i], r)
		})
	}
	if c.Stdin != nil {
		go p.feed(c.Stdin)
	}
	return nil
}

func closeAll(files []*os.File) {
	for _, f := range files {
		_ = f.Close()
	}
}

// feed writes the input. A command may end without reading all of it, but an input that breaks must not look
// complete to the command.
func (p *process) feed(in io.Reader) {
	buf := make([]byte, 32<<10)
	for {
		n, err := in.Read(buf)
		if n > 0 {
			if _, werr := p.stdin.Write(buf[:n]); werr != nil {
				break
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			p.cancel(callerError{err})
			return
		}
	}
	_ = p.stdin.Close()
}

// drain passes the output on. A caller that stops taking it ends the command.
func (p *process) drain(to io.Writer, r *os.File) {
	buf := make([]byte, 32<<10)
	for {
		n, err := r.Read(buf)
		if n > 0 {
			if _, werr := to.Write(buf[:n]); werr != nil {
				p.cancel(callerError{werr})
				return
			}
		}
		if err != nil {
			return
		}
	}
}

// wait returns the exit code once the command has ended and all of its output is passed on.
func (p *process) wait(ctx context.Context) int {
	done := make(chan struct{})
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		select {
		case <-done:
			return
		case <-ctx.Done():
		}
		p.family.quit()
		select {
		case <-done:
		case <-time.After(killDelay):
		}
		// What ignored the first signal goes now, also after the command itself has ended.
		p.family.kill()
		select {
		case <-done:
		case <-time.After(killDelay):
			// Something left the family and still holds the output.
			closeAll(p.outputs)
		}
	}()
	_ = p.cmd.Wait()
	if p.stdin != nil {
		_ = p.stdin.Close()
	}
	p.copies.Wait()
	close(done)
	<-stopped
	p.family.release()
	closeAll(p.outputs)
	status, ok := p.cmd.ProcessState.Sys().(syscall.WaitStatus)
	if ok && status.Signaled() {
		return 128 + int(status.Signal())
	}
	return p.cmd.ProcessState.ExitCode()
}
