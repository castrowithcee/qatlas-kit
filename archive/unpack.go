package archive

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"math"
	"path"
	"slices"
	"strings"
	"sync"
	"time"
)

// Target is where a new folder or a new archive can appear. Local is one.
type Target interface {
	// WindowsNames reports whether an entry can only have a name that Windows allows.
	WindowsNames() bool
	// Lstat is that of Source. It is only asked for a name in the target itself.
	Lstat(ctx context.Context, name string) (Info, error)
	// Stage makes a new empty folder under a temporary name that only the user may look into, or nothing.
	Stage(ctx context.Context) (Stage, error)
}

// Stage is a folder that is not yet under its name. Its methods are safe for concurrent use.
//
// Names are relative to the folder, with slashes and without "..". A call never leads out of the folder, also where
// something else has put a link into it meanwhile. An error quotes every name in its text, as %q does.
type Stage interface {
	// Mkdir makes one folder. A name that is taken, also in the eyes of a file system that ignores case, is
	// fs.ErrExist, as it is for Create and Symlink.
	Mkdir(ctx context.Context, name string, perm fs.FileMode) error
	// Create makes a file with everything content returns until io.EOF. The system takes its umask off perm.
	Create(ctx context.Context, name string, perm fs.FileMode, content io.Reader) error
	// Open opens a file made before.
	Open(ctx context.Context, name string) (File, error)
	// Symlink makes a link that stores target. Where the system lets the user make none, the error is
	// errors.ErrUnsupported.
	Symlink(ctx context.Context, target, name string) error
	SetModTime(ctx context.Context, name string, t time.Time) error
	// Restrict takes the rights away from a file or folder that perm does not hold, where the system has such rights.
	Restrict(ctx context.Context, name string, perm fs.FileMode) error
	// Publish gives the folder its name in the target, in one step. It never replaces anything: that is fs.ErrExist,
	// after which Publish may be called again with another name.
	Publish(ctx context.Context, name string) error
	// PublishFile gives the file made as from its name in the target instead, just as Publish does it for the folder.
	PublishFile(ctx context.Context, from, name string) error
	// Discard removes what is left under the temporary name, which is only the rest after Publish. It is always the
	// last call.
	Discard(ctx context.Context) error
}

// Progress is how far Unpack or Pack is.
type Progress struct {
	// Entry is the name of the entry in work.
	Entry string
	// Files counts everything but folders.
	Files, TotalFiles int
	Bytes, TotalBytes int64
}

// UnpackOptions tune Archive.Unpack. The zero value is safe.
type UnpackOptions struct {
	// Progress takes how far the work is. It is called often and never twice at once.
	Progress func(Progress)
	// Another gives the name to try after n names were taken, or "" to give up. Without it a name that is taken is
	// fs.ErrExist at once.
	Another func(n int) string
	// OutsideLinks makes also the links that lead out of the folder, as they are in the archive. Nothing is written
	// through them, but who follows one later leaves the folder.
	OutsideLinks bool
}

// Left is an entry that is not in the unpacked folder or in the new archive.
type Left struct {
	// Name is that of the entry in the archive or, for Pack, in the Source. It can hold anything.
	Name string
	Err  error
}

// Unpacked is what Unpack made.
type Unpacked struct {
	// Name is that of the new folder in the target, or "" after an error.
	Name string
	// Left are the entries that stay out, with the reason.
	Left []Left
	// Leftover is why something is still in the target under a temporary name, also after an error.
	Leftover error
}

const (
	// blockSize is up to which size a file is held in memory, and how much of a larger one is read at once.
	blockSize = 1 << 20
	// parallel is how many entries are written at once, so that small ones do not wait for each answer of a distant
	// target.
	parallel = 8
	// clearTime bounds the end of work that failed or was stopped, which may have to delete many files.
	clearTime = 2 * time.Minute
)

// Unpack makes the folder name in the target with all the archive holds. The folder appears only when it is complete, and
// never in place of something else. After an error there is nothing under its name. A stop gives the cause of ctx.
func (a *Archive) Unpack(ctx context.Context, to Target, name string, opts UnpackOptions) (Unpacked, error) {
	r := &unpacking{Archive: a, target: to, windows: to.WindowsNames(), opts: opts}
	out, err := r.all(ctx, name)
	if err != nil && ctx.Err() != nil {
		err = context.Cause(ctx)
	}
	return out, err
}

func (r *unpacking) all(ctx context.Context, name string) (out Unpacked, err error) {
	if err := checkNew(name, r.windows); err != nil {
		return out, err
	}
	if r.opts.Another == nil {
		if err := free(ctx, r.target, name); err != nil {
			return out, err
		}
	}
	found, err := r.Entries(ctx)
	if err == nil {
		err = r.sort(ctx, found)
	}
	if err == nil {
		r.stage, err = r.target.Stage(ctx)
	}
	if err != nil {
		return out, err
	}
	if err = r.run(ctx); err == nil {
		out.Name, err = r.publish(ctx, name)
	}
	if err == nil {
		out.Left = r.left
	}
	out.Leftover = discard(ctx, r.stage)
	return out, err
}

