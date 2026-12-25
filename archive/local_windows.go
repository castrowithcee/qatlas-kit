package archive

import (
	"errors"
	"io/fs"
	"path/filepath"

	"golang.org/x/sys/windows"
)

const noBlock = 0

// noLinks reports whether err says that only an administrator or a device in developer mode may make links.
func noLinks(err error) bool { return errors.Is(err, windows.ERROR_PRIVILEGE_NOT_HELD) }

// Windows has owners without numbers.
func ownerOf(fs.FileInfo) (uid, gid int) { return -1, -1 }
func userName(int) string                { return "" }
func groupName(int) string               { return "" }

// moveNew needs the path of the folder, since os.Root only knows a rename that replaces files.
func (l *Local) moveNew(dir, from, to string, _ bool) error {
	old, err := windows.UTF16PtrFromString(filepath.Join(l.dir, dir, from))
	if err != nil {
		return err
	}
	name, err := windows.UTF16PtrFromString(filepath.Join(l.dir, to))
	if err != nil {
		return err
	}
	return windows.MoveFileEx(old, name, 0)
}
