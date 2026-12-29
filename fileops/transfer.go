package fileops

import (
	"context"
	"errors"
	"path"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/jobs"
)

// What a Transfer refuses beside the errors of fsys.
var (
	ErrIntoItself = errors.New("a folder cannot go into itself")
	// ErrSameFile means that source and destination turned out to be one file under two names.
	ErrSameFile = errors.New("source and destination are the same file")
	ErrSpecial  = errors.New("a device, pipe or socket cannot be copied")
)

// parallel is how many files of one transfer are under way at once, so that small files do not wait for each answer
// of a distant host.
const parallel = 8

// TransferSpec says what to copy or move.
type TransferSpec struct {
	Move bool
	// Paths are entries of FromHost. Each goes under its own name into the folder Dir of ToHost, or stays in its folder
	// where Dir is empty, which makes a copy under another name.
	FromHost string
	Paths    []string
	ToHost   string
	Dir      string
	Connect  Connect
	// Ask decides a conflict; calls come one at a time. An error of it ends the transfer.
	Ask     func(context.Context, Conflict) (Answer, error)
	Journal *Journal
	// TempPrefix begins the name of a file at ToHost until it is complete.
	TempPrefix fsys.TempPrefix
}

// Transfer copies or moves entries with all they hold, within a host or between two. Links stay links.
//
// A file appears under its name only when it is complete. A move that has to copy deletes the source only after all of
// it is at the destination and was read back there.
type Transfer struct {
	spec  TransferSpec
	id    int
	roots []*item

	asking sync.Mutex
	// always holds the answers for all further conflicts of a kind.
	always map[ConflictKind]Choice

	mu sync.Mutex
	// temps are files under a temporary name, which have to go.
	temps map[string]bool
	// copies are the entries of a move that could not be renamed. Their sources go at the very end.
	copies []*item
	// emptied are the folders whose entries were renamed one by one into others, the outermost first.
	emptied []*item
}

// item is one entry on its way.
type item struct {
	src  string
	info fsys.Info
	// as is its name at the destination, empty for the one it has.
	as string
	// dir is the folder it goes to and dst its path there, which holds once decided is set. apart gives it a name of
	// its own there, and over is what it replaces or merges with.
	dir, dst       string
	decided, apart bool
	over           *fsys.Info
	state          itemState
	// after is the state at the destination.
	after fsys.Info
	// copied is how much of it counts in the progress.
	copied atomic.Int64
	// archive is the one at the source that holds it, or "".
	archive string
	// whole says that a rename moved it with all it holds, and gone that the source is deleted.
	whole, gone bool

	// The rest is for folders. listed says that kids is complete, and made that the folder is new at the destination.
	kids         []*item
	listed, made bool
}

// name is what it is called at the destination, unless that is taken.
func (it *item) name() string {
	if it.as != "" {
		return it.as
	}
	return path.Base(it.src)
}

// merging reports whether a folder takes the entries one by one into one that is there.
func (it *item) merging() bool { return it.decided && it.over != nil && it.info.Mode.IsDir() }

type itemState uint8

const (
	itemOpen itemState = iota
	itemDone
	// itemSkipped stays at the source because the person said so.
	itemSkipped
)

// NewTransfer returns the transfer. Run starts it.
func NewTransfer(s TransferSpec) *Transfer {
	t := &Transfer{spec: s, id: s.Journal.newID(), always: map[ConflictKind]Choice{}, temps: map[string]bool{}}
	paths := slices.Clone(s.Paths)
	slices.Sort(paths)
	for _, p := range slices.Compact(paths) {
		// What lies in a folder that goes as well goes with it.
		if !slices.ContainsFunc(t.roots, func(r *item) bool { return inside(p, r.src) }) {
			dir := s.Dir
			if dir == "" {
				dir = path.Dir(p)
			}
			t.roots = append(t.roots, &item{src: p, dir: dir})
		}
	}
	return t
}

// Placed are the chosen entries that are at their destination, by their paths there. It holds after Run.
func (t *Transfer) Placed() []string {
	var out []string
	for _, it := range t.roots {
		if it.state == itemDone {
			out = append(out, it.dst)
		}
	}
	return out
}

func inside(p, dir string) bool {
	return p == dir || strings.HasPrefix(p, strings.TrimSuffix(dir, "/")+"/")
}

