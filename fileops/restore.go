package fileops

import (
	"context"
	"errors"
	"path"
	"slices"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/jobs"
	"github.com/castrowithcee/qatlas-kit/trash"
)

// ErrNoOrigin means that the trash does not say where an entry was.
var ErrNoOrigin = errors.New("the trash does not say where it was")

// RestoreSpec says what to take out of the trash.
type RestoreSpec struct {
	Host    string
	Items   []trash.Item
	Connect Connect
	// Ask decides about a name that is taken. Nothing merges here, so Replace counts only for a file over a file. Nil
	// leaves out every entry whose name is taken.
	Ask func(context.Context, Conflict) (Answer, error)
}

// Restoration moves entries from the trash back to where they were, with the folders above them that are missing.
type Restoration struct {
	spec   RestoreSpec
	always map[ConflictKind]Choice
}

// NewRestoration returns the restoration. Run starts it.
func NewRestoration(s RestoreSpec) *Restoration {
	s.Items = slices.Clone(s.Items)
	return &Restoration{spec: s, always: map[ConflictKind]Choice{}}
}

// Run is the Run of a job.
func (r *Restoration) Run(ctx context.Context, p *jobs.Progress) error {
	return eachItem(ctx, p, r.spec.Host, r.spec.Connect, &r.spec.Items, true, r.one)
}

func (r *Restoration) one(ctx context.Context, files fsys.FS, item trash.Item) error {
	if item.From == "" {
		return ErrNoOrigin
	}
	if err := makeFolders(ctx, files, path.Dir(item.From)); err != nil {
		return err
	}
	for n := 1; ; n++ {
		to, over, err := r.place(ctx, files, item)
		if err != nil || to == "" {
			return err
		}
		if err = trash.Restore(ctx, files, item, to, over); !errors.Is(err, fsys.ErrExist) || n == tries {
			return err
		}
	}
}

// place finds the path an entry goes back to, "" where it stays in the trash.
func (r *Restoration) place(ctx context.Context, files fsys.FS, item trash.Item) (to string, over bool, err error) {
	old, err := standing(ctx, files, item.From)
	if err != nil || old == nil {
		return item.From, false, err
	}
	if r.spec.Ask == nil {
		return "", false, &fsys.Error{Op: fsys.OpRename, Path: item.From, Kind: fsys.ErrExist}
	}
	c := Conflict{Kind: conflictOf(*old, item.State), Host: r.spec.Host, Path: item.From, Old: *old, New: item.State}
	choice, known := r.always[c.Kind]
	if !known {
		a, err := r.spec.Ask(ctx, c)
		if err != nil {
			return "", false, err
		}
		if choice = a.Choice; a.All {
			r.always[c.Kind] = choice
		}
	}
	switch {
	case choice == KeepBoth:
		to, err := freePath(ctx, files, item.From, item.State.Mode.IsDir())
		return to, false, err
	case choice == Replace && c.Kind == FileOverFile:
		return item.From, true, nil
	}
	return "", false, nil
}

// makeFolders makes dir with the folders above it that are missing.
func makeFolders(ctx context.Context, files fsys.FS, dir string) error {
	_, err := files.Stat(ctx, dir)
	if !errors.Is(err, fsys.ErrNotExist) || dir == "/" {
		return err
	}
	if err := makeFolders(ctx, files, path.Dir(dir)); err != nil {
		return err
	}
	if err := files.Mkdir(ctx, dir, 0o777); !errors.Is(err, fsys.ErrExist) {
		return err
	}
	return nil
}
