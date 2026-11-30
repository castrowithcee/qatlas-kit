//go:build !windows

package transition

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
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
		for _, metadata := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, metadata %v", name, metadata), func(t *testing.T) {
				root, backups, paths := backupFixture(t)
				path := filepath.Join(append([]string{root}, fifo...)...)
				if err := os.RemoveAll(path); err != nil {
					t.Fatal(err)
				}
				mkdirs(t, filepath.Dir(path))
				if err := unix.Mkfifo(path, 0o600); err != nil {
					t.Fatal(err)
				}
				run := newBackupRun(osOps{}, root, backups)
				var err error
				if metadata {
					_, err = run.save(nil, paths)
				} else {
					_, err = run.save(paths, nil)
				}
				if !errors.Is(err, ErrSpecialFile) {
					t.Fatalf("got %v, want ErrSpecialFile", err)
				}
				if _, err := os.Lstat(filepath.Join(root, "state")); !errors.Is(err, fs.ErrNotExist) {
					t.Fatalf("something was created at the backup location: %v", err)
				}
			})
		}
	}
}

func TestBackupIsPrivate(t *testing.T) {
	old := syscall.Umask(0)
	defer syscall.Umask(old)
	root, backups, paths := backupFixture(t)
	writeFile(t, filepath.Join(root, "etc", "app", "conf"), "x", 0o666)
	if _, err := newBackupRun(osOps{}, root, backups).save(paths, nil); err != nil {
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
	dir, err := newBackupRun(osOps{}, root, backups).save(paths, nil)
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
	if _, err := restore(ops, dir); err != nil {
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

func TestMetadataRestoreKeepsSpecialModesAndOwners(t *testing.T) {
	root, backups, _ := backupFixture(t)
	app := filepath.Join(root, "etc", "app")
	conf := filepath.Join(app, "conf")
	link := filepath.Join(app, "current")
	if err := os.Symlink("sub", link); err != nil {
		t.Fatal(err)
	}
	modes := map[string]fs.FileMode{
		conf:                                   0o755 | fs.ModeSetuid,
		filepath.Join(app, "sub", "data"):      0o750 | fs.ModeSetgid,
		filepath.Join(app, "empty"):            0o777 | fs.ModeSticky,
		filepath.Join(app, "sub"):              0o555,
		filepath.Join(app, "sub", "deep"):      0o711,
		filepath.Join(app, "sub", "deep", "x"): 0o604,
	}
	if _, err := os.Lstat(filepath.Join(app, "sub", "deep", "x")); errors.Is(err, fs.ErrNotExist) {
		writeFile(t, filepath.Join(app, "sub", "deep", "x"), "x", 0o600)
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
	before := treeState(t, root, filepath.Join(root, "state"))
	confInfo, err := os.Lstat(conf)
	if err != nil {
		t.Fatal(err)
	}
	uid, gid := owner(confInfo)
	dir, err := newBackupRun(osOps{}, root, backups).save(nil, []string{hp("etc", "app")})
	if err != nil {
		t.Fatal(err)
	}

	for p := range modes {
		if err := os.Chmod(p, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	other := -1
	if groups, err := os.Getgroups(); err == nil {
		for _, g := range groups {
			if g != gid {
				other = g
				break
			}
		}
	}
	if other >= 0 {
		for _, p := range []string{conf, link} {
			if err := os.Lchown(p, -1, other); err != nil {
				t.Fatal(err)
			}
		}
	}

	ops := &faultOps{}
	if _, err := restore(ops, dir); err != nil {
		t.Fatal(err)
	}
	assertSameTree(t, before, treeState(t, root, filepath.Join(root, "state")))
	if info, err := os.Lstat(link); err != nil {
		t.Fatal(err)
	} else if _, g := owner(info); g != gid {
		t.Fatalf("link has group %d, want %d", g, gid)
	}
	chown := slices.Index(ops.calls, fmt.Sprintf("lchown %s %d %d", conf, uid, gid))
	chmod := slices.Index(ops.calls, fmt.Sprintf("chmod %s %o", conf, modes[conf]))
	if chown < 0 || chmod < chown {
		t.Fatalf("calls %v lack lchown before chmod for %s", ops.calls, conf)
	}
	if !slices.Contains(ops.calls, fmt.Sprintf("lchown %s %d %d", link, uid, gid)) {
		t.Fatalf("calls %v lack lchown of the link", ops.calls)
	}
	for _, c := range ops.calls {
		if strings.HasPrefix(c, "chmod "+link+" ") {
			t.Fatalf("restore called %s", c)
		}
	}
	if other < 0 {
		t.Skip("the current user has no second group, so the change of group is not checked")
	}
}

func TestMetadataRestoreLeavesSpecialFilesOfApply(t *testing.T) {
	root, backups, _ := backupFixture(t)
	app := filepath.Join(root, "etc", "app")
	dir, err := newBackupRun(osOps{}, root, backups).save(nil, []string{hp("etc", "app")})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(app, "conf")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"conf", "queue"} {
		if err := unix.Mkfifo(filepath.Join(app, name), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	ops := &faultOps{}
	changes, err := restore(ops, dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []change{{base: app, rel: "conf"}, {base: app, rel: "conf", created: true}, {base: app, rel: "queue", created: true}}
	if !reflect.DeepEqual(changes, want) {
		t.Fatalf("changes %+v, want %+v", changes, want)
	}
	for _, name := range []string{"conf", "queue"} {
		p := filepath.Join(app, name)
		if info, err := os.Lstat(p); err != nil || info.Mode() != fs.ModeNamedPipe|0o640 {
			t.Fatalf("%s is %v (%v), want the FIFO of the run", p, info.Mode(), err)
		}
		for _, c := range ops.calls {
			if strings.HasPrefix(c, "lchown "+p+" ") || strings.HasPrefix(c, "chmod "+p+" ") {
				t.Fatalf("restore called %s", c)
			}
		}
	}
}
