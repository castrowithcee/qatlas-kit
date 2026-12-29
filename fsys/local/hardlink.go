package local

import (
	"context"
	"os"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// Link makes name a hard link to the file from. It never replaces anything: that is ErrExist. fsys.FS leaves it out,
// because the ways to other hosts do not all have it.
func (f *FS) Link(ctx context.Context, from, name string) error {
	return do(ctx, fsys.OpHardLink, name, nativeNew, func(at string) error {
		source, err := native(from)
		if err != nil {
			return fail(fsys.OpHardLink, from, err)
		}
		return os.Link(source, at)
	})
}

// SameFile reports whether a and b lead to one file, following symlinks.
func (f *FS) SameFile(ctx context.Context, a, b string) (bool, error) {
	var found [2]os.FileInfo
	for i, name := range []string{a, b} {
		err := do(ctx, fsys.OpStat, name, native, func(at string) (err error) {
			found[i], err = os.Stat(at)
			return err
		})
		if err != nil {
			return false, err
		}
	}
	return os.SameFile(found[0], found[1]), nil
}
