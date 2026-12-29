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

// ErrGone means that nothing of an operation can come back, since it deleted everything for good.
var ErrGone = errors.New("deleted for good")

// UndoSpec says what to undo.
type UndoSpec struct {
	// Record is the operation, such as the last one of Journal.
	Record  Record
	Connect Connect
	// Ask is for copies and new entries that no trash takes.
	Ask     AskNoTrash
	Journal *Journal
	// TempPrefix is that of TransferSpec and RenameSpec, for what moves back or gets its old name.
	TempPrefix fsys.TempPrefix
}

// Undo takes an operation back: what moved goes back, what was deleted leaves the trash, and what is new goes there.
// It changes nothing where something else has changed an entry since.
type Undo struct {
	spec  UndoSpec
	parts []*part
	// checked says that nothing had changed when the first run began.
	checked bool

	// back moves entries to where they were, away puts others into the trash, and restored takes them out of it. Nil
	// is nothing to do. names gives entries their old names back. hollow are folders that then hold nothing any more, a folder before those in it.
	back     *Transfer
	away     *Deletion
	restored *Restoration
	names    *Renaming
	rights   *securityUndo
	hollow   []string
}

// part is an entry that goes as one, with those below it.
type part struct {
	Entry
	kids []*part
}

// way is what undoing does with a part.
type way uint8

const (
	// goesBack moves it to where it was.
	goesBack way = iota
	// goesAway puts it into the trash, since what it came from is still there or it came from nowhere.
	goesAway
	// mixed needs a look at each of its kids.
	mixed
)

// NewUndo returns what undoes a record. Run starts it.
func NewUndo(s UndoSpec) *Undo {
	u := &Undo{spec: s, parts: s.Record.parts()}
	u.plan()
	return u
}

func (r Record) parts() []*part {
	var out []*part
	known := map[string]*part{}
	for _, e := range r.Entries {
		p := &part{Entry: e}
		if parent := known[path.Dir(e.Path)]; parent != nil {
			parent.kids = append(parent.kids, p)
		} else {
			out = append(out, p)
		}
		if e.State.Mode.IsDir() && !e.Whole {
			known[e.Path] = p
		}
	}
	return out
}

// Top are the entries that lie in none of the others.
func (r Record) Top() []Entry {
	var out []Entry
	for _, p := range r.parts() {
		out = append(out, p.Entry)
	}
	return out
}

func (u *Undo) plan() {
	rec := u.spec.Record
	switch rec.Kind {
	case SetRights:
		u.rights = newSecurityUndo(rec)
		return
	case Rename:
		var names []NewName
		for _, e := range rec.Entries {
			names = append(names, NewName{Path: e.Path, Name: path.Base(e.From), Was: e.State})
		}
		u.names = NewRenaming(RenameSpec{Host: rec.Host, Names: names, Connect: u.spec.Connect, Journal: &Journal{}, TempPrefix: u.spec.TempPrefix})
		return
	case Delete:
		var items []trash.Item
		for _, e := range rec.Entries {
			items = append(items, e.item)
		}
		u.restored = NewRestoration(RestoreSpec{Host: rec.Host, Items: items, Connect: u.spec.Connect})
		return
	}
	var back []*item
	var away []string
	var sort func([]*part)
	sort = func(parts []*part) {
		for _, p := range parts {
			switch u.wayOf(p) {
			case goesBack:
				back = append(back, &item{src: p.Path, dir: path.Dir(p.From), as: path.Base(p.From)})
			case goesAway:
				away = append(away, p.Path)
			default:
				u.hollow = append(u.hollow, p.Path)
				sort(p.kids)
			}
		}
	}
	sort(u.parts)
	if len(away) > 0 {
		u.away = NewDeletion(DeleteSpec{Host: rec.Host, Paths: away, Connect: u.spec.Connect, Ask: u.spec.Ask, Journal: &Journal{}})
	}
	if len(back) > 0 {
		u.back = NewTransfer(TransferSpec{Move: true, FromHost: rec.Host, ToHost: rec.FromHost, Connect: u.spec.Connect, Journal: &Journal{}, Ask: onlyMerge, TempPrefix: u.spec.TempPrefix})
		u.back.roots = back
	}
}

