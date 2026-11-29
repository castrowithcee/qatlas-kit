package transition

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

var errInjected = errors.New("injected failure")

// faultOps passes every operation to osOps, except that fail may refuse one first, and records each lchown
// and chmod in calls.
type faultOps struct {
	osOps
	fail  func(op, path string) error
	calls []string
}

// failAt makes op on path fail with errInjected.
func failAt(op, path string) func(string, string) error {
	return func(o, p string) error {
		if o == op && p == path {
			return errInjected
		}
		return nil
	}
}

func (f *faultOps) check(op, path string) error {
	if f.fail == nil {
		return nil
	}
	return f.fail(op, path)
}

func (f *faultOps) lstat(p string) (fs.FileInfo, error) {
	if err := f.check("lstat", p); err != nil {
		return nil, err
	}
	return f.osOps.lstat(p)
}

func (f *faultOps) readFile(p string) ([]byte, error) {
	if err := f.check("readFile", p); err != nil {
		return nil, err
	}
	return f.osOps.readFile(p)
}

func (f *faultOps) writeFile(p string, data []byte, perm fs.FileMode, private bool) error {
	if err := f.check("writeFile", p); err != nil {
		return err
	}
	return f.osOps.writeFile(p, data, perm, private)
}

func (f *faultOps) mkdirAll(p string, perm fs.FileMode, private bool) error {
	if err := f.check("mkdirAll", p); err != nil {
		return err
	}
	return f.osOps.mkdirAll(p, perm, private)
}

func (f *faultOps) mkdir(p string, perm fs.FileMode, private bool) error {
	if err := f.check("mkdir", p); err != nil {
		return err
	}
	return f.osOps.mkdir(p, perm, private)
}

func (f *faultOps) removeAll(p string) error {
	if err := f.check("removeAll", p); err != nil {
		return err
	}
	return f.osOps.removeAll(p)
}

func (f *faultOps) readDir(p string) ([]string, error) {
	if err := f.check("readDir", p); err != nil {
		return nil, err
	}
	return f.osOps.readDir(p)
}

func (f *faultOps) symlink(target, p string) error {
	if err := f.check("symlink", p); err != nil {
		return err
	}
	return f.osOps.symlink(target, p)
}

func (f *faultOps) readlink(p string) (string, error) {
	if err := f.check("readlink", p); err != nil {
		return "", err
	}
	return f.osOps.readlink(p)
}

func (f *faultOps) security(p string) (string, error) {
	if err := f.check("security", p); err != nil {
		return "", err
	}
	return f.osOps.security(p)
}

func (f *faultOps) setSecurity(p, sddl string) error {
	if err := f.check("setSecurity", p); err != nil {
		return err
	}
	return f.osOps.setSecurity(p, sddl)
}

func (f *faultOps) chmod(p string, mode fs.FileMode) error {
	f.calls = append(f.calls, fmt.Sprintf("chmod %s %o", p, mode))
	if err := f.check("chmod", p); err != nil {
		return err
	}
	return f.osOps.chmod(p, mode)
}

func (f *faultOps) lchown(p string, uid, gid int) error {
	f.calls = append(f.calls, fmt.Sprintf("lchown %s %d %d", p, uid, gid))
	if err := f.check("lchown", p); err != nil {
		return err
	}
	return f.osOps.lchown(p, uid, gid)
}

