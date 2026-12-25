package archive

import (
	"bufio"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"
	"sync"
)

// Why Pack makes no archive, beside the errors of the Source and the Target.
var (
	// ErrIncomplete means that something could not be read. Packed.Unread names it.
	ErrIncomplete = errors.New("something could not be read, so no archive was made")
	ErrNothing    = errors.New("there is nothing that can go into an archive")
)

// PackOptions tune Pack. The zero value is safe.
type PackOptions struct {
	// Format is "zip", "tar.gz" or that of a Compression with a NewWriter. Empty means the one that the ending of the
	// name tells.
	Format string
	// Compressions are written beside gzip.
	Compressions []Compression
	// MaxEntries and MaxBytes are how much goes into an archive, counted as Read and Unpack do, so that these take it
	// with the same limits; 0 means DefaultMaxEntries and DefaultMaxBytes.
	MaxEntries int
	MaxBytes   int64
	// Progress takes how far the work is. It is called often and never twice at once.
	Progress func(Progress)
}

// Packed is what Pack made.
type Packed struct {
	// Name is that of the archive in the target, or "" after an error.
	Name string
	// Left are the entries that stay out, with the reason, also after an error.
	Left []Left
	// Unread are the entries that could not be read, where the error is ErrIncomplete.
	Unread []Left
	// Leftover is why something is still in the target under a temporary name, also after an error.
	Leftover error
}

// Pack makes the archive name in the target from entries of a Source, each with all it holds. Their names in the archive
// count from the deepest folder that holds all of them, and "." stands for everything the Source has. The archive
// appears only when it is complete, and never in place of something else. After an error there is nothing under its name.
//
// A stop gives the cause of ctx. A Source that has lost its connection for good can stop ctx itself, as Pack otherwise
// tries the other entries as well to name all that cannot be read.
func Pack(ctx context.Context, from Source, names []string, to Target, name string, opts PackOptions) (Packed, error) {
	r := &packing{from: from, opts: opts}
	err := r.all(ctx, names, to, name)
	if err != nil && ctx.Err() != nil {
		err = context.Cause(ctx)
	}
	return r.out, err
}

// packing is one call of Pack.
type packing struct {
	from     Source
	opts     PackOptions
	limits   Options
	format   format
	progress Progress
	out      Packed
}

// toPack is one entry of the new archive.
type toPack struct {
	// name is the path in the Source, and inner the one in the archive.
	name, inner string
	info        Info
}

func (r *packing) all(ctx context.Context, names []string, to Target, name string) (err error) {
	r.limits, err = Options{Compressions: r.opts.Compressions, MaxEntries: r.opts.MaxEntries, MaxBytes: r.opts.MaxBytes}.check()
	if err != nil {
		return err
	}
	if r.format, err = packFormat(name, r.opts); err != nil {
		return err
	}
	if err := checkNew(name, to.WindowsNames()); err != nil {
		return err
	}
	roots, base, err := choose(names)
	if err != nil {
		return err
	}
	if err := free(ctx, to, name); err != nil {
		return err
	}
	// Before anything is written, so that the archive never holds itself.
	entries, err := r.scan(ctx, roots, base)
	if err != nil {
		return err
	}
	if err := r.plan(entries); err != nil {
		return err
	}
	stage, err := to.Stage(ctx)
	if err != nil {
		return err
	}
	if err = r.fill(ctx, stage, name, entries); err == nil {
		err = ctx.Err()
	}
	if err == nil {
		err = stage.PublishFile(ctx, name, name)
	}
	if err == nil {
		r.out.Name = name
	}
	r.out.Leftover = discard(ctx, stage)
	return err
}

// packFormat is what opts or the ending of name ask for.
func packFormat(name string, opts PackOptions) (format, error) {
	for _, f := range formats(opts.Compressions) {
		if _, ok := f.stem(name); f.name != opts.Format && (opts.Format != "" || !ok) {
			continue
		}
		if f.name == zipped || f.pack != nil {
			return f, nil
		}
		break
	}
	return format{}, fmt.Errorf("%w: no way to pack %q as %q", errors.ErrUnsupported, name, opts.Format)
}

// choose returns the names without those that others hold already, and the deepest folder that holds them all.
func choose(names []string) (roots []string, base string, err error) {
	for _, name := range names {
		if name != "." && slices.ContainsFunc(strings.Split(name, "/"), func(elem string) bool { return !oneName(elem) }) {
			return nil, "", named(name, fs.ErrInvalid)
		}
	}
	for _, name := range slices.Compact(slices.Sorted(slices.Values(names))) {
		if !slices.ContainsFunc(names, func(dir string) bool { return dir != name && inside(name, dir) }) {
			roots = append(roots, name)
		}
	}
	for i, name := range roots {
		dir := path.Dir(name)
		if i == 0 {
			base = dir
		}
		for !inside(dir, base) {
			base = path.Dir(base)
		}
	}
	return roots, base, nil
}

