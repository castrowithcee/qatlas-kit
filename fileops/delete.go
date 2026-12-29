package fileops

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"sync"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/jobs"
	"github.com/castrowithcee/qatlas-kit/trash"
)

// Connect returns the access to a host and may wait.
type Connect func(ctx context.Context, host string) (fsys.FS, error)

// NoTrash says that no trash takes some entries.
type NoTrash struct {
	Host  string
	Paths []string
	// Why is the reason: one of package trash or of fsys.
	Why error
}

// AskNoTrash decides whether entries that no trash takes are deleted for good. An error of it ends the operation.
type AskNoTrash func(context.Context, NoTrash) (bool, error)

// DeleteSpec says what to delete.
type DeleteSpec struct {
	Host    string
	Paths   []string
	Connect Connect
	Ask     AskNoTrash
	Journal *Journal
}

// Deletion puts entries with all they hold into the trash of their host. Those the user may not move go to the trash
// of root, and on Windows to none. Nothing is deleted for good unless Ask says so.
type Deletion struct {
	spec DeleteSpec
	id   int

	mu   sync.Mutex
	open []string
	done []Entry
	lost int
}

// NewDeletion returns the deletion. Run starts it.
func NewDeletion(s DeleteSpec) *Deletion {
	return &Deletion{spec: s, id: s.Journal.newID(), open: outermost(s.Paths)}
}

// outermost leaves out what lies in another one of paths.
func outermost(paths []string) []string {
	var out []string
	paths = slices.Clone(paths)
	slices.Sort(paths)
	for _, p := range slices.Compact(paths) {
		if !slices.ContainsFunc(out, func(dir string) bool { return inside(p, dir) }) {
			out = append(out, p)
		}
	}
	return out
}

// Run deletes everything that is still there. It is the Run of a job.
func (d *Deletion) Run(ctx context.Context, p *jobs.Progress) error {
	if err := d.spec.Journal.begin(d.id, false); err != nil {
		return err
	}
	defer d.spec.Journal.end(d.id)
	ctx, end := fsys.AsOne(ctx)
	defer end()
	p.Plan(len(d.open), 0)
	p.Planned()
	files, err := d.spec.Connect(ctx, d.spec.Host)
	if err != nil {
		return err
	}
	if err := fsys.Allow(ctx, files, d.open...); err != nil {
		return stopped(err)
	}
	defer d.record()
	b := &bins{files: files, local: d.spec.Host == ""}
	if b.user, err = userTrash(ctx, files, b.local); err != nil {
		return err
	}
	var none []NoTrash
	inner, abort := context.WithCancelCause(ctx)
	defer abort(nil)
	each(d.open, func(name string) {
		if inner.Err() != nil {
			return
		}
		p.Work(name)
		item, err := b.put(inner, name)
		d.mu.Lock()
		defer d.mu.Unlock()
		switch {
		case err == nil:
			d.leave(name)
			d.done = append(d.done, Entry{Path: item.Path, State: item.State, From: name, item: item})
			p.File()
		case errors.Is(err, trash.ErrNone):
			none = group(none, d.spec.Host, name, err)
		case errors.Is(err, fsys.ErrDisconnected), errors.Is(err, fsys.ErrDeclined):
			abort(stopped(err))
		case inner.Err() == nil:
			p.Fail(name, err)
		}
	})
	if inner.Err() != nil {
		return context.Cause(inner)
	}
	return d.forGood(ctx, files, none, p)
}

// Gone returns the paths that are no longer there, and whether one of them is in the trash.
func (d *Deletion) Gone() (paths []string, trashed bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, p := range outermost(d.spec.Paths) {
		if !slices.Contains(d.open, p) {
			paths = append(paths, p)
		}
	}
	return paths, len(d.done) > 0
}

// leave takes name off the list. The caller holds the lock.
func (d *Deletion) leave(name string) {
	d.open = slices.DeleteFunc(slices.Clone(d.open), func(p string) bool { return p == name })
}

func group(all []NoTrash, host, name string, err error) []NoTrash {
	for i := range all {
		if all[i].Why.Error() == err.Error() {
			all[i].Paths = append(all[i].Paths, name)
			slices.Sort(all[i].Paths)
			return all
		}
	}
	return append(all, NoTrash{Host: host, Paths: []string{name}, Why: err})
}

// forGood deletes what no trash takes after a yes for each reason.
func (d *Deletion) forGood(ctx context.Context, files fsys.FS, none []NoTrash, p *jobs.Progress) error {
	kept := false
	for _, n := range none {
		yes, err := d.spec.Ask(ctx, n)
		if err != nil {
			return err
		}
		if !yes {
			kept = true
			continue
		}
		for _, name := range n.Paths {
			p.Work(name)
			err := trash.Erase(ctx, files, name)
			if ctx.Err() != nil {
				return context.Cause(ctx)
			}
			if err != nil {
				p.Fail(name, err)
				continue
			}
			d.mu.Lock()
			d.leave(name)
			d.lost++
			d.mu.Unlock()
			p.File()
		}
	}
	if kept {
		return jobs.ErrStopped
	}
	return nil
}

