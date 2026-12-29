package fileops

import (
	"cmp"
	"context"
	"errors"
	"path"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/jobs"
)

// NewName is the name an entry gets in its folder.
type NewName struct {
	Path, Name string
	// Was is the entry as the person saw it. One that has changed since keeps its name.
	Was fsys.Info
}

// RenameSpec says what to rename.
type RenameSpec struct {
	Host    string
	Names   []NewName
	Connect Connect
	Journal *Journal
	// TempPrefix begins the interim name of a swap.
	TempPrefix fsys.TempPrefix
}

// Renaming gives several entries other names as one operation, also where they swap them. It replaces nothing.
type Renaming struct {
	spec    RenameSpec
	id      int
	entries []*named
	byPath  map[string]*named
}

// named is an entry of a Renaming.
type named struct {
	NewName
	// at is the name it has now, and maybe the one it may have instead because the host did not answer.
	at, maybe string
}

func (e *named) open() bool { return e.at != e.Name || e.maybe != "" }

// InterimError says that an entry may still have the name it had only for the time of a swap.
type InterimError struct {
	// Name is the one it had before.
	Name string
}

func (e *InterimError) Error() string { return e.Name + " may still have this interim name" }

// NewRenaming returns the operation. Run starts it.
func NewRenaming(s RenameSpec) *Renaming {
	r := &Renaming{spec: s, id: s.Journal.newID(), byPath: map[string]*named{}}
	for _, n := range s.Names {
		e := &named{NewName: n, at: path.Base(n.Path)}
		r.entries = append(r.entries, e)
		r.byPath[n.Path] = e
	}
	return r
}

// now is where the entry that was at p before the operation is, since a folder above it may have another name as well.
func (r *Renaming) now(p string) string {
	if p == "/" {
		return p
	}
	name := path.Base(p)
	if e := r.byPath[p]; e != nil {
		name = e.at
	}
	return path.Join(r.now(path.Dir(p)), name)
}

// wanted is the path e gets.
func (r *Renaming) wanted(e *named) string { return path.Join(r.now(path.Dir(e.Path)), e.Name) }

func (r *Renaming) open() []*named {
	return slices.DeleteFunc(slices.Clone(r.entries), func(e *named) bool { return !e.open() })
}

// Wrong is a name an entry cannot get.
type Wrong struct {
	// Index is the place of the entry in RenameSpec.Names.
	Index   int
	Problem Problem
	// Other is the place of the entry with the same name where Problem is Twice.
	Other int
	// Err is the reason where Problem is Refused.
	Err error
}

// Check returns every name that cannot be given, in the order of the entries. It changes nothing.
func (r *Renaming) Check(ctx context.Context) ([]Wrong, error) {
	var out []Wrong
	known, wrong := map[string]int{}, map[*named]bool{}
	for i, e := range r.entries {
		w := Wrong{Index: i}
		if e.open() {
			w.Problem = CheckName(e.Name)
		}
		at := path.Dir(e.Path) + "\x00" + e.Name
		if first, twice := known[at]; w.Problem == OK && twice {
			w.Problem, w.Other = Twice, first
		} else if !twice {
			known[at] = i
		}
		if w.Problem != OK {
			out, wrong[e] = append(out, w), true
		}
	}
	ctx, end := fsys.AsOne(ctx)
	defer end()
	files, err := r.spec.Connect(ctx, r.spec.Host)
	if err != nil {
		return nil, err
	}
	for i, e := range r.entries {
		if err := fsys.CheckName(files, fsys.OpRename, r.wanted(e)); err != nil && e.open() && !wrong[e] {
			out, wrong[e] = append(out, Wrong{Index: i, Problem: Refused, Err: err}), true
		}
	}
	taken, err := r.taken(ctx, files, slices.DeleteFunc(r.open(), func(e *named) bool { return wrong[e] }))
	for i, e := range r.entries {
		if taken[e] {
			out = append(out, Wrong{Index: i, Problem: Taken})
		}
	}
	slices.SortFunc(out, func(a, b Wrong) int { return cmp.Compare(a.Index, b.Index) })
	return out, err
}

// taken returns the entries whose new name something else has that keeps it.
func (r *Renaming) taken(ctx context.Context, files fsys.FS, open []*named) (map[*named]bool, error) {
	// Where one of the entries has the name, it leaves it, or both want it, which Check tells by itself.
	leaves := map[string]bool{}
	for _, e := range r.entries {
		leaves[r.now(e.Path)] = e.open()
	}
	look := func(e *named) (bool, error) {
		at := r.wanted(e)
		if _, ours := leaves[at]; ours {
			return false, nil
		}
		if _, err := files.Lstat(ctx, at); err != nil {
			if errors.Is(err, fsys.ErrNotExist) {
				err = nil
			}
			return false, err
		}
		for name, leaves := range leaves {
			if !leaves || !strings.EqualFold(name, at) {
				continue
			}
			// Only the list of the folder tells whether the file system ignores case or has both names.
			names, err := fsys.Entries(ctx, files, path.Dir(at))
			_, both := names[e.Name]
			return both, err
		}
		return true, nil
	}
	type answer struct {
		e     *named
		taken bool
		err   error
	}
	answers := make([]*answer, len(open))
	for i, e := range open {
		answers[i] = &answer{e: e}
	}
	each(answers, func(a *answer) { a.taken, a.err = look(a.e) })
	out := map[*named]bool{}
	for _, a := range answers {
		if a.err != nil {
			return nil, a.err
		}
		if a.taken {
			out[a.e] = true
		}
	}
	return out, nil
}