func inside(name, dir string) bool {
	return dir == "." || name == dir || strings.HasPrefix(name, dir+"/")
}

// scanner reads trees. A Source can be anything, so it need not end by itself.
type scanner struct {
	from       Source
	base       string
	maxEntries int
	stop       context.CancelCauseFunc
	folders    sync.WaitGroup
	// room is how many folders are read at once.
	room chan struct{}

	mu              sync.Mutex
	entries         []toPack
	special, unread []Left
}

// scan finds the roots and all they hold, a folder right before what is in it.
func (r *packing) scan(ctx context.Context, roots []string, base string) ([]toPack, error) {
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	s := &scanner{from: r.from, base: base, maxEntries: r.limits.MaxEntries, stop: stop, room: make(chan struct{}, parallel)}
	for _, name := range roots {
		if name == "." {
			s.add(ctx, name, Info{Mode: fs.ModeDir})
		} else if info, err := r.from.Lstat(ctx, name); err != nil {
			s.miss(name, err)
		} else {
			s.add(ctx, name, info)
		}
	}
	s.folders.Wait()
	if ctx.Err() != nil {
		return nil, context.Cause(ctx)
	}
	slices.SortFunc(s.entries, func(a, b toPack) int { return comparePaths(a.name, b.name) })
	for _, left := range [][]Left{s.special, s.unread} {
		slices.SortFunc(left, func(a, b Left) int { return comparePaths(a.Name, b.Name) })
	}
	r.out.Left, r.out.Unread = s.special, s.unread
	switch {
	case len(s.unread) > 0:
		return nil, r.incomplete()
	case len(s.entries) == 0:
		return nil, ErrNothing
	}
	return s.entries, nil
}

func comparePaths(a, b string) int {
	return cmp.Compare(strings.ReplaceAll(a, "/", "\x00"), strings.ReplaceAll(b, "/", "\x00"))
}

func (r *packing) incomplete() error {
	return fmt.Errorf("%w: %w", ErrIncomplete, r.out.Unread[0].Err)
}

func (s *scanner) miss(name string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.unread = append(s.unread, Left{name, err})
}

func (s *scanner) add(ctx context.Context, name string, info Info) {
	inner, kind := name, info.Mode.Type()
	if s.base != "." {
		inner = strings.TrimPrefix(name, s.base+"/")
	}
	switch {
	case len(inner) > maxPath:
		s.stop(errLongPath)
		return
	case kind == 0 && info.Size < 0, kind == fs.ModeSymlink && (info.Link == "" || len(info.Link) > maxTarget || strings.ContainsRune(info.Link, 0)):
		s.miss(name, named(name, fs.ErrInvalid))
		return
	}
	s.mu.Lock()
	switch {
	case name == ".":
	case kind == 0, kind == fs.ModeDir, kind == fs.ModeSymlink:
		s.entries = append(s.entries, toPack{name, inner, info})
	default:
		s.special = append(s.special, Left{name, named(name, ErrSpecial)})
	}
	if max(len(s.entries), len(s.special)) > s.maxEntries {
		s.stop(ErrTooLarge)
	}
	s.mu.Unlock()
	if kind == fs.ModeDir {
		s.folders.Go(func() { s.list(ctx, name) })
	}
}

func (s *scanner) list(ctx context.Context, name string) {
	s.room <- struct{}{}
	defer func() { <-s.room }()
	if ctx.Err() != nil {
		return
	}
	kids, err := s.from.List(ctx, name)
	if err != nil {
		s.miss(name, err)
		return
	}
	seen := make(map[string]bool, len(kids))
	for _, kid := range kids {
		at := name + "/" + kid.Name // which path.Join would clean
		if name == "." {
			at = kid.Name
		}
		switch {
		case !oneName(kid.Name):
			s.miss(at, named(at, fs.ErrInvalid))
		case !seen[kid.Name]: // a folder that changes while it is read may name one twice
			seen[kid.Name] = true
			s.add(ctx, at, kid)
		}
	}
}

