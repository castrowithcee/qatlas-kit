package local

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/winacl"
)

// securer has the calls that need fsys.CanSecurity.
//
// It writes descriptors as they are with the calls for a kernel object. SetNamedSecurityInfo would instead change
// everything below a folder in one call that nobody can watch, stop or take back.
type securer struct {
	// accounts remembers the name of each SID, because a lookup may ask a server far away.
	accounts sync.Map
}

func (*securer) Security(ctx context.Context, name string) (out fsys.Security, err error) {
	err = do(ctx, fsys.OpSecurity, name, nativeSecurity, func(at string) error {
		h, err := openSecurity(at, 0)
		if err != nil {
			return err
		}
		defer func() { _ = windows.CloseHandle(h) }()
		out, _, err = readSecurity(h, at)
		return err
	})
	return out, err
}

// nativeSecurity is native for an entry that has rights, which the list of drives has not.
func nativeSecurity(name string) (string, error) {
	if isTop(name) {
		return "", errDrives
	}
	return native(name)
}

func (*securer) SetSecurity(ctx context.Context, name string, was, now fsys.Security) error {
	return do(ctx, fsys.OpSetSecurity, name, nativeEntry, func(at string) error {
		now.Group, now.Folder, now.Link = was.Group, was.Folder, was.Link
		change := func(from, to fsys.Security) error { return changeSecurity(at, from, to) }
		if was.Owner != now.Owner {
			change = func(from, to fsys.Security) (err error) {
				withOwnerPrivileges(func() { err = changeSecurity(at, from, to) })
				return err
			}
		}
		return setSecurity(was, now, change)
	})
}

// setSecurity changes all at once. Where the user may not do that yet, it goes one step after the other, since a new
// owner may change the rights and new rights may allow the attributes.
func setSecurity(was, now fsys.Security, change func(from, to fsys.Security) error) error {
	err := change(was, now)
	if !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		return err
	}
	owned := was
	owned.Owner = now.Owner
	listed := now
	listed.Attributes = was.Attributes
	var steps [][2]fsys.Security
	from := was
	for _, to := range []fsys.Security{owned, listed, now} {
		if !winacl.Same(from, to) {
			steps = append(steps, [2]fsys.Security{from, to})
			from = to
		}
	}
	if len(steps) < 2 {
		return err
	}
	for i, step := range steps {
		if err := change(step[0], step[1]); err != nil {
			for i--; i >= 0; i-- {
				if back := change(steps[i][1], steps[i][0]); back != nil {
					return errors.Join(err, fmt.Errorf("going back: %w", back))
				}
			}
			return err
		}
	}
	return nil
}

// changeSecurity makes was to now over one handle, which has every right it needs before anything changes.
func changeSecurity(at string, was, now fsys.Security) error {
	var access uint32
	var what windows.SECURITY_INFORMATION
	if was.Owner != now.Owner {
		access |= windows.WRITE_OWNER
		what |= windows.OWNER_SECURITY_INFORMATION
	}
	if !winacl.SameList(was, now) || was.AutoInherited != now.AutoInherited {
		access |= windows.WRITE_DAC
		what |= windows.DACL_SECURITY_INFORMATION
	}
	if was.Attributes != now.Attributes {
		access |= windows.FILE_WRITE_ATTRIBUTES
	}
	h, err := openSecurity(at, access)
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(h) }()
	present, bits, err := readSecurity(h, at)
	if err != nil {
		return err
	}
	if present.Folder != was.Folder || present.Link != was.Link || !winacl.Same(present, was) {
		return known{fsys.ErrChanged, fsys.ErrChanged}
	}
	if was.Attributes != now.Attributes {
		if err := writeAttributes(h, withAttributes(bits, now.Attributes)); err != nil {
			return err
		}
	}
	if what == 0 {
		return nil
	}
	err = writeSecurity(h, at, what, was, now)
	if err != nil && was.Attributes != now.Attributes {
		_ = writeAttributes(h, bits)
	}
	return err
}

