package fileops

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/memfs"
	"github.com/castrowithcee/qatlas-kit/trash"
)

// closed is a host where nobody may move or delete anything. Where more is not nil, it is why there are no more rights.
type closed struct {
	*memfs.FS
	// windows makes it one with Windows, though files keep their owners.
	windows bool
	more    error
	// changed are the calls for a change that did not keep to the rights of the user.
	changed []string
}

func (c *closed) Can(what fsys.Capability) bool {
	return what == fsys.CanRoot && c.more == nil || what == fsys.WindowsNames && c.windows || c.FS.Can(what)
}

func (c *closed) Lstat(ctx context.Context, name string) (fsys.Info, error) {
	if fsys.WithRoot(ctx) && c.more != nil {
		return fsys.Info{}, &fsys.Error{Op: fsys.OpLstat, Path: name, Kind: fsys.ErrPermission, Err: c.more}
	}
	return c.FS.Lstat(ctx, name)
}

func (c *closed) Rename(ctx context.Context, from, _ string) error {
	if !fsys.WithOwnRights(ctx) {
		c.changed = append(c.changed, from)
	}
	return &fsys.Error{Op: fsys.OpRename, Path: from, Kind: fsys.ErrPermission}
}

// TestNoTrashForAdministrators leaves the trash of the user alone where only administrator rights would do.
func TestNoTrashForAdministrators(t *testing.T) {
	const name = memfs.HomeDir + "/file"
	noWindow := errors.New("there is no window")
	for title, c := range map[string]struct{ more, want error }{
		"rights to ask for": {nil, trash.ErrAdmin},
		"none to get":       {noWindow, noWindow},
	} {
		t.Run(title, func(t *testing.T) {
			f := &closed{FS: memfs.New(), more: c.more}
			check(t, f.Create(t.Context(), name, 0o600, strings.NewReader("text")))
			// The trash is that of another system, since a test must not reach a real Recycle Bin.
			b := &bins{files: f}
			var err error
			b.user, err = trash.Open(t.Context(), f, false)
			check(t, err)
			f.windows = true
			_, err = b.put(t.Context(), name)
			if !errors.Is(err, c.want) || errors.Is(err, trash.ErrNone) != (c.more == nil) {
				t.Errorf("got %v, want %v", err, c.want)
			}
			if _, err := f.FS.Lstat(t.Context(), name); err != nil {
				t.Errorf("the file is gone: %v", err)
			}
			if len(f.changed) > 0 {
				t.Errorf("more rights were wanted for %v", f.changed)
			}
		})
	}
}

// TestTrashOnWindowsKeepsToTheUser lets no entry leave the Recycle Bin, or go from there, with administrator rights.
func TestTrashOnWindowsKeepsToTheUser(t *testing.T) {
	f := &closed{FS: memfs.New(), windows: true}
	item := trash.Item{Path: memfs.HomeDir + "/$R", From: memfs.HomeDir + "/file"}
	if err := trash.Restore(t.Context(), f, item, item.From, false); !errors.Is(err, fsys.ErrPermission) || len(f.changed) > 0 {
		t.Errorf("got %v, and more rights were wanted for %v", err, f.changed)
	}
}