// treeState describes every entry below root by kind, mode, owner, and contents or link target, without
// following links. Entries that are or lie inside a skipped path are left out.
func treeState(t *testing.T, root string, skip ...string) map[string]string {
	t.Helper()
	state := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		for _, s := range skip {
			if p == s || strings.HasPrefix(p, s+string(filepath.Separator)) {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		uid, gid := owner(info)
		desc := fmt.Sprintf("%v owner %d:%d", info.Mode()&(modeBits|fs.ModeType), uid, gid)
		switch {
		case info.Mode()&fs.ModeSymlink != 0:
			target, err := os.Readlink(p)
			if err != nil {
				return err
			}
			desc = "link to " + target
		case info.Mode().IsRegular():
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			desc += fmt.Sprintf(" %q", data)
		}
		rel, _ := filepath.Rel(root, p)
		state[rel] = desc
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return state
}

// assertSameTree fails unless got equals want, naming every difference.
func assertSameTree(t *testing.T, want, got map[string]string) {
	t.Helper()
	for p, w := range want {
		if g, ok := got[p]; !ok {
			t.Errorf("%s is missing, want %s", p, w)
		} else if g != w {
			t.Errorf("%s is %s, want %s", p, g, w)
		}
	}
	for p, g := range got {
		if _, ok := want[p]; !ok {
			t.Errorf("%s is there as %s, want nothing", p, g)
		}
	}
}

func mkdirs(t *testing.T, paths ...string) {
	t.Helper()
	for _, p := range paths {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func writeFile(t *testing.T, path, data string, perm fs.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), perm); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, perm); err != nil {
		t.Fatal(err)
	}
}

// backupFixture builds a tree below a fresh root and returns the root, the resolved backups directory and
// the host paths of one transition: a directory, a file and a missing path.
func backupFixture(t *testing.T) (root, backups string, paths []string) {
	t.Helper()
	root = t.TempDir()
	app := filepath.Join(root, "etc", "app")
	mkdirs(t, filepath.Join(app, "sub", "deep"), filepath.Join(app, "empty"), filepath.Join(root, "srv"))
	writeFile(t, filepath.Join(app, "conf"), "listen = example.invalid\n", 0o644)
	writeFile(t, filepath.Join(app, "sub", "data"), "two", 0o600)
	writeFile(t, filepath.Join(app, "sub", "deep", "empty-file"), "", 0o644)
	writeFile(t, filepath.Join(root, "etc", "app.env"), "MODE=test\n", 0o640)
	if err := os.Chmod(filepath.Join(app, "empty"), 0o700); err != nil {
		t.Fatal(err)
	}
	return root, filepath.Join(root, "state", "backups"), []string{hp("etc", "app"), hp("etc", "app.env"), hp("srv", "new")}
}

func TestRestoreBringsBackTheBackedUpTree(t *testing.T) {
	root, backups, paths := backupFixture(t)
	skip := filepath.Join(root, "state")
	before := treeState(t, root, skip)
	dir, err := newBackupRun(osOps{}, root, backups).save(paths)
	if err != nil {
		t.Fatal(err)
	}
	assertSameTree(t, before, treeState(t, root, skip))

	app := filepath.Join(root, "etc", "app")
	writeFile(t, filepath.Join(app, "conf"), "changed", 0o644)
	writeFile(t, filepath.Join(app, "extra"), "new", 0o644)
	if err := os.RemoveAll(filepath.Join(app, "sub")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(app, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, "etc", "app.env")); err != nil {
		t.Fatal(err)
	}
	mkdirs(t, filepath.Join(root, "etc", "app.env"))
	mkdirs(t, filepath.Join(root, "srv", "new", "inside"))
	if reflect.DeepEqual(before, treeState(t, root, skip)) {
		t.Fatal("the changes changed nothing")
	}

	if err := restore(osOps{}, dir); err != nil {
		t.Fatal(err)
	}
	assertSameTree(t, before, treeState(t, root, skip))
}

func readManifest(t *testing.T, dir string) backupManifest {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, manifestName))
	if err != nil {
		t.Fatal(err)
	}
	var m backupManifest
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestBackupKeepsLinksAsLinks(t *testing.T) {
	root := t.TempDir()
	elsewhere := t.TempDir()
	writeFile(t, filepath.Join(elsewhere, "secret"), "not to be copied", 0o600)
	app := filepath.Join(root, "etc", "app")
	mkdirs(t, filepath.Join(app, "sub"))
	writeFile(t, filepath.Join(app, "sub", "conf"), "x", 0o644)
	symlinkOrSkip(t, "sub", filepath.Join(app, "current"))
	symlinkOrSkip(t, elsewhere, filepath.Join(app, "outside"))
	symlinkOrSkip(t, filepath.Join(elsewhere, "secret"), filepath.Join(root, "etc", "secret"))
	backups := filepath.Join(root, "state", "backups")
	skip := filepath.Join(root, "state")
	before, outside := treeState(t, root, skip), treeState(t, elsewhere)

	dir, err := newBackupRun(osOps{}, root, backups).save([]string{hp("etc", "app"), hp("etc", "secret")})
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]int{}
	for _, bp := range readManifest(t, dir).Paths {
		for _, e := range bp.Entries {
			kinds[e.Kind]++
		}
	}
	if want := map[string]int{kindDir: 2, kindFile: 1, kindLink: 3}; !reflect.DeepEqual(kinds, want) {
		t.Fatalf("backup has %v, want %v", kinds, want)
	}

	if err := os.Remove(filepath.Join(app, "current")); err != nil {
		t.Fatal(err)
	}
	mkdirs(t, filepath.Join(app, "current"))
	if err := os.Remove(filepath.Join(app, "outside")); err != nil {
		t.Fatal(err)
	}
	symlinkOrSkip(t, "current", filepath.Join(app, "outside"))
	if err := os.Remove(filepath.Join(root, "etc", "secret")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "etc", "secret"), "replaced", 0o644)

	if err := restore(osOps{}, dir); err != nil {
		t.Fatal(err)
	}
	assertSameTree(t, before, treeState(t, root, skip))
	assertSameTree(t, outside, treeState(t, elsewhere))
}

