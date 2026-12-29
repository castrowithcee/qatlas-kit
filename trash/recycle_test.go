package trash_test

import (
	"encoding/binary"
	"errors"
	"io/fs"
	"path"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/memfs"
	"github.com/castrowithcee/qatlas-kit/fsys/recyclebin"
	"github.com/castrowithcee/qatlas-kit/trash"
)

const (
	binC = "/C:/$Recycle.Bin/S-1-5-21-7"
	binE = "/C:/mnt/disk/$Recycle.Bin/S-1-5-21-7"
)

// winDevice is a device with a Recycle Bin of 1000 bytes on C: and on the volume in C:\mnt\disk, and drives without one.
func winDevice(t *testing.T) (*memfs.FS, trash.Bins) {
	t.Helper()
	f := memfs.New()
	f.Windows = true
	for _, dir := range []string{"/C:", "/C:/data", "/C:/mnt", "/C:/mnt/disk", "/E:", "/F:"} {
		must(t, f.Mkdir(t.Context(), dir, 0o755))
	}
	bins := trash.Bins{List: []recyclebin.Bin{{Top: "/C:", Dir: binC, Limit: 1000}, {Top: "/C:/mnt/disk", Dir: binE, Limit: 1000}}}
	bins.Find = func(dir string) (recyclebin.Bin, error) {
		switch {
		case strings.HasPrefix(dir, "/E:"):
			return recyclebin.Bin{}, recyclebin.ErrNone
		case strings.HasPrefix(dir, "/F:"):
			return recyclebin.Bin{}, recyclebin.ErrOff
		case strings.HasPrefix(dir, "/C:/mnt/disk"):
			return bins.List[1], nil
		}
		return bins.List[0], nil
	}
	bins.Make = func(b recyclebin.Bin) error {
		for _, dir := range []string{path.Dir(b.Dir), b.Dir} {
			if err := f.Mkdir(t.Context(), dir, 0o755); err != nil && !errors.Is(err, fsys.ErrExist) {
				return err
			}
		}
		return nil
	}
	return f, bins
}

func put(t *testing.T, f fsys.FS, name, text string) {
	t.Helper()
	must(t, f.Create(t.Context(), name, 0o644, strings.NewReader(text)))
}

func TestRecycleAndRestore(t *testing.T) {
	f, bins := winDevice(t)
	ctx, bin := t.Context(), trash.OpenBins(f, bins)
	must(t, f.Mkdir(ctx, "/C:/data/Grüße", 0o755))
	put(t, f, "/C:/data/Grüße/a", "12345")
	put(t, f, "/C:/mnt/disk/b.txt", "b")
	for _, name := range []string{"/C:/data/Grüße", "/C:/mnt/disk/b.txt"} {
		item, err := bin.Put(ctx, name)
		must(t, err)
		if _, err := f.Lstat(ctx, name); !errors.Is(err, fsys.ErrNotExist) || item.From != name {
			t.Errorf("%s: %v, %+v", name, err, item)
		}
	}
	items, err := bin.List(ctx)
	must(t, err)
	if len(items) != 2 {
		t.Fatalf("got %+v", items)
	}
	for _, item := range items {
		if ending := path.Ext(item.From); path.Ext(item.Path) != ending || time.Since(item.Deleted).Abs() > time.Minute {
			t.Errorf("got %+v", item)
		}
		must(t, trash.Restore(ctx, f, item, item.From, false))
	}
	if got := content(t, f, "/C:/data/Grüße/a") + content(t, f, "/C:/mnt/disk/b.txt"); got != "12345b" {
		t.Errorf("got %q", got)
	}
}

// TestRecycleTakesANameTwice also deletes for good, which leaves nothing in the Recycle Bins.
func TestRecycleTakesANameTwice(t *testing.T) {
	f, bins := winDevice(t)
	ctx, bin := t.Context(), trash.OpenBins(f, bins)
	for _, text := range []string{"first", "second"} {
		put(t, f, "/C:/data/same.txt", text)
		_, err := bin.Put(ctx, "/C:/data/same.txt")
		must(t, err)
	}
	items, err := bin.List(ctx)
	must(t, err)
	if len(items) != 2 {
		t.Fatalf("got %+v", items)
	}
	put(t, f, "/C:/data/same.txt", "new")
	if err := trash.Restore(ctx, f, items[0], items[0].From, false); !errors.Is(err, fsys.ErrExist) {
		t.Errorf("a taken name gives %v", err)
	}
	for _, item := range items {
		must(t, trash.Delete(ctx, f, item))
	}
	if left, err := fsys.Entries(ctx, f, binC); err != nil || len(left) != 0 {
		t.Errorf("left %v, %v", left, err)
	}
}

