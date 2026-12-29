package trash

import (
	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/recyclebin"
)

// Bins are the Recycle Bins of a test, by the root of their volume.
type Bins struct {
	// Find returns the Recycle Bin for the entries of a folder.
	Find func(dir string) (recyclebin.Bin, error)
	List []recyclebin.Bin
	Make func(recyclebin.Bin) error
}

func (b Bins) all() ([]recyclebin.Bin, error)        { return b.List, nil }
func (b Bins) of(dir string) (recyclebin.Bin, error) { return b.Find(dir) }
func (b Bins) check(recyclebin.Bin) error            { return nil }
func (b Bins) make(bin recyclebin.Bin) error         { return b.Make(bin) }

// OpenBins is Open for a device with Windows and these Recycle Bins.
func OpenBins(files fsys.FS, b Bins) *Trash { return &Trash{files: files, recycler: b} }

// KeepToHome leaves the trashes of other file systems out, so that a test never sees one of this device.
func (t *Trash) KeepToHome() { t.tops = func() ([]string, error) { return nil, nil } }