func TestLinkAtBackupsIsRefused(t *testing.T) {
	root, backups, paths := backupFixture(t)
	elsewhere := t.TempDir()
	writeFile(t, filepath.Join(elsewhere, "1"), "keep", 0o600)
	mkdirs(t, filepath.Dir(backups))
	symlinkOrSkip(t, elsewhere, backups)
	want := treeState(t, elsewhere)
	if _, err := newBackupRun(osOps{}, root, backups).save(paths); !errors.Is(err, ErrLink) {
		t.Fatalf("save: got %v, want ErrLink", err)
	}
	if err := removeBackups(osOps{}, backups); !errors.Is(err, ErrLink) {
		t.Fatalf("remove: got %v, want ErrLink", err)
	}
	assertSameTree(t, want, treeState(t, elsewhere))
}

func TestFailedRestoreNamesThePathAndKeepsTheBackup(t *testing.T) {
	root, backups, paths := backupFixture(t)
	app := filepath.Join(root, "etc", "app")
	cases := map[string]func(string, string) error{
		"remove":      failAt("removeAll", app),
		"create dir":  failAt("mkdir", filepath.Join(app, "sub")),
		"create file": failAt("writeFile", filepath.Join(app, "sub", "data")),
		"read backup": func(op, p string) error {
			if op == "readFile" && filepath.Base(p) == "3" && strings.HasPrefix(p, backups) {
				return errInjected
			}
			return nil
		},
		"set mode":     failAt("chmod", filepath.Join(app, "conf")),
		"set owner":    failAt("lchown", app),
		"set DACL":     failAt("setSecurity", filepath.Join(app, "conf")),
		"second path":  failAt("writeFile", filepath.Join(root, "etc", "app.env")),
		"missing path": failAt("removeAll", filepath.Join(root, "srv", "new")),
	}
	skip := filepath.Join(root, "state")
	before := treeState(t, root, skip)
	for name, fail := range cases {
		t.Run(name, func(t *testing.T) {
			if name == "set owner" && runtime.GOOS == "windows" {
				t.Skip("Windows keeps no owners")
			}
			if name == "set DACL" && runtime.GOOS != "windows" {
				t.Skip("only Windows keeps a DACL")
			}
			dir, err := newBackupRun(osOps{}, root, backups).save(paths)
			if err != nil {
				t.Fatal(err)
			}
			backup := treeState(t, dir)
			writeFile(t, filepath.Join(app, "conf"), "changed", 0o644)
			mkdirs(t, filepath.Join(root, "srv", "new"))

			err = restore(&faultOps{fail: fail}, dir)
			if !errors.Is(err, errInjected) {
				t.Fatalf("got %v, want the injected failure", err)
			}
			if !strings.Contains(err.Error(), filepath.Join(root, "etc")) && !strings.Contains(err.Error(), filepath.Join(root, "srv")) {
				t.Fatalf("error %q names no path", err)
			}
			assertSameTree(t, backup, treeState(t, dir))
			if err := restore(osOps{}, dir); err != nil {
				t.Fatal(err)
			}
			assertSameTree(t, before, treeState(t, root, skip))
		})
	}
}

