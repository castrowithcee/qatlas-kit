package memfs_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/fsystest"
	"github.com/castrowithcee/qatlas-kit/fsys/memfs"
)

func target(f *memfs.FS) fsystest.Target {
	return fsystest.Target{
		FS: f, Dir: memfs.HomeDir, Link: f.Link, Inode: f.Inode, SetFree: f.SetFree,
		Fill: func(dir string, n int) error {
			names := make([]string, n)
			for i := range names {
				names[i] = fmt.Sprintf("file-%06d", i)
			}
			return f.Fill(dir, names)
		},
	}
}

func TestContract(t *testing.T) {
	fsystest.Run(t, func(*testing.T) fsystest.Target {
		f := memfs.New()
		f.Lacks = map[fsys.Capability]bool{fsys.CanRun: true}
		return target(f)
	})
}

func TestContractWithoutCapabilities(t *testing.T) {
	fsystest.Run(t, func(*testing.T) fsystest.Target {
		f := memfs.New()
		f.Lacks = map[fsys.Capability]bool{fsys.CanRun: true, fsys.CanSpace: true, fsys.CanSymlink: true}
		return target(f)
	})
}

// TestBefore loses the connection in the middle of a change.
func TestBefore(t *testing.T) {
	f := memfs.New()
	path := memfs.HomeDir + "/file"
	if err := f.Create(t.Context(), path, 0o644, strings.NewReader("old")); err != nil {
		t.Fatal(err)
	}
	info, err := f.Stat(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	steps := 0
	f.Before = func(_ context.Context, op fsys.Op, _ string) error {
		if op == fsys.OpReplace {
			steps++
		}
		if steps > 2 {
			return fsys.ErrDisconnected
		}
		return nil
	}
	_, err = f.Replace(t.Context(), path, strings.NewReader(strings.Repeat("x", 1<<20)), info.Version())
	if !errors.Is(err, fsys.ErrDisconnected) || !errors.Is(err, fsys.ErrIncomplete) {
		t.Fatalf("error %v, want a lost connection with incomplete content", err)
	}
	if _, err := f.Stat(t.Context(), path); !errors.Is(err, fsys.ErrDisconnected) {
		t.Fatalf("error %v, want the connection to stay lost", err)
	}
}

func TestCommand(t *testing.T) {
	f := memfs.New()
	cmd := fsys.Command{Args: []string{"git", "status"}}
	if _, err := f.Run(t.Context(), cmd); !errors.Is(err, fsys.ErrNotExist) {
		t.Fatalf("error %v, want no program", err)
	}
	f.Command = func(_ context.Context, c fsys.Command) (int, error) { return len(c.Args), nil }
	if code, err := f.Run(t.Context(), cmd); code != 2 || err != nil {
		t.Fatalf("code %d, %v", code, err)
	}
}

func TestSecurity(t *testing.T) {
	f := memfs.New()
	f.Windows = true
	fsystest.Security(t, target(f))
}
