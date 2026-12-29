package fileops

import (
	"context"
	"errors"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/jobs"
)

// Rights are the bits of a mode that a person sets.
const Rights = fs.ModePerm | fs.ModeSetuid | fs.ModeSetgid | fs.ModeSticky

// ModeChange sets some bits and clears others. All the rest stay as they are.
type ModeChange struct{ Set, Clear fs.FileMode }

// Of is mode after the change.
func (c ModeChange) Of(mode fs.FileMode) fs.FileMode { return mode&^(c.Clear&Rights) | c.Set&Rights }

// AttributesSpec says what to change of the entries at Paths.
type AttributesSpec struct {
	Host    string
	Paths   []string
	Connect Connect
	// Below takes in everything the folders hold.
	Below bool
	// Folders and Files are the changes of the rights.
	Folders, Files ModeChange
	// UID and GID are the new owner and group, -1 for the present ones.
	UID, GID int
}

// Attributes changes rights, owner and group. It leaves out links, since their own rights mean nothing and what they
// lead to may lie anywhere.
type Attributes struct {
	spec AttributesSpec
	open []string
	// total is what Count found, 0 before.
	total int
}

// NewAttributes returns the change. Run starts it.
func NewAttributes(s AttributesSpec) *Attributes {
	a := &Attributes{spec: s, open: slices.Clone(s.Paths)}
	if s.Below {
		a.open = outermost(s.Paths)
	}
	return a
}

// Look returns what is at paths now, in their order. Where it may not look without a question, it takes known.
func Look(ctx context.Context, files fsys.FS, paths []string, known map[string]fsys.Info) ([]fsys.Info, error) {
	ctx = fsys.Quiet(ctx)
	out, errs, all := make([]fsys.Info, len(paths)), make([]error, len(paths)), make([]int, len(paths))
	for i := range all {
		all[i] = i
	}
	each(all, func(i int) {
		out[i], errs[i] = files.Lstat(ctx, paths[i])
		if info, ok := known[paths[i]]; ok && errors.Is(errs[i], fsys.ErrPermission) {
			out[i], errs[i] = info, nil
		}
	})
	return out, errors.Join(errs...)
}

// Reach is how many entries a change is about. Closed are the folders among them whose content nobody could count.
type Reach struct{ Folders, Files, Closed int }

// Count counts the entries Run will change. It asks nothing, so that the question for more rights comes once, with Run.
func (a *Attributes) Count(ctx context.Context) (Reach, error) {
	files, err := a.spec.Connect(ctx, a.spec.Host)
	if err != nil {
		return Reach{}, err
	}
	ctx = fsys.Quiet(ctx)
	var out Reach
	for _, name := range a.open {
		tree, err := a.read(ctx, files, name)
		if errors.Is(err, fsys.ErrPermission) {
			out.Closed++
			continue
		}
		if err != nil {
			return out, err
		}
		tree.count(&out)
	}
	if out.Closed == 0 {
		a.total = out.Folders + out.Files
	}
	return out, nil
}

// twig is an entry with those below it.
type twig struct {
	at   string
	info fsys.Info
	kids []*twig
	// err is why a folder cannot be read yet.
	err error
}

func (t *twig) count(r *Reach) {
	switch {
	case t.info.Mode.IsDir():
		r.Folders++
		if t.err != nil {
			r.Closed++
		}
	case t.info.Mode&fs.ModeSymlink == 0:
		r.Files++
	}
	for _, kid := range t.kids {
		kid.count(r)
	}
}

func (a *Attributes) read(ctx context.Context, files fsys.FS, name string) (*twig, error) {
	info, err := files.Lstat(ctx, name)
	if err != nil {
		return nil, err
	}
	root := &twig{at: name, info: info}
	if a.spec.Below {
		for level := []*twig{root}; len(level) > 0; {
			var mu sync.Mutex
			var next []*twig
			each(level, func(t *twig) {
				t.fill(ctx, files)
				mu.Lock()
				defer mu.Unlock()
				next = append(next, t.kids...)
			})
			if ctx.Err() != nil {
				return nil, context.Cause(ctx)
			}
			level = next
		}
	}
	return root, nil
}

func (t *twig) fill(ctx context.Context, files fsys.FS) {
	if !t.info.Mode.IsDir() {
		return
	}
	found, err := fsys.Entries(ctx, files, t.at)
	t.err = err
	for name, info := range found {
		t.kids = append(t.kids, &twig{at: path.Join(t.at, name), info: info})
	}
}

// Run changes everything. A retry starts again, which changes nothing that is right already. It is the Run of a job.
func (a *Attributes) Run(ctx context.Context, p *jobs.Progress) error {
	ctx, end := fsys.AsOne(ctx)
	defer end()
	files, err := a.spec.Connect(ctx, a.spec.Host)
	if err != nil {
		return err
	}
	if err := fsys.Allow(ctx, files, a.open...); err != nil {
		return stopped(err)
	}
	ctx, abort := context.WithCancelCause(ctx)
	defer abort(nil)
	c := &attributesRun{Attributes: a, files: files, progress: p, abort: abort}
	if a.total > 0 {
		p.Plan(a.total, 0)
		p.Planned()
	}
	for _, name := range a.open {
		info, err := files.Lstat(ctx, name)
		if err != nil {
			c.fail(ctx, name, err)
			continue
		}
		c.change(ctx, []*twig{{at: name, info: info}})
	}
	p.Planned()
	return context.Cause(ctx)
}

