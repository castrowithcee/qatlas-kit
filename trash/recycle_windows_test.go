package trash_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/recyclebin"
	"github.com/castrowithcee/qatlas-kit/trash"
)

// recycled is a folder of the test whose entries go to the real Recycle Bin, which Windows cannot put elsewhere. Only the
// runners of the CI do that, and what comes from this folder leaves the Recycle Bin again.
func recycled(t *testing.T) (fsys.FS, *trash.Trash, string) {
	t.Helper()
	if os.Getenv("GITHUB_ACTIONS") != "true" {
		t.Skip("it would use the Recycle Bin of this device")
	}
	f := device(t)
	// The folder for temporary files may have a short name, and the Explorer writes the long one.
	long, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	dir := fsys.ParsePath(long)
	bin := open(t, f)
	t.Cleanup(func() {
		for _, item := range below(t, bin, dir) {
			if err := trash.Delete(context.Background(), f, item); err != nil {
				t.Error(err)
			}
		}
	})
	return f, bin, dir
}

// below are the items that come from dir.
func below(t *testing.T, bin *trash.Trash, dir string) []trash.Item {
	t.Helper()
	items, err := bin.List(context.Background()) // also after the end of the test
	must(t, err)
	var out []trash.Item
	for _, item := range items {
		if strings.HasPrefix(item.From, dir+"/") {
			out = append(out, item)
		}
	}
	return out
}

// explorer runs a script of PowerShell with at as $args[0].
func explorer(t *testing.T, script, at string) string {
	t.Helper()
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command",
		"& { $ErrorActionPreference = 'Stop'; [Console]::OutputEncoding = [Text.Encoding]::UTF8; "+script+" } '"+at+"'")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	return string(out)
}

const (
	// shellItems prints where each entry of the Recycle Bin lies and came from, as the Explorer knows it.
	shellItems = `(New-Object -ComObject Shell.Application).Namespace(10).Items() | ForEach-Object { $_.Path + '|' + $_.ExtendedProperty('System.Recycle.DeletedFrom') }`
	// shellRestore lets the Explorer restore the entry that lies at a path.
	shellRestore = `$at = $args[0]; (New-Object -ComObject Shell.Application).Namespace(10).Items() | Where-Object { $_.Path -eq $at } | ForEach-Object { $_.InvokeVerb('undelete') }; Start-Sleep -Seconds 2`
	shellDelete  = `Add-Type -AssemblyName Microsoft.VisualBasic; [Microsoft.VisualBasic.FileIO.FileSystem]::DeleteFile($args[0], 'OnlyErrorDialogs', 'SendToRecycleBin')`
)

func TestRecycleBinOfWindows(t *testing.T) {
	f, bin, dir := recycled(t)
	ctx := t.Context()
	names := []string{"with space.txt", "Grüße", ".hidden", "日本.tar.gz", strings.Repeat("x", 200) + ".txt"}
	for _, name := range names {
		for range 2 {
			put(t, f, path.Join(dir, name), name)
			_, err := bin.Put(ctx, path.Join(dir, name))
			must(t, err)
		}
	}
	must(t, f.Mkdir(ctx, path.Join(dir, "folder"), 0o755))
	must(t, f.Mkdir(ctx, path.Join(dir, "folder/sub"), 0o755))
	put(t, f, path.Join(dir, "folder/sub/file"), "deep")
	folder, err := bin.Put(ctx, path.Join(dir, "folder"))
	must(t, err)

	items := below(t, bin, dir)
	if len(items) != 2*len(names)+1 {
		t.Fatalf("%d items: %+v", len(items), items)
	}
	// Windows names its folder $RECYCLE.BIN on some volumes.
	shown := strings.ToLower(explorer(t, shellItems, ""))
	for _, item := range items {
		if want := fsys.Native("", item.Path) + "|" + fsys.Native("", path.Dir(item.From)); !strings.Contains(shown, strings.ToLower(want)) {
			t.Errorf("the Explorer does not show %q:\n%s", want, shown)
		}
	}

	must(t, trash.Restore(ctx, f, folder, folder.From, false))
	if got := content(t, f, path.Join(dir, "folder/sub/file")); got != "deep" {
		t.Errorf("got %q", got)
	}
	back := map[string]bool{}
	for _, item := range below(t, bin, dir) {
		err := trash.Restore(ctx, f, item, item.From, false)
		if back[item.From] != errors.Is(err, fsys.ErrExist) || !back[item.From] && err != nil {
			t.Errorf("%s: %v", item.From, err)
		}
		back[item.From] = true
		if got := content(t, f, item.From); got != path.Base(item.From) {
			t.Errorf("%s holds %q", item.From, got)
		}
	}
}

func TestSharesTheRecycleBinWithTheExplorer(t *testing.T) {
	f, bin, dir := recycled(t)
	theirs, ours := path.Join(dir, "theirs.txt"), path.Join(dir, "ours.txt")
	put(t, f, theirs, "theirs")
	explorer(t, shellDelete, fsys.Native("", theirs))
	items := below(t, bin, dir)
	if len(items) != 1 || items[0].From != theirs {
		t.Fatalf("got %+v", items)
	}
	must(t, trash.Restore(t.Context(), f, items[0], theirs, false))
	if got := content(t, f, theirs); got != "theirs" {
		t.Errorf("got %q", got)
	}

	put(t, f, ours, "ours")
	item, err := bin.Put(t.Context(), ours)
	must(t, err)
	explorer(t, shellRestore, fsys.Native("", item.Path))
	if got := content(t, f, ours); got != "ours" {
		t.Errorf("got %q", got)
	}
}

// TestRecycleBinRefuses keeps what Windows would delete for good without a question.
func TestRecycleBinRefuses(t *testing.T) {
	f, bin, dir := recycled(t)
	where, err := recyclebin.Of(dir)
	must(t, err)
	big, err := os.Create(fsys.Native("", path.Join(dir, "big")))
	must(t, err)
	// Without this the file takes the room of the whole limit.
	var n uint32
	must(t, windows.DeviceIoControl(windows.Handle(big.Fd()), windows.FSCTL_SET_SPARSE, nil, 0, nil, 0, &n, nil))
	must(t, big.Truncate(where.Limit+1))
	must(t, big.Close())
	put(t, f, path.Join(dir, "small"), "x")
	volume, rest, _ := fsys.Volume(dir)
	shared := fsys.ParsePath(`\\localhost\`+volume[:1]+`$`) + rest
	for name, want := range map[string]error{path.Join(dir, "big"): trash.ErrTooLarge, shared + "/small": trash.ErrFileSystem} {
		if _, err := bin.Put(t.Context(), name); !errors.Is(err, want) || !errors.Is(err, trash.ErrNone) {
			t.Errorf("%s: %v, want %v", name, err, want)
		}
		if _, err := f.Lstat(t.Context(), name); err != nil {
			t.Error(err)
		}
	}
}

// TestMakesARecycleBin makes one in a folder that stands for a volume.
func TestMakesARecycleBin(t *testing.T) {
	_, _, dir := recycled(t)
	where, err := recyclebin.Of(dir)
	must(t, err)
	b := recyclebin.Bin{Top: dir, Dir: path.Join(dir, "$Recycle.Bin", path.Base(where.Dir))}
	if err := b.Check(); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a missing one gives %v", err)
	}
	for range 2 {
		must(t, b.Make())
	}
	must(t, b.Check())
	if _, err := os.Stat(fsys.Native("", path.Join(b.Dir, "desktop.ini"))); err != nil {
		t.Error(err)
	}
}
