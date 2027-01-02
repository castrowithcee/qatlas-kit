//go:build unix

package local

import (
	"os"

	"golang.org/x/sys/unix"
)

// entry is what lstat tells of an entry. Only a Root gives an os.FileInfo below an opened folder, and a Root needs the
// right to read that folder.
type entry struct {
	dev, ino uint64
	folder   bool
}

func (e entry) IsDir() bool { return e.folder }

func sameFile(a, b entry) bool { return a.dev == b.dev && a.ino == b.ino }

func (p spot) lstat() (entry, error) {
	var st unix.Stat_t
	err := retry(func() error { return unix.Fstatat(int(p.dir.Fd()), p.name, &st, unix.AT_SYMLINK_NOFOLLOW) })
	return entry{uint64(st.Dev), st.Ino, st.Mode&unix.S_IFMT == unix.S_IFDIR}, err
}

// list opens the folder anew, to be listed from the start.
func (p spot) list() (*os.File, error) {
	return openAt(int(p.dir.Fd()), ".", unix.O_RDONLY)
}

// openFolder opens the folder itself, never what a link leads to, with no right to list it.
func openFolder(path string) (*os.File, error) {
	return openAt(unix.AT_FDCWD, path, searchOnly|unix.O_NOFOLLOW)
}

func openAt(dir int, path string, how int) (*os.File, error) {
	var fd int
	err := retry(func() (err error) {
		fd, err = unix.Openat(dir, path, how|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
		return err
	})
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), path), nil
}

// duplicate returns another handle of the opened folder fd.
func duplicate(fd uintptr, name string) (*os.File, error) {
	other, err := unix.FcntlInt(fd, unix.F_DUPFD_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(other), name), nil
}