// plan counts what there is to do, and holds it against the limits as the reader of an archive does.
func (r *packing) plan(entries []toPack) error {
	b := newBuilder(Info{}, r.limits.MaxEntries)
	for _, e := range entries {
		inner := e.inner
		if e.info.Mode.IsDir() {
			inner += "/"
		}
		if err := b.add(inner, &node{info: e.info}); err != nil {
			return err
		}
		if e.info.Mode.IsRegular() {
			if err := r.count(e.info.Size); err != nil {
				return err
			}
		}
		if !e.info.Mode.IsDir() {
			r.progress.TotalFiles++
		}
	}
	return nil
}

func (r *packing) count(size int64) error {
	if size > r.limits.MaxBytes-r.progress.TotalBytes {
		return ErrTooLarge
	}
	r.progress.TotalBytes += size
	return nil
}

func (r *packing) step(change func(*Progress)) {
	change(&r.progress)
	if r.opts.Progress != nil {
		r.opts.Progress(r.progress)
	}
}

// errCut means that the target took no more of the archive.
var errCut = errors.New("the target did not take the whole archive")

// fill writes the archive into stage, under the name that it gets, as an error tells it.
func (r *packing) fill(ctx context.Context, stage Stage, name string, entries []toPack) error {
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	out, in := io.Pipe()
	done := make(chan error, 1)
	go func() {
		err := r.write(ctx, in, entries)
		_ = in.CloseWithError(err)
		done <- err
	}()
	err := stage.Create(ctx, name, 0o666, out)
	stop(errCut)
	_ = out.CloseWithError(errCut)
	// What went wrong first is what counts.
	if werr := <-done; werr != nil && (err == nil || !errors.Is(werr, errCut)) {
		return werr
	}
	return err
}

// write writes the archive to out. After something could not be read, it only looks for more of that.
func (r *packing) write(ctx context.Context, out io.Writer, entries []toPack) error {
	buffer := bufio.NewWriterSize(out, blockSize)
	to, err := newPacker(r.format, buffer, r.limits.MaxBytes)
	if err != nil {
		return err
	}
	for _, e := range entries {
		r.step(func(p *Progress) { p.Entry = e.name })
		err := r.add(ctx, to, e)
		var bad unreadable
		switch {
		case ctx.Err() != nil:
			return context.Cause(ctx)
		case errors.As(err, &bad):
			r.out.Unread = append(r.out.Unread, Left{e.name, bad.error})
		case err != nil:
			return err
		case !e.info.Mode.IsDir():
			r.step(func(p *Progress) { p.Files++ })
		}
	}
	if len(r.out.Unread) > 0 {
		return r.incomplete()
	}
	if err := to.Close(); err != nil {
		return err
	}
	return buffer.Flush()
}

// unreadable is a failure of an entry and not of the archive.
type unreadable struct{ error }

// add packs one entry, or only tries to open it where the archive is lost already.
func (r *packing) add(ctx context.Context, to packer, e toPack) error {
	look := len(r.out.Unread) > 0
	if !e.info.Mode.IsRegular() {
		if look {
			return nil
		}
		return to.add(e, strings.NewReader(""))
	}
	f, err := r.from.Open(ctx, e.name)
	if err != nil {
		return unreadable{err}
	}
	defer func() { _ = f.Close() }()
	if look {
		return nil
	}
	was, err := f.Stat(ctx)
	if err == nil && was.Size < 0 {
		err = named(e.name, fs.ErrInvalid)
	}
	if err != nil {
		return unreadable{err}
	}
	r.progress.TotalBytes -= e.info.Size
	if err := r.count(was.Size); err != nil {
		return err
	}
	e.info.Size, e.info.ModTime = was.Size, was.ModTime
	content := &fileReader{r: r, name: e.name, left: was.Size,
		in: bufio.NewReaderSize(io.NewSectionReader(readerAt{ctx, f}, 0, was.Size), int(min(blockSize, was.Size)))}
	err = to.add(e, content)
	if content.err != nil {
		return unreadable{content.err}
	}
	if err != nil {
		return err
	}
	now, err := f.Stat(ctx)
	// A file that only grew, such as a log, is in the archive as it was at the start.
	if err == nil && now.Size <= was.Size && !now.sameContent(was) {
		err = named(e.name, ErrChanged)
	}
	if err != nil {
		return unreadable{err}
	}
	return nil
}

// fileReader reads a file and keeps its error apart from one of the archive.
type fileReader struct {
	r    *packing
	name string
	in   io.Reader
	left int64
	err  error
}

func (f *fileReader) Read(p []byte) (int, error) {
	n, err := f.in.Read(p)
	f.left -= int64(n)
	f.r.step(func(p *Progress) { p.Bytes += int64(n) })
	if err == io.EOF && f.left > 0 {
		err = named(f.name, ErrChanged) // it got shorter
	}
	if err != io.EOF {
		f.err = err
	}
	return n, err
}
