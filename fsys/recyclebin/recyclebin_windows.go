package recyclebin

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

const (
	folderName = "$Recycle.Bin"
	// persistentACLs is FILE_PERSISTENT_ACLS: the file system keeps who may read an entry.
	persistentACLs = 0x8

	explorerKey = `Software\Microsoft\Windows\CurrentVersion\Explorer\BitBucket\Volume\`
	policyKey   = `Software\Microsoft\Windows\CurrentVersion\Policies\Explorer`

	// shellFolder makes the Explorer show the folder as the Recycle Bin.
	shellFolder = "[.ShellClassInfo]\r\nCLSID={645FF040-5081-101B-9F08-00AA002F954E}\r\nLocalizedResourceName=@%SystemRoot%\\system32\\shell32.dll,-8964\r\n"
)

// All returns the Recycle Bins of the volumes of this device, also those whose folder is missing.
func All() ([]Bin, error) {
	name := make([]uint16, windows.MAX_PATH+1)
	find, err := windows.FindFirstVolume(&name[0], uint32(len(name)))
	if err != nil {
		return nil, err
	}
	defer func() { _ = windows.FindVolumeClose(find) }()
	var out []Bin
	for {
		if root := mountedAt(&name[0]); root != "" {
			if bin, _, err := at(root); err == nil {
				out = append(out, bin)
			}
		}
		err := windows.FindNextVolume(find, &name[0], uint32(len(name)))
		if errors.Is(err, windows.ERROR_NO_MORE_FILES) {
			return out, nil
		}
		if err != nil {
			return out, err
		}
	}
}

// mountedAt is the first folder or drive that leads to a volume, or "".
func mountedAt(volume *uint16) string {
	paths := make([]uint16, 4*windows.MAX_PATH)
	for {
		var need uint32
		err := windows.GetVolumePathNamesForVolumeName(volume, &paths[0], uint32(len(paths)), &need)
		if errors.Is(err, windows.ERROR_MORE_DATA) && int(need) > len(paths) {
			paths = make([]uint16, need)
			continue
		}
		if err != nil {
			return ""
		}
		return windows.UTF16ToString(paths)
	}
}

// Of returns the Recycle Bin for the entries of the folder dir, a path without links.
func Of(dir string) (Bin, error) {
	if _, _, ok := fsys.Volume(dir); !ok {
		return Bin{}, ErrNone
	}
	// The long form has no limit of 260 characters. A share has no Recycle Bin in any form.
	name := fsys.Native("", dir)
	if strings.HasPrefix(name, `\\`) {
		return Bin{}, ErrNone
	}
	from, err := windows.UTF16PtrFromString(`\\?\` + name)
	if err != nil {
		return Bin{}, err
	}
	root := make([]uint16, len(name)+windows.MAX_PATH)
	if err := windows.GetVolumePathName(from, &root[0], uint32(len(root))); err != nil {
		return Bin{}, err
	}
	bin, volume, err := at(strings.TrimPrefix(windows.UTF16ToString(root), `\\?\`))
	if err != nil {
		return Bin{}, err
	}
	bin.Limit, err = limit(bin, volume)
	return bin, err
}

// at is the Recycle Bin of the volume whose root is at, which ends with a backslash, and the name of the volume.
func at(root string) (Bin, string, error) {
	p, err := windows.UTF16PtrFromString(root)
	if err != nil {
		return Bin{}, "", err
	}
	if windows.GetDriveType(p) != windows.DRIVE_FIXED {
		return Bin{}, "", ErrNone
	}
	var flags uint32
	volume := make([]uint16, windows.MAX_PATH)
	// A drive that stands for a folder has no volume of its own.
	if err := windows.GetVolumeNameForVolumeMountPoint(p, &volume[0], uint32(len(volume))); err != nil {
		return Bin{}, "", ErrNone
	}
	if err := windows.GetVolumeInformation(p, nil, 0, nil, nil, &flags, nil, 0); err != nil || flags&persistentACLs == 0 {
		return Bin{}, "", ErrNone
	}
	who, err := user()
	if err != nil {
		return Bin{}, "", err
	}
	top := path.Clean(fsys.ParsePath(root))
	return Bin{Top: top, Dir: path.Join(top, folderName, who)}, windows.UTF16ToString(volume), nil
}

func user() (string, error) {
	who, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return "", err
	}
	return who.User.Sid.String(), nil
}

// limit reads what the person and the administrator set for the Recycle Bin of a volume.
func limit(b Bin, volume string) (int64, error) {
	for _, root := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		if number(root, policyKey, "NoRecycleFiles") > 0 {
			return 0, ErrOff
		}
	}
	key := explorerKey + strings.TrimSuffix(strings.TrimPrefix(volume, `\\?\Volume`), `\`)
	if number(registry.CURRENT_USER, key, "NukeOnDelete") > 0 {
		return 0, ErrOff
	}
	if megabytes := number(registry.CURRENT_USER, key, "MaxCapacity"); megabytes >= 0 {
		return megabytes << 20, nil
	}
	// The Explorer has not set it up yet. It begins with a tenth of the first 40 GB and a twentieth of the rest.
	root, err := windows.UTF16PtrFromString(fsys.Native("", b.Top))
	if err != nil {
		return 0, err
	}
	var free, total, all uint64
	if err := windows.GetDiskFreeSpaceEx(root, &free, &total, &all); err != nil {
		return 0, err
	}
	const first = 40 << 30
	size := int64(total)
	return min(size, first)/10 + max(size-first, 0)/20, nil
}

// number is a value of the registry, -1 where there is none.
func number(root registry.Key, key, name string) int64 {
	k, err := registry.OpenKey(root, key, registry.QUERY_VALUE)
	if err != nil {
		return -1
	}
	defer func() { _ = k.Close() }()
	n, _, err := k.GetIntegerValue(name)
	if err != nil {
		return -1
	}
	return int64(n)
}

// Check returns nil where the folder of b is there and belongs to the user alone.
func (b Bin) Check() error {
	for _, dir := range []string{path.Dir(b.Dir), b.Dir} {
		name, err := windows.UTF16PtrFromString(fsys.Native("", dir))
		if err != nil {
			return err
		}
		attributes, err := windows.GetFileAttributes(name)
		if err != nil {
			return &fs.PathError{Op: "stat", Path: dir, Err: err}
		}
		if attributes&windows.FILE_ATTRIBUTE_DIRECTORY == 0 || attributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
			return ErrForeign
		}
	}
	about, err := windows.GetNamedSecurityInfo(fsys.Native("", b.Dir), windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	owner, _, err := about.Owner()
	if err != nil {
		return err
	}
	// Windows itself, or a program with the rights of an administrator, may have made it for the user.
	if owner.String() != path.Base(b.Dir) && !owner.IsWellKnown(windows.WinBuiltinAdministratorsSid) && !owner.IsWellKnown(windows.WinLocalSystemSid) {
		return ErrForeign
	}
	return nil
}

// Make is Check, but makes the folder first where it is missing.
func (b Bin) Make() error {
	err := b.Check()
	if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	who := path.Base(b.Dir)
	// Everybody may add a folder of their own to the outer one and not look into those of others.
	const all = "D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)"
	if _, err := makeHidden(path.Dir(b.Dir), all+"(A;;0x1201ad;;;BU)"); err != nil {
		return err
	}
	made, err := makeHidden(b.Dir, "O:"+who+all+"(A;OICI;FA;;;"+who+")")
	if err != nil {
		return err
	}
	if made {
		ini := fsys.Native("", path.Join(b.Dir, "desktop.ini"))
		if err := os.WriteFile(ini, []byte(shellFolder), 0o600); err != nil {
			return err
		}
		if err := hide(ini); err != nil {
			return err
		}
	}
	return b.Check()
}

// makeHidden makes a folder with the access list of rules, unless it is there.
func makeHidden(dir, rules string) (bool, error) {
	at := fsys.Native("", dir)
	name, err := windows.UTF16PtrFromString(at)
	if err != nil {
		return false, err
	}
	access, err := windows.SecurityDescriptorFromString(rules)
	if err != nil {
		return false, err
	}
	with := windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: access}
	err = windows.CreateDirectory(name, &with)
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return false, nil
	}
	if err != nil {
		return false, &fs.PathError{Op: "mkdir", Path: dir, Err: err}
	}
	return true, hide(at)
}

func hide(at string) error {
	name, err := windows.UTF16PtrFromString(at)
	if err != nil {
		return err
	}
	return windows.SetFileAttributes(name, windows.FILE_ATTRIBUTE_HIDDEN|windows.FILE_ATTRIBUTE_SYSTEM)
}