// run is one Run of a Transfer.
type run struct {
	*Transfer
	// ctx ends with the first failure that stops everything, which is its cause.
	ctx      context.Context
	abort    context.CancelCauseFunc
	from, to fsys.FS
	progress *jobs.Progress
	// failed says that an entry was left out because of a failure.
	failed bool
	owners owners
	// packed are files from archives, which go in the order of those.
	packed []found
	// commands limits the commands that run on a host at once, since an SSH server allows few sessions.
	commands chan struct{}
}

// Run transfers everything that is not at its destination yet. It is the Run of a job.
func (t *Transfer) Run(ctx context.Context, p *jobs.Progress) error {
	if err := t.spec.Journal.begin(t.id, false); err != nil {
		return err
	}
	defer t.spec.Journal.end(t.id)
	ctx, end := fsys.AsOne(ctx)
	defer end()
	inner, abort := context.WithCancelCause(ctx)
	defer abort(nil)
	r := &run{Transfer: t, ctx: inner, abort: abort, progress: p, commands: make(chan struct{}, 2)}
	if err := r.connect(); err != nil {
		return err
	}
	if err := t.spec.TempPrefix.Check(r.to.Can(fsys.WindowsNames)); err != nil {
		return err
	}
	r.owners.files, r.owners.same = r.to, t.spec.FromHost == t.spec.ToHost
	r.removeTemps()
	err := r.all()
	t.record()
	return err
}

func (r *run) connect() (err error) {
	if r.from, err = r.spec.Connect(r.ctx, r.spec.FromHost); err != nil {
		return err
	}
	r.to = r.from
	if r.spec.ToHost != r.spec.FromHost {
		r.to, err = r.spec.Connect(r.ctx, r.spec.ToHost)
	}
	return err
}

func (r *run) all() error {
	open, err := r.check()
	if err != nil {
		return err
	}
	if r.spec.Move && r.spec.FromHost == r.spec.ToHost {
		open = r.rename(open)
	}
	if r.ctx.Err() == nil {
		r.scan(open)
		r.progress.Planned()
	}
	if r.ctx.Err() == nil {
		r.place(open)
	}
	r.finishFolders(open)
	for _, it := range r.roots {
		it.close()
	}
	if r.spec.Move {
		for _, it := range open {
			if !slices.Contains(r.copies, it) {
				r.copies = append(r.copies, it)
			}
		}
	}
	if r.ctx.Err() != nil {
		return context.Cause(r.ctx)
	}
	if r.spec.Move && !r.failed {
		r.deleteSources()
	}
	return nil
}

// close marks a folder as done once everything in it is.
func (it *item) close() bool {
	if it.state != itemOpen {
		return true
	}
	if finished := it.merging() || it.made && it.after.Mode != 0; !it.info.Mode.IsDir() || !it.listed || !finished {
		return false
	}
	done := true
	for _, kid := range it.kids {
		done = kid.close() && done
	}
	if done {
		it.state = itemDone
	}
	return done
}

// fail leaves it out, or ends the whole run where the rest would fail just the same.
func (r *run) fail(path string, err error) {
	if r.ctx.Err() != nil {
		return
	}
	r.note(path, err)
	if errors.Is(err, fsys.ErrDisconnected) || errors.Is(err, fsys.ErrNoSpace) || errors.Is(err, fsys.ErrDeclined) {
		r.abort(stopped(err))
	}
}

func (r *run) note(path string, err error) {
	r.mu.Lock()
	r.failed = true
	r.mu.Unlock()
	r.progress.Fail(path, err)
}

// check looks at the chosen entries and returns those that still have to go.
func (r *run) check() ([]*item, error) {
	dirs := map[string]string{}
	for _, it := range r.roots {
		if _, known := dirs[it.dir]; known || it.state != itemOpen {
			continue
		}
		dir, err := fsys.RealPath(r.ctx, r.to, it.dir)
		if err != nil {
			return nil, err
		}
		dirs[it.dir] = dir
	}
	var open []*item
	for _, it := range r.roots {
		if it.state != itemOpen {
			continue
		}
		info, err := r.from.Lstat(r.ctx, it.src)
		if err == nil {
			it.info, it.archive = info, r.archiveOf(it.src)
			err = r.checkPlace(it, dirs[it.dir])
		}
		if err != nil {
			r.fail(it.src, err)
		} else if it.state == itemOpen {
			open = append(open, it)
		}
		if r.ctx.Err() != nil {
			return nil, context.Cause(r.ctx)
		}
	}
	return open, r.allow(open)
}