// Run gives every entry its name that does not have it yet. It is the Run of a job.
func (r *Renaming) Run(ctx context.Context, p *jobs.Progress) error {
	if err := r.spec.Journal.begin(r.id, false); err != nil {
		return err
	}
	defer r.spec.Journal.end(r.id)
	ctx, end := fsys.AsOne(ctx)
	defer end()
	files, err := r.spec.Connect(ctx, r.spec.Host)
	if err != nil {
		return err
	}
	err = r.work(ctx, files, p)
	r.record()
	return stopped(err)
}

// allow asks what has to be asked before anything changes.
func (r *Renaming) allow(ctx context.Context, files fsys.FS, open []*named) error {
	for _, e := range open {
		if err := fsys.Allow(ctx, files, r.now(e.Path), r.wanted(e)); err != nil {
			return err
		}
	}
	return nil
}

func (r *Renaming) work(ctx context.Context, files fsys.FS, p *jobs.Progress) error {
	if err := r.spec.TempPrefix.Check(files.Can(fsys.WindowsNames)); err != nil {
		return err
	}
	open := r.open()
	p.Plan(len(open), 0)
	p.Planned()
	open, err := r.unchanged(ctx, files, open, p)
	if err == nil {
		err = r.allow(ctx, files, open)
	}
	if err != nil {
		return err
	}
	// What lies in a folder comes before the folder, which would take it along to another path.
	folders := map[string][]*named{}
	var order []string
	for _, e := range open {
		dir := path.Dir(e.Path)
		if folders[dir] == nil {
			order = append(order, dir)
		}
		folders[dir] = append(folders[dir], e)
	}
	slices.SortStableFunc(order, func(a, b string) int { return cmp.Compare(strings.Count(b, "/"), strings.Count(a, "/")) })
	w := &renaming{Renaming: r, ctx: ctx, files: files, progress: p}
	for _, dir := range order {
		if err := w.folder(folders[dir]); err != nil {
			return err
		}
	}
	return nil
}

// unchanged leaves out every entry that is not what the person saw.
func (r *Renaming) unchanged(ctx context.Context, files fsys.FS, open []*named, p *jobs.Progress) ([]*named, error) {
	errs := make(map[*named]*error, len(open))
	for _, e := range open {
		errs[e] = new(error)
	}
	each(open, func(e *named) { *errs[e] = r.look(ctx, files, e) })
	if ctx.Err() != nil {
		return nil, context.Cause(ctx)
	}
	var out []*named
	for _, e := range open {
		switch err := *errs[e]; {
		case errors.Is(err, fsys.ErrDisconnected):
			return nil, err
		case err != nil:
			p.Fail(r.now(e.Path), err)
		case !e.open():
			p.File() // it had got the name already
		default:
			out = append(out, e)
		}
	}
	return out, nil
}

func (r *Renaming) look(ctx context.Context, files fsys.FS, e *named) error {
	now, err := files.Lstat(ctx, r.now(e.Path))
	if e.maybe != "" && errors.Is(err, fsys.ErrNotExist) {
		if now, err = files.Lstat(ctx, path.Join(path.Dir(r.now(e.Path)), e.maybe)); err == nil {
			e.at = e.maybe
		}
	}
	if err != nil {
		return err
	}
	e.maybe = ""
	return unchangedSince(Entry{Path: e.Path, State: e.Was}, now)
}

// record writes every entry with another name than before into the journal.
func (r *Renaming) record() {
	rec := Record{Kind: Rename, Host: r.spec.Host, id: r.id}
	for _, e := range r.entries {
		if e.at != path.Base(e.Path) {
			rec.Entries = append(rec.Entries, Entry{Path: r.now(e.Path), State: e.Was, From: e.Path, Whole: e.Was.Mode.IsDir()})
		}
	}
	if len(rec.Entries) > 0 {
		r.spec.Journal.add(rec)
	}
}

// Done are the entries that have their new name by now. It holds after Run.
func (r *Renaming) Done() []NewName {
	var out []NewName
	for _, e := range r.entries {
		if !e.open() && e.at != path.Base(e.Path) {
			out = append(out, e.NewName)
		}
	}
	return out
}

// renaming is one run of a Renaming.
type renaming struct {
	*Renaming
	ctx      context.Context
	files    fsys.FS
	progress *jobs.Progress
}