// onlyMerge lets a folder go back into what is left of it.
func onlyMerge(_ context.Context, c Conflict) (Answer, error) {
	if c.Kind == FolderOverFolder {
		return Answer{Choice: Replace}, nil
	}
	return Answer{}, &fsys.Error{Op: fsys.OpRename, Path: c.Path, Kind: fsys.ErrExist}
}

func (u *Undo) wayOf(p *part) way {
	out := goesBack
	if p.FromStays || u.spec.Record.Kind == Create {
		out = goesAway
	}
	for _, kid := range p.kids {
		if u.wayOf(kid) != out {
			return mixed
		}
	}
	return out
}

// Run is the Run of a job.
func (u *Undo) Run(ctx context.Context, p *jobs.Progress) error {
	rec := u.spec.Record
	if err := u.spec.Journal.begin(rec.id, true); err != nil {
		return err
	}
	defer u.spec.Journal.end(rec.id)
	if len(rec.Entries)+len(rec.Left) == 0 {
		return ErrGone
	}
	ctx, end := fsys.AsOne(ctx)
	defer end()
	files, err := u.spec.Connect(ctx, rec.Host)
	if err != nil {
		return err
	}
	from := files
	if rec.Kind == Move && rec.FromHost != rec.Host {
		if from, err = u.spec.Connect(ctx, rec.FromHost); err != nil {
			return err
		}
	}
	// Before anything changes, also the folders that come first.
	if err := u.spec.TempPrefix.Check(from.Can(fsys.WindowsNames)); err != nil {
		return err
	}
	if !u.checked {
		c := &comparison{ctx: ctx, files: files, from: from, progress: p}
		if u.rights != nil {
			u.rights.check(ctx, files, p)
		} else {
			c.record(u)
		}
		if ctx.Err() != nil || p.Failed() {
			return context.Cause(ctx)
		}
		u.checked = true
	}
	if err := u.allow(ctx, files, from); err != nil {
		return stopped(err)
	}
	u.spec.Journal.takenBack(rec.id, false)
	if err := u.act(ctx, files, from, p); err != nil {
		return stopped(err)
	}
	if !p.Failed() {
		u.spec.Journal.takenBack(rec.id, true)
	}
	return nil
}

// allow asks what has to be asked before anything changes.
func (u *Undo) allow(ctx context.Context, files, from fsys.FS) error {
	rec := u.spec.Record
	if u.names != nil {
		return u.names.allow(ctx, files, u.names.open())
	}
	for _, p := range u.parts {
		if err := fsys.Allow(ctx, files, p.Path); err != nil {
			return err
		}
		if rec.Kind == Delete || rec.Kind == Move {
			if err := fsys.Allow(ctx, from, p.From); err != nil {
				return err
			}
		}
	}
	for _, e := range rec.Left {
		if err := fsys.Allow(ctx, from, e.Path); err != nil {
			return err
		}
	}
	return nil
}

func (u *Undo) act(ctx context.Context, files, from fsys.FS, p *jobs.Progress) error {
	rec := u.spec.Record
	switch {
	case u.names != nil:
		return u.names.work(ctx, files, p)
	case u.rights != nil:
		return u.rights.work(ctx, files, p)
	case u.restored != nil:
		return u.restored.Run(ctx, p)
	}
	if err := remake(ctx, from, rec.Left); err != nil {
		return err
	}
	if u.back != nil {
		if err := u.back.Run(ctx, p); err != nil {
			return err
		}
	}
	if u.away != nil {
		if err := u.away.Run(ctx, p); err != nil {
			return err
		}
	}
	for _, dir := range slices.Backward(u.hollow) {
		if err := files.Remove(ctx, dir); err != nil && !errors.Is(err, fsys.ErrNotExist) && !errors.Is(err, fsys.ErrNotEmpty) {
			p.Fail(dir, err)
		}
	}
	u.dressLeft(ctx, from, p)
	return nil
}

// remake makes the folders a move deleted. Nobody else looks in before they have their own rights again.
func remake(ctx context.Context, files fsys.FS, left []Entry) error {
	for _, e := range left {
		if err := files.Mkdir(ctx, e.Path, 0o700); err != nil && !errors.Is(err, fsys.ErrExist) {
			return err
		}
	}
	return nil
}

func (u *Undo) dressLeft(ctx context.Context, from fsys.FS, p *jobs.Progress) {
	r := &run{to: from, owners: owners{files: from, same: true}}
	for _, e := range slices.Backward(u.spec.Record.Left) {
		made, err := from.Lstat(ctx, e.Path)
		if err == nil {
			_, err = r.dress(ctx, e.Path, e.State, made, false)
		}
		if err != nil {
			p.Fail(e.Path, err)
		}
	}
}

