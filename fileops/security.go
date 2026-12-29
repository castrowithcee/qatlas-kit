package fileops

import (
	"context"
	"errors"
	"io/fs"
	"path"
	"slices"
	"strings"
	"sync"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/winacl"
	"github.com/castrowithcee/qatlas-kit/jobs"
)

// SecuritySpec says what to change of the rights Windows keeps of the entries at Paths.
type SecuritySpec struct {
	Host    string
	Paths   []string
	Connect Connect
	// Below changes everything the folders hold in the same way, see winacl.Change.Below.
	Below   bool
	Change  winacl.Change
	Journal *Journal
}

// SecurityChange changes rights, owner and attributes on Windows. What lies in a folder and takes rights over from it
// gets the new ones as well, also without Below, as Windows does it. Links stay out.
type SecurityChange struct {
	spec SecuritySpec
	open []string
	id   int
	// total is what Check found, 0 before.
	total int

	mu   sync.Mutex
	done []Entry
	// at is the place of each path in done.
	at map[string]int
	// states holds each state once, since most entries of a tree share a few.
	states map[string]*fsys.Security
}

// NewSecurityChange returns the change. Run starts it.
func NewSecurityChange(s SecuritySpec) *SecurityChange {
	// What lies in a folder comes after the folder, whose rights it may take over.
	open := slices.Compact(slices.Sorted(slices.Values(s.Paths)))
	if s.Below {
		open = outermost(s.Paths)
	}
	return &SecurityChange{spec: s, id: s.Journal.newID(), open: open, at: map[string]int{}, states: map[string]*fsys.Security{}}
}

// SecurityEffect is what a change will do.
type SecurityEffect struct {
	// Reach counts the entries it looks at. Those that are right already are among them.
	Reach Reach
	// Losing is how many entries the user could read, write or give out rights of before, but not after the change,
	// and Lost the first of them. Privileges that would let an administrator take them back do not count.
	Losing int
	Lost   string
}

// Check finds out what Run will do and changes nothing. It asks nothing either. An entry it cannot read is only in
// Reach.Closed.
func (c *SecurityChange) Check(ctx context.Context) (SecurityEffect, error) {
	files, err := c.spec.Connect(ctx, c.spec.Host)
	if err != nil {
		return SecurityEffect{}, err
	}
	ctx, abort := context.WithCancelCause(fsys.Quiet(ctx))
	defer abort(nil)
	who, err := files.Identity(ctx)
	if err != nil {
		return SecurityEffect{}, err
	}
	var mu sync.Mutex
	var out SecurityEffect
	w := &securityWalk{SecurityChange: c, files: files}
	w.fail = func(_ string, err error) {
		mu.Lock()
		defer mu.Unlock()
		if errors.Is(err, fsys.ErrDisconnected) || errors.Is(err, fsys.ErrInvalid) {
			abort(err)
			return
		}
		out.Reach.Closed++
	}
	w.apply = func(at string, was, now fsys.Security) error {
		mu.Lock()
		defer mu.Unlock()
		if was.Folder {
			out.Reach.Folders++
		} else {
			out.Reach.Files++
		}
		if winacl.Loses(winacl.Access(who, was), winacl.Access(who, now)) {
			if out.Losing++; out.Losing == 1 || at < out.Lost {
				out.Lost = at
			}
		}
		return nil
	}
	w.walk(ctx)
	if ctx.Err() != nil {
		return out, context.Cause(ctx)
	}
	if out.Reach.Closed == 0 {
		c.total = out.Reach.Folders + out.Reach.Files
	}
	return out, nil
}