type attributesRun struct {
	*Attributes
	files    fsys.FS
	progress *jobs.Progress
	abort    context.CancelCauseFunc
}

func (c *attributesRun) fail(ctx context.Context, name string, err error) {
	if ctx.Err() != nil {
		return
	}
	if errors.Is(err, fsys.ErrDisconnected) || errors.Is(err, fsys.ErrDeclined) {
		c.abort(stopped(err))
		return
	}
	c.progress.Fail(name, err)
}

// change works through one level of the tree after the other and gives folders what they lose only after those below
// them, so that the way there stays open.
func (c *attributesRun) change(ctx context.Context, level []*twig) {
	var folders []*twig
	for _, t := range level {
		if t.info.Mode&fs.ModeSymlink == 0 && c.total == 0 {
			c.progress.Plan(1, 0)
		}
		if t.info.Mode.IsDir() {
			folders = append(folders, t)
		}
	}
	if c.spec.Below && len(folders) > 0 {
		each(folders, func(t *twig) {
			c.enter(ctx, t)
			if t.fill(ctx, c.files); t.err != nil {
				c.fail(ctx, t.at, t.err)
			}
		})
		var below []*twig
		for _, t := range folders {
			below = append(below, t.kids...)
			t.kids = nil
		}
		if ctx.Err() == nil {
			c.change(ctx, below)
		}
	}
	each(level, func(t *twig) {
		if t.info.Mode&fs.ModeSymlink != 0 || ctx.Err() != nil {
			return
		}
		c.progress.Work(t.at)
		if err := c.one(ctx, t); err != nil {
			c.fail(ctx, t.at, err)
			return
		}
		c.progress.File()
	})
}

// enter gives a folder the rights it is to have where it lacks those to read what it holds.
func (c *attributesRun) enter(ctx context.Context, t *twig) {
	const need = 0o500
	if want := c.spec.Folders.Of(t.info.Mode); t.info.Mode&need != need && want&need == need {
		// Something may have put a link in its place.
		if now, err := c.files.Lstat(ctx, t.at); err == nil && now.Mode.IsDir() && c.files.Chmod(ctx, t.at, want) == nil {
			t.info.Mode = want
		}
	}
}

// one changes an entry. The system may take the setuid and setgid bits away with a new owner.
func (c *attributesRun) one(ctx context.Context, t *twig) error {
	// Something may have put a link in its place, and the calls would follow it.
	now, err := c.files.Lstat(ctx, t.at)
	if err != nil {
		return err
	}
	if now.Mode.Type() != t.info.Mode.Type() {
		return &fsys.Error{Op: fsys.OpChmod, Path: t.at, Kind: fsys.ErrChanged}
	}
	change := c.spec.Files
	if now.Mode.IsDir() {
		change = c.spec.Folders
	}
	want := change.Of(now.Mode)
	owner := c.spec.UID != -1 && c.spec.UID != now.UID || c.spec.GID != -1 && c.spec.GID != now.GID
	if owner {
		if err := c.files.Chown(ctx, t.at, c.spec.UID, c.spec.GID); err != nil {
			return err
		}
	}
	if want != now.Mode || owner && want&specialBits != 0 {
		return c.files.Chmod(ctx, t.at, want)
	}
	return nil
}

// Account is a user or a group of a host.
type Account struct {
	Name string
	ID   int
}

// Accounts are the users and groups of a host.
type Accounts struct{ Users, Groups []Account }

// ReadAccounts asks a host for its users and groups. What it does not say is missing.
func ReadAccounts(ctx context.Context, files fsys.FS) Accounts {
	if !rooted(files) {
		ctx = fsys.OwnRights(ctx)
	}
	return Accounts{
		Users:  readAccounts(ctx, files, "passwd", "/Users", "UniqueID"),
		Groups: readAccounts(ctx, files, "group", "/Groups", "PrimaryGroupID"),
	}
}

func readAccounts(ctx context.Context, files fsys.FS, database, directory, key string) []Account {
	known := ids(ctx, files, "/etc/"+database)
	if known == nil {
		known = map[string]int{}
	}
	if files.Can(fsys.CanRun) {
		var out strings.Builder
		// The host may know more of them from a network, and macOS keeps people out of the file.
		if code, err := files.Run(ctx, fsys.Command{Args: []string{"getent", database}, Stdout: &out}); err == nil && code == 0 {
			for name, id := range parseIDs(out.String()) {
				known[name] = id
			}
		} else if code, err := files.Run(ctx, fsys.Command{Args: []string{"dscl", ".", "-list", directory, key}, Stdout: &out}); err == nil && code == 0 {
			for line := range strings.Lines(out.String()) {
				if fields := strings.Fields(line); len(fields) == 2 {
					if id, err := strconv.Atoi(fields[1]); err == nil {
						known[fields[0]] = id
					}
				}
			}
		}
	}
	var all []Account
	for name, id := range known {
		all = append(all, Account{name, id})
	}
	slices.SortFunc(all, func(a, b Account) int { return strings.Compare(a.Name, b.Name) })
	return all
}

// FindAccount returns the number of an account by its name or number.
func FindAccount(all []Account, typed string) (int, bool) {
	for _, a := range all {
		if a.Name == typed {
			return a.ID, true
		}
	}
	id, err := strconv.ParseUint(typed, 10, 31)
	return int(id), err == nil
}
