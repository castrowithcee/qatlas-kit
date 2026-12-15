package winservice

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestEscapeArgMatchesWindows(t *testing.T) {
	for arg := range escapeCases {
		if got, want := escapeArg(arg), syscall.EscapeArg(arg); got != want {
			t.Errorf("escapeArg(%q) = %s, syscall.EscapeArg %s", arg, got, want)
		}
	}
}

func TestConstantsMatchWindows(t *testing.T) {
	if startAutomatic != windows.SERVICE_AUTO_START || ownProcess != windows.SERVICE_WIN32_OWN_PROCESS {
		t.Fatal("service constants differ from Windows")
	}
}

func TestKnownFoldersAndSecurityDescriptors(t *testing.T) {
	programFiles, programData, err := knownFolders()
	if err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(programFiles) || !filepath.IsAbs(programData) {
		t.Fatalf("folders %q and %q are not absolute", programFiles, programData)
	}
	for _, sddl := range []string{adminSDDL, programSDDL, dataSDDL("S-1-5-80-1-2-3-4-5")} {
		if _, err := windows.SecurityDescriptorFromString(sddl); err != nil {
			t.Errorf("%s: %v", sddl, err)
		}
	}
}

func TestProtectRefusesForeignDirectories(t *testing.T) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	sid := user.User.Sid.String()
	if sid == sidSystem {
		t.Skip("SYSTEM owns a trusted directory")
	}
	dir := filepath.Join(t.TempDir(), "foreign")
	sd, err := windows.SecurityDescriptorFromString("O:" + sid + "D:P(A;OICI;FA;;;" + sid + ")")
	if err != nil {
		t.Fatal(err)
	}
	name, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		t.Fatal(err)
	}
	sa := windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: sd}
	if err := windows.CreateDirectory(name, &sa); err != nil {
		t.Fatal(err)
	}
	for _, create := range []bool{false, true} {
		if err := protect(dir, adminSDDL, create); err == nil || !strings.Contains(err.Error(), "is owned by") {
			t.Errorf("create %v: %v", create, err)
		}
	}
	if got := aces(t, dir); len(got) != 1 || got[sid] == 0 {
		t.Fatalf("the refused directory changed: %v", got)
	}
	if err := protect(filepath.Join(dir, "missing"), adminSDDL, false); err != nil {
		t.Fatalf("missing directory: %v", err)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Logf("symbolic link not checked: %v", err)
		return
	}
	if err := protect(link, adminSDDL, false); err == nil || !strings.Contains(err.Error(), "not a plain directory") {
		t.Errorf("symbolic link: %v", err)
	}
}
