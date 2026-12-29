package checksum

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"sync"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/jobs"
)

const (
	// readers is how many files are looked at or read at once.
	readers = 4
	// blockSize is how much is read in one go.
	blockSize = 256 << 10
	// perCall is how many files one call of a way or program gets. It tells nothing before its end, so more would hide
	// how far it is.
	perCall = 16
)

// Result is the checksum of one file, or why there is none. A file that changed meanwhile has fsys.ErrChanged.
type Result struct {
	Path string
	// Sum is in lower-case hexadecimal digits, empty beside an error.
	Sum string
	Err error
}

type work struct {
	files    fsys.FS
	progress *jobs.Progress
	results  []Result
	// before describes each file as it was at the start.
	before []fsys.Info
}

// ErrAnswer means that a way that computes checksums itself gave no valid one for a file, or more than one.
var ErrAnswer = errors.New("no valid checksum in the answer of the way")

// Sum returns one result for each of the absolute paths, in their order, until ctx ends. Links are followed. remote says
// that files are not those of this device. Files that give no checksum fail in p as well.
func Sum(ctx context.Context, files fsys.FS, remote bool, paths []string, p *jobs.Progress) ([]Result, error) {
	ctx, end := fsys.AsOne(ctx)
	defer end()
	w := &work{files: files, progress: p, results: make([]Result, len(paths)), before: make([]fsys.Info, len(paths))}
	all := make([]int, len(paths))
	for i, name := range paths {
		all[i], w.results[i].Path = i, name
	}
	w.each(ctx, all, w.look)
	p.Planned()
	if way, ok := files.(fsys.Summer); ok {
		w.askWay(ctx, way, w.left())
	}
	if remote && files.Can(fsys.CanRun) {
		w.askHost(ctx, w.left())
	}
	w.each(ctx, w.left(), w.read)
	w.each(ctx, all, w.check)
	if ctx.Err() != nil {
		return nil, context.Cause(ctx)
	}
	for _, r := range w.results {
		if r.Err != nil {
			p.Fail(r.Path, r.Err)
		}
	}
	return w.results, nil
}

// each runs do for some files, a few at once.
func (w *work) each(ctx context.Context, files []int, do func(context.Context, int)) {
	var all sync.WaitGroup
	next := make(chan int)
	for range min(readers, len(files)) {
		all.Go(func() {
			for i := range next {
				if ctx.Err() == nil {
					do(ctx, i)
				}
			}
		})
	}
	for _, i := range files {
		next <- i
	}
	close(next)
	all.Wait()
}

// left are the files with neither a checksum nor an error.
func (w *work) left() []int {
	var out []int
	for i, r := range w.results {
		if r.Sum == "" && r.Err == nil {
			out = append(out, i)
		}
	}
	return out
}

func (w *work) look(ctx context.Context, i int) {
	r := &w.results[i]
	w.before[i], r.Err = w.files.Stat(ctx, r.Path)
	if r.Err == nil && !w.before[i].Mode.IsRegular() {
		r.Err = &fsys.Error{Op: fsys.OpOpen, Path: r.Path, Kind: fsys.ErrUnsupported}
	}
	if r.Err == nil {
		w.progress.Plan(1, w.before[i].Size)
	}
}

// check drops the checksum of a file that is not the same as at the start.
func (w *work) check(ctx context.Context, i int) {
	r := &w.results[i]
	if r.Err != nil {
		return
	}
	now, err := w.files.Stat(ctx, r.Path)
	if err == nil && !now.Version().Same(w.before[i].Version()) {
		err = &fsys.Error{Op: fsys.OpRead, Path: r.Path, Kind: fsys.ErrChanged}
	}
	if err != nil {
		r.Sum, r.Err = "", err
	}
}

// read computes the checksum here.
func (w *work) read(ctx context.Context, i int) {
	r := &w.results[i]
	w.progress.Work(r.Path)
	f, err := w.files.Open(ctx, r.Path)
	if err != nil {
		r.Err = err
		return
	}
	defer func() { _ = f.Close() }()
	hash, buffer := sha256.New(), make([]byte, blockSize)
	for off := int64(0); err == nil; {
		var n int
		n, err = f.ReadAt(ctx, buffer, off)
		hash.Write(buffer[:n])
		w.progress.Add(int64(n))
		off += int64(n)
	}
	if !errors.Is(err, io.EOF) {
		r.Err = err
		return
	}
	r.Sum = hex.EncodeToString(hash.Sum(nil))
	w.progress.File()
}
