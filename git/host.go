package git

import (
	"context"
	"errors"
	"io"
	"os/exec"
	"path"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// Host is a device with repositories on it and the git that is asked about them. Local is this device, and Over one that
// an fsys.FS reaches. A Host is safe for concurrent use.
type Host interface {
	// Files reaches the files of the host. Every path given to this package is one of it: absolute and with slashes, on
	// Windows as fsys.ParsePath writes it.
	Files() fsys.FS
	// Run starts git, never with more rights than those of the user, and returns its exit code once it has ended and its
	// output is passed on. A code other than 0 is no error. The end of ctx ends git with everything it started.
	//
	// A host without git is ErrMissing, and a Dir that is gone is fsys.ErrNotExist. ErrHeld comes with the exit code: git
	// has ended, but its output may lack the end. An error of Stdout or Stderr ends git and is returned as it is.
	Run(ctx context.Context, c Call) (int, error)
}

// Call is one start of git. No shell reads any of it.
type Call struct {
	// Dir is the folder git runs in.
	Dir string
	// Args are the arguments of git.
	Args []string
	// Unset names variables git does not inherit, and Env holds NAME=value for those it gets instead of the inherited ones.
	Unset, Env []string
	// Secret holds NAME=value like Env, for a password: a Host passes it on so that no list of processes shows it, and
	// returns errors.ErrUnsupported where it cannot. No value holds a line break.
	Secret []string
	// Stdin is the input; nil means none. An error of it is returned, but git may take it for the end of the input.
	Stdin io.Reader
	// Stdout and Stderr take the output as it comes, each on a goroutine of its own; nil discards it.
	Stdout, Stderr io.Writer
	// LowPriority lets this git and what it starts give way to other programs. A Host that cannot do that takes no notice.
	LowPriority bool
}

var (
	// ErrMissing means that the host has no git.
	ErrMissing = errors.New("git is not installed")
	// ErrHeld means that git has ended, but a process it left behind still held its output open. What git said may lack its
	// end. A git that changes something has done its work then and must not run again.
	ErrHeld = errors.New("another process held the output of git open")
)

// heldDelay is how long a git that has ended gets to close its output, and killDelay how long one that was told to stop may
// clean up, such as take its locks away.
const (
	heldDelay = 5 * time.Second
	killDelay = 2 * time.Second
)

// checkDir refuses a folder that would leave the choice to the host.
func checkDir(c Call) error { return fsys.CheckPath(fsys.OpRun, c.Dir) }

// startError tells a host without git from a folder that is gone.
func startError(ctx context.Context, files fsys.FS, dir string, err error) error {
	info, statErr := files.Stat(fsys.OwnRights(ctx), dir)
	switch {
	case errors.Is(statErr, fsys.ErrNotExist):
		return statErr
	case statErr == nil && !info.Mode.IsDir():
		return &fsys.Error{Op: fsys.OpRun, Path: dir, Kind: fsys.ErrNotExist}
	case errors.Is(err, fsys.ErrNotExist), errors.Is(err, exec.ErrNotFound), errors.Is(err, exec.ErrDot):
		return ErrMissing
	}
	return err
}

// stat, lstat, open and entries never use more rights than git has.
func stat(ctx context.Context, h Host, name string) (fsys.Info, error) {
	return h.Files().Stat(fsys.OwnRights(ctx), name)
}

func lstat(ctx context.Context, h Host, name string) (fsys.Info, error) {
	return h.Files().Lstat(fsys.OwnRights(ctx), name)
}

func entries(ctx context.Context, h Host, dir string) (map[string]fsys.Info, error) {
	return fsys.Entries(fsys.OwnRights(ctx), h.Files(), dir)
}

// readFile returns at most the first limit bytes of a regular file.
func readFile(ctx context.Context, h Host, name string, limit int64) ([]byte, error) {
	ctx = fsys.OwnRights(ctx)
	f, err := h.Files().Open(ctx, name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat(ctx)
	if err != nil {
		return nil, err
	}
	data := make([]byte, min(info.Size, limit))
	n, err := f.ReadAt(ctx, data, 0)
	if err == io.EOF {
		err = nil
	}
	return data[:n], err
}

// from is name, a path as git or a file of it writes it, counted from dir.
func from(h Host, dir, name string) string {
	if h.Files().Can(fsys.WindowsNames) {
		name = fsys.ParsePath(name)
	}
	if path.IsAbs(name) {
		return name
	}
	return path.Join(dir, name)
}

// argPath is name, a path of h, as an argument of its git.
func argPath(h Host, name string) string {
	if h.Files().Can(fsys.WindowsNames) {
		return strings.TrimPrefix(name, "/")
	}
	return name
}

// nothing is the path of the file on h that is always empty.
func nothing(h Host) string {
	if h.Files().Can(fsys.WindowsNames) {
		return "NUL"
	}
	return "/dev/null"
}