func (d *Deletion) record() {
	if len(d.done)+d.lost == 0 {
		return
	}
	slices.SortFunc(d.done, func(a, b Entry) int { return cmp.Compare(a.From, b.From) })
	d.spec.Journal.add(Record{Kind: Delete, Host: d.spec.Host, Entries: slices.Clone(d.done), Lost: d.lost, id: d.id})
}

// userTrash is where entries go first: the trash of the user, or that of root on a way that has no other rights.
func userTrash(ctx context.Context, files fsys.FS, local bool) (*trash.Trash, error) {
	if rooted(files) {
		return trash.OpenRoot(ctx, files, local)
	}
	return trash.Open(ctx, files, local)
}

func rooted(files fsys.FS) bool {
	r, ok := files.(fsys.Rooted)
	return ok && r.Root()
}

// bins are the trashes of a host.
type bins struct {
	files fsys.FS
	local bool
	user  *trash.Trash

	once    sync.Once
	root    *trash.Trash
	rootErr error
}

// put moves an entry into the trash of the user, or into that of root where the user may not move it.
func (b *bins) put(ctx context.Context, name string) (trash.Item, error) {
	item, err := b.user.Put(ctx, name)
	if errors.Is(err, trash.ErrNone) || !errors.Is(err, fsys.ErrPermission) {
		return item, err
	}
	if !b.files.Can(fsys.CanRoot) {
		// Only a call that wants more rights hears why there are none. This one changes nothing.
		if _, why := b.files.Lstat(fsys.AsRoot(ctx), name); why != nil {
			err = why
		}
		return item, err
	}
	b.once.Do(func() { b.root, b.rootErr = trash.OpenRoot(ctx, b.files, b.local) })
	if b.rootErr != nil {
		return trash.Item{}, b.rootErr
	}
	return b.root.Put(ctx, name)
}

// Trashed lists what the trashes of a host hold, the newest first. That of root is among it while the host gives the
// rights of root without a question.
func Trashed(ctx context.Context, files fsys.FS, local bool) ([]trash.Item, error) {
	ctx, end := fsys.AsOne(ctx)
	defer end()
	bin, err := userTrash(ctx, files, local)
	if err != nil {
		return nil, err
	}
	out, err := bin.List(ctx)
	if err != nil || !files.Can(fsys.CanRoot) {
		return out, err
	}
	quiet := fsys.Quiet(ctx)
	if bin, err := trash.OpenRoot(quiet, files, local); err == nil {
		if more, err := bin.List(quiet); err == nil {
			out = append(out, more...)
			slices.SortStableFunc(out, func(a, b trash.Item) int { return b.Deleted.Compare(a.Deleted) })
		}
	}
	return out, ctx.Err()
}

// Erasure deletes entries of the trash for good.
type Erasure struct {
	host    string
	connect Connect
	open    []trash.Item
}

// NewErasure returns the erasure. Run starts it.
func NewErasure(host string, items []trash.Item, connect Connect) *Erasure {
	return &Erasure{host, connect, slices.Clone(items)}
}

// Run is the Run of a job.
func (e *Erasure) Run(ctx context.Context, p *jobs.Progress) error {
	return eachItem(ctx, p, e.host, e.connect, &e.open, false, func(ctx context.Context, files fsys.FS, item trash.Item) error {
		err := trash.Delete(ctx, files, item)
		if errors.Is(err, fsys.ErrNotExist) {
			return nil // somebody else was faster
		}
		return err
	})
}

// eachItem calls do for every open item, some at once unless inTurn is set, and keeps those that are left.
func eachItem(ctx context.Context, p *jobs.Progress, host string, connect Connect, open *[]trash.Item, inTurn bool,
	do func(context.Context, fsys.FS, trash.Item) error) error {
	ctx, end := fsys.AsOne(ctx)
	defer end()
	p.Plan(len(*open), 0)
	p.Planned()
	files, err := connect(ctx, host)
	if err != nil {
		return err
	}
	ctx, abort := context.WithCancelCause(ctx)
	defer abort(nil)
	var mu sync.Mutex
	var left []trash.Item
	one := func(item trash.Item) {
		err := context.Cause(ctx)
		if err == nil {
			p.Work(item.Path)
			err = do(ctx, files, item)
		}
		if err == nil {
			p.File()
			return
		}
		mu.Lock()
		defer mu.Unlock()
		left = append(left, item)
		if errors.Is(err, fsys.ErrDisconnected) || errors.Is(err, jobs.ErrStopped) || errors.Is(err, fsys.ErrDeclined) {
			abort(stopped(err))
		} else if ctx.Err() == nil {
			p.Fail(cmp.Or(item.From, item.Path), err)
		}
	}
	if inTurn {
		for _, item := range *open {
			one(item)
		}
	} else {
		each(*open, one)
	}
	*open = left
	return context.Cause(ctx)
}