// discard also works after a stop.
func discard(ctx context.Context, stage Stage) error {
	ctx, stop := context.WithTimeout(context.WithoutCancel(ctx), clearTime)
	defer stop()
	return stage.Discard(ctx)
}

// free fails where name is taken, so that nobody waits for something that has no place.
func free(ctx context.Context, to Target, name string) error {
	_, err := to.Lstat(ctx, name)
	if err == nil {
		return named(name, fs.ErrExist)
	}
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// oneName reports whether name can be that of one entry.
func oneName(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, "/\x00")
}

// checkNew refuses what cannot be the name of something new in the target.
func checkNew(name string, windows bool) error {
	if !oneName(name) {
		return named(name, fs.ErrInvalid)
	}
	if windows {
		if err := windowsName(name); err != nil {
			return named(name, err)
		}
	}
	return nil
}

// unpacking is one call of Unpack.
type unpacking struct {
	*Archive
	target  Target
	stage   Stage
	windows bool
	opts    UnpackOptions

	// Links come last, so that nothing is written through one. again are files that others before them hold already.
	folders, files, again, links []Entry
	// closed are files that nobody may read, though their content is needed once more.
	closed map[string]bool
	// written is how much the archive really unpacked to.
	written int64

	mu       sync.Mutex
	progress Progress
	left     []Left
}

// sort tells what is made and in which order, and what stays out.
func (r *unpacking) sort(ctx context.Context, found []Entry) error {
	r.closed = map[string]bool{}
	for _, name := range r.cat.replaced {
		r.leave(name, named(name, ErrReplaced))
	}
	for _, e := range found {
		if err := ctx.Err(); err != nil {
			return err
		}
		kind := e.Info.Mode.Type()
		if err := r.staysOut(e); err != nil {
			r.leave(e.Name, err)
			continue
		}
		if e.Err != nil {
			return e.Err
		}
		switch {
		case kind == fs.ModeDir:
			r.folders = append(r.folders, e)
			continue
		case kind == fs.ModeSymlink:
			r.links = append(r.links, e)
		case e.Same != "":
			r.again = append(r.again, e)
			r.closed[e.Same] = r.closed[e.Same] || e.Info.Mode&0o400 == 0
		default:
			r.files = append(r.files, e)
		}
		r.progress.TotalFiles++
		if kind != 0 {
			continue
		}
		if e.Info.Size < 0 || e.Info.Size > r.cat.opts.MaxBytes-r.progress.TotalBytes {
			return ErrTooLarge
		}
		r.progress.TotalBytes += e.Info.Size
	}
	return nil
}

// staysOut is the reason why e is not made, or nil.
func (r *unpacking) staysOut(e Entry) error {
	kind := e.Info.Mode.Type()
	if kind != 0 && kind != fs.ModeDir && kind != fs.ModeSymlink {
		if e.Err != nil {
			return e.Err
		}
		return named(e.Name, ErrSpecial)
	}
	if r.windows {
		// A file cannot be made either when the one it repeats is not there.
		for elem := range strings.SplitSeq(path.Join(e.Name, e.Same), "/") {
			if err := windowsName(elem); err != nil {
				return named(e.Name, err)
			}
		}
	}
	if kind == fs.ModeSymlink && e.Err == nil && !r.opts.OutsideLinks && !r.cat.stays(e.Name, e.Info.Link, r.windows) {
		return named(e.Name, ErrOutside)
	}
	return nil
}

func (r *unpacking) leave(name string, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.left = append(r.left, Left{name, err})
}

// step changes the progress and tells of it.
func (r *unpacking) step(change func(*Progress)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	change(&r.progress)
	if r.opts.Progress != nil {
		r.opts.Progress(r.progress)
	}
}

func (r *unpacking) run(ctx context.Context) error {
	for _, e := range r.folders {
		perm := fs.FileMode(0o777)
		if !e.Implied {
			perm = e.Info.Mode.Perm() | 0o700
		}
		if err := r.stage.Mkdir(ctx, e.Name, perm); err != nil {
			return err
		}
	}
	err := r.each(ctx, r.files, func(ctx context.Context, e Entry) (func(context.Context) error, error) {
		f, err := r.Open(ctx, e.Name)
		return r.file(ctx, f, err, e)
	})
	if err == nil {
		err = r.each(ctx, r.again, func(ctx context.Context, e Entry) (func(context.Context) error, error) {
			f, err := r.stage.Open(ctx, e.Same)
			return r.file(ctx, f, err, e)
		})
	}
	if err == nil {
		err = r.each(ctx, r.links, func(_ context.Context, e Entry) (func(context.Context) error, error) {
			return func(ctx context.Context) error { return r.link(ctx, e) }, nil
		})
	}
	if err == nil {
		err = r.dress(ctx)
	}
	return err
}

