package local

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

func inode(at string) (uint64, error) {
	h, err := open(at, windows.GENERIC_READ, windows.FILE_ATTRIBUTE_NORMAL)
	if err != nil {
		return 0, err
	}
	defer h.Close()
	var d windows.ByHandleFileInformation
	err = windows.GetFileInformationByHandle(windows.Handle(h.Fd()), &d)
	return uint64(d.FileIndexHigh)<<32 | uint64(d.FileIndexLow), err
}

// place is an empty folder as files takes it.
func place(t *testing.T) (files *FS, dir string) {
	t.Helper()
	return newFS(t), fsys.ParsePath(t.TempDir())
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func namesIn(t *testing.T, files *FS, dir string) []string {
	t.Helper()
	all, err := fsys.Entries(t.Context(), files, dir)
	must(t, err)
	var out []string
	for name := range all {
		out = append(out, name)
	}
	return out
}

func TestErrorKinds(t *testing.T) {
	for no, want := range map[syscall.Errno]error{
		windows.ERROR_ACCESS_DENIED: fsys.ErrPermission, windows.ERROR_PATH_NOT_FOUND: fsys.ErrNotExist,
		windows.ERROR_SHARING_VIOLATION: fsys.ErrInUse, windows.ERROR_LOCK_VIOLATION: fsys.ErrInUse, windows.ERROR_DISK_FULL: fsys.ErrNoSpace,
		windows.ERROR_DIR_NOT_EMPTY: fsys.ErrNotEmpty, windows.ERROR_NOT_SAME_DEVICE: fsys.ErrUnsupported, windows.ERROR_CRC: nil,
		syscall.EEXIST: fsys.ErrExist, syscall.ENOTSUP: fsys.ErrUnsupported,
	} {
		err := fail(fsys.OpOpen, "/C:/x", &os.PathError{Op: "open", Path: `C:\x`, Err: no})
		var e *fsys.Error
		if !errors.As(err, &e) || e.Kind != want || e.Err != no {
			t.Errorf("%v became %#v, want kind %v", no, err, want)
		}
	}
}

func TestDrives(t *testing.T) {
	files, dir := place(t)
	volume, _, _ := fsys.Volume(dir)
	for _, top := range []string{"/", "//", "/" + volume + "/.."} {
		all, err := fsys.Entries(t.Context(), files, top)
		must(t, err)
		if drive, ok := all[volume]; !ok || !drive.Mode.IsDir() {
			t.Errorf("%s holds %v, want %s", top, all, volume)
		}
		info, err := files.Stat(t.Context(), top)
		if err != nil || !info.Mode.IsDir() {
			t.Errorf("%s is %+v, %v", top, info, err)
		}
	}
	info, err := files.Lstat(t.Context(), "/"+volume)
	if err != nil || info.Name != volume || !info.Mode.IsDir() {
		t.Errorf("the drive is %+v, %v", info, err)
	}
	if len(namesIn(t, files, "/"+volume)) == 0 {
		t.Error("the drive is empty")
	}
	for _, err := range []error{
		files.Mkdir(t.Context(), "/new", 0o755), files.Remove(t.Context(), "/"), files.Remove(t.Context(), "/"+volume),
		files.Rename(t.Context(), "/"+volume, dir+"/x"),
	} {
		if !errors.Is(err, fsys.ErrOnlyDrives) {
			t.Errorf("error %v, want %v", err, fsys.ErrOnlyDrives)
		}
	}
	if _, err := files.Stat(t.Context(), "/home/user"); !errors.Is(err, fsys.ErrNotExist) {
		t.Errorf("a path without a drive: %v", err)
	}
	if real, err := fsys.RealPath(t.Context(), files, dir+"/../"+path.Base(dir)); err != nil || !strings.EqualFold(real, dir) {
		t.Errorf("%s leads to %s, %v", dir, real, err)
	}
}

// TestShare reaches the drive of the folder over the network of this device.
func TestShare(t *testing.T) {
	files, dir := place(t)
	must(t, files.Create(t.Context(), dir+"/file", 0o644, strings.NewReader("x")))
	volume, rest, _ := fsys.Volume(dir)
	share := `\\localhost\` + volume[:1] + "$"
	if _, err := os.Stat(share + `\`); err != nil {
		t.Skipf("no share of the drive here: %v", err)
	}
	at := fsys.ParsePath(share + strings.ReplaceAll(rest, "/", `\`))
	if got := namesIn(t, files, at); len(got) != 1 || got[0] != "file" {
		t.Errorf("%s holds %q", at, got)
	}
	must(t, files.Rename(t.Context(), at+"/file", at+"/other"))
	if got := namesIn(t, files, dir); len(got) != 1 || got[0] != "other" {
		t.Errorf("%s holds %q", dir, got)
	}
}

func TestLongPath(t *testing.T) {
	files, dir := place(t)
	for range 5 {
		dir += "/" + strings.Repeat("long ", 19) + "name"
		must(t, files.Mkdir(t.Context(), dir, 0o755))
	}
	if len(dir) < 400 {
		t.Fatalf("%d characters are not long", len(dir))
	}
	must(t, files.Create(t.Context(), dir+"/a", 0o644, strings.NewReader("x")))
	info, err := files.Stat(t.Context(), dir+"/a")
	must(t, err)
	_, err = files.Replace(t.Context(), dir+"/a", strings.NewReader("yy"), info.Version())
	must(t, err)
	must(t, files.Rename(t.Context(), dir+"/a", dir+"/b"))
	must(t, files.Symlink(t.Context(), dir+"/b", dir+"/link"))
	if info, err = files.Stat(t.Context(), dir+"/link"); err != nil || info.Size != 2 {
		t.Errorf("%+v, %v", info, err)
	}
	must(t, files.Remove(t.Context(), dir+"/link"))
	must(t, files.Remove(t.Context(), dir+"/b"))
	if got := namesIn(t, files, dir); len(got) != 0 {
		t.Errorf("%q is left", got)
	}
}

// TestInUse keeps a file open as most programs on Windows do.
func TestInUse(t *testing.T) {
	files, dir := place(t)
	file := dir + "/file"
	must(t, files.Create(t.Context(), file, 0o644, strings.NewReader("x")))
	info, err := files.Stat(t.Context(), file)
	must(t, err)
	name, err := windows.UTF16PtrFromString(fsys.Native("", file))
	must(t, err)
	h, err := windows.CreateFile(name, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, 0, 0)
	must(t, err)
	_, openErr := files.Open(t.Context(), file)
	_, replaceErr := files.Replace(t.Context(), file, strings.NewReader("y"), info.Version())
	for call, err := range map[string]error{"Open": openErr, "Replace": replaceErr,
		"Rename": files.Rename(t.Context(), file, dir+"/other"), "Remove": files.Remove(t.Context(), file)} {
		if !errors.Is(err, fsys.ErrInUse) {
			t.Errorf("%s: error %v, want %v", call, err, fsys.ErrInUse)
		}
	}
	must(t, windows.CloseHandle(h))
	_, err = files.Replace(t.Context(), file, strings.NewReader("y"), info.Version())
	must(t, err)
}

func attributes(t *testing.T, at string) uint32 {
	t.Helper()
	name, err := windows.UTF16PtrFromString(at)
	must(t, err)
	bits, err := windows.GetFileAttributes(name)
	must(t, err)
	return bits
}

func rights(t *testing.T, at string) string {
	t.Helper()
	sd, err := windows.GetNamedSecurityInfo(at, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	must(t, err)
	return sd.String()
}

// TestReplaceKeepsWhatWindowsKnows checks rights of its own, an attribute and a second stream.
func TestReplaceKeepsWhatWindowsKnows(t *testing.T) {
	files, dir := place(t)
	file := dir + "/file"
	must(t, files.Create(t.Context(), file, 0o644, strings.NewReader("old")))
	at := fsys.Native("", file)
	must(t, os.WriteFile(at+":Zone.Identifier", []byte("[ZoneTransfer]"), 0o600))
	if out, err := exec.Command("icacls", at, "/inheritance:d", "/grant", "*S-1-5-11:R").CombinedOutput(); err != nil {
		t.Fatalf("icacls: %v\n%s", err, out)
	}
	name, err := windows.UTF16PtrFromString(at)
	must(t, err)
	must(t, windows.SetFileAttributes(name, windows.FILE_ATTRIBUTE_HIDDEN|windows.FILE_ATTRIBUTE_ARCHIVE))
	before := rights(t, at)
	info, err := files.Stat(t.Context(), file)
	must(t, err)
	if !info.Hidden {
		t.Error("the file is not hidden")
	}
	_, err = files.Replace(t.Context(), file, strings.NewReader("new content"), info.Version())
	must(t, err)
	if now := rights(t, at); now != before {
		t.Errorf("the rights are %s, want %s", now, before)
	}
	if attributes(t, at)&windows.FILE_ATTRIBUTE_HIDDEN == 0 {
		t.Error("the file is not hidden any more")
	}
	if zone, err := os.ReadFile(at + ":Zone.Identifier"); err != nil || string(zone) != "[ZoneTransfer]" {
		t.Errorf("the stream holds %q, %v", zone, err)
	}
	if got, err := os.ReadFile(at); err != nil || string(got) != "new content" {
		t.Errorf("the file holds %q, %v", got, err)
	}
}

func TestReadOnly(t *testing.T) {
	files, dir := place(t)
	file := dir + "/file"
	must(t, files.Create(t.Context(), file, 0o444, strings.NewReader("x")))
	info, err := files.Stat(t.Context(), file)
	must(t, err)
	if _, err := files.Replace(t.Context(), file, strings.NewReader("y"), info.Version()); !errors.Is(err, fsys.ErrPermission) {
		t.Errorf("error %v, want no permission", err)
	}
	must(t, files.Remove(t.Context(), file))
}

// TestJunction expects a link, since a walk that follows one may never end and deletes in another place.
func TestJunction(t *testing.T) {
	files, dir := place(t)
	must(t, files.Mkdir(t.Context(), dir+"/real", 0o755))
	must(t, files.Create(t.Context(), dir+"/real/kept", 0o644, strings.NewReader("x")))
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", fsys.Native("", dir+"/junction"), fsys.Native("", dir+"/real")).CombinedOutput(); err != nil {
		t.Fatalf("mklink: %v\n%s", err, out)
	}
	all, err := fsys.Entries(t.Context(), files, dir)
	must(t, err)
	if at := all["junction"]; at.Mode.Type() != fs.ModeSymlink || !strings.EqualFold(at.Link, dir+"/real") {
		t.Errorf("the junction is %+v", at)
	}
	if got := namesIn(t, files, dir+"/junction"); len(got) != 1 {
		t.Errorf("behind the junction are %q", got)
	}
	if real, err := fsys.RealPath(t.Context(), files, dir+"/junction/kept"); err != nil || !strings.EqualFold(real, dir+"/real/kept") {
		t.Errorf("it leads to %s, %v", real, err)
	}
	must(t, files.Remove(t.Context(), dir+"/junction"))
	if got := namesIn(t, files, dir+"/real"); len(got) != 1 {
		t.Errorf("the folder holds %q", got)
	}
}

func TestLinkNeedsADrive(t *testing.T) {
	files, dir := place(t)
	if err := files.Symlink(t.Context(), "/etc/hosts", dir+"/link"); !errors.Is(err, fsys.ErrInvalid) {
		t.Errorf("error %v", err)
	}
	must(t, files.Mkdir(t.Context(), dir+"/to", 0o755))
	must(t, files.Symlink(t.Context(), "to", dir+"/link"))
	if got := namesIn(t, files, dir+"/link"); len(got) != 0 {
		t.Errorf("behind the link are %q", got)
	}
}

// TestStreamsAreNoFiles keeps a name with a colon from reaching another stream of a file.
func TestStreamsAreNoFiles(t *testing.T) {
	files, dir := place(t)
	must(t, files.Create(t.Context(), dir+"/file", 0o644, strings.NewReader("x")))
	for _, name := range []string{"/file:other", "/file::$DATA", `/..\file`} {
		if _, err := files.Stat(t.Context(), dir+name); !errors.Is(err, fsys.ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