func TestRestoreDoesNotCreateAMissingParent(t *testing.T) {
	root, backups, _ := backupFixture(t)
	dir, err := newBackupRun(osOps{}, root, backups).save([]string{hp("etc", "app", "conf")})
	if err != nil {
		t.Fatal(err)
	}
	app := filepath.Join(root, "etc", "app")
	if err := os.RemoveAll(app); err != nil {
		t.Fatal(err)
	}
	err = restore(osOps{}, dir)
	if err == nil || !strings.Contains(err.Error(), filepath.Join(app, "conf")) {
		t.Fatalf("got %v, want an error that names the path", err)
	}
	if _, err := os.Lstat(app); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing parent was created: %v", err)
	}
}

func TestEachRunAndTransitionGetsItsOwnBackup(t *testing.T) {
	root, backups, paths := backupFixture(t)
	first := newBackupRun(osOps{}, root, backups)
	a, err := first.save(paths[:1])
	if err != nil {
		t.Fatal(err)
	}
	b, err := first.save(paths[1:])
	if err != nil {
		t.Fatal(err)
	}
	kept := treeState(t, a)
	c, err := newBackupRun(osOps{}, root, backups).save(paths[:1])
	if err != nil {
		t.Fatal(err)
	}
	if a == b || filepath.Dir(a) != filepath.Dir(b) || filepath.Dir(c) == filepath.Dir(a) {
		t.Fatalf("backup directories %s, %s and %s are not one per transition and run", a, b, c)
	}
	assertSameTree(t, kept, treeState(t, a))

	writeFile(t, filepath.Join(backups, "foreign"), "stays", 0o600)
	if err := removeBackups(osOps{}, backups); err != nil {
		t.Fatal(err)
	}
	names, err := os.ReadDir(backups)
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 1 || names[0].Name() != "foreign" {
		t.Fatalf("backups left %v, want only the foreign entry", names)
	}
	if err := removeBackups(osOps{}, filepath.Join(root, "absent")); err != nil {
		t.Fatalf("missing backups directory: %v", err)
	}
}

func TestRemoveBackupsDoesNotFollowLinks(t *testing.T) {
	root, backups, paths := backupFixture(t)
	if _, err := newBackupRun(osOps{}, root, backups).save(paths); err != nil {
		t.Fatal(err)
	}
	elsewhere := t.TempDir()
	writeFile(t, filepath.Join(elsewhere, "keep"), "keep", 0o600)
	symlinkOrSkip(t, elsewhere, filepath.Join(backups, "7"))
	symlinkOrSkip(t, elsewhere, filepath.Join(backups, "1", "linked"))
	want := treeState(t, elsewhere)
	if err := removeBackups(osOps{}, backups); err != nil {
		t.Fatal(err)
	}
	assertEmpty(t, backups)
	assertSameTree(t, want, treeState(t, elsewhere))
}
