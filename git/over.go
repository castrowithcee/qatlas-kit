package git

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

type overHost struct {
	files fsys.FS
	held  time.Duration // heldDelay but in tests
}

// Over is the host that files reaches, with the git in the PATH there. Beside git it needs env and, unless it runs Windows,
// sh. Git and the files of a repository are reached with the rights of the user alone, see fsys.OwnRights.
func Over(files fsys.FS) Host { return &overHost{files: files, held: heldDelay} }

func (o *overHost) Files() fsys.FS { return o.files }

// endScript runs its arguments and then says their exit code behind its own name on the error output. Run of an fsys.FS waits
// until the output is closed, so nothing else tells that git has ended while another process holds it.
const endScript = `"$@"; code=$?; printf '\000%s %d\000' "$0" "$code" >&2; exit "$code"`

// secretScript exports the settings it reads from the input up to an empty line, and then runs its arguments.
const secretScript = `while :; do IFS= read -r line || exit 1; [ -n "$line" ] || break; export "$line"; done; exec "$@"`

// heldRounds bounds the wait for an output that still moves, as it does behind a slow connection or from a process that never
// stops talking.
const heldRounds = 12

func (o *overHost) Run(ctx context.Context, c Call) (int, error) {
	if err := checkDir(c); err != nil {
		return 0, err
	}
	line := []string{"env"}
	for _, name := range c.Unset {
		line = append(line, "-u", name)
	}
	if slices.ContainsFunc(c.Secret, func(s string) bool { return strings.ContainsAny(s, "\r\n") }) {
		return 0, &fsys.Error{Op: fsys.OpRun, Path: c.Dir, Kind: fsys.ErrInvalid}
	}
	line = slices.Concat(line, c.Env, []string{"git"}, c.Args)
	cmd := fsys.Command{Args: line, Dir: c.Dir, Stdin: c.Stdin, Stdout: c.Stdout, Stderr: c.Stderr,
		LowPriority: c.LowPriority}
	if o.files.Can(fsys.WindowsNames) {
		if len(c.Secret) > 0 {
			// There is no sh, and nothing tells how the way hands the settings of env over.
			return 0, fmt.Errorf("the way to this host cannot hand over a password without showing it: %w", errors.ErrUnsupported)
		}
		// shortcut: without sh nothing tells of a held output, which ends with ctx only. Local covers this device.
		code, err := o.files.Run(fsys.OwnRights(ctx), cmd)
		return code, o.explain(ctx, c.Dir, err)
	}

	mark := rand.Text()
	end := &endMark{to: c.Stderr, mark: []byte("\x00" + mark + " "), code: make(chan int, 1)}
	var moved atomic.Int64
	cmd.Args = append([]string{"sh", "-c", endScript, mark}, line...)
	cmd.Stderr = counted{end, &moved}
	if c.Stdout != nil {
		cmd.Stdout = counted{c.Stdout, &moved}
	}
	if len(c.Secret) > 0 {
		// env would take them as arguments, so they go through the input.
		cmd.Args = append([]string{"sh", "-c", secretScript, "sh"}, cmd.Args...)
		cmd.Stdin = strings.NewReader(strings.Join(c.Secret, "\n") + "\n\n")
		if c.Stdin != nil {
			cmd.Stdin = io.MultiReader(cmd.Stdin, c.Stdin)
		}
	}
	type result struct {
		code int
		err  error
	}
	within, stop := context.WithCancel(fsys.OwnRights(ctx))
	defer stop()
	done := make(chan result, 1)
	go func() {
		code, err := o.files.Run(within, cmd)
		done <- result{code, err}
	}()
	var (
		over   bool // git has ended, with code
		code   int
		quiet  <-chan time.Time
		before int64
		rounds int
	)
	for {
		select {
		case r := <-done:
			select {
			case code = <-end.code:
				over = true
			default:
			}
			stopped := errors.Is(r.err, context.Canceled) || errors.Is(r.err, context.DeadlineExceeded)
			if over && stopped && (code == 0 || ctx.Err() == nil) {
				return code, ErrHeld
			}
			return r.code, o.explain(ctx, c.Dir, r.err)
		case code = <-end.code:
			over = true
			quiet, before = time.After(o.held), moved.Load()
		case <-quiet:
			now := moved.Load()
			if rounds++; now != before && rounds < heldRounds {
				quiet, before = time.After(o.held), now
				continue
			}
			// This also ends what holds the output, unless it left the process group.
			stop()
			quiet = nil
		}
	}
}

func (o *overHost) explain(ctx context.Context, dir string, err error) error {
	var failed *fsys.Error // else it is that of an input or output of the caller
	switch {
	case err == nil:
		return nil
	case ctx.Err() != nil:
		return context.Cause(ctx)
	case errors.As(err, &failed):
		return startError(ctx, o.files, dir, err)
	}
	return err
}

// counted counts the writes to w.
type counted struct {
	io.Writer
	n *atomic.Int64
}

func (c counted) Write(p []byte) (int, error) {
	defer c.n.Add(1)
	return c.Writer.Write(p)
}

// endMark passes an error output on without what endScript adds, and hands the exit code over.
type endMark struct {
	to   io.Writer // nil discards
	mark []byte
	code chan int
	open []byte // may belong to the mark
	over bool
}

func (e *endMark) Write(p []byte) (int, error) {
	if e.over {
		return len(p), e.pass(p)
	}
	e.open = append(e.open, p...)
	at := bytes.Index(e.open, e.mark)
	if at < 0 {
		tail := min(len(e.open), len(e.mark)-1)
		for !bytes.HasPrefix(e.mark, e.open[len(e.open)-tail:]) {
			tail--
		}
		at = len(e.open) - tail
	}
	err := e.pass(e.open[:at])
	e.open = e.open[at:]
	if len(e.open) <= len(e.mark) {
		return len(p), err
	}
	number, rest, whole := bytes.Cut(e.open[len(e.mark):], []byte{0})
	if !whole {
		return len(p), err
	}
	code, parseErr := strconv.Atoi(string(number))
	if parseErr != nil {
		return len(p), parseErr
	}
	e.over, e.open = true, nil
	e.code <- code
	return len(p), errors.Join(err, e.pass(rest))
}

func (e *endMark) pass(p []byte) error {
	if e.to == nil || len(p) == 0 {
		return nil
	}
	_, err := e.to.Write(p)
	return err
}
