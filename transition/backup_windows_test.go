package transition

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func dacl(t *testing.T, path string) (string, bool) {
	t.Helper()
	sddl, err := readSecurity(path)
	if err != nil {
		t.Fatal(err)
	}
	sd, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		t.Fatal(err)
	}
	control, _, err := sd.Control()
	if err != nil {
		t.Fatal(err)
	}
	return sddl, control&windows.SE_DACL_PROTECTED != 0
}

func TestRestoreKeepsTheDACL(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "etc", "app")
	mkdirs(t, dir)
	secret := filepath.Join(dir, "secret")
	plain := filepath.Join(dir, "plain")
	writeFile(t, secret, "token = invented", 0o600)
	writeFile(t, plain, "x", 0o644)
	if err := setPrivateACL(secret, privateFileSDDL); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{}
	for path, protected := range map[string]bool{secret: true, plain: false} {
		sddl, got := dacl(t, path)
		if got != protected {
			t.Fatalf("%s: protected %v before the backup, want %v", path, got, protected)
		}
		want[path] = sddl
	}
	backup, err := newBackupRun(osOps{}, root, filepath.Join(root, "state", "backups")).save(
		[]string{hp("etc", "app", "secret"), hp("etc", "app", "plain")})
	if err != nil {
		t.Fatal(err)
	}
	for path := range want {
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	if err := restore(osOps{}, backup); err != nil {
		t.Fatal(err)
	}
	for path, sddl := range want {
		if got, protected := dacl(t, path); got != sddl || protected != (path == secret) {
			t.Errorf("%s has DACL %s (protected %v), want %s", path, got, protected, sddl)
		}
	}
}