// Run changes everything. A retry starts again, which changes nothing that is right already. It is the Run of a job.
func (c *SecurityChange) Run(ctx context.Context, p *jobs.Progress) error {
	if err := c.spec.Journal.begin(c.id, false); err != nil {
		return err
	}
	defer c.spec.Journal.end(c.id)
	ctx, end := fsys.AsOne(ctx)
	defer end()
	files, err := c.spec.Connect(ctx, c.spec.Host)
	if err != nil {
		return err
	}
	if err := fsys.Allow(ctx, files, c.open...); err != nil {
		return stopped(err)
	}
	ctx, abort := context.WithCancelCause(ctx)
	defer abort(nil)
	if c.total > 0 {
		p.Plan(c.total, 0)
		p.Planned()
	}
	w := &securityWalk{SecurityChange: c, files: files}
	w.fail = func(at string, err error) { failOrAbort(ctx, p, abort, at, err) }
	w.apply = func(at string, was, now fsys.Security) error {
		if c.total == 0 {
			p.Plan(1, 0)
		}
		p.Work(at)
		if !winacl.Same(was, now) {
			if err := files.SetSecurity(ctx, at, was, now); err != nil {
				return err
			}
			c.note(at, was, now)
		}
		p.File()
		return nil
	}
	w.walk(ctx)
	p.Planned()
	if len(c.done) > 0 {
		c.spec.Journal.add(Record{Kind: SetRights, Host: c.spec.Host, Entries: slices.Clone(c.done), id: c.id})
	}
	return context.Cause(ctx)
}

// failOrAbort notes a failure and ends the job where everything after it would fail as well.
func failOrAbort(ctx context.Context, p *jobs.Progress, abort context.CancelCauseFunc, at string, err error) {
	switch {
	case ctx.Err() != nil:
	case errors.Is(err, fsys.ErrDisconnected), errors.Is(err, fsys.ErrDeclined):
		abort(stopped(err))
	default:
		p.Fail(at, err)
	}
}

// note records a change. Over several runs the first state before and the last one after count.
func (c *SecurityChange) note(at string, was, now fsys.Security) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if i, ok := c.at[at]; ok {
		c.done[i].now = c.state(now)
		return
	}
	info := fsys.Info{Name: path.Base(at)}
	if was.Folder {
		info.Mode = fs.ModeDir
	}
	c.at[at] = len(c.done)
	c.done = append(c.done, Entry{Path: at, State: info, was: c.state(was), now: c.state(now)})
}

func (c *SecurityChange) state(s fsys.Security) *fsys.Security {
	key := strings.Join([]string{s.Owner, s.Group, string(s.ACL), string([]byte{byte(s.Attributes), bit(s.Folder), bit(s.Link), bit(s.Open), bit(s.Protected), bit(s.AutoInherited)})}, "\x00")
	if c.states[key] == nil {
		c.states[key] = &s
	}
	return c.states[key]
}

func bit(b bool) byte {
	if b {
		return 1
	}
	return 0
}

// securityWalk goes through the trees from the top down, since what lies in a folder takes over what the folder has
// after the change.
type securityWalk struct {
	*SecurityChange
	files fsys.FS
	// apply is called for each entry with its state before and after, and fail for what goes wrong. Both are safe for
	// concurrent use.
	apply func(at string, was, now fsys.Security) error
	fail  func(at string, err error)
}

// rung is an entry of the walk.
type rung struct {
	at string
	// folder is what the entry lies in after the change, nil where it takes nothing new over.
	folder *fsys.Security
	// before is the folder before the change, which tells what an entry has from there. It is nil where chosen.
	before *fsys.Security
	chosen bool
}

func (w *securityWalk) walk(ctx context.Context) {
	for _, at := range w.open {
		for level := []rung{{at: at, chosen: true}}; len(level) > 0 && ctx.Err() == nil; {
			var mu sync.Mutex
			var next []rung
			each(level, func(r rung) {
				if ctx.Err() != nil {
					return
				}
				kids, err := w.visit(ctx, r)
				if err != nil {
					w.fail(r.at, err)
				}
				mu.Lock()
				defer mu.Unlock()
				next = append(next, kids...)
			})
			level = next
		}
	}
}

