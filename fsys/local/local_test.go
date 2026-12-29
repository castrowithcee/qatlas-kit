package local

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/fsystest"
)

func TestContract(t *testing.T) {
	// Commands start in the home directory, which must not be the real one.
	for _, name := range []string{"HOME", "USERPROFILE"} {
		t.Setenv(name, t.TempDir())
	}
	fsystest.Run(t, func(t *testing.T) fsystest.Target {
		f := newFS(t)
		return fsystest.Target{
			FS: f, Dir: fsys.ParsePath(t.TempDir()), Root: os.Geteuid() == 0, UTF8Only: runtime.GOOS == "darwin",
			Link:  func(from, to string) error { return os.Link(fsys.Native("", from), fsys.Native("", to)) },
			Inode: func(name string) (uint64, error) { return inode(fsys.Native("", name)) },
			Fill:  func(dir string, n int) error { return fill(fsys.Native("", dir), n) }, SetFree: f.setFree,
		}
	})
}

func fill(dir string, n int) error {
	for i := range n {
		f, err := os.Create(fmt.Sprintf("%s/file-%06d", dir, i))
		if err != nil {
			return err
		}
		if err := f.Close(); err != nil {
			return err
		}
	}
	return nil
}

// setFree makes writes fail like a disk with room for n more bytes, the last one after a part of its bytes.
func (f *FS) setFree(n int64) {
	var left atomic.Int64
	left.Store(n)
	f.write = func(h *os.File, p []byte, off int64) (int, error) {
		if room := left.Add(-int64(len(p))) + int64(len(p)); room < int64(len(p)) {
			m, _ := h.WriteAt(p[:max(0, room)], off)
			return m, &os.PathError{Op: "write", Path: h.Name(), Err: syscall.ENOSPC}
		}
		return h.WriteAt(p, off)
	}
}

// TestRenameCase changes only the case of a name; on a file system that ignores case both names are one entry.
func TestRenameCase(t *testing.T) {
	dir := fsys.ParsePath(t.TempDir())
	f := newFS(t)
	if err := f.Create(t.Context(), dir+"/name", 0o644, strings.NewReader("x")); err != nil {
		t.Fatal(err)
	}
	if err := f.Rename(t.Context(), dir+"/name", dir+"/NAME"); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(fsys.Native("", dir))
	if err != nil || len(entries) != 1 || entries[0].Name() != "NAME" {
		t.Fatalf("entries %v, %v", entries, err)
	}
}
