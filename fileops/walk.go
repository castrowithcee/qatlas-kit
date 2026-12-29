package fileops

import (
	"context"
	"errors"
	"path"
	"slices"
	"sync"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// list fills the kids of a folder. Those an earlier run knows keep what it decided.
func (r *run) list(it *item) error {
	found, err := fsys.Entries(r.ctx, r.from, it.src)
	if err != nil {
		return err
	}
	for _, kid := range it.kids {
		name := path.Base(kid.src)
		if info, ok := found[name]; ok && kid.state == itemOpen {
			kid.info = info
		}
		delete(found, name)
	}
	for name, info := range found {
		it.kids = append(it.kids, &item{src: path.Join(it.src, name), info: info, archive: it.archive})
	}
	slices.SortFunc(it.kids, func(a, b *item) int {
		if a.src < b.src {
			return -1
		}
		return 1
	})
	it.listed = true
	return nil
}

// each calls do for every item, some at once.
func each[T any](items []T, do func(T)) {
	var workers sync.WaitGroup
	next := make(chan T)
	for range min(parallel, len(items)) {
		workers.Go(func() {
			for it := range next {
				do(it)
			}
		})
	}
	for _, it := range items {
		next <- it
	}
	close(next)
	workers.Wait()
}

// rename moves entries within a host without copying and returns those that lie on another file system than their
// destination.
func (r *run) rename(open []*item) (rest []*item) {
	for _, it := range open {
		old, err := r.standingFor(it)
		if err != nil {
			r.fail(it.src, err)
			continue
		}
		rest = append(rest, r.renameOne(it, old)...)
	}
	return rest
}

// standingFor is what has the name of a chosen entry at the destination.
func (r *run) standingFor(it *item) (*fsys.Info, error) {
	if it.decided || it.apart {
		return nil, nil
	}
	return standing(r.ctx, r.to, path.Join(it.dir, it.name()))
}

func (r *run) renameOne(it *item, old *fsys.Info) (rest []*item) {
	if r.ctx.Err() != nil || it.state != itemOpen {
		return nil
	}
	r.progress.Work(it.src)
	ok, err := r.settle(it, old, func() error {
		switch {
		case it.over == nil:
			return r.from.Rename(r.ctx, it.src, it.dst)
		case it.merging():
			return nil
		}
		if err := r.unchanged(it); err != nil {
			return err
		}
		return r.from.RenameOver(r.ctx, it.src, it.dst)
	})
	switch {
	case errors.Is(err, fsys.ErrUnsupported):
		return []*item{it}
	case err != nil:
		r.fail(it.src, err)
	case !ok:
		it.state = itemSkipped
	case it.merging():
		return r.renameInto(it)
	default:
		r.progress.Plan(1, 0)
		r.progress.File()
		it.state, it.whole, it.gone, it.after = itemDone, true, true, it.info
		it.after.Name = path.Base(it.dst)
	}
	return nil
}

// renameInto moves what a folder holds into one that is there.
func (r *run) renameInto(it *item) (rest []*item) {
	taken, err := fsys.Entries(r.ctx, r.to, it.dst)
	if err == nil {
		err = r.list(it)
	}
	if err != nil {
		r.fail(it.src, err)
		return nil
	}
	if !slices.Contains(r.emptied, it) {
		r.emptied = append(r.emptied, it)
	}
	for _, kid := range it.kids {
		kid.dir = it.dst
		rest = append(rest, r.renameOne(kid, lookup(taken, kid))...)
	}
	return rest
}

func lookup(taken map[string]fsys.Info, it *item) *fsys.Info {
	if info, ok := taken[path.Base(it.src)]; ok {
		return &info
	}
	return nil
}

// scan reads the trees below items, so that nothing that is written later counts as a source.
func (r *run) scan(items []*item) {
	var folders sync.WaitGroup
	room := make(chan struct{}, parallel)
	var visit func(*item)
	visit = func(it *item) {
		switch {
		case it.state != itemOpen:
			return
		case !it.info.Mode.IsDir():
			r.progress.Plan(1, size(it))
			return
		}
		folders.Go(func() {
			if !it.listed {
				room <- struct{}{}
				err := r.ctx.Err()
				if err == nil {
					err = r.list(it)
				}
				<-room
				if err != nil {
					r.fail(it.src, err)
				}
			}
			for _, kid := range it.kids {
				visit(kid)
			}
		})
	}
	for _, it := range items {
		visit(it)
	}
	folders.Wait()
}

func size(it *item) int64 {
	if it.info.Mode.IsRegular() {
		return it.info.Size
	}
	return 0
}

// found is a file with what has its name at the destination.
type found struct {
	*item
	old *fsys.Info
}

// place makes the folders one after the other and copies the files meanwhile.
func (r *run) place(open []*item) {
	var workers sync.WaitGroup
	files := make(chan found)
	for range parallel {
		workers.Go(func() {
			for f := range files {
				r.placeFile(f.item, f.old)
			}
		})
	}
	for _, it := range open {
		old, err := r.standingFor(it)
		if err != nil {
			r.fail(it.src, err)
			continue
		}
		r.walk(it, old, files)
	}
	r.unpack(files)
	close(files)
	workers.Wait()
}

// enter lets the user write into a folder of an earlier run.
func (r *run) enter(dir string) error {
	if !r.to.Can(fsys.CanRights) {
		return nil
	}
	return r.to.Chmod(r.ctx, dir, 0o700)
}

func (r *run) makeFolder(it *item) error {
	if it.merging() {
		return nil
	}
	err := fsys.CheckName(r.to, fsys.OpMkdir, it.dst)
	if err == nil {
		// Nobody else looks in before the folder has its own rights.
		err = r.to.Mkdir(r.ctx, it.dst, 0o700)
	}
	it.made = err == nil
	return err
}

func (r *run) walk(it *item, old *fsys.Info, files chan<- found) {
	switch {
	case it.state != itemOpen || r.ctx.Err() != nil:
		return
	case !it.info.Mode.IsDir() && it.archive != "":
		r.packed = append(r.packed, found{it, old})
		return
	case !it.info.Mode.IsDir():
		files <- found{it, old}
		return
	}
	var taken map[string]fsys.Info
	ok, err := true, error(nil)
	if it.made && it.after.Mode != 0 {
		// An earlier run gave it its rights, which may keep the user from writing.
		err = r.enter(it.dst)
	} else if !it.made {
		ok, err = r.settle(it, old, func() error { return r.makeFolder(it) })
	}
	if ok && it.merging() {
		taken, err = fsys.Entries(r.ctx, r.to, it.dst)
	}
	switch {
	case err != nil:
		r.fail(it.src, err)
		return
	case !ok:
		r.skip(it)
		return
	}
	for _, kid := range it.kids {
		kid.dir = it.dst
		r.walk(kid, lookup(taken, kid), files)
	}
}

// unpack copies files from archives. Where an archive has to be read in its own order, small files are read one after
// the other, which the way keeps for the Open that follows, and large ones go at once.
func (r *run) unpack(files chan<- found) {
	archives := map[string][]string{}
	all := map[string]found{}
	for _, f := range r.packed {
		archives[f.archive] = append(archives[f.archive], f.src)
		all[f.src] = f
	}
	r.packed = nil
	for at, names := range archives {
		ordered := fsys.Sequence(r.ctx, r.from, at, names)
		for _, name := range ordered {
			f := all[name]
			switch {
			case r.ctx.Err() != nil:
				return
			case f.info.Mode.IsRegular() && f.info.Size > blockSize:
				r.placeFile(f.item, f.old)
				continue
			case f.info.Mode.IsRegular() && f.info.Size > 0:
				r.readAhead(name)
			}
			files <- f
		}
		if ordered == nil {
			for _, name := range names {
				files <- all[name]
			}
		}
	}
}

// readAhead leaves a failure to the one who copies the file.
func (r *run) readAhead(name string) {
	f, err := r.from.Open(r.ctx, name)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	_, _ = f.ReadAt(r.ctx, make([]byte, 1), 0)
}

func (r *run) placeFile(it *item, old *fsys.Info) {
	if r.ctx.Err() != nil {
		return
	}
	r.progress.Work(it.src)
	ok, err := r.settle(it, old, func() error { return r.copy(it) })
	switch {
	case err != nil:
		r.fail(it.src, err)
	case !ok:
		r.skip(it)
	default:
		it.state = itemDone
		r.progress.File()
	}
}

// skip leaves it at the source. It counts as done.
func (r *run) skip(it *item) {
	if it.state != itemOpen {
		return
	}
	it.state = itemSkipped
	if !it.info.Mode.IsDir() {
		r.progress.File()
		r.progress.Add(size(it))
	}
	for _, kid := range it.kids {
		r.skip(kid)
	}
}

// levels sorts the folders below items by their depth.
func levels(items []*item) [][]*item {
	var out [][]*item
	for len(items) > 0 {
		var here, below []*item
		for _, it := range items {
			if it.info.Mode.IsDir() && it.state != itemSkipped {
				here = append(here, it)
				below = append(below, it.kids...)
			}
		}
		if len(here) > 0 {
			out = append(out, here)
		}
		items = below
	}
	return out
}

// finishFolders gives the new folders the rights and times of their sources, the deepest first, since rights may take
// the way to what is below. It runs after a stop as well.
func (r *run) finishFolders(open []*item) {
	if errors.Is(context.Cause(r.ctx), fsys.ErrDisconnected) {
		return
	}
	ctx := r.ctx
	if ctx.Err() != nil {
		var stop context.CancelFunc
		ctx, stop = context.WithTimeout(context.WithoutCancel(r.ctx), cleanupTime)
		defer stop()
	}
	for _, level := range slices.Backward(levels(open)) {
		each(level, func(it *item) {
			if !it.made || it.state != itemOpen {
				return
			}
			made, err := r.to.Lstat(ctx, it.dst)
			if err == nil {
				made, err = r.dress(ctx, it.dst, it.info, made, it.archive != "")
			}
			if err != nil {
				r.fail(it.src, err)
				return
			}
			it.after = made
		})
	}
}

// deleteSources ends a move that had to copy. Everything is at its destination, so a stop no longer ends it: that
// would leave half of the source.
func (r *run) deleteSources() {
	ctx := context.WithoutCancel(r.ctx)
	for _, it := range r.copies {
		if it.info.Mode.IsDir() || it.state != itemDone || it.gone {
			continue
		}
		now, err := r.from.Lstat(ctx, it.src)
		switch {
		case errors.Is(err, fsys.ErrNotExist):
			it.gone = true
		case err != nil:
			r.note(it.src, err)
		default:
			r.deleteFile(ctx, it, now)
		}
	}
	for _, level := range slices.Backward(levels(r.copies)) {
		for _, dir := range level {
			r.deleteFiles(ctx, dir)
		}
		each(level, func(it *item) { r.delete(ctx, it) })
	}
	for _, it := range slices.Backward(r.emptied) {
		r.delete(ctx, it)
	}
}

// deleteFiles deletes what a folder holds except for folders.
func (r *run) deleteFiles(ctx context.Context, dir *item) {
	if dir.gone {
		return
	}
	now, err := fsys.Entries(ctx, r.from, dir.src)
	if err != nil {
		r.note(dir.src, err)
		return
	}
	each(dir.kids, func(it *item) {
		if it.info.Mode.IsDir() || it.state != itemDone {
			return
		}
		if info, ok := now[path.Base(it.src)]; ok {
			r.deleteFile(ctx, it, info)
		} else {
			it.gone = true
		}
	})
}

// deleteFile deletes a file that is still as it was copied.
func (r *run) deleteFile(ctx context.Context, it *item, now fsys.Info) {
	if now.Mode.Type() != it.info.Mode.Type() || !now.Version().Same(it.info.Version()) {
		r.note(it.src, &fsys.Error{Op: fsys.OpRemove, Path: it.src, Kind: fsys.ErrChanged})
		return
	}
	r.delete(ctx, it)
}

func (r *run) delete(ctx context.Context, it *item) {
	if it.gone {
		return
	}
	r.progress.Work(it.src)
	err := r.from.Remove(ctx, it.src)
	if err == nil || errors.Is(err, fsys.ErrNotExist) {
		it.gone = true
	} else if !errors.Is(err, fsys.ErrNotEmpty) || !it.keeps() {
		r.note(it.src, err)
	}
}

// keeps reports whether something in a folder stays at the source because the person said so.
func (it *item) keeps() bool {
	return it.state == itemSkipped || slices.ContainsFunc(it.kids, (*item).keeps)
}
