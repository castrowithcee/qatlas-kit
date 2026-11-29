//go:build windows

package transition

import (
	"fmt"
	"io/fs"
	"os"

	"golang.org/x/sys/windows"
)

const (
	privateFileSDDL = "D:P(A;;FA;;;%s)"
	privateDirSDDL  = "D:P(A;OICI;FA;;;%s)"
)

// owner returns -1, -1: Windows has no owner and group that a backup keeps.
func owner(fs.FileInfo) (uid, gid int) { return -1, -1 }

func restrictFile(path string) error {
	if err := os.Chmod(path, fileMode); err != nil {
		return err
	}
	return setPrivateACL(path, privateFileSDDL)
}

func restrictDir(path string) error { return setPrivateACL(path, privateDirSDDL) }

func privateDACL(sddl string) (*windows.ACL, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, fmt.Errorf("determine current user: %w", err)
	}
	sd, err := windows.SecurityDescriptorFromString(fmt.Sprintf(sddl, user.User.Sid.String()))
	if err != nil {
		return nil, err
	}
	dacl, _, err := sd.DACL()
	return dacl, err
}

func setPrivateACL(path, sddl string) error {
	dacl, err := privateDACL(sddl)
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil)
}

func readSecurity(path string) (string, error) {
	h, err := openEntry(path, windows.READ_CONTROL)
	if err != nil {
		return "", err
	}
	defer windows.CloseHandle(h)
	sd, err := windows.GetSecurityInfo(h, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err == nil {
		var sddl string
		if sddl, err = daclOnly(sd); err == nil {
			return sddl, nil
		}
	}
	return "", &fs.PathError{Op: "read security", Path: path, Err: err}
}

// daclOnly keeps the DACL and its protection flag of sd and drops owner, group and the auto-inherited flag,
// which SetSecurityInfo sets on its own when it applies inheritance.
func daclOnly(sd *windows.SECURITY_DESCRIPTOR) (string, error) {
	dacl, _, err := sd.DACL()
	if err != nil {
		return "", err
	}
	control, _, err := sd.Control()
	if err != nil {
		return "", err
	}
	out, err := windows.NewSecurityDescriptor()
	if err == nil {
		err = out.SetDACL(dacl, true, false)
	}
	if err == nil {
		err = out.SetControl(windows.SE_DACL_PROTECTED, control&windows.SE_DACL_PROTECTED)
	}
	if err == nil {
		out, err = out.ToSelfRelative()
	}
	if err != nil {
		return "", err
	}
	return out.String(), nil
}

// writeSecurity sets the DACL of sddl and its protection from inheritance; an unprotected DACL takes the
// inherited entries from the parent again.
func writeSecurity(path, sddl string) error {
	sd, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		return fmt.Errorf("security of %s: %w", path, err)
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return fmt.Errorf("security of %s: %w", path, err)
	}
	control, _, err := sd.Control()
	if err != nil {
		return fmt.Errorf("security of %s: %w", path, err)
	}
	info := windows.SECURITY_INFORMATION(windows.DACL_SECURITY_INFORMATION | windows.UNPROTECTED_DACL_SECURITY_INFORMATION)
	if control&windows.SE_DACL_PROTECTED != 0 {
		info = windows.DACL_SECURITY_INFORMATION | windows.PROTECTED_DACL_SECURITY_INFORMATION
	}
	h, err := openEntry(path, windows.READ_CONTROL|windows.WRITE_DAC)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	if err := windows.SetSecurityInfo(h, windows.SE_FILE_OBJECT, info, nil, nil, dacl, nil); err != nil {
		return &fs.PathError{Op: "set security", Path: path, Err: err}
	}
	return nil
}

// openEntry opens the file or directory path itself and refuses a link there.
func openEntry(path string, access uint32) (windows.Handle, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, &fs.PathError{Op: "open", Path: path, Err: err}
	}
	h, err := windows.CreateFile(name, access,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return 0, &fs.PathError{Op: "open", Path: path, Err: err}
	}
	var info windows.ByHandleFileInformation
	err = windows.GetFileInformationByHandle(h, &info)
	if err == nil && info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		err = ErrLink
	}
	if err != nil {
		_ = windows.CloseHandle(h)
		return 0, &fs.PathError{Op: "open", Path: path, Err: err}
	}
	return h, nil
}

func openRead(path string) (*os.File, error) {
	return openNoFollow(path, windows.GENERIC_READ, windows.OPEN_EXISTING)
}

// openLockFile opens or creates the lock file at path and gives it the user-only ACL through the open
// handle, so the file that was checked is the file that is changed.
func openLockFile(path string) (*os.File, error) {
	f, err := openNoFollow(path, windows.GENERIC_READ|windows.GENERIC_WRITE|windows.WRITE_DAC, windows.OPEN_ALWAYS)
	if err != nil {
		return nil, err
	}
	dacl, err := privateDACL(privateFileSDDL)
	if err == nil {
		err = windows.SetSecurityInfo(windows.Handle(f.Fd()), windows.SE_FILE_OBJECT,
			windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil)
	}
	if err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("make lock file %s private: %w", path, err)
	}
	return f, nil
}

// openNoFollow opens a link itself instead of its target and then refuses it, like O_NOFOLLOW.
func openNoFollow(path string, access, disposition uint32) (*os.File, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: path, Err: err}
	}
	handle, err := windows.CreateFile(name, access,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, disposition,
		windows.FILE_ATTRIBUTE_NORMAL|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: path, Err: err}
	}
	f := os.NewFile(uintptr(handle), path)
	var info windows.ByHandleFileInformation
	err = windows.GetFileInformationByHandle(handle, &info)
	switch {
	case err != nil:
	case info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0:
		err = ErrLink
	case info.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0:
		err = errNotRegular
	default:
		if t, typeErr := windows.GetFileType(handle); typeErr != nil {
			err = typeErr
		} else if t != windows.FILE_TYPE_DISK {
			err = errNotRegular
		}
	}
	if err != nil {
		_ = f.Close()
		return nil, &fs.PathError{Op: "open", Path: path, Err: err}
	}
	return f, nil
}
