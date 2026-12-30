//go:build unix

package local

import (
	"io/fs"
	"os"
	"syscall"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// securer refuses the calls that only Windows has.
type securer = fsys.NoSecurity

// Can is true for everything but more rights and what only Windows has.
func (f *FS) Can(c fsys.Capability) bool {
	return c != fsys.CanRoot && c != fsys.WindowsNames && c != fsys.CanSecurity
}

// native, nativeEntry and nativeNew are the path as the system takes it, which is the same here.
func native(name string) (string, error)      { return name, nil }
func nativeEntry(name string) (string, error) { return name, nil }
func nativeNew(name string) (string, error)   { return name, nil }

// isTop reports whether name is the list of drives, which only Windows has.
func isTop(string) bool { return false }
func top() fsys.Info    { return fsys.Info{} }

type drives struct {
	fsys.Listing
	path string
}

func isRegular(st fs.FileInfo) bool        { return st.Mode().IsRegular() }
func isLink(_ string, st fs.FileInfo) bool { return st.Mode()&fs.ModeSymlink != 0 }

func readLink(_, at string) (string, error) { return os.Readlink(at) }

func symlink(target, at string) error         { return os.Symlink(target, at) }
func chmod(at string, mode fs.FileMode) error { return os.Chmod(at, mode) }
func chown(at string, uid, gid int) error     { return os.Chown(at, uid, gid) }
func renameOver(from, to string) error        { return os.Rename(from, to) }
func (p spot) lstat() (os.FileInfo, error)    { return p.root.Lstat(p.name) }
func publish(temp, at string) error           { return renameNew(temp, at) }
func systemKind(error) error                  { return nil }
func openFile(at string, flag int) (*os.File, error) {
	return os.OpenFile(at, flag|syscall.O_NONBLOCK, 0)
}

func moveReplacing(from, to spot) error {
	return unix.Renameat(int(from.dir.Fd()), from.name, int(to.dir.Fd()), to.name)
}

// openDir opens nothing but a directory, since a pipe would block.
func openDir(at string) (*os.File, error) {
	return os.OpenFile(at, os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NONBLOCK, 0)
}

// settle makes the time of the last write final, which it already is here.
func settle(*os.File) error { return nil }

func space(at string) (fsys.Space, error) {
	var st unix.Statfs_t
	if err := retry(func() error { return unix.Statfs(at, &st) }); err != nil {
		return fsys.Space{}, err
	}
	size := int64(st.Bsize)
	return fsys.Space{Total: int64(st.Blocks) * size, Free: int64(st.Bavail) * size}, nil
}

func (f *FS) info(name string, st fs.FileInfo) fsys.Info {
	info := fsys.Info{Name: name, Size: st.Size(), Mode: st.Mode(), ModTime: st.ModTime()}
	if sys, ok := st.Sys().(*syscall.Stat_t); ok {
		info.UID, info.GID = int(sys.Uid), int(sys.Gid)
		info.User, info.Group = f.users.name(info.UID), f.groups.name(info.GID)
		const block = 512 // whatever the file system has
		info.Disk = fsys.Disk{Known: true, Used: int64(sys.Blocks) * block, Device: uint64(sys.Dev), Inode: uint64(sys.Ino), Links: uint64(sys.Nlink)}
	}
	return info
}