var errNoRights = known{errors.New("the file system keeps no rights"), fsys.ErrUnsupported}

// otherRights is what the file system made of rights that it should keep.
type otherRights struct{ want, got fsys.Security }

func (otherRights) Error() string { return "the file system keeps these rights in another way" }

// Rights are those written and those read after that, for who has to find out why.
func (o otherRights) Rights() (want, got fsys.Security) { return o.want, o.got }

// writeSecurity writes owner, list or both and makes sure that they are there. FAT takes them and forgets them, and a
// server may store something else.
func writeSecurity(h windows.Handle, at string, what windows.SECURITY_INFORMATION, was, now fsys.Security) error {
	var flags uint32
	if err := windows.GetVolumeInformationByHandle(h, nil, 0, nil, nil, &flags, nil, 0); err == nil && flags&windows.FILE_PERSISTENT_ACLS == 0 {
		return errNoRights
	}
	set := func(s fsys.Security) error {
		raw, err := winacl.Descriptor(s)
		if err != nil {
			return known{err, fsys.ErrInvalid}
		}
		// The type has pointers in it, so it needs their alignment and its whole size, also for a shorter one.
		whole := make([]uintptr, (len(raw)+int(unsafe.Sizeof(windows.SECURITY_DESCRIPTOR{})))/int(unsafe.Sizeof(uintptr(0)))+1)
		copy(unsafe.Slice((*byte)(unsafe.Pointer(&whole[0])), len(raw)), raw)
		return windows.SetKernelObjectSecurity(h, what, (*windows.SECURITY_DESCRIPTOR)(unsafe.Pointer(&whole[0])))
	}
	if err := set(now); err != nil {
		return err
	}
	got, _, err := readSecurity(h, at)
	if err == nil && got.Owner == now.Owner && winacl.SameList(got, now) {
		return nil
	}
	if err == nil {
		err = known{otherRights{now, got}, fsys.ErrUnsupported}
	}
	return errors.Join(err, set(was))
}