// folder renames entries of one folder. Each waits for the one that has its new name.
func (w *renaming) folder(open []*named) error {
	holds, folded := map[string]*named{}, map[string][]*named{}
	for _, e := range open {
		holds[e.at] = e
		fold := strings.ToLower(e.at)
		folded[fold] = append(folded[fold], e)
	}
	before := func(e *named) *named {
		if other := holds[e.Name]; other != nil {
			return other
		}
		// Where the file system ignores case, the name is taken as well.
		for _, other := range folded[strings.ToLower(e.Name)] {
			if other == e {
				continue
			}
			if _, err := w.files.Lstat(w.ctx, w.wanted(e)); err == nil {
				return other
			}
		}
		return nil
	}
	seen := map[*named]bool{}
	for _, e := range open {
		var row []*named
		for e != nil && !seen[e] {
			seen[e] = true
			row = append(row, e)
			e = before(e)
		}
		if i := slices.Index(row, e); i >= 0 {
			if err := w.ring(row[i:]); err != nil {
				return err
			}
			row = row[:i]
		}
		for _, e := range slices.Backward(row) {
			if err := w.step(w.ctx, e, e.Name); err != nil {
				if err := w.fail(e, err); err != nil {
					return err
				}
				continue
			}
			w.progress.File()
		}
	}
	return nil
}

// fail leaves e out, or returns what ends the whole run.
func (w *renaming) fail(e *named, err error) error {
	if w.ctx.Err() != nil {
		return context.Cause(w.ctx)
	}
	w.progress.Fail(w.now(e.Path), err)
	if errors.Is(err, fsys.ErrDisconnected) || errors.Is(err, fsys.ErrDeclined) {
		return err
	}
	return nil
}

// step gives e a name. After an error that leaves it open whether the host did it, step looks.
func (w *renaming) step(ctx context.Context, e *named, name string) error {
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	from := w.now(e.Path)
	to := path.Join(path.Dir(from), name)
	err := w.files.Rename(ctx, from, to)
	if err == nil {
		e.at = name
		return nil
	}
	if errors.Is(err, fsys.ErrExist) || errors.Is(err, fsys.ErrPermission) || errors.Is(err, fsys.ErrDeclined) {
		return err
	}
	ctx, stop := context.WithTimeout(context.WithoutCancel(ctx), cleanupTime)
	defer stop()
	_, stays := w.files.Lstat(ctx, from)
	if stays == nil {
		return err
	}
	now, moved := w.files.Lstat(ctx, to)
	switch {
	case moved == nil && errors.Is(stays, fsys.ErrNotExist) && unchangedSince(Entry{State: e.Was}, now) == nil:
		e.at = name
		return nil
	case !errors.Is(stays, fsys.ErrNotExist), moved != nil && !errors.Is(moved, fsys.ErrNotExist):
		e.maybe = name
	}
	return err
}

// ring renames entries of which each wants the name of the next, and the last that of the first. Either all get their
// names, or all keep those they had, as far as the host does it.
func (w *renaming) ring(ring []*named) error {
	first, old := ring[0], make([]string, len(ring))
	for i, e := range ring {
		old[i] = e.at
	}
	interim, err := w.spec.TempPrefix.Name(w.files.Can(fsys.WindowsNames))
	if err != nil {
		return err
	}
	failed, err := first, w.step(w.ctx, first, interim)
	for i := len(ring) - 1; i > 0 && err == nil; i-- {
		failed, err = ring[i], w.step(w.ctx, ring[i], ring[i].Name)
	}
	if err == nil {
		failed, err = first, w.step(w.ctx, first, first.Name)
	}
	if err != nil {
		w.takeBack(ring, old)
	}
	for _, e := range ring {
		switch {
		case !e.open():
			w.progress.File()
		case e.at == interim || e.maybe == interim:
			w.progress.Fail(path.Join(path.Dir(w.now(e.Path)), interim), &InterimError{Name: old[0]})
		case e != failed && w.ctx.Err() == nil:
			w.progress.Fail(w.now(e.Path), &fsys.Error{Op: fsys.OpRename, Path: w.wanted(e), Kind: fsys.ErrExist})
		}
	}
	if err != nil {
		return w.fail(failed, err)
	}
	return nil
}

// takeBack gives the entries of a ring their old names, also after the end of the run. The first one, which has the
// interim name, rather takes its new one than keeps that.
func (w *renaming) takeBack(ring []*named, old []string) {
	back := func(e *named, name string) bool {
		if e.at == name {
			return true
		}
		ctx, stop := context.WithTimeout(context.WithoutCancel(w.ctx), cleanupTime)
		defer stop()
		err := w.step(ctx, e, name)
		// Every further call would only wait for the host once more.
		return !errors.Is(err, fsys.ErrDisconnected) && ctx.Err() == nil
	}
	for i := 1; i < len(ring); i++ {
		if !back(ring[i], old[i]) {
			return
		}
	}
	if first := ring[0]; back(first, old[0]) && first.at != old[0] {
		back(first, first.Name)
	}
}

// See returns what is at each of paths, for NewName.Was.
func See(ctx context.Context, files fsys.FS, paths []string) ([]fsys.Info, error) {
	ctx, end := fsys.AsOne(ctx)
	defer end()
	out, errs := make([]fsys.Info, len(paths)), make([]error, len(paths))
	var places []int
	for i := range paths {
		places = append(places, i)
	}
	each(places, func(i int) { out[i], errs[i] = files.Lstat(ctx, paths[i]) })
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}