// comparison compares everything an operation left behind with what is there now.
type comparison struct {
	ctx context.Context
	// files is where the entries are, and from where they came from.
	files, from fsys.FS
	progress    *jobs.Progress
	// left are the folders that are made again.
	left map[string]bool
}

func (c *comparison) record(u *Undo) {
	rec := u.spec.Record
	c.left = map[string]bool{}
	for _, e := range rec.Left {
		c.left[e.Path] = true
		c.parent(e.Path)
		c.free(e.Path, false)
	}
	if u.names != nil {
		c.names(u.names)
		return
	}
	each(u.parts, func(p *part) {
		ctx := c.ctx
		if p.item.Root {
			ctx = fsys.AsRoot(ctx)
		}
		if now, ok := c.entry(ctx, p.Entry); ok {
			c.below(p, now)
		}
		if rec.Kind == Delete || u.wayOf(p) == goesBack {
			c.free(p.From, rec.Kind == Move && !p.Whole && p.State.Mode.IsDir())
			if rec.Kind == Move {
				c.parent(p.From)
			}
		}
	})
}

// names checks that every entry can have its old name again.
func (c *comparison) names(r *Renaming) {
	open, err := r.unchanged(c.ctx, c.files, r.open(), c.progress)
	var taken map[*named]bool
	if err == nil {
		taken, err = r.taken(c.ctx, c.files, open)
	}
	if err != nil {
		c.progress.Fail(r.entries[0].Path, err)
	}
	for _, e := range open {
		if taken[e] {
			c.progress.Fail(r.wanted(e), &fsys.Error{Op: fsys.OpRename, Path: r.wanted(e), Kind: fsys.ErrExist})
		}
	}
}

// entry checks one entry and returns its present state.
func (c *comparison) entry(ctx context.Context, e Entry) (fsys.Info, bool) {
	now, err := c.files.Lstat(ctx, e.Path)
	if err == nil {
		err = unchangedSince(e, now)
	}
	if err != nil {
		c.progress.Fail(e.Path, err)
	}
	return now, err == nil
}

func unchangedSince(e Entry, now fsys.Info) error {
	if e.State.Name == "" || now.Mode.Type() != e.State.Mode.Type() || !now.Mode.IsDir() && !now.Version().Same(e.State.Version()) {
		return &fsys.Error{Op: fsys.OpLstat, Path: e.Path, Kind: fsys.ErrChanged}
	}
	return nil
}

// below checks what a folder holds that the operation made.
func (c *comparison) below(p *part, now fsys.Info) {
	if !now.Mode.IsDir() || p.Whole || p.item.Path != "" {
		return
	}
	found, err := fsys.Entries(c.ctx, c.files, p.Path)
	if err != nil {
		c.progress.Fail(p.Path, err)
		return
	}
	for _, kid := range p.kids {
		name := path.Base(kid.Path)
		now, ok := found[name]
		delete(found, name)
		err := unchangedSince(kid.Entry, now)
		if !ok {
			err = &fsys.Error{Op: fsys.OpLstat, Path: kid.Path, Kind: fsys.ErrNotExist}
		}
		if err != nil {
			c.progress.Fail(kid.Path, err)
			continue
		}
		c.below(kid, now)
	}
	for name := range found {
		c.progress.Fail(path.Join(p.Path, name), &fsys.Error{Op: fsys.OpLstat, Path: p.Path, Kind: fsys.ErrChanged})
	}
}

// free checks that nothing has taken the old place of an entry. With merge a folder may be there.
func (c *comparison) free(at string, merge bool) {
	old, err := standing(c.ctx, c.from, at)
	if err == nil && old != nil && !(merge && old.Mode.IsDir()) {
		err = &fsys.Error{Op: fsys.OpRename, Path: at, Kind: fsys.ErrExist}
	}
	if err != nil {
		c.progress.Fail(at, err)
	}
}

// parent checks that the folder of an old place is still there or comes back.
func (c *comparison) parent(at string) {
	dir := path.Dir(at)
	if c.left[dir] {
		return
	}
	if _, err := c.from.Stat(c.ctx, dir); err != nil {
		c.progress.Fail(dir, err)
	}
}
