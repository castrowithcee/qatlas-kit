package git

import (
	"bytes"
	"context"
	"errors"
	"io"
	"path"
	"slices"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// maxPaths is how many bytes of paths one command takes, since a host bounds the length of a line.
const maxPaths = 16 << 10

// hooksOff are the arguments for a git that changes the index or the working tree only: it runs no hook. A commit, a
// switch, a pull and a push run them, as a person expects in a shell. Text filters stay, since without them the index
// would hold something else than git add puts there.
func hooksOff(ctx context.Context, h Host, root string) ([]string, error) {
	c, err := readConfig(ctx, h, root)
	return append([]string{"-c", "core.hooksPath=" + nothing(h)}, c.noHooks...), err
}

// alter starts such a git. Its paths are paths, not patterns, and its error is the refusal of git.
func alter(ctx context.Context, h Host, root string, off []string, in io.Reader, args ...string) error {
	return alterWith(ctx, h, root, []string{"GIT_LITERAL_PATHSPECS=1"}, off, in, args...)
}

// alterWith is alter with the variables env, for a command that must not take paths literally.
func alterWith(ctx context.Context, h Host, root string, env, off []string, in io.Reader, args ...string) error {
	var said bytes.Buffer
	c := changing(root, env, slices.Concat(off, args)...)
	c.Stdin, c.Stderr = in, &said
	code, err := once(ctx, h, c)
	if err != nil {
		return err
	}
	if code != 0 {
		return ended{code, said.String()}.refusal()
	}
	return nil
}

// onPaths runs git with args and the paths behind them, in several steps where they are many.
func onPaths(ctx context.Context, h Host, root string, paths []string, args ...string) error {
	if len(paths) == 0 {
		return nil
	}
	off, err := hooksOff(ctx, h, root)
	if err != nil {
		return err
	}
	for len(paths) > 0 {
		n, size := 0, 0
		for n < len(paths) && (n == 0 || size+len(paths[n]) <= maxPaths) {
			size += len(paths[n])
			n++
		}
		if err := alter(ctx, h, root, off, nil, slices.Concat(args, []string{"--"}, paths[:n])...); err != nil {
			return err
		}
		paths = paths[n:]
	}
	return nil
}

// both are the paths of changes, with the old ones where one changed its name on the side of kind.
func both(changes []Change, kind func(Change) Kind) []string {
	var out []string
	for _, c := range changes {
		out = append(out, c.Path)
		if c.From != "" && kind(c) == Renamed {
			out = append(out, c.From)
		}
	}
	return out
}

// Stage puts the state of the working tree into the next commit, as git add does. It also settles a conflict.
func Stage(ctx context.Context, h Host, root string, changes []Change) error {
	return onPaths(ctx, h, root, both(changes, func(c Change) Kind { return c.Tree }), "add", "--all")
}

// Unstage takes changes out of the next commit, as git reset does. The working tree stays as it is.
func Unstage(ctx context.Context, h Host, root string, changes []Change) error {
	return onPaths(ctx, h, root, both(changes, func(c Change) Kind { return c.Index }), "reset", "--quiet")
}

// The reasons Discard refuses a change.
var (
	// ErrKeeps is a change nothing can be put back for: a conflict or a submodule.
	ErrKeeps = errors.New("this change cannot be discarded")
	// ErrBlocked means that a folder took the place of the file, or something else that of a folder above it. Git would
	// delete that.
	ErrBlocked = errors.New("something else took the place of the file or its folder")
)

// CanDiscard reports whether Discard takes c.
func (c Change) CanDiscard() bool {
	return !c.Unmerged && !c.Submodule && (c.Untracked || c.Tree != Same && c.Tree != Renamed && c.Tree != Copied)
}

// Discard puts back what is staged, or takes an untracked file away. What the working tree holds goes to trash first,
// and nothing changes where that fails. trash gets a path of h.Files().
func Discard(ctx context.Context, h Host, root string, c Change, trash func(context.Context, string) error) error {
	if !c.CanDiscard() {
		return ErrKeeps
	}
	root = path.Clean(root)
	at := path.Join(root, c.Path)
	// Git would make way for the file, also where that deletes something.
	for dir := path.Dir(at); len(dir) > len(root); dir = path.Dir(dir) {
		info, err := lstat(ctx, h, dir)
		if err == nil && !info.Mode.IsDir() {
			return ErrBlocked
		}
		if err != nil && !errors.Is(err, fsys.ErrNotExist) {
			return err
		}
	}
	info, err := lstat(ctx, h, at)
	switch {
	case err == nil && info.Mode.IsDir() && !c.Untracked:
		return ErrBlocked
	case err == nil:
		err = trash(ctx, at)
	case errors.Is(err, fsys.ErrNotExist):
		err = nil
	}
	if err != nil || c.Untracked {
		return err
	}
	return onPaths(ctx, h, root, []string{c.Path}, "checkout", "--quiet")
}
