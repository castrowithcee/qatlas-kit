package local

import (
	"errors"
	"os"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// openEntry opens the entry itself, never what a link leads to, and lets other programs rename and delete it.
func (p spot) openEntry(access uint32) (windows.Handle, error) {
	name, err := windows.NewNTUnicodeString(p.name)
	if err != nil {
		return 0, err
	}
	at := windows.OBJECT_ATTRIBUTES{RootDirectory: windows.Handle(p.dir.Fd()), ObjectName: name, Attributes: windows.OBJ_CASE_INSENSITIVE}
	at.Length = uint32(unsafe.Sizeof(at))
	const (
		share   = windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE | windows.FILE_SHARE_DELETE
		options = windows.FILE_OPEN_REPARSE_POINT | windows.FILE_OPEN_FOR_BACKUP_INTENT | windows.FILE_SYNCHRONOUS_IO_NONALERT
	)
	var h windows.Handle
	err = windows.NtCreateFile(&h, access|windows.SYNCHRONIZE, &at, &windows.IO_STATUS_BLOCK{}, nil, 0, share, windows.FILE_OPEN, options, 0, 0)
	return h, ntError(err)
}

// entry is what lstat tells of an entry.
type entry = os.FileInfo

func sameFile(a, b entry) bool { return os.SameFile(a, b) }

// lstat asks for no more than the attributes. Root.Lstat asks to read, which fails while another program keeps the
// file to itself.
func (p spot) lstat() (entry, error) {
	h, err := p.openEntry(windows.FILE_READ_ATTRIBUTES)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(h), p.name)
	defer f.Close()
	return f.Stat()
}

// list opens the folder anew, to be listed from the start.
func (p spot) list() (*os.File, error) {
	// Without a name it is the folder itself that opens.
	h, err := spot{dir: p.dir}.openEntry(windows.FILE_LIST_DIRECTORY)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(h), p.dir.Name()), nil
}

// openFolder opens the folder itself, never what a link or junction leads to, with no right to list it.
func openFolder(path string) (*os.File, error) {
	dir, err := open(path, windows.FILE_READ_ATTRIBUTES, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT)
	if err != nil {
		return nil, err
	}
	st, err := dir.Stat()
	if err == nil && !st.IsDir() {
		err = syscall.ENOTDIR
	}
	if err != nil {
		_ = dir.Close()
		return nil, err
	}
	return dir, nil
}

// duplicate returns another handle of the opened folder fd.
func duplicate(fd uintptr, name string) (*os.File, error) {
	var h windows.Handle
	self := windows.CurrentProcess()
	if err := windows.DuplicateHandle(self, windows.Handle(fd), self, &h, 0, false, windows.DUPLICATE_SAME_ACCESS); err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(h), name), nil
}

func moveExclusive(from, to spot) error {
	return from.withEntry(to, func(h windows.Handle) error {
		err := setName(h, to, 0, windows.FileRenameInformation)
		if errors.Is(err, windows.ERROR_ALREADY_EXISTS) || errors.Is(err, windows.ERROR_FILE_EXISTS) {
			return syscall.EEXIST
		}
		return err
	})
}

func moveReplacing(from, to spot) error {
	return from.withEntry(to, func(h windows.Handle) error {
		const flags = windows.FILE_RENAME_REPLACE_IF_EXISTS | windows.FILE_RENAME_POSIX_SEMANTICS
		if setName(h, to, flags, fileRenameInformationEx) == nil {
			return nil
		}
		// Not every file system and version of Windows knows the flags; without them the other file must not be open.
		return setName(h, to, windows.FILE_RENAME_REPLACE_IF_EXISTS, windows.FileRenameInformation)
	})
}

// withEntry hands move the entry with the right to move it. Its failure says so when a folder was to move into itself.
func (p spot) withEntry(to spot, move func(windows.Handle) error) error {
	h, err := p.openEntry(windows.DELETE)
	if err == nil {
		defer windows.CloseHandle(h)
		err = move(h)
	}
	if err != nil && p.holds(to.dir) {
		return known{errors.New("a folder cannot move into itself"), fsys.ErrInvalid}
	}
	return err
}

// holds reports whether dir is the entry or below it. It compares paths, so it is only for the wording of a failure.
func (p spot) holds(dir *os.File) bool {
	h, err := p.openEntry(windows.FILE_READ_ATTRIBUTES)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	entry, below := finalPath(h), finalPath(windows.Handle(dir.Fd()))
	return entry != "" && strings.HasPrefix(below+`\`, entry+`\`)
}

func finalPath(h windows.Handle) string {
	at := make([]uint16, windows.MAX_LONG_PATH)
	if n, err := windows.GetFinalPathNameByHandle(h, &at[0], uint32(len(at)), 0); err != nil || int(n) >= len(at) {
		return ""
	}
	return windows.UTF16ToString(at)
}

// fileRenameInformationEx is missing in the windows package.
const fileRenameInformationEx = 65

// renameInformation is FILE_RENAME_INFORMATION. fileRenameInformationEx reads all of flags, FileRenameInformation only
// the first byte, as whether to replace.
type renameInformation struct {
	flags  uint32
	root   windows.Handle
	length uint32 // of name in bytes
	name   [windows.MAX_PATH]uint16
}

func setName(h windows.Handle, to spot, flags, class uint32) error {
	name, err := windows.UTF16FromString(to.name)
	if err != nil {
		return err
	}
	info := renameInformation{flags: flags, root: windows.Handle(to.dir.Fd()), length: uint32(len(name)-1) * 2}
	if len(name) > len(info.name) {
		return windows.ERROR_FILENAME_EXCED_RANGE
	}
	copy(info.name[:], name)
	return ntError(windows.NtSetInformationFile(h, &windows.IO_STATUS_BLOCK{}, (*byte)(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)), class))
}

// ntError gives err the number that the rest of Windows uses; nil stays nil.
func ntError(err error) error {
	var status windows.NTStatus
	if errors.As(err, &status) {
		return status.Errno()
	}
	return err
}
