//go:build !windows

package transition

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"
)

func TestSpecialFileIsRefusedBeforeAnyEffect(t *testing.T) {
	cases := map[string][]string{
		"deep in a directory": {"etc", "app", "a", "b", "queue"},
		"the path itself":     {"etc", "app.env"},
	}
	for name, fifo := range cases {
		t.Run(name, func(t *testing.T) {
			root, backups, paths := backupFixture(t)
			path := filepath.Join(append([]string{root}, fifo...)...)
			if err := os.RemoveAll(path); err != nil {
				t.Fatal(err)
			}
			mkdirs(t, filepath.Dir(path))
			if err := unix.Mkfifo(path, 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := newBackupRun(osOps{}, root, backups).save(paths)
			if !errors.Is(err, ErrSpecialFile) {
				t.Fatalf("got %v, want ErrSpecialFile", err)
			}
			if _, err := os.Lstat(filepath.Join(root, "state")); !errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("something was created at the backup location: %v", err)
			}
		})
	}
}

func TestBackupIsPrivate(t *testing.T) {
	old := syscall.Umask(0)
	defer syscall.Umask(old)
	root, backups, paths := backupFixture(t)
	writeFile(t, filepath.Join(root, "etc", "app", "conf"), "x", 0o666)
	if _, err := newBackupRun(osOps{}, root, backups).save(paths); err != nil {
		t.Fatal(err)
	}
	err := filepath.WalkDir(filepath.Join(root, "state"), func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		want := fs.FileMode(fileMode)
		if d.IsDir() {
			want = dirMode
		}
		if got := mode(t, p); got != want {
			t.Errorf("%s has mode %o, want %o", p, got, want)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestRestoreKeepsSpecialModesAndOwners(t *testing.T) {
	root, backups, paths := backupFixture(t)
	app := filepath.Join(root, "etc", "app")
	modes := map[string]fs.FileMode{
		filepath.Join(app, "conf"):              0o755 | fs.ModeSetuid,
		filepath.Join(app, "sub", "data"):       0o750 | fs.ModeSetgid,
		filepath.Join(app, "empty"):             0o777 | fs.ModeSticky,
		filepath.Join(app, "sub"):               0o555,
		filepath.Join(root, "etc", "app.env"):   0o400,
		filepath.Join(app, "sub", "deep"):       0o711,
		filepath.Join(app, "sub", "deep", "x"):  0o604,
		filepath.Join(app, "sub", "deep", "z"):  0o700 | fs.ModeSetuid | fs.ModeSetgid,
		filepath.Join(app, "sub", "deep", "zz"): 0o644,
	}
	for p := range modes {
		if _, err := os.Lstat(p); errors.Is(err, fs.ErrNotExist) {
			writeFile(t, p, filepath.Base(p), 0o600)
		}
	}
	for p, m := range modes {
		if err := os.Chmod(p, m); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(app, "sub"), 0o755) })
	for p, m := range modes {
		if info, err := os.Lstat(p); err != nil || info.Mode()&modeBits != m {
			t.Skipf("this file system does not keep mode %v at %s (%v)", m, p, err)
		}
	}
	skip := filepath.Join(root, "state")
	before := treeState(t, root, skip)
	dir, err := newBackupRun(osOps{}, root, backups).save(paths)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(app, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(app); err != nil {
		t.Fatal(err)
	}

	ops := &faultOps{}
	if err := restore(ops, dir); err != nil {
		t.Fatal(err)
	}
	assertSameTree(t, before, treeState(t, root, skip))

	info, err := os.Lstat(filepath.Join(app, "conf"))
	if err != nil {
		t.Fatal(err)
	}
	uid, gid := owner(info)
	if uid != os.Getuid() {
		t.Fatalf("restored file has owner %d, want %d", uid, os.Getuid())
	}
	conf := filepath.Join(app, "conf")
	chown := slices.Index(ops.calls, fmt.Sprintf("lchown %s %d %d", conf, uid, gid))
	chmod := slices.Index(ops.calls, fmt.Sprintf("chmod %s %o", conf, modes[conf]))
	if chown < 0 || chmod < chown {
		t.Fatalf("calls %v lack lchown before chmod for %s", ops.calls, conf)
	}
}