// each calls begin for one entry after the other, as the archive is read in order, and what that returns for several at
// once.
func (r *unpacking) each(ctx context.Context, entries []Entry, begin func(context.Context, Entry) (func(context.Context) error, error)) error {
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	var workers sync.WaitGroup
	ends := make(chan func(context.Context) error)
	for range min(parallel, len(entries)) {
		workers.Go(func() {
			for end := range ends {
				if ctx.Err() != nil {
					continue
				}
				if err := end(ctx); err != nil {
					stop(err)
				}
			}
		})
	}
	for _, e := range entries {
		if ctx.Err() != nil {
			break
		}
		r.step(func(p *Progress) { p.Entry = e.Name })
		end, err := begin(ctx, e)
		if err != nil {
			stop(err)
			break
		}
		ends <- end
	}
	close(ends)
	workers.Wait()
	return context.Cause(ctx)
}

// file reads f, the content of e. A small one is written later, a large one at once.
func (r *unpacking) file(ctx context.Context, f File, err error, e Entry) (func(context.Context) error, error) {
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	size := e.Info.Size
	content := &counted{r: r, in: io.NewSectionReader(readerAt{ctx, f}, 0, size), left: size}
	if size > blockSize {
		if err := r.write(ctx, e, bufio.NewReaderSize(content, blockSize)); err != nil {
			return nil, err
		}
		return func(ctx context.Context) error { return r.finish(ctx, e) }, nil
	}
	data := make([]byte, size)
	if _, err := io.ReadFull(content, data); err != nil {
		return nil, err
	}
	return func(ctx context.Context) error {
		if err := r.write(ctx, e, bytes.NewReader(data)); err != nil {
			return err
		}
		return r.finish(ctx, e)
	}, nil
}

// readerAt binds a File to a context.
type readerAt struct {
	ctx context.Context
	f   File
}

func (r readerAt) ReadAt(p []byte, off int64) (int, error) { return r.f.ReadAt(r.ctx, p, off) }

// counted counts what comes out of the archive. Only one is in use at a time.
type counted struct {
	r    *unpacking
	in   io.Reader
	left int64
}

func (c *counted) Read(p []byte) (int, error) {
	n, err := c.in.Read(p)
	c.left -= int64(n)
	if c.r.written += int64(n); c.r.written > c.r.cat.opts.MaxBytes {
		return 0, ErrTooLarge
	}
	c.r.step(func(p *Progress) { p.Bytes += int64(n) })
	if err == io.EOF && c.left > 0 {
		err = ErrChanged // it got shorter
	}
	return n, err
}

func (r *unpacking) write(ctx context.Context, e Entry, content io.Reader) error {
	perm := e.Info.Mode.Perm()
	if r.closed[e.Name] {
		perm |= 0o400
	}
	return r.stage.Create(ctx, e.Name, perm, content)
}

func (r *unpacking) finish(ctx context.Context, e Entry) error {
	err := r.date(ctx, e)
	if err == nil {
		r.step(func(p *Progress) { p.Files++ })
	}
	return err
}

// date sets the time of an entry, unless it is one that SFTP and older file systems have no number for.
func (r *unpacking) date(ctx context.Context, e Entry) error {
	if at := e.Info.ModTime.Unix(); at < 0 || at > math.MaxUint32 {
		return nil
	}
	return r.stage.SetModTime(ctx, e.Name, e.Info.ModTime)
}

func (r *unpacking) link(ctx context.Context, e Entry) error {
	err := r.stage.Symlink(ctx, e.Info.Link, e.Name)
	// Windows lets not everybody make links, and none that begins with "/". The rest is of use without them.
	if errors.Is(err, errors.ErrUnsupported) || r.windows && (errors.Is(err, fs.ErrPermission) || errors.Is(err, fs.ErrInvalid)) {
		r.leave(e.Name, err)
		return nil
	}
	if err == nil {
		r.step(func(p *Progress) { p.Files++ })
	}
	return err
}

// dress gives the folders their times and rights, the deepest first.
func (r *unpacking) dress(ctx context.Context) error {
	for _, e := range r.files {
		if perm := e.Info.Mode.Perm(); r.closed[e.Name] {
			if err := r.stage.Restrict(ctx, e.Name, perm); err != nil {
				return err
			}
		}
	}
	for _, e := range slices.Backward(r.folders) {
		if err := ctx.Err(); err != nil {
			return err
		}
		if e.Implied {
			continue
		}
		if err := r.date(ctx, e); err != nil {
			return err
		}
		if perm := e.Info.Mode.Perm(); perm&0o700 != 0o700 {
			if err := r.stage.Restrict(ctx, e.Name, perm); err != nil {
				return err
			}
		}
	}
	return nil
}

// publish gives the new folder its name, unless the archive changed meanwhile.
func (r *unpacking) publish(ctx context.Context, name string) (string, error) {
	now, err := r.Archive.file.Stat(ctx)
	if err != nil {
		return "", err
	}
	if !now.sameContent(r.cat.archive) {
		return "", ErrChanged
	}
	for n := 1; ; n++ {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		err := r.stage.Publish(ctx, name)
		if err == nil {
			return name, nil
		}
		if !errors.Is(err, fs.ErrExist) || r.opts.Another == nil {
			return "", err
		}
		next := r.opts.Another(n)
		if next == "" {
			return "", err
		}
		if err := checkNew(next, r.windows); err != nil {
			return "", err
		}
		name = next
	}
}
