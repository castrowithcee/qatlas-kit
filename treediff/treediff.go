package treediff

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"path"
	"slices"
	"sync"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/jobs"
)

// maxEntries bounds what a comparison holds.
var maxEntries = 1_000_000

var (
	// ErrTooMany means that the folders hold more than a comparison takes. What was found until then stays.
	ErrTooMany = errors.New("too many entries")
	// ErrSpecial is about an entry without a content to compare, such as a device.
	ErrSpecial = errors.New("neither file, folder nor link")
)

// Side is one of the two folders.
type Side struct {
	Files fsys.FS
	// Root is an absolute folder. The top of an archive ends with a slash.
	Root string
	// Remote says that the host is another device.
	Remote bool
}

func (s Side) at(name string) string {
	if name == "" {
		return s.Root
	}
	return path.Join(s.Root, name)
}

// The sides of a comparison, as an index.
const (
	Left = iota
	Right
)

// State is what a comparison says of an entry.
type State uint8

// The states of an entry.
const (
	// Same files have the same size and time, or the same content once that was compared.
	Same State = iota
	// Maybe is for files of the same size with other times, whose content was not compared.
	Maybe
	Different
	OnlyLeft
	OnlyRight
	// Unread entries could not be compared, see Entry.Errs. They never count as the same.
	Unread
	states
)

// Why says in what two entries differ.
type Why uint8

// The reasons of Different.
const (
	ByNothing Why = iota
	ByKind
	BySize
	ByContent
	// ByLink is for links that lead to different places.
	ByLink
)

// Entry is one entry of the folders. A folder only one side has stands for all that is below it, and one both sides have
// is no entry, only what it holds.
type Entry struct {
	// Path is relative to both roots.
	Path  string
	State State
	Why   Why
	// Checked says that the content was compared.
	Checked bool
	// Modes are the kinds of the entry on both sides, and Sizes those of files. They mean nothing for a side without it.
	Modes [2]fs.FileMode
	Sizes [2]int64
	// Errs says for Unread which side could not be read.
	Errs [2]error
}

// Files reports whether both sides have a file there.
func (e Entry) Files() bool {
	return e.State != OnlyLeft && e.State != OnlyRight && e.Modes[Left].IsRegular() && e.Modes[Right].IsRegular()
}

// open reports whether only the content can tell whether the files are the same.
func (e Entry) open() bool { return !e.Checked && e.Files() && e.Sizes[Left] == e.Sizes[Right] }

// Error is about one of the two folders as a whole.
type Error struct {
	Side int
	Err  error
}

func (e *Error) Error() string { return e.Err.Error() }
func (e *Error) Unwrap() error { return e.Err }

// Status says how far a comparison is.
type Status struct {
	// Counts holds how many entries there are by State.
	Counts [states]int
	// Open is how many files have the same size and no compared content, and Checked how many have one.
	Open, Checked int
	// Share is how much of the content Check has read, from 0 to 1.
	Share float64
}

// Comparison compares two folders. Status and Entries are safe also while Read or Check runs.
type Comparison struct {
	sides [2]Side

	mu      sync.Mutex
	entries []Entry
	status  Status
	// progress counts what Check reads, and bytes is what it has to.
	progress *jobs.Progress
	bytes    int64
}

// New returns a comparison that knows nothing yet. Read comes first, and then Check as often as wanted.
func New(left, right Side) *Comparison { return &Comparison{sides: [2]Side{left, right}} }

// Status returns how far the comparison is.
func (c *Comparison) Status() Status {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.status
	if c.progress != nil && c.bytes > 0 {
		s.Share = min(float64(c.progress.Done())/float64(c.bytes), 1)
	}
	return s
}

// Entries returns the entries with one of the states by path, up to limit of them, and how many there are.
func (c *Comparison) Entries(limit int, of ...State) (some []Entry, total int) {
	c.mu.Lock()
	for _, e := range c.entries {
		if slices.Contains(of, e.State) {
			some = append(some, e)
		}
	}
	c.mu.Unlock()
	slices.SortFunc(some, func(a, b Entry) int { return cmp.Compare(a.Path, b.Path) })
	total = len(some)
	if total > limit {
		some = slices.Clone(some[:limit])
	}
	return some, total
}

func (c *Comparison) add(entries []Entry) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, e := range entries {
		if len(c.entries) >= maxEntries {
			return ErrTooMany
		}
		c.entries = append(c.entries, e)
		c.count(e, 1)
	}
	return nil
}

// count takes e into the status, or out of it with -1. The caller holds the lock.
func (c *Comparison) count(e Entry, by int) {
	c.status.Counts[e.State] += by
	if e.open() {
		c.status.Open += by
	}
	if e.Checked {
		c.status.Checked += by
	}
}

// folders is how many folders are read at once on each side.
const folders = 16

