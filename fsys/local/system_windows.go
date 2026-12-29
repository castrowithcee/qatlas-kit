package local

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"

	"github.com/castrowithcee/qatlas-kit/fileretry"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// Can leaves out the rights of root, and owners and permissions as Unix has them.
func (f *FS) Can(c fsys.Capability) bool { return c != fsys.CanRoot && c != fsys.CanRights }

// known is a failure this package finds before the system does.
type known struct {
	error
	kind error
}

func (k known) Unwrap() error { return k.error }

var errDrives = known{fsys.ErrOnlyDrives, fsys.ErrUnsupported}

// native is name as Windows takes it, in the long form: that has no limit of 260 characters, and it reaches entries
// whose names Windows would read as something else. The system then does not clean a path, so this does.
func native(name string) (string, error) {
	volume, rest, ok := fsys.Volume(path.Clean(name))
	if !ok {
		return "", syscall.ENOENT
	}
	if strings.ContainsAny(rest, `\:`) {
		// A backslash would part the name, and a colon lead to another stream of the file.
		return "", known{fsys.ErrNameCharacter, fsys.ErrInvalid}
	}
	if rest == "" {
		rest = "/"
	}
	at := strings.ReplaceAll(rest, "/", `\`)
	switch {
	case strings.HasPrefix(volume, `\\?\`):
		at = volume + at
	case strings.HasPrefix(volume, `\\`):
		at = `\\?\UNC` + volume[1:] + at
	default:
		at = `\\?\` + volume + at
	}
	if strings.HasSuffix(name, "/") && rest != "/" {
		if st, err := os.Stat(at); err == nil && !st.IsDir() {
			return "", syscall.ENOTDIR
		}
	}
	return at, nil
}

// nativeEntry is native for an entry that a call removes or moves.
func nativeEntry(name string) (string, error) {
	if _, rest, ok := fsys.Volume(path.Clean(name)); isTop(name) || ok && rest == "" {
		return "", errDrives
	}
	return native(name)
}

// nativeNew is native for an entry that a call makes.
func nativeNew(name string) (string, error) {
	volume, rest, ok := fsys.Volume(path.Clean(name))
	switch {
	case ok && rest == "":
		return "", syscall.EEXIST
	case !ok && path.Dir(path.Clean(name)) == "/":
		return "", errDrives
	case !ok:
		return "", syscall.ENOENT
	}
	if err := fsys.WindowsName(path.Base(volume + rest)); err != nil {
		return "", known{err, fsys.ErrInvalid}
	}
	return native(name)
}

// isTop reports whether name is the list of drives.
func isTop(name string) bool { return path.Clean(name) == "/" }

func top() fsys.Info { return fsys.Info{Name: "/", Mode: fs.ModeDir | 0o555, UID: -1, GID: -1} }

// drives lists the drives. It asks none of them, since one in the network or without a medium may take long to answer.
type drives struct {
	path string
	done bool
}

func (d *drives) Next(ctx context.Context) ([]fsys.Info, error) {
	if err := ctx.Err(); err != nil {
		return nil, fail(fsys.OpList, d.path, err)
	}
	if d.done {
		return nil, io.EOF
	}
	d.done = true
	mask, err := windows.GetLogicalDrives()
	if err != nil {
		return nil, fail(fsys.OpList, d.path, err)
	}
	var out []fsys.Info
	for i := range 26 {
		if mask&(1<<i) != 0 {
			out = append(out, fsys.Info{Name: string(rune('A'+i)) + ":", Mode: fs.ModeDir | 0o755, UID: -1, GID: -1})
		}
	}
	if len(out) == 0 {
		return nil, io.EOF
	}
	return out, nil
}

func (d *drives) Close() error { return nil }

// isRegular also takes a file whose content comes from somewhere else, such as one in the cloud.
func isRegular(st fs.FileInfo) bool {
	return st.Mode().Type()&^fs.ModeIrregular == 0 && !hasAttribute(st, windows.FILE_ATTRIBUTE_DIRECTORY)
}

// isLink also takes a junction and the place where another drive is mounted, so that nothing walks through them.
func isLink(at string, st fs.FileInfo) bool {
	if st.Mode()&fs.ModeIrregular != 0 {
		_, err := os.Readlink(at)
		return err == nil
	}
	return st.Mode()&fs.ModeSymlink != 0
}

func hasAttribute(st fs.FileInfo, bit uint32) bool {
	sys, ok := st.Sys().(*syscall.Win32FileAttributeData)
	return ok && sys.FileAttributes&bit != 0
}

func readLink(name, at string) (string, error) {
	target, err := os.Readlink(at)
	if err != nil {
		return "", err
	}
	if full := fsys.ParsePath(target); full != target || strings.HasPrefix(full, "/") {
		return full, nil
	}
	target = strings.ReplaceAll(target, `\`, "/")
	if strings.HasPrefix(target, "/") {
		// It begins at the drive of the link.
		volume, _, _ := fsys.Volume(path.Clean(name))
		target = "/" + volume + target
	}
	return target, nil
}

// maxShort is the longest target a link gets in the usual form.
const maxShort = 240

// unprivileged lets people in developer mode make links without the rights of an administrator.
const unprivileged = 0x2

func symlink(target, at string) error {
	var stored, full string
	if strings.HasPrefix(target, "/") {
		var err error
		if full, err = native(target); err != nil {
			return known{errors.New("the target needs a drive"), fsys.ErrInvalid}
		}
		if stored = fsys.Native("", path.Clean(target)); len(stored) > maxShort {
			stored = full
		}
	} else {
		stored = strings.ReplaceAll(target, "/", `\`)
		full = filepath.Join(filepath.Dir(at), stored)
	}
	from, err := windows.UTF16PtrFromString(stored)
	if err != nil {
		return err
	}
	link, err := windows.UTF16PtrFromString(at)
	if err != nil {
		return err
	}
	// Windows knows links to files and links to folders. One that leads nowhere yet is for a file.
	flags := uint32(unprivileged)
	if st, err := os.Stat(full); err == nil && st.IsDir() {
		flags |= windows.SYMBOLIC_LINK_FLAG_DIRECTORY
	}
	return windows.CreateSymbolicLink(link, from, flags)
}

func chmod(at string, _ fs.FileMode) error { return notYet(at) }
func chown(at string, _, _ int) error      { return notYet(at) }

// notYet refuses a call for an entry that exists.
func notYet(at string) error {
	if _, err := os.Stat(at); err != nil {
		return err
	}
	return known{fsys.ErrNotOnWindows, fsys.ErrUnsupported}
}

func renameExclusive(from, to string) error {
	if below, ok := strings.CutPrefix(strings.ToUpper(to), strings.ToUpper(from)); ok && strings.HasPrefix(below, `\`) {
		if st, err := os.Lstat(from); err == nil && st.IsDir() {
			return known{errors.New("a folder cannot move into itself"), fsys.ErrInvalid}
		}
	}
	if _, err := os.Lstat(to); err == nil && !sameEntry(from, to) {
		// Windows takes another name of the same file for the one it has to get, and drops the old one.
		return syscall.EEXIST
	}
	old, err := windows.UTF16PtrFromString(from)
	if err != nil {
		return err
	}
	now, err := windows.UTF16PtrFromString(to)
	if err != nil {
		return err
	}
	err = windows.MoveFileEx(old, now, 0)
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) || errors.Is(err, windows.ERROR_FILE_EXISTS) {
		return syscall.EEXIST
	}
	return err
}

func renameOver(from, to string) error {
	if st, err := os.Lstat(to); err == nil && st.IsDir() {
		if _, err := os.Lstat(from); err != nil {
			return err
		}
		return syscall.EEXIST
	}
	return os.Rename(from, to)
}

// publish gives a new file its name. A virus scanner may look at it at that moment and keep it open.
func publish(temp, at string) error {
	return fileretry.Do(func() error { return renameNew(temp, at) }, fileretry.Options{Transient: fileretry.Transient})
}

func systemKind(err error) error {
	var k known
	if errors.As(err, &k) {
		return k.kind
	}
	var no syscall.Errno
	if !errors.As(err, &no) {
		return nil
	}
	switch no {
	case windows.ERROR_ACCESS_DENIED, windows.ERROR_PRIVILEGE_NOT_HELD, windows.ERROR_WRITE_PROTECT, windows.ERROR_LOGON_FAILURE,
		windows.ERROR_INVALID_OWNER, windows.ERROR_ELEVATION_REQUIRED:
		return fsys.ErrPermission
	case windows.ERROR_FILE_NOT_FOUND, windows.ERROR_PATH_NOT_FOUND, windows.ERROR_INVALID_DRIVE, windows.ERROR_DIRECTORY,
		windows.ERROR_CANT_RESOLVE_FILENAME, windows.ERROR_BAD_NETPATH, windows.ERROR_BAD_NET_NAME:
		return fsys.ErrNotExist
	case windows.ERROR_ALREADY_EXISTS, windows.ERROR_FILE_EXISTS:
		return fsys.ErrExist
	case windows.ERROR_DIR_NOT_EMPTY:
		return fsys.ErrNotEmpty
	case windows.ERROR_INVALID_NAME, windows.ERROR_INVALID_PARAMETER, windows.ERROR_FILENAME_EXCED_RANGE, windows.ERROR_NOT_A_REPARSE_POINT:
		return fsys.ErrInvalid
	case windows.ERROR_DISK_FULL, windows.ERROR_HANDLE_DISK_FULL, windows.ERROR_DISK_QUOTA_EXCEEDED:
		return fsys.ErrNoSpace
	case windows.ERROR_SHARING_VIOLATION, windows.ERROR_LOCK_VIOLATION, windows.ERROR_USER_MAPPED_FILE:
		return fsys.ErrInUse
	case windows.ERROR_NETNAME_DELETED, windows.ERROR_UNEXP_NET_ERR, windows.ERROR_DEV_NOT_EXIST, windows.ERROR_NETWORK_UNREACHABLE:
		return fsys.ErrDisconnected
	case windows.ERROR_NOT_SAME_DEVICE, windows.ERROR_NOT_SUPPORTED, windows.ERROR_INVALID_FUNCTION:
		return fsys.ErrUnsupported
	}
	return nil
}

// open lets other programs rename and delete what is open here, as it is everywhere else.
func open(at string, access, flags uint32) (*os.File, error) {
	name, err := windows.UTF16PtrFromString(at)
	if err != nil {
		return nil, err
	}
	const share = windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE | windows.FILE_SHARE_DELETE
	h, err := windows.CreateFile(name, access, share, nil, windows.OPEN_EXISTING, flags, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(h), at), nil
}

func openFile(at string, flag int) (*os.File, error) {
	access := uint32(windows.GENERIC_READ)
	if flag&os.O_RDWR != 0 {
		access |= windows.GENERIC_WRITE
	}
	return open(at, access, windows.FILE_ATTRIBUTE_NORMAL)
}

func openDir(at string) (*os.File, error) {
	st, err := os.Stat(at)
	if err != nil {
		return nil, err
	}
	if !st.IsDir() {
		return nil, syscall.ENOTDIR
	}
	// Windows opens a folder only with this flag. An administrator would read with it what others keep to themselves, so
	// files go without.
	return open(at, windows.GENERIC_READ, windows.FILE_FLAG_BACKUP_SEMANTICS)
}

// settle makes the time of the last write final. Windows sets it by itself only once the file is closed.
func settle(h *os.File) error {
	now := windows.NsecToFiletime(time.Now().UnixNano())
	return windows.SetFileTime(windows.Handle(h.Fd()), nil, nil, &now)
}

func space(at string) (fsys.Space, error) {
	st, err := os.Stat(at)
	if err != nil {
		return fsys.Space{}, err
	}
	if !st.IsDir() {
		at = filepath.Dir(at)
	}
	dir, err := windows.UTF16PtrFromString(at)
	if err != nil {
		return fsys.Space{}, err
	}
	var free, total, all uint64
	if err := windows.GetDiskFreeSpaceEx(dir, &free, &total, &all); err != nil {
		return fsys.Space{}, err
	}
	return fsys.Space{Total: int64(total), Free: int64(free)}, nil
}

// info leaves out what Windows does not have in this form. The permissions are those a copy on another host gets.
func (f *FS) info(name string, st fs.FileInfo) fsys.Info {
	mode := st.Mode().Type() &^ fs.ModeIrregular
	if hasAttribute(st, windows.FILE_ATTRIBUTE_DIRECTORY) && mode == 0 {
		mode = fs.ModeDir
	}
	if mode&fs.ModeDir != 0 {
		// The attribute does not keep anybody from changing what a folder holds.
		mode |= 0o755
	} else {
		mode |= 0o644
		if hasAttribute(st, windows.FILE_ATTRIBUTE_READONLY) {
			mode &^= 0o200
		}
	}
	return fsys.Info{Name: name, Size: st.Size(), Mode: mode, ModTime: st.ModTime(), UID: -1, GID: -1,
		Hidden: hasAttribute(st, windows.FILE_ATTRIBUTE_HIDDEN), Attributes: attributesOf(st)}
}
