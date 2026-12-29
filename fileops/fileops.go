package fileops

import (
	"context"
	"errors"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/trash"
)

// Kind names an operation.
type Kind string

// The kinds of operation.
const (
	Create Kind = "create"
	Rename Kind = "rename"
	Copy   Kind = "copy"
	Move   Kind = "move"
	Delete Kind = "delete"
	// SetRights is a SecurityChange.
	SetRights Kind = "rights"
)

// Record is one finished operation with what it takes to undo it.
type Record struct {
	Kind Kind
	Host string
	When time.Time
	// FromHost is where the entries of a Copy or Move came from; they are on Host now.
	FromHost string
	// Entries are what the operation left behind: every new entry of a Create, Copy or Move, a folder before what is
	// in it, or the entries of a Rename under their new paths. Those of a Delete lie in the trash, and those of SetRights
	// got other rights.
	Entries []Entry
	// Left are the folders on FromHost that a Move deleted after everything in them went into folders that were there
	// already, a folder before what was in it.
	Left []Entry
	// Lost is how many entries a Delete deleted for good.
	Lost int

	// id is the number of the operation, which keeps one record over all its runs.
	id int
}

// Entry is a path and its state right after the operation. Who undoes the operation compares it with the state
// then. A State without a name means that it could not be read.
type Entry struct {
	Path  string
	State fsys.Info
	// From is the path before a Rename, or the one on FromHost a Copy or Move took the entry from. FromStays says that it is still there, as after
	// a Copy and after a Move that could not end.
	From      string
	FromStays bool
	// Whole marks a folder that moved or got its name as one. What it holds is no entry of its own.
	Whole bool
	// Replaced says that the entry took the place of a file, which is gone.
	Replaced bool

	// item is the entry in the trash after a Delete.
	item trash.Item
	// was and now are the rights before and after SetRights.
	was, now *fsys.Security
}

// maxRecords is how many operations a Journal keeps.
const maxRecords = 100

// Journal holds the last operations of this run. Its methods are safe for concurrent use.
type Journal struct {
	mu      sync.Mutex
	records []Record
	lastID  int
	// busy are the operations that run, and undone those that were taken back, at least in part.
	busy, undone map[int]bool
}

// What keeps an operation from starting.
var (
	// ErrBusy means that the operation still runs.
	ErrBusy = errors.New("the operation still runs")
	// ErrUndone means that the operation was taken back. Going on with it could delete what came back.
	ErrUndone = errors.New("the operation was undone")
)

// begin marks an operation as running until end.
func (j *Journal) begin(id int, undo bool) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	switch {
	case j.busy[id]:
		return ErrBusy
	case j.undone[id] && !undo:
		return ErrUndone
	}
	if j.busy == nil {
		j.busy, j.undone = map[int]bool{}, map[int]bool{}
	}
	j.busy[id] = true
	return nil
}

func (j *Journal) end(id int) {
	j.mu.Lock()
	defer j.mu.Unlock()
	delete(j.busy, id)
}

// takenBack notes that the operation is being undone, and with done that nothing of it is left.
func (j *Journal) takenBack(id int, done bool) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.undone[id] = true
	if done {
		j.records = slices.DeleteFunc(j.records, func(r Record) bool { return r.id == id })
	}
}

// Last is the newest operation.
func (j *Journal) Last() (Record, bool) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if len(j.records) == 0 {
		return Record{}, false
	}
	return j.records[len(j.records)-1], true
}

func (j *Journal) add(r Record) {
	j.mu.Lock()
	defer j.mu.Unlock()
	r.When = time.Now()
	if r.id == 0 {
		j.lastID++
		r.id = j.lastID
	}
	if i := slices.IndexFunc(j.records, func(old Record) bool { return old.id == r.id }); i >= 0 {
		j.records = slices.Delete(j.records, i, i+1)
	}
	j.records = append(j.records, r)
	if len(j.records) > maxRecords {
		j.records = append([]Record(nil), j.records[1:]...)
	}
}

// newID returns a number for an operation that may run several times.
func (j *Journal) newID() int {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.lastID++
	return j.lastID
}

// Host is where operations run and the journal they go to.
type Host struct {
	Name    string
	Files   fsys.FS
	Journal *Journal
}

