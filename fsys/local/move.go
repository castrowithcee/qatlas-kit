package local

import (
	"errors"
	"io"
	"os"
	"runtime"
	"strings"
	"syscall"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// MoveOptions is what an application chooses for Move.
type MoveOptions struct {
	// Replace lets the entry take the place of another one. Neither of them can be a folder: that is ErrExist.
	Replace bool
}

// Move moves the entry name of the opened folder from into the opened folder to, as newName. No path is looked up
// again: whatever takes the place of a folder after it was opened, such as a link, leads nowhere else. For a folder
// further below use Root.OpenRoot, for one the user may not read OpenFolder. The folders stay open.
//
// Both names are single names: one that is empty, "." or "..", or that holds a separator is ErrInvalid. A link is
// moved itself. Without Replace the promise is that of Rename: it never replaces anything, that is ErrExist, a change
// of only the letter case works, and another file system is ErrUnsupported. With Replace, Unix leaves both names when
// they are hard links to one file.
func Move(from *os.Root, name string, to *os.Root, newName string, o MoveOptions) error {
	in := func(root *os.Root) func(string) (spot, error) {
		return func(name string) (spot, error) { return openSpot(root, name) }
	}
	return move(in(from), name, in(to), newName, o)
}

// move is Move between the folders in which from and to open a spot.
func move(from func(string) (spot, error), name string, to func(string) (spot, error), newName string, o MoveOptions) error {
	if err := checkSingle(name, false); err != nil {
		return err
	}
	if err := checkSingle(newName, true); err != nil {
		return err
	}
	source, err := from(name)
	if err != nil {
		return fail(fsys.OpRename, name, err)
	}
	defer source.dir.Close()
	target, err := to(newName)
	if err != nil {
		return fail(fsys.OpRename, newName, err)
	}
	defer target.dir.Close()
	if o.Replace {
		return fail(fsys.OpRename, name, moveOver(source, target))
	}
	return fail(fsys.OpRename, name, moveNew(source, target, moveExclusive))
}

// checkSingle refuses what is no single name, and a new one that Windows does not allow.
func checkSingle(name string, isNew bool) error {
	var err error
	if runtime.GOOS == "windows" {
		if strings.ContainsAny(name, `\:`) {
			// A colon leads to another stream of the file.
			err = fsys.ErrNameCharacter
		} else if isNew {
			err = fsys.WindowsName(name)
		}
	}
	if err != nil || name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\x00") {
		return &fsys.Error{Op: fsys.OpRename, Path: name, Kind: fsys.ErrInvalid, Err: err}
	}
	return nil
}

// spot is a name in an opened folder.
type spot struct {
	dir  *os.File
	name string
}

func openSpot(root *os.Root, name string) (spot, error) {
	// A Root does not hand out its handle.
	dir, err := root.Open(".")
	return spot{dir, name}, err
}

// moveNew moves without replacing anything. exclusive is moveExclusive outside of tests.
func moveNew(from, to spot, exclusive func(from, to spot) error) error {
	a, err := from.lstat()
	if err != nil {
		return err
	}
	same := false
	if b, err := to.lstat(); err == nil {
		// Some systems take another name of the same file for a success, and Windows drops the old one.
		if same = sameSpot(a, b, from, to); !same {
			return syscall.EEXIST
		}
	}
	err = retry(func() error { return exclusive(from, to) })
	switch {
	case errors.Is(err, syscall.EEXIST) && same:
		return retry(func() error { return moveReplacing(from, to) })
	case errors.Is(err, syscall.EINVAL), errors.Is(err, syscall.ENOSYS), errors.Is(err, syscall.ENOTSUP):
		// The file system has no exclusive rename; a name that appears right after the look is replaced.
		if b, lerr := to.lstat(); lerr == nil && !sameSpot(a, b, from, to) {
			return syscall.EEXIST
		}
		return retry(func() error { return moveReplacing(from, to) })
	}
	return err
}

// moveOver moves also in place of an entry that is no folder.
func moveOver(from, to spot) error {
	a, err := from.lstat()
	if err != nil {
		return err
	}
	if b, err := to.lstat(); err == nil && (a.IsDir() || b.IsDir()) && !sameSpot(a, b, from, to) {
		return syscall.EEXIST
	}
	return retry(func() error { return moveReplacing(from, to) })
}

// sameSpot is sameEntry for a and b, which are at from and to.
func sameSpot(a, b entry, from, to spot) bool {
	if !sameFile(a, b) {
		return false
	}
	in, inErr := from.dir.Stat()
	out, outErr := to.dir.Stat()
	if inErr != nil || outErr != nil || !os.SameFile(in, out) {
		return false
	}
	// A handle of its own lists the folder from the start on every call.
	dir, err := to.list()
	if err != nil {
		return false
	}
	defer dir.Close()
	return unlisted(dir, to.name)
}

// unlisted reports whether dir, which is freshly opened, does not list name in this spelling.
func unlisted(dir *os.File, name string) bool {
	for {
		names, err := dir.Readdirnames(partSize)
		for _, n := range names {
			if n == name {
				return false
			}
		}
		if err != nil {
			return err == io.EOF
		}
	}
}
