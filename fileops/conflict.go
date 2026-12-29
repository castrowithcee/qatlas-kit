package fileops

import (
	"context"
	"errors"
	"path"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// ConflictKind says what stands in the way of what.
type ConflictKind uint8

// The kinds of conflict.
const (
	// FileOverFile has something that is no folder on both sides.
	FileOverFile ConflictKind = iota
	// FolderOverFolder can merge the two, which the choice Replace does.
	FolderOverFolder
	// Mixed has a folder on one side only. It cannot replace.
	Mixed
)

// Conflict is a name at the destination that is taken.
type Conflict struct {
	Kind ConflictKind
	// Host and Path are where the name is taken.
	Host, Path string
	// Old stands there and New would go there.
	Old, New fsys.Info
}

// Choice decides a conflict.
type Choice uint8

// The choices.
const (
	// Skip leaves the new entry out.
	Skip Choice = iota
	// KeepBoth gives the new entry another name.
	KeepBoth
	// Replace puts the new file in place of the old one, or merges two folders.
	Replace
)

// Answer is a Choice. All takes it for every further conflict of the same kind.
type Answer struct {
	Choice Choice
	All    bool
}

func conflictOf(old, new fsys.Info) ConflictKind {
	switch {
	case old.Mode.IsDir() && new.Mode.IsDir():
		return FolderOverFolder
	case old.Mode.IsDir() || new.Mode.IsDir():
		return Mixed
	}
	return FileOverFile
}

// tries is how often the name of one entry may be taken by another program right before it goes there.
const tries = 5

// decide finds the place of it in its folder, where old has its name, nil for nothing. Without a place ok is false.
func (r *run) decide(it *item, old *fsys.Info) (ok bool, err error) {
	it.over = nil
	if it.apart {
		it.dst, err = freePath(r.ctx, r.to, path.Join(it.dir, it.name()), it.info.Mode.IsDir())
		return err == nil, err
	}
	it.dst = path.Join(it.dir, it.name())
	if old == nil {
		return true, nil
	}
	c := Conflict{Kind: conflictOf(*old, it.info), Host: r.spec.ToHost, Path: it.dst, Old: *old, New: it.info}
	choice, err := r.choose(c)
	if err != nil {
		return false, err
	}
	switch {
	case choice == Replace && c.Kind != Mixed:
		it.over = old
		return true, nil
	case choice == KeepBoth:
		it.apart = true
		return r.decide(it, nil)
	}
	return false, nil
}

func (r *run) choose(c Conflict) (Choice, error) {
	r.asking.Lock()
	defer r.asking.Unlock()
	if choice, ok := r.always[c.Kind]; ok {
		return choice, nil
	}
	if err := r.ctx.Err(); err != nil {
		return Skip, err
	}
	a, err := r.spec.Ask(r.ctx, c)
	if err != nil {
		r.abort(err)
		return Skip, err
	}
	if a.All {
		r.always[c.Kind] = a.Choice
	}
	return a.Choice, nil
}

// freePath is a path beside at that nothing has yet, with a name close to it.
func freePath(ctx context.Context, files fsys.FS, at string, folder bool) (string, error) {
	dir, name := path.Split(at)
	for n := 2; ; n++ {
		at := path.Join(dir, numbered(name, n, folder))
		old, err := standing(ctx, files, at)
		if err != nil || old == nil {
			return at, err
		}
	}
}

// PutFolder gives the folder at from the path at, or where that is taken, one beside it with a number. It returns where
// the folder is then.
func PutFolder(ctx context.Context, files fsys.FS, from, at string) (string, error) {
	for n := 1; ; n++ {
		to := at
		old, err := standing(ctx, files, at)
		if err == nil && old != nil {
			to, err = freePath(ctx, files, at, true)
		}
		if err == nil {
			err = files.Rename(ctx, from, to)
		}
		if err == nil {
			return to, nil
		}
		if !errors.Is(err, fsys.ErrExist) || n == tries {
			return "", err
		}
	}
}

// standing is what has a path, nil for nothing.
func standing(ctx context.Context, files fsys.FS, at string) (*fsys.Info, error) {
	info, err := files.Lstat(ctx, at)
	switch {
	case errors.Is(err, fsys.ErrNotExist):
		return nil, nil
	case err != nil:
		return nil, err
	}
	return &info, nil
}

// settle finds the place of it and calls put, again where another program takes the place first. It returns false
// where the entry stays out.
func (r *run) settle(it *item, old *fsys.Info, put func() error) (bool, error) {
	for n := 1; ; n++ {
		if !it.decided {
			if ok, err := r.decide(it, old); !ok {
				return false, err
			}
			it.decided = true
		}
		err := put()
		if !errors.Is(err, fsys.ErrExist) || n == tries {
			return err == nil, err
		}
		it.decided = false
		if old, err = standing(r.ctx, r.to, path.Join(it.dir, it.name())); err != nil {
			return false, err
		}
	}
}

// unchanged makes sure that what it goes over is still what the person decided about.
func (r *run) unchanged(it *item) error {
	now, err := r.to.Lstat(r.ctx, it.dst)
	if err != nil {
		return err
	}
	if now.Mode.Type() != it.over.Mode.Type() || !now.Version().Same(it.over.Version()) {
		return &fsys.Error{Op: fsys.OpRename, Path: it.dst, Kind: fsys.ErrExist}
	}
	return nil
}