// CreateFile makes an empty file at name below dir, with the folders in between that are missing. Nothing that
// exists is replaced; that is fsys.ErrExist.
func (h Host) CreateFile(ctx context.Context, dir, name string) error {
	return h.create(ctx, dir, name, func(at string) error { return h.Files.Create(ctx, at, 0o666, strings.NewReader("")) })
}

// CreateFolder is CreateFile for a folder.
func (h Host) CreateFolder(ctx context.Context, dir, name string) error {
	return h.create(ctx, dir, name, func(at string) error { return h.Files.Mkdir(ctx, at, 0o777) })
}

// CreateLink is CreateFile for a symlink that stores target as given, so a relative one counts from the folder of
// the link.
func (h Host) CreateLink(ctx context.Context, dir, name, target string) error {
	return h.create(ctx, dir, name, func(at string) error { return h.Files.Symlink(ctx, target, at) })
}

// Created notes new entries that another package has made, so that they can be undone as those of CreateFile.
// A folder goes as one with all it holds.
func (h Host) Created(ctx context.Context, paths ...string) {
	made := h.states(ctx, paths)
	for i := range made {
		made[i].Whole = made[i].State.Mode.IsDir()
	}
	h.Journal.add(Record{Kind: Create, Host: h.Name, Entries: made})
}

func (h Host) create(ctx context.Context, dir, name string, last func(at string) error) error {
	if CheckPath(name) != OK {
		return &fsys.Error{Op: fsys.OpCreate, Path: path.Join(dir, name), Kind: fsys.ErrInvalid}
	}
	ctx, end := fsys.AsOne(ctx)
	defer end()
	var made []string
	names := strings.Split(name, "/")
	at := dir
	var err error
	for i, n := range names {
		at = path.Join(at, n)
		isNew := true
		if i == len(names)-1 {
			err = last(at)
		} else {
			isNew, err = h.folder(ctx, at)
		}
		if err != nil {
			break
		}
		if isNew {
			made = append(made, at)
		}
	}
	if err != nil {
		made = h.takeBack(ctx, made)
	}
	if len(made) > 0 {
		h.Journal.add(Record{Kind: Create, Host: h.Name, Entries: h.states(ctx, made)})
	}
	return err
}

// folder makes sure that at is a folder and reports whether it is new.
func (h Host) folder(ctx context.Context, at string) (isNew bool, err error) {
	exists := func() bool {
		info, err := h.Files.Stat(ctx, at)
		return err == nil && info.Mode.IsDir()
	}
	if exists() {
		return false, nil
	}
	err = h.Files.Mkdir(ctx, at, 0o777)
	if errors.Is(err, fsys.ErrExist) && exists() {
		return false, nil // another program was faster
	}
	return err == nil, err
}

// cleanupTime bounds what follows an operation, also one that was stopped.
const cleanupTime = 10 * time.Second

// takeBack removes the folders of an operation that failed and returns those that stay.
func (h Host) takeBack(ctx context.Context, made []string) []string {
	ctx, stop := context.WithTimeout(context.WithoutCancel(ctx), cleanupTime)
	defer stop()
	for len(made) > 0 && h.Files.Remove(ctx, made[len(made)-1]) == nil {
		made = made[:len(made)-1]
	}
	return made
}

func (h Host) states(ctx context.Context, paths []string) []Entry {
	ctx, stop := context.WithTimeout(context.WithoutCancel(ctx), cleanupTime)
	defer stop()
	out := make([]Entry, len(paths))
	for i, p := range paths {
		out[i].Path = p
		if info, err := h.Files.Lstat(ctx, p); err == nil {
			out[i].State = info
		}
	}
	return out
}

// Rename gives the entry at from another name in its folder. It replaces nothing; that is fsys.ErrExist. A change of
// only the letter case works on every file system.
func (h Host) Rename(ctx context.Context, from, name string) error {
	to := path.Join(path.Dir(from), name)
	if CheckName(name) != OK {
		return &fsys.Error{Op: fsys.OpRename, Path: to, Kind: fsys.ErrInvalid}
	}
	ctx, end := fsys.AsOne(ctx)
	defer end()
	if err := h.Files.Rename(ctx, from, to); err != nil {
		return err
	}
	made := h.states(ctx, []string{to})
	made[0].From, made[0].Whole = from, made[0].State.Mode.IsDir()
	h.Journal.add(Record{Kind: Rename, Host: h.Name, Entries: made})
	return nil
}
