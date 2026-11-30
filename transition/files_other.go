//go:build !windows

package transition

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

// owner returns the owner and group of info.
func owner(info fs.FileInfo) (uid, gid int) {
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		return int(st.Uid), int(st.Gid)
	}
	return -1, -1
}

func readSecurity(string) (string, error) { return "", nil }

func writeSecurity(path, _ string) error {
	return fmt.Errorf("set security of %s: %w", path, errors.ErrUnsupported)
}

func restrictFile(path string) error { return os.Chmod(path, fileMode) }

func restrictDir(path string) error { return os.Chmod(path, dirMode) }

// openRead opens a regular file for reading. O_NONBLOCK keeps a FIFO at path from blocking the open.
func openRead(path string) (*os.File, error) {
	return openNoFollow(path, unix.O_RDONLY|unix.O_NONBLOCK, 0)
}

// openLockFile opens or creates the private lock file at path.
func openLockFile(path string) (*os.File, error) {
	f, err := openNoFollow(path, unix.O_RDWR|unix.O_CREAT, fileMode)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err == nil && info.Mode().Perm()&0o077 != 0 {
		err = fmt.Errorf("lock file %s is not private", path)
	}
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	return f, nil
}

func openNoFollow(path string, flag int, perm uint32) (*os.File, error) {
	fd, err := unix.Open(path, flag|unix.O_NOFOLLOW|unix.O_CLOEXEC, perm)
	if errors.Is(err, unix.ELOOP) {
		err = ErrLink
	}
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: path, Err: err}
	}
	f := os.NewFile(uintptr(fd), path)
	info, err := f.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = &fs.PathError{Op: "open", Path: path, Err: errNotRegular}
	}
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	return f, nil
}
