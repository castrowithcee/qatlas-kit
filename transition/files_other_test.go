//go:build !windows

package transition

import (
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func mode(t *testing.T, path string) fs.FileMode {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode().Perm()
}

func TestLogLockAndDirectoriesArePrivate(t *testing.T) {
	o := testOptions(t)
	s := mustOpen(t, nil, o)
	if err := s.save([]logEntry{{ID: "a", At: time.Now().UTC(), Version: o.Version}}); err != nil {
		t.Fatal(err)
	}
	log := join(o.Root, o.Log)
	for path, want := range map[string]fs.FileMode{
		log:                            0o600,
		log + lockSuffix:               0o600,
		filepath.Dir(log):              0o700,
		filepath.Join(o.Root, "state"): 0o700,
	} {
		if got := mode(t, path); got != want {
			t.Errorf("%s has mode %o, want %o", path, got, want)
		}
	}
}

func TestLockFileThatIsNotPrivateIsRefused(t *testing.T) {
	o := testOptions(t)
	lock := join(o.Root, o.Log) + lockSuffix
	if err := os.MkdirAll(filepath.Dir(lock), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lock, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(lock, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := openSession(nil, o); err == nil {
		t.Fatal("open with a readable lock file succeeded")
	}
	if got := mode(t, lock); got != 0o644 {
		t.Fatalf("lock file mode changed to %o", got)
	}
}

func TestHostHelpersSetExactModes(t *testing.T) {
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	root := t.TempDir()
	h := Host{root: root}
	if err := h.MkdirAll(hp("srv", "app"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := h.WriteFile(hp("srv", "app", "conf"), []byte("x"), 0o640); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]fs.FileMode{
		filepath.Join(root, "srv"):                0o750,
		filepath.Join(root, "srv", "app"):         0o750,
		filepath.Join(root, "srv", "app", "conf"): 0o640,
	} {
		if got := mode(t, path); got != want {
			t.Errorf("%s has mode %o, want %o", path, got, want)
		}
	}
}

func TestFIFOIsNotReadAsAFile(t *testing.T) {
	o := testOptions(t)
	path := join(o.Root, o.Log)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := openSession(nil, o); err == nil {
		t.Fatal("open with a FIFO as log succeeded")
	}
}