// archiveOf looks once for each folder of the chosen entries.
func (r *run) archiveOf(name string) string {
	dir := path.Dir(name)
	for _, it := range r.roots {
		if it.src != name && it.info.Name != "" && path.Dir(it.src) == dir {
			return it.archive
		}
	}
	return fsys.ArchiveOf(r.ctx, r.from, name)
}

// allow asks what has to be asked before anything changes, also for the sources a move deletes at its end.
func (r *run) allow(open []*item) error {
	for _, it := range open {
		err := fsys.Allow(r.ctx, r.to, path.Join(it.dir, it.name()))
		if err == nil && r.spec.Move {
			err = fsys.Allow(r.ctx, r.from, it.src)
		}
		if err != nil {
			return stopped(err)
		}
	}
	return nil
}

// stopped ends a job as the person wants it where err is a no to a question.
func stopped(err error) error {
	if errors.Is(err, fsys.ErrDeclined) {
		return errors.Join(jobs.ErrStopped, err)
	}
	return err
}

// checkPlace compares places on one host with all links followed.
func (r *run) checkPlace(it *item, dir string) error {
	if r.spec.FromHost != r.spec.ToHost {
		return nil
	}
	parent, err := fsys.RealPath(r.ctx, r.from, path.Dir(it.src))
	if err != nil {
		return err
	}
	src := path.Join(parent, path.Base(it.src))
	switch {
	case it.info.Mode.IsDir() && inside(dir, src):
		return &fsys.Error{Op: fsys.OpRename, Path: it.src, Err: ErrIntoItself}
	case parent == dir && r.spec.Move && it.name() == path.Base(it.src):
		it.state = itemSkipped // it is there already
	case parent == dir && !r.spec.Move:
		it.apart = true
	}
	return nil
}

// temp returns a new name beside name and remembers it until keep or drop.
func (r *run) temp(name string) (string, error) {
	base, err := r.spec.TempPrefix.Name(r.to.Can(fsys.WindowsNames))
	if err != nil {
		return "", err
	}
	at := path.Join(path.Dir(name), base)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.temps[at] = true
	return at, nil
}

// renamed says that nothing stands under the temporary name any more.
func (r *run) renamed(temp string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.temps, temp)
}

// drop removes a temporary file, also after the end of the run. One that stays, such as after a lost connection, goes
// with the next run.
func (r *run) drop(temp string) {
	ctx, stop := context.WithTimeout(context.WithoutCancel(r.ctx), cleanupTime)
	defer stop()
	if err := r.to.Remove(ctx, temp); err == nil || errors.Is(err, fsys.ErrNotExist) {
		r.renamed(temp)
	}
}

func (r *run) removeTemps() {
	r.mu.Lock()
	temps := make([]string, 0, len(r.temps))
	for t := range r.temps {
		temps = append(temps, t)
	}
	r.mu.Unlock()
	for _, t := range temps {
		r.drop(t)
	}
}

// record writes everything that is at the destination by now into the journal.
func (t *Transfer) record() {
	rec := Record{Kind: Copy, Host: t.spec.ToHost, FromHost: t.spec.FromHost, id: t.id, When: time.Now()}
	if t.spec.Move {
		rec.Kind = Move
	}
	var add func(*item)
	add = func(it *item) {
		if it.made || it.whole || it.state == itemDone && !it.info.Mode.IsDir() {
			rec.Entries = append(rec.Entries, Entry{Path: it.dst, State: it.after, From: it.src, FromStays: !it.whole && !it.gone,
				Whole: it.whole && it.info.Mode.IsDir(), Replaced: it.over != nil})
		}
		if it.merging() && it.gone {
			rec.Left = append(rec.Left, Entry{Path: it.src, State: it.info})
		}
		for _, kid := range it.kids {
			add(kid)
		}
	}
	for _, it := range t.roots {
		add(it)
	}
	if len(rec.Entries)+len(rec.Left) > 0 {
		t.spec.Journal.add(rec)
	}
}
