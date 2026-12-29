package fileops

import (
	"context"
	"io"
	"io/fs"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/memfs"
	"github.com/castrowithcee/qatlas-kit/jobs"
)

// watched notes which operation its calls belong to.
type watched struct {
	*memfs.FS
	t          *testing.T
	mu         sync.Mutex
	operations map[*fsys.Operation]bool
}

func (w *watched) note(ctx context.Context, quiet bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.operations[fsys.OperationOf(ctx)] = true
	if fsys.IsQuiet(ctx) != quiet {
		w.t.Errorf("quiet is %v, want %v", !quiet, quiet)
	}
}

func (w *watched) Create(ctx context.Context, name string, perm fs.FileMode, content io.Reader) error {
	w.note(ctx, false)
	return w.FS.Create(ctx, name, perm, content)
}

func (w *watched) Chmod(ctx context.Context, name string, mode fs.FileMode) error {
	w.note(ctx, true)
	return w.FS.Chmod(ctx, name, mode)
}

// TestTransferIsOneOperation keeps a copy from asking for more rights again and again, and for a mere owner or mode.
func TestTransferIsOneOperation(t *testing.T) {
	w := &watched{FS: memfs.New(), t: t, operations: map[*fsys.Operation]bool{}}
	tree(t, w.FS, "/home/user/from", map[string]string{"a": "1", "b": "2", "c/d": "3"})
	tree(t, w.FS, "/home/user/to", nil)
	job := NewTransfer(TransferSpec{Paths: []string{"/home/user/from"}, Dir: "/home/user/to", Journal: &Journal{},
		Connect: func(context.Context, string) (fsys.FS, error) { return w, nil }})
	check(t, job.Run(t.Context(), &jobs.Progress{}))
	if len(w.operations) != 1 || w.operations[nil] {
		t.Errorf("%d operations, want one", len(w.operations))
	}
}