// TestRecycleRefuses leaves every entry where it is, so that the person is asked before one goes for good.
func TestRecycleRefuses(t *testing.T) {
	f, bins := winDevice(t)
	ctx, bin := t.Context(), trash.OpenBins(f, bins)
	must(t, f.Mkdir(ctx, "/C:/data/big", 0o755))
	put(t, f, "/C:/data/big/a", strings.Repeat("x", 600))
	put(t, f, "/C:/data/big/b", strings.Repeat("x", 401))
	put(t, f, "/E:/a", "a")
	put(t, f, "/F:/a", "a")
	must(t, bins.Make(bins.List[0]))
	put(t, f, binC+"/$Rstray", "a")
	for name, want := range map[string]error{"/C:/data/big": trash.ErrTooLarge, "/E:/a": trash.ErrFileSystem, "/F:/a": trash.ErrOff,
		"/C:": trash.ErrInTrash, "/C:/$recycle.bin": trash.ErrInTrash, binC + "/$Rstray": trash.ErrInTrash} {
		if name == "/C:/$recycle.bin" {
			name = path.Dir(binC)
		}
		if _, err := bin.Put(ctx, name); !errors.Is(err, want) || !errors.Is(err, trash.ErrNone) {
			t.Errorf("%s: %v, want %v", name, err, want)
		}
		if _, err := f.Lstat(ctx, name); err != nil {
			t.Error(err)
		}
	}
	bins.Make = func(recyclebin.Bin) error { return recyclebin.ErrForeign }
	if _, err := trash.OpenBins(f, bins).Put(ctx, "/C:/data/big/a"); !errors.Is(err, trash.ErrForeign) || !errors.Is(err, trash.ErrNone) {
		t.Errorf("a foreign one gives %v", err)
	}
	if left, _ := fsys.Entries(ctx, f, binC); len(left) != 1 {
		t.Errorf("left %v", left)
	}
}

// explorerInfo is the information as the Explorer writes it.
func explorerInfo(version uint64, old string) string {
	out := binary.LittleEndian.AppendUint64(nil, version)
	out = binary.LittleEndian.AppendUint64(out, 5)
	out = binary.LittleEndian.AppendUint64(out, 133485408000000000) // 2024-01-01 00:00 UTC
	units := append(utf16.Encode([]rune(old)), 0)
	if version == 2 {
		out = binary.LittleEndian.AppendUint32(out, uint32(len(units)))
	} else {
		units = append(units, make([]uint16, 260-len(units))...)
	}
	for _, unit := range units {
		out = binary.LittleEndian.AppendUint16(out, unit)
	}
	return string(out)
}

func TestReadsTheExplorer(t *testing.T) {
	f, bins := winDevice(t)
	for _, b := range bins.List {
		must(t, bins.Make(b))
	}
	want := map[string]string{}
	for i, c := range []struct{ dir, info, from string }{
		{binC, explorerInfo(2, `C:\data\日本 1.txt`), "/C:/data/日本 1.txt"},
		{binC, explorerInfo(1, `C:\old`), "/C:/old"},
		{binC, explorerInfo(2, `D:\data\a`), "/C:/data/a"}, // the drive had another letter
		{binE, explorerInfo(2, `C:\mnt\disk\b`), "/C:/mnt/disk/b"},
		{binE, explorerInfo(2, `C:\Windows\b`), ""},
		{binC, explorerInfo(2, `C:\data\..\..\x`), ""},
		{binC, explorerInfo(2, `\\server\share\x`), ""},
		{binC, explorerInfo(2, ""), ""},
	} {
		name := string(rune('A' + i))
		put(t, f, c.dir+"/$R"+name, name)
		put(t, f, c.dir+"/$I"+name, c.info)
		want[c.dir+"/$R"+name] = c.from
	}
	for name, text := range map[string]string{"$Rlone": "x", "$Igone": explorerInfo(2, `C:\gone`), "desktop.ini": "x", "$Rbad": "x", "$Ibad": "short", "$Rnew": "x",
		"$Inew": explorerInfo(3, `C:\new`)} {
		put(t, f, binC+"/"+name, text)
	}
	items, err := trash.OpenBins(f, bins).List(t.Context())
	must(t, err)
	if len(items) != len(want) {
		t.Errorf("%d items, want %d", len(items), len(want))
	}
	for _, item := range items {
		if from, ok := want[item.Path]; !ok || item.From != from || !item.Deleted.Equal(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)) {
			t.Errorf("got %+v, want %q", item, from)
		}
	}
	if info, err := f.Lstat(t.Context(), binC); err != nil || info.Mode&fs.ModeDir == 0 {
		t.Error(err)
	}
}