// Read compares the folders by what the hosts tell of their entries. It follows no links.
func (c *Comparison) Read(ctx context.Context) error {
	ctx, end := fsys.AsOne(ctx)
	defer end()
	w := &walk{c: c, todo: []string{""}}
	w.free.L = &w.mu
	var all sync.WaitGroup
	for range folders {
		all.Go(func() { w.work(ctx) })
	}
	all.Wait()
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	return w.err
}

// walk goes through the folders both sides have. Those found last are read first, which keeps todo short.
type walk struct {
	c    *Comparison
	mu   sync.Mutex
	free sync.Cond
	todo []string
	busy int
	err  error
}

func (w *walk) work(ctx context.Context) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for {
		for len(w.todo) == 0 && w.busy > 0 && w.err == nil {
			w.free.Wait()
		}
		if len(w.todo) == 0 || w.err != nil {
			return
		}
		name := w.todo[len(w.todo)-1]
		w.todo = w.todo[:len(w.todo)-1]
		w.busy++
		w.mu.Unlock()
		below, err := w.c.folder(ctx, name)
		w.mu.Lock()
		w.busy--
		w.todo = append(w.todo, below...)
		if w.err == nil {
			w.err = err
		}
		w.free.Broadcast()
	}
}

// folder compares what one folder holds on both sides and returns the folders in it that both have.
func (c *Comparison) folder(ctx context.Context, name string) (below []string, err error) {
	var all [2]map[string]fsys.Info
	var errs [2]error
	var both sync.WaitGroup
	for i, s := range c.sides {
		both.Go(func() { all[i], errs[i] = fsys.Entries(ctx, s.Files, s.at(name)) })
	}
	both.Wait()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	for i, err := range errs {
		if err != nil && (name == "" || errors.Is(err, fsys.ErrDisconnected)) {
			return nil, &Error{i, err}
		}
	}
	if errs[Left] != nil || errs[Right] != nil {
		// What one side alone tells says nothing, so the folder stands for all that is below it.
		return nil, c.add([]Entry{{Path: name, State: Unread, Modes: [2]fs.FileMode{fs.ModeDir, fs.ModeDir}, Errs: errs}})
	}
	var found []Entry
	for base, left := range all[Left] {
		at := path.Join(name, base)
		right, ok := all[Right][base]
		switch {
		case !ok:
			found = append(found, Entry{Path: at, State: OnlyLeft, Modes: [2]fs.FileMode{Left: left.Mode.Type()}, Sizes: [2]int64{Left: size(left)}})
		case left.Mode.IsDir() && right.Mode.IsDir():
			below = append(below, at)
		default:
			e := c.judge(ctx, at, left, right)
			e.Path, e.Modes, e.Sizes = at, [2]fs.FileMode{left.Mode.Type(), right.Mode.Type()}, [2]int64{size(left), size(right)}
			found = append(found, e)
		}
	}
	for base, right := range all[Right] {
		if _, ok := all[Left][base]; !ok {
			found = append(found, Entry{Path: path.Join(name, base), State: OnlyRight, Modes: [2]fs.FileMode{Right: right.Mode.Type()}, Sizes: [2]int64{Right: size(right)}})
		}
	}
	return below, c.add(found)
}

func size(info fsys.Info) int64 {
	if !info.Mode.IsRegular() {
		return 0
	}
	return info.Size
}

// judge says what is known of an entry both sides have.
func (c *Comparison) judge(ctx context.Context, name string, left, right fsys.Info) Entry {
	switch {
	case left.Mode.Type() != right.Mode.Type():
		return Entry{State: Different, Why: ByKind}
	case left.NameOnly || right.NameOnly:
		e := Entry{State: Unread}
		for i, info := range []fsys.Info{left, right} {
			if info.NameOnly {
				e.Errs[i] = &fsys.Error{Op: fsys.OpLstat, Path: c.sides[i].at(name), Kind: fsys.ErrPermission}
			}
		}
		return e
	case left.Mode.Type() == fs.ModeSymlink:
		return c.links(ctx, name, left, right)
	case !left.Mode.IsRegular():
		return Entry{State: Unread, Errs: [2]error{ErrSpecial, ErrSpecial}}
	case left.Size != right.Size:
		return Entry{State: Different, Why: BySize}
	case left.Version().Same(right.Version()):
		return Entry{State: Same}
	}
	return Entry{State: Maybe}
}

// links compares where two links lead.
func (c *Comparison) links(ctx context.Context, name string, left, right fsys.Info) Entry {
	e := Entry{State: Same}
	targets := [2]string{left.Link, right.Link}
	for i, s := range c.sides {
		if targets[i] == "" {
			targets[i], e.Errs[i] = s.Files.ReadLink(ctx, s.at(name))
		}
	}
	switch {
	case e.Errs[Left] != nil || e.Errs[Right] != nil:
		e.State = Unread
	case targets[Left] != targets[Right]:
		e.State, e.Why = Different, ByLink
	}
	return e
}
