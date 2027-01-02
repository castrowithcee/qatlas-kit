package local

import (
	"os"
	"path/filepath"
	"syscall"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// Folder is an opened folder whose entries Move moves. Unlike an os.Root it needs no right to read the folder, which
// also means that it cannot list it. Calls may run at the same time, also with Close.
type Folder struct{ dir *os.File }

// OpenFolder opens the folder at path, a path of the system as os.OpenRoot takes it, cleaned as by filepath.Clean. Only
// the right to search it is needed, not that to read it; whoever moves entries also has to have the right to write.
// A link in the place of the folder is ErrNotExist, as is anything else that is no folder, while links before the last
// element are followed.
func OpenFolder(path string) (*Folder, error) {
	if path == "" {
		return nil, fail(fsys.OpOpen, path, syscall.ENOENT)
	}
	// A slash at the end would have the system follow a link.
	dir, err := openFolder(filepath.Clean(path))
	if err != nil {
		return nil, fail(fsys.OpOpen, fsys.ParsePath(path), err)
	}
	return &Folder{dir}, nil
}

// FolderOf returns the opened folder of root, to move between it and a Folder. Both stay open until each is closed.
func FolderOf(root *os.Root) (*Folder, error) {
	dir, err := root.Open(".")
	if err != nil {
		return nil, fail(fsys.OpOpen, fsys.ParsePath(root.Name()), err)
	}
	return &Folder{dir}, nil
}

// Close ends the use of the folder. A move that runs meanwhile still ends in the opened folder.
func (f *Folder) Close() error { return f.dir.Close() }

// Move moves the entry name of the folder into the folder to, as newName, and promises what the function Move does.
// Only a change of nothing but the letter case has to read the folder where the file system ignores case: without that
// right it is ErrExist, except for a file with Replace.
func (f *Folder) Move(name string, to *Folder, newName string, o MoveOptions) error {
	return move(f.spot, name, to.spot, newName, o)
}

// spot opens the folder a second time, so that it stays the same one when Close runs meanwhile.
func (f *Folder) spot(name string) (spot, error) {
	conn, err := f.dir.SyscallConn()
	if err != nil {
		return spot{}, err
	}
	var dir *os.File
	var failed error
	if conn.Control(func(fd uintptr) { dir, failed = duplicate(fd, f.dir.Name()) }) != nil {
		// Nothing else makes Control fail, but it does not say so with this error.
		return spot{}, os.ErrClosed
	}
	return spot{dir, name}, failed
}