// visit changes one entry and returns those in it that come next.
func (w *securityWalk) visit(ctx context.Context, r rung) ([]rung, error) {
	was, err := w.files.Security(ctx, r.at)
	if err != nil || was.Link {
		return nil, err
	}
	seen, err := w.seen(ctx, r, was)
	if err != nil {
		return nil, err
	}
	now, err := w.wanted(ctx, r, seen)
	if err != nil {
		var known *fsys.Error
		if !errors.As(err, &known) {
			err = &fsys.Error{Op: fsys.OpSetSecurity, Path: r.at, Kind: fsys.ErrInvalid, Err: err}
		}
		return nil, err
	}
	hand := !now.Protected && r.folder != nil || (r.chosen || w.spec.Below) && w.spec.Change.PassesOn()
	now = winacl.Unseen(was, seen, now)
	if !was.Folder || !hand && !w.spec.Below {
		return nil, w.apply(r.at, was, now)
	}
	return w.enter(ctx, r, was, now, hand)
}

// enter changes a folder and returns what it holds. With hand that takes over what the folder passes on.
func (w *securityWalk) enter(ctx context.Context, r rung, was, now fsys.Security, hand bool) ([]rung, error) {
	// The change may take away the right to look into the folder, or give it.
	names, look := w.names(ctx, r.at)
	if err := w.apply(r.at, was, now); err != nil {
		if !w.spec.Below {
			return nil, err
		}
		w.fail(r.at, err)
		hand = false
	}
	if errors.Is(look, fsys.ErrPermission) {
		names, look = w.names(ctx, r.at)
	}
	kids, before := make([]rung, len(names)), w.first(r.at, was)
	for i, name := range names {
		if kids[i].at, kids[i].before = path.Join(r.at, name), before; hand {
			kids[i].folder = &now
		}
	}
	return kids, look
}

// seen is was with a mark on what comes from the folder, where the list does not tell and the change needs to know.
func (w *securityWalk) seen(ctx context.Context, r rung, was fsys.Security) (fsys.Security, error) {
	if !w.spec.Change.List() || !winacl.Unmarked(was) {
		return was, nil
	}
	if r.chosen {
		folder, err := folderOf(ctx, w.files, r.at)
		return winacl.Mark(was, folder), err
	}
	return winacl.Mark(was, *r.before), nil
}

// first is the state of an entry before the first run of the change. After that what it passed on is not there any more.
func (c *SecurityChange) first(at string, was fsys.Security) *fsys.Security {
	c.mu.Lock()
	defer c.mu.Unlock()
	if i, ok := c.at[at]; ok {
		return c.done[i].was
	}
	return &was
}

// folderOf reads the folder the entry at lies in.
func folderOf(ctx context.Context, files fsys.FS, at string) (fsys.Security, error) {
	dir, err := fsys.RealPath(ctx, files, path.Dir(at))
	if err != nil {
		return fsys.Security{}, err
	}
	return files.Security(ctx, dir)
}

// names are what a folder holds, without links.
func (w *securityWalk) names(ctx context.Context, at string) ([]string, error) {
	found, err := fsys.Entries(ctx, w.files, at)
	var out []string
	for name, info := range found {
		if info.Mode&fs.ModeSymlink == 0 {
			out = append(out, name)
		}
	}
	return out, err
}

func (w *securityWalk) wanted(ctx context.Context, r rung, was fsys.Security) (now fsys.Security, err error) {
	now = was
	if r.folder != nil {
		if w.spec.Below && w.spec.Change.Owner != "" {
			// The folder may hand on what is for the owner.
			if now.Owner, err = winacl.SID(w.spec.Change.Owner); err != nil {
				return now, err
			}
		}
		if now, err = winacl.TakeOver(now, *r.folder); err != nil {
			return now, err
		}
	}
	switch {
	case !r.chosen && !w.spec.Below:
		return now, nil
	case !r.chosen:
		return w.spec.Change.Below(now, r.folder)
	case w.spec.Change.Inherit != winacl.On:
		return w.spec.Change.Of(now, nil)
	}
	folder, err := folderOf(ctx, w.files, r.at)
	if err != nil {
		return now, err
	}
	return w.spec.Change.Of(now, &folder)
}
