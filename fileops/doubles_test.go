package fileops

import (
	"context"
	"testing"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/local"
)

func newLocal(t *testing.T) fsys.FS {
	t.Helper()
	files, err := local.New(local.Options{})
	check(t, err)
	return files
}

// asker is a way that asks before a change of what lies in under.
type asker struct {
	fsys.FS
	under string
	ask   func() bool
}

func (a *asker) Allow(_ context.Context, name string) error {
	if inside(name, a.under) && !a.ask() {
		return &fsys.Error{Op: fsys.OpStat, Path: name, Err: fsys.ErrDeclined}
	}
	return nil
}
