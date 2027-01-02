package git

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/local"
)

// LocalOptions is what an application chooses for Local.
type LocalOptions struct {
	// LowPriority lets git and what it starts give way to other programs. It is for work nobody waits for.
	LowPriority bool
}

type localHost struct {
	LocalOptions
	files fsys.FS
	held  time.Duration // heldDelay but in tests
	tools atomic.Bool   // the developer tools of macOS are there
}

// Local is this device with the git in the PATH, which gets neither the terminal of this process nor, on Windows, a window.
func Local(o LocalOptions) Host {
	files, err := local.New(local.Options{})
	if err != nil {
		panic(err) // only an option can be wrong
	}
	return &localHost{LocalOptions: o, files: files, held: heldDelay}
}

func (l *localHost) Files() fsys.FS { return l.files }

// outputError is what a writer of the caller returned.
type outputError struct{ error }

func (l *localHost) Run(ctx context.Context, c Call) (int, error) {
	if err := checkDir(c); err != nil {
		return 0, err
	}
	if ctx.Err() != nil {
		return 0, context.Cause(ctx)
	}
	within, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	program, err := l.findGit(ctx)
	if err != nil {
		return 0, startError(ctx, l.files, c.Dir, err)
	}
	cmd := exec.Command(program, c.Args...)
	// The delay is for an input that blocks. The output has pipes of its own, because exec hides a held one behind an exit
	// code other than 0.
	cmd.Dir, cmd.Env, cmd.Stdin, cmd.WaitDelay = fsys.Native("", c.Dir), environment(c), c.Stdin, l.held
	pipes, err := connect(cmd, c, func(err error) { stop(outputError{err}) })
	if err != nil {
		return 0, err
	}
	git, err := startFamily(cmd, l.LowPriority || c.LowPriority)
	if err != nil {
		pipes.abandon()
		return 0, startError(ctx, l.files, c.Dir, &fsys.Error{Op: fsys.OpRun, Path: "git", Err: err})
	}
	pipes.begin()
	end := make(chan struct{})
	var watch sync.WaitGroup
	watch.Go(func() { git.endWith(within, end) })
	waitErr := cmd.Wait()
	held := !pipes.drained(l.held)
	close(end)
	watch.Wait()
	git.release()

	code := exitCode(cmd.ProcessState)
	cause := context.Cause(within)
	var broken outputError
	switch {
	case errors.As(cause, &broken):
		return 0, broken.error
	case cause != nil && code != 0:
		return 0, cause
	case held:
		return code, ErrHeld
	case code == 0 && !errors.Is(waitErr, exec.ErrWaitDelay):
		return 0, waitErr // that of the input
	}
	return code, nil
}

// endWith ends f once ctx has ended, unless end comes first.
func (f family) endWith(ctx context.Context, end <-chan struct{}) {
	select {
	case <-end:
		return
	case <-ctx.Done():
	}
	f.quit()
	select {
	case <-end:
	case <-time.After(killDelay):
	}
	// What ignored the first signal goes now, also after git itself has ended.
	f.kill()
}

func exitCode(state *os.ProcessState) int {
	if status, ok := state.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		return 128 + int(status.Signal())
	}
	return state.ExitCode()
}

// environment is that of this process with the changes of c. Names are compared without case, as Windows does.
func environment(c Call) []string {
	env := slices.DeleteFunc(os.Environ(), func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return slices.ContainsFunc(c.Unset, func(u string) bool { return strings.EqualFold(u, name) })
	})
	return append(append(env, c.Env...), c.Secret...)
}

// pipes carry the output of a git to the writers of the caller.
type pipes struct {
	ours, theirs []*os.File
	sinks        []io.Writer
	copies       sync.WaitGroup
}

// sink hands on what git writes and reports a writer that fails.
type sink struct {
	to   io.Writer
	fail func(error)
}

func (s sink) Write(p []byte) (int, error) {
	n, err := s.to.Write(p)
	if err != nil {
		s.fail(err)
	}
	return n, err
}

func connect(cmd *exec.Cmd, c Call, fail func(error)) (*pipes, error) {
	p := &pipes{}
	for _, out := range []struct {
		to    io.Writer
		child *io.Writer
	}{{c.Stdout, &cmd.Stdout}, {c.Stderr, &cmd.Stderr}} {
		if out.to == nil {
			continue
		}
		r, w, err := os.Pipe()
		if err != nil {
			p.abandon()
			return nil, err
		}
		*out.child = w
		p.ours, p.theirs, p.sinks = append(p.ours, r), append(p.theirs, w), append(p.sinks, sink{out.to, fail})
	}
	return p, nil
}

func closeAll(files []*os.File) {
	for _, f := range files {
		_ = f.Close()
	}
}

func (p *pipes) abandon() {
	closeAll(p.theirs)
	closeAll(p.ours)
}

// begin comes after the start of git, which has its own ends by then.
func (p *pipes) begin() {
	closeAll(p.theirs)
	for i, r := range p.ours {
		p.copies.Go(func() { _, _ = io.Copy(p.sinks[i], r) })
	}
}

// drained waits for the end of the output of a git that has ended. It gives up after the delay, which is false, and ends
// the copies in either case.
func (p *pipes) drained(delay time.Duration) bool {
	done := make(chan struct{})
	go func() {
		p.copies.Wait()
		close(done)
	}()
	whole := true
	select {
	case <-done:
	case <-time.After(delay):
		whole = false
	}
	closeAll(p.ours)
	<-done
	return whole
}
