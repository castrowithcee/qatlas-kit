package local

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

// renameNew moves from to to without replacing anything.
func renameNew(from, to string) error {
	if from == to {
		// macOS takes this for a success.
		if _, err := os.Lstat(from); err != nil {
			return err
		}
		return syscall.EEXIST
	}
	err := retry(func() error { return renameExclusive(from, to) })
	switch {
	case errors.Is(err, syscall.EEXIST):
		if sameEntry(from, to) {
			return os.Rename(from, to)
		}
	case errors.Is(err, syscall.EINVAL), errors.Is(err, syscall.ENOSYS), errors.Is(err, syscall.ENOTSUP):
		// The file system has no exclusive rename; a name that appears right after the look is replaced.
		if _, serr := os.Lstat(to); serr == nil && !sameEntry(from, to) {
			return syscall.EEXIST
		}
		return os.Rename(from, to)
	}
	return err
}

// sameEntry reports whether both paths are one entry that a file system ignoring case finds under both names.
// Two hard links are the same file as well, but then the directory lists the new name.
func sameEntry(from, to string) bool {
	a, aerr := os.Lstat(from)
	b, berr := os.Lstat(to)
	if aerr != nil || berr != nil || !os.SameFile(a, b) {
		return false
	}
	dir, err := os.Open(filepath.Dir(to))
	if err != nil {
		return false
	}
	defer dir.Close()
	for {
		names, err := dir.Readdirnames(partSize)
		for _, name := range names {
			if name == filepath.Base(to) {
				return false
			}
		}
		if err != nil {
			return err == io.EOF
		}
	}
}
