package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
)

// Error is a refusal of git, such as a repository that belongs to someone else.
type Error struct {
	// Text is what git said on one line. It can repeat names of the repository, so it is untrusted.
	Text string
	// Kind is the reason where this package knows it, such as ErrNoCommit, else nil.
	Kind error
	// code is the exit code of git, 0 where none applies.
	code int
}

func (e *Error) Error() string { return e.Text }
func (e *Error) Unwrap() error { return e.Kind }

// ErrNoCommit means that the repository has no commit yet.
var ErrNoCommit = errors.New("there is no commit yet")

// foreign are the variables that name a repository. A git that started the application may have set them for its own.
var foreign = []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR", "GIT_OBJECT_DIRECTORY",
	"GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_NAMESPACE", "GIT_PREFIX"}

// readEnv keeps a git that reads from writing, asking and fetching: no lock on the index, no download of a missing object,
// and no transport, because a fetch would run the ssh command of the repository. Older versions know only
// GIT_ALLOW_PROTOCOL against it. LC_ALL=C keeps the words this package parses the same on every host.
var readEnv = []string{"GIT_OPTIONAL_LOCKS=0", "GIT_NO_LAZY_FETCH=1", "GIT_ALLOW_PROTOCOL=none", "GIT_TERMINAL_PROMPT=0",
	"GIT_LITERAL_PATHSPECS=1", "LC_ALL=C"}

// ReadCall is the call every reading function of this package makes, for a command of the application that reads as well: it
// runs no hook and no file system monitor of the repository, takes no optional lock, reaches no remote and asks nothing. It
// does not make a command that writes into one that reads. Text filters, external diffs, text conversions and the check of
// signatures are up to args.
func ReadCall(h Host, dir string, args ...string) Call {
	return Call{Dir: dir, Unset: slices.Clone(foreign), Env: slices.Clone(readEnv),
		Args: slices.Concat([]string{"--no-pager", "-c", "core.fsmonitor=false", "-c", "core.hooksPath=" + nothing(h)}, args)}
}

// ended is how a git that ran came to its end.
type ended struct {
	code int
	said string
}

func (e ended) refusal() *Error {
	text := mask(strings.Join(strings.Fields(e.said), " "))
	if text == "" {
		text = fmt.Sprintf("git ended with code %d", e.code)
	}
	return &Error{Text: text, code: e.code}
}

// output takes what a reading git writes. Reset drops it for another run.
type output interface {
	io.Writer
	Reset()
}

// look starts a git that only reads, and once more where its output may lack the end.
func look(ctx context.Context, h Host, dir string, out output, args ...string) (ended, error) {
	for again := false; ; again = true {
		var said bytes.Buffer
		c := ReadCall(h, dir, args...)
		c.Stdout, c.Stderr = out, &said
		code, err := h.Run(ctx, c)
		if !errors.Is(err, ErrHeld) || again {
			return ended{code, said.String()}, err
		}
		if ctx.Err() != nil {
			return ended{}, context.Cause(ctx)
		}
		out.Reset()
	}
}

// run starts a git that only reads in dir and returns its output. Any exit code beside 0 is an *Error.
func run(ctx context.Context, h Host, dir string, args ...string) (string, error) {
	var out bytes.Buffer
	end, err := look(ctx, h, dir, &out, args...)
	switch {
	case err != nil:
		return "", err
	case end.code != 0:
		return "", end.refusal()
	}
	return out.String(), nil
}

// hasCommit reports whether something is checked out in root, which nothing is before the first commit.
func hasCommit(ctx context.Context, h Host, root string) (bool, error) {
	_, err := run(ctx, h, root, "rev-parse", "--quiet", "--verify", "HEAD")
	var refused *Error
	if errors.As(err, &refused) && refused.code == 1 {
		return false, nil
	}
	return err == nil, err
}
