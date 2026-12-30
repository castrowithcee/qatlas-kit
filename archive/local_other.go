//go:build !windows

package archive

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"syscall"
)

// noBlock keeps a pipe that takes the place of a file from blocking.
const noBlock = syscall.O_NONBLOCK

func noLinks(error) bool { return false }

func ownerOf(st fs.FileInfo) (uid, gid int) {
	if sys, ok := st.Sys().(*syscall.Stat_t); ok {
		return int(sys.Uid), int(sys.Gid)
	}
	return -1, -1
}

func userName(id int) string {
	u, err := user.LookupId(strconv.Itoa(id))
	if err != nil {
		return ""
	}
	return u.Username
}

func groupName(id int) string {
	g, err := user.LookupGroupId(strconv.Itoa(id))
	if err != nil {
		return ""
	}
	return g.Name
}

func (l *Local) moveNew(root *os.Root, dir, from, to string, folder bool) error {
	in, err := root.Open(".")
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := l.root.Open(".")
	if err != nil {
		return err
	}
	defer func() { _ = out.Close() }()
	for err = syscall.EINTR; errors.Is(err, syscall.EINTR); {
		err = renameExclusive(int(in.Fd()), from, int(out.Fd()), to)
	}
	if errors.Is(err, syscall.EINVAL) || errors.Is(err, errors.ErrUnsupported) {
		// The file system has no exclusive rename.
		if !folder {
			return l.linkNew(dir, from, to)
		}
		// A name that appears after the look of the caller is only replaced where it is an empty folder too.
		return l.root.Rename(filepath.Join(dir, from), to)
	}
	return err
}

// linkNew gives a file a second name, which never replaces anything. The first one goes with the temporary folder.
func (l *Local) linkNew(dir, from, to string) error {
	err := l.root.Link(filepath.Join(dir, from), to)
	if errors.Is(err, syscall.EPERM) || errors.Is(err, errors.ErrUnsupported) {
		return fmt.Errorf("%w: this file system cannot name a file without the risk to replace another", errors.ErrUnsupported)
	}
	return err
}