// openSecurity opens the entry itself, also a link, with no more rights than needed. CreateFile would always ask for
// the right to wait as well, which not even the owner has on an entry that is closed to all.
func openSecurity(at string, access uint32) (windows.Handle, error) {
	name, err := windows.NewNTUnicodeString(`\??\` + strings.TrimPrefix(at, `\\?\`))
	if err != nil {
		return 0, err
	}
	object := windows.OBJECT_ATTRIBUTES{ObjectName: name, Attributes: windows.OBJ_CASE_INSENSITIVE}
	object.Length = uint32(unsafe.Sizeof(object))
	open := func(access uint32) (h windows.Handle, err error) {
		var status windows.IO_STATUS_BLOCK
		const share = windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE | windows.FILE_SHARE_DELETE
		err = windows.NtCreateFile(&h, access, &object, &status, nil, 0, share, windows.FILE_OPEN, windows.FILE_OPEN_REPARSE_POINT, 0, 0)
		var nt windows.NTStatus
		if errors.As(err, &nt) {
			return 0, nt.Errno()
		}
		return h, err
	}
	h, err := open(access | windows.READ_CONTROL | windows.FILE_READ_ATTRIBUTES)
	if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		// The attributes are also in the folder, see lookUp.
		return open(access | windows.READ_CONTROL)
	}
	return h, err
}

var getKernelObjectSecurity = windows.NewLazySystemDLL("advapi32.dll").NewProc("GetKernelObjectSecurity")

// rawSecurity returns owner, group and list as they are stored. GetSecurityInfo may tidy them up.
func rawSecurity(h windows.Handle) ([]byte, error) {
	const what = windows.OWNER_SECURITY_INFORMATION | windows.GROUP_SECURITY_INFORMATION | windows.DACL_SECURITY_INFORMATION
	raw := make([]byte, 1024)
	for {
		var need uint32
		ok, _, err := getKernelObjectSecurity.Call(uintptr(h), what, uintptr(unsafe.Pointer(&raw[0])), uintptr(len(raw)), uintptr(unsafe.Pointer(&need)))
		if ok != 0 {
			return raw, nil
		}
		if !errors.Is(err, windows.ERROR_INSUFFICIENT_BUFFER) || int(need) <= len(raw) {
			return nil, err
		}
		raw = make([]byte, need)
	}
}

// lookUp returns all attributes of an entry as Windows numbers them, and what kind of link it is. Where the entry keeps
// them to itself, its folder tells.
func lookUp(h windows.Handle, at string) (bits, tag uint32, err error) {
	var basic basicInfo
	err = windows.GetFileInformationByHandleEx(h, windows.FileBasicInfo, (*byte)(unsafe.Pointer(&basic)), uint32(unsafe.Sizeof(basic)))
	if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		name, err := windows.UTF16PtrFromString(at)
		if err != nil {
			return 0, 0, err
		}
		var found windows.Win32finddata
		search, err := windows.FindFirstFile(name, &found)
		if err != nil {
			return 0, 0, err
		}
		return found.FileAttributes, found.Reserved0, windows.FindClose(search)
	}
	if err != nil || basic.attributes&windows.FILE_ATTRIBUTE_REPARSE_POINT == 0 {
		return basic.attributes, 0, err
	}
	var kind struct{ attributes, tag uint32 }
	err = windows.GetFileInformationByHandleEx(h, windows.FileAttributeTagInfo, (*byte)(unsafe.Pointer(&kind)), uint32(unsafe.Sizeof(kind)))
	return basic.attributes, kind.tag, err
}

// readSecurity also returns all attributes of the entry at the path at.
func readSecurity(h windows.Handle, at string) (fsys.Security, uint32, error) {
	bits, tag, err := lookUp(h, at)
	if err != nil {
		return fsys.Security{}, 0, err
	}
	raw, err := rawSecurity(h)
	if err != nil {
		return fsys.Security{}, 0, err
	}
	s, err := winacl.ParseDescriptor(raw)
	if err != nil {
		return fsys.Security{}, 0, known{err, fsys.ErrUnsupported}
	}
	s.Attributes = attributesFrom(bits)
	s.Folder = bits&windows.FILE_ATTRIBUTE_DIRECTORY != 0
	s.Link = bits&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 && (tag == windows.IO_REPARSE_TAG_SYMLINK || tag == windows.IO_REPARSE_TAG_MOUNT_POINT)
	return s, bits, nil
}

// basicInfo is FILE_BASIC_INFO. A 0 leaves a value as it is.
type basicInfo struct {
	created, accessed, written, changed int64
	attributes                          uint32
	_                                   uint32
}

func writeAttributes(h windows.Handle, bits uint32) error {
	if bits == 0 {
		bits = windows.FILE_ATTRIBUTE_NORMAL
	}
	basic := basicInfo{attributes: bits}
	return windows.SetFileInformationByHandle(h, windows.FileBasicInfo, (*byte)(unsafe.Pointer(&basic)), uint32(unsafe.Sizeof(basic)))
}

var attributeBits = map[fsys.Attributes]uint32{fsys.ReadOnly: windows.FILE_ATTRIBUTE_READONLY,
	fsys.HiddenEntry: windows.FILE_ATTRIBUTE_HIDDEN, fsys.SystemEntry: windows.FILE_ATTRIBUTE_SYSTEM}

func attributesFrom(bits uint32) (out fsys.Attributes) {
	for a, bit := range attributeBits {
		if bits&bit != 0 {
			out |= a
		}
	}
	return out
}

// withAttributes keeps every other bit.
func withAttributes(bits uint32, want fsys.Attributes) uint32 {
	for a, bit := range attributeBits {
		if bits &^= bit; want&a != 0 {
			bits |= bit
		}
	}
	return bits
}

func attributesOf(st fs.FileInfo) fsys.Attributes {
	sys, ok := st.Sys().(*syscall.Win32FileAttributeData)
	if !ok {
		return 0
	}
	return attributesFrom(sys.FileAttributes)
}

// withOwnerPrivileges runs do with what an administrator needs to take an entry and to give it to somebody else. Only
// the thread of do has the privileges, and it ends with it: elsewhere they would open what others keep to themselves.
// Who does not hold them goes without.
func withOwnerPrivileges(do func()) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		runtime.LockOSThread() // and never unlocked, so that the thread ends here
		enableOwnerPrivileges()
		do()
	}()
	<-done
}

func enableOwnerPrivileges() {
	if windows.ImpersonateSelf(windows.SecurityImpersonation) != nil {
		return
	}
	var token windows.Token
	if windows.OpenThreadToken(windows.CurrentThread(), windows.TOKEN_ADJUST_PRIVILEGES|windows.TOKEN_QUERY, false, &token) != nil {
		return
	}
	defer func() { _ = token.Close() }()
	for _, privilege := range []string{"SeTakeOwnershipPrivilege", "SeRestorePrivilege"} {
		name, err := windows.UTF16PtrFromString(privilege)
		if err != nil {
			continue
		}
		want := windows.Tokenprivileges{PrivilegeCount: 1}
		want.Privileges[0].Attributes = windows.SE_PRIVILEGE_ENABLED
		if windows.LookupPrivilegeValue(nil, name, &want.Privileges[0].Luid) == nil {
			_ = windows.AdjustTokenPrivileges(token, false, &want, 0, nil, nil)
		}
	}
}

func (*securer) Identity(ctx context.Context) (fsys.Identity, error) {
	if err := ctx.Err(); err != nil {
		return fsys.Identity{}, fail(fsys.OpIdentity, "", err)
	}
	token := windows.GetCurrentProcessToken()
	user, err := token.GetTokenUser()
	if err != nil {
		return fsys.Identity{}, fail(fsys.OpIdentity, "", err)
	}
	groups, err := token.GetTokenGroups()
	if err != nil {
		return fsys.Identity{}, fail(fsys.OpIdentity, "", err)
	}
	out := fsys.Identity{User: user.User.Sid.String()}
	for _, g := range groups.AllGroups() {
		if g.Attributes&(windows.SE_GROUP_ENABLED|windows.SE_GROUP_USE_FOR_DENY_ONLY) != 0 {
			out.Groups = append(out.Groups, fsys.IdentityGroup{SID: g.Sid.String(), DenyOnly: g.Attributes&windows.SE_GROUP_USE_FOR_DENY_ONLY != 0})
		}
	}
	runtime.KeepAlive(groups)
	runtime.KeepAlive(user)
	return out, nil
}

func (s *securer) Accounts(ctx context.Context, asked []string) ([]fsys.Account, error) {
	out := make([]fsys.Account, len(asked))
	for i, text := range asked {
		if err := ctx.Err(); err != nil {
			return nil, fail(fsys.OpAccounts, text, err)
		}
		sid, err := winacl.SID(text)
		if err != nil {
			found, _, _, err := windows.LookupSID("", text)
			if errors.Is(err, windows.ERROR_NONE_MAPPED) || text == "" {
				continue
			}
			if err != nil {
				return nil, fail(fsys.OpAccounts, text, err)
			}
			sid = found.String()
		}
		out[i] = fsys.Account{SID: sid, Name: s.accountName(sid)}
	}
	return out, nil
}

// accountName is the name of a SID with its domain, or the SID where nobody knows one.
func (s *securer) accountName(text string) string {
	if v, ok := s.accounts.Load(text); ok {
		return v.(string)
	}
	name := text
	if sid, err := windows.StringToSid(text); err == nil {
		if account, domain, _, err := sid.LookupAccount(""); err == nil && account != "" {
			if name = account; domain != "" {
				name = domain + `\` + account
			}
		}
	}
	s.accounts.Store(text, name)
	return name
}
