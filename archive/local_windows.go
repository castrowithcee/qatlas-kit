package archive

import (
	"errors"
	"io/fs"
	"os"

	"golang.org/x/sys/windows"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/local"
)

const noBlock = 0

// noLinks reports whether err says that only an administrator or a device in developer mode may make links.
func noLinks(err error) bool { return errors.Is(err, windows.ERROR_PRIVILEGE_NOT_HELD) }

// Windows has owners without numbers.
func ownerOf(fs.FileInfo) (uid, gid int) { return -1, -1 }
func userName(int) string                { return "" }
func groupName(int) string               { return "" }

// moveNew uses local.Move, since os.Root only knows a rename that replaces files. On Windows local.Move has no other way
// than the exclusive rename.
func (l *Local) moveNew(in *os.Root, _, from, to string, _ bool) error {
	err := local.Move(in, from, l.root, to, local.MoveOptions{})
	var moved *fsys.Error
	if errors.As(err, &moved) && moved.Err != nil {
		return moved.Err // the caller names the operation and the entry
	}
	return err
}
