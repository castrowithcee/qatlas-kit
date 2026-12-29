package fileops

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"hash"
	"io"
	"io/fs"
	"path"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// byCommand is the size from which a file is worth a command on its host. Below, starting one takes longer than the
// content takes through this process.
const byCommand = 1 << 20

// copy puts it at its place, first under a temporary name in the same folder.
func (r *run) copy(it *item) error {
	if err := fsys.CheckName(r.to, fsys.OpCreate, it.dst); err != nil {
		return err
	}
	temp, err := r.temp(it.dst)
	if err != nil {
		return err
	}
	made, err := r.fill(it, temp)
	if err == nil {
		err = r.publish(it, temp)
	}
	if err != nil {
		r.progress.Add(-it.copied.Swap(0))
		r.drop(temp)
		return err
	}
	r.renamed(temp)
	it.after = made
	it.after.Name = path.Base(it.dst)
	return nil
}

func (r *run) fill(it *item, temp string) (fsys.Info, error) {
	switch {
	case it.info.Mode&fs.ModeSymlink != 0:
		return r.fillLink(it, temp)
	case it.archive != "" && it.info.Mode&fs.ModeIrregular != 0:
		f, err := r.from.Open(r.ctx, it.src) // which says why it is not allowed
		if err == nil {
			_ = f.Close()
			err = &fsys.Error{Op: fsys.OpOpen, Path: it.src, Err: ErrSpecial}
		}
		return fsys.Info{}, err
	case !it.info.Mode.IsRegular():
		return fsys.Info{}, &fsys.Error{Op: fsys.OpOpen, Path: it.src, Err: ErrSpecial}
	}
	if it.archive == "" && r.owners.same && r.spec.ToHost != "" && it.info.Size >= byCommand && r.to.Can(fsys.CanRun) {
		made, err := r.copyOnHost(it, temp)
		if !errors.Is(err, errNoCommand) {
			return made, err
		}
	}
	return r.copyThrough(it, temp)
}

func (r *run) fillLink(it *item, temp string) (fsys.Info, error) {
	target, err := r.from.ReadLink(r.ctx, it.src)
	if err == nil {
		err = r.to.Symlink(r.ctx, target, temp)
	}
	if err != nil {
		return fsys.Info{}, err
	}
	return r.to.Lstat(r.ctx, temp)
}

// publish gives the finished temporary file its name.
func (r *run) publish(it *item, temp string) error {
	if it.over == nil {
		return r.to.Rename(r.ctx, temp, it.dst)
	}
	if r.spec.Move {
		// Two paths, and even two names of a host, may lead to one folder. The file would replace itself, and the
		// end of the move would delete it.
		_, err := r.from.Lstat(r.ctx, path.Join(path.Dir(it.src), path.Base(temp)))
		if err == nil {
			return &fsys.Error{Op: fsys.OpRename, Path: it.src, Err: ErrSameFile}
		}
		if !errors.Is(err, fsys.ErrNotExist) {
			return err
		}
	}
	if err := r.unchanged(it); err != nil {
		return err
	}
	return r.to.RenameOver(r.ctx, temp, it.dst)
}

// copyThrough copies a file through this process.
func (r *run) copyThrough(it *item, temp string) (fsys.Info, error) {
	f, err := r.from.Open(r.ctx, it.src)
	if err != nil {
		return fsys.Info{}, err
	}
	defer func() { _ = f.Close() }()
	src, err := f.Stat(r.ctx)
	if err != nil {
		return fsys.Info{}, err
	}
	content := newFlow(r.ctx, f, src.Size, func(n int) { it.copied.Add(int64(n)); r.progress.Add(int64(n)) })
	if r.spec.Move {
		content.sum = sha256.New()
	}
	err = r.to.Create(r.ctx, temp, 0o600, content)
	content.close()
	if err != nil {
		return fsys.Info{}, err
	}
	if err := r.checkSource(it, src); err != nil {
		return fsys.Info{}, err
	}
	// Some ways give no names for an open file.
	if src.User == "" && src.UID == it.info.UID {
		src.User = it.info.User
	}
	if src.Group == "" && src.GID == it.info.GID {
		src.Group = it.info.Group
	}
	src.Name = it.info.Name
	it.info = src
	made, err := r.to.Lstat(r.ctx, temp)
	if err == nil && made.Size != src.Size {
		err = &fsys.Error{Op: fsys.OpCreate, Path: it.dst, Kind: fsys.ErrChanged}
	}
	if err == nil && r.spec.Move {
		err = r.confirm(temp, src.Size, content.sum.Sum(nil))
	}
	if err != nil {
		return fsys.Info{}, err
	}
	return r.dress(r.ctx, temp, src, made, it.archive != "")
}

// checkSource fails where the file changed while it was read. A copy takes one that only grew, such as a log, as it
// was at the start.
func (r *run) checkSource(it *item, was fsys.Info) error {
	now, err := r.from.Lstat(r.ctx, it.src)
	if err != nil {
		return err
	}
	grew := !r.spec.Move && now.Size > was.Size
	if !now.Mode.IsRegular() || !grew && !now.Version().Same(was.Version()) {
		return &fsys.Error{Op: fsys.OpRead, Path: it.src, Kind: fsys.ErrChanged}
	}
	return nil
}

// confirm compares what the host has in temp with the sum of what was read.
func (r *run) confirm(temp string, size int64, sum []byte) error {
	var got []byte
	if r.spec.ToHost != "" && size >= byCommand && r.to.Can(fsys.CanRun) {
		var out strings.Builder
		code, err := r.command(r.to, fsys.Command{Args: []string{"sha256sum", "./" + path.Base(temp)}, Dir: path.Dir(temp), Stdout: &out})
		if err == nil && code == 0 {
			word, _, _ := strings.Cut(out.String(), " ")
			got, _ = hex.DecodeString(word)
		}
	}
	if len(got) != sha256.Size {
		f, err := r.to.Open(r.ctx, temp)
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		back := newFlow(r.ctx, f, size, func(int) {})
		back.sum = sha256.New()
		defer back.close()
		if _, err := io.Copy(io.Discard, back); err != nil {
			return err
		}
		got = back.sum.Sum(nil)
	}
	if !bytes.Equal(got, sum) {
		return &fsys.Error{Op: fsys.OpCreate, Path: temp, Kind: fsys.ErrChanged}
	}
	return nil
}

// errNoCommand means that a command is no way to copy here.
var errNoCommand = errors.New("no command")

func (r *run) command(files fsys.FS, cmd fsys.Command) (int, error) {
	select {
	case r.commands <- struct{}{}:
	case <-r.ctx.Done():
		return 0, context.Cause(r.ctx)
	}
	defer func() { <-r.commands }()
	return files.Run(r.ctx, cmd)
}

// copyOnHost lets the host copy a file, so that its content does not pass through this device.
func (r *run) copyOnHost(it *item, temp string) (fsys.Info, error) {
	before, err := r.from.Lstat(r.ctx, it.src)
	if err != nil {
		return fsys.Info{}, err
	}
	var complaint strings.Builder
	stop := r.watch(it, temp)
	code, err := r.command(r.to, fsys.Command{Args: []string{"env", "LC_ALL=C", "cp", "-pP", "--", it.src, temp}, Dir: "/", Stderr: &complaint})
	stop()
	switch {
	case errors.Is(err, fsys.ErrNotExist), errors.Is(err, fsys.ErrPermission), errors.Is(err, fsys.ErrUnsupported):
		return fsys.Info{}, errNoCommand
	case err != nil:
		return fsys.Info{}, err
	case strings.Contains(complaint.String(), "No space left"):
		return fsys.Info{}, &fsys.Error{Op: fsys.OpCreate, Path: it.dst, Kind: fsys.ErrNoSpace}
	case code != 0:
		return r.giveUpCommand(it, temp)
	}
	if err := r.checkSource(it, before); err != nil {
		return fsys.Info{}, err
	}
	made, err := r.to.Lstat(r.ctx, temp)
	if err != nil {
		return fsys.Info{}, err
	}
	if made.Size < before.Size {
		return fsys.Info{}, &fsys.Error{Op: fsys.OpCreate, Path: it.dst, Kind: fsys.ErrChanged}
	}
	if r.spec.Move {
		same, err := r.sameOnHost(it.src, temp)
		if errors.Is(err, errNoCommand) {
			return r.giveUpCommand(it, temp)
		}
		if err != nil {
			return fsys.Info{}, err
		}
		if !same {
			return fsys.Info{}, &fsys.Error{Op: fsys.OpCreate, Path: it.dst, Kind: fsys.ErrChanged}
		}
	}
	r.progress.Add(size(it) - it.copied.Swap(size(it)))
	it.info = before
	return made, nil
}

// giveUpCommand makes room for the way through this process, which either works or names the reason.
func (r *run) giveUpCommand(it *item, temp string) (fsys.Info, error) {
	r.progress.Add(-it.copied.Swap(0))
	if err := r.to.Remove(r.ctx, temp); err != nil && !errors.Is(err, fsys.ErrNotExist) {
		return fsys.Info{}, err
	}
	return fsys.Info{}, errNoCommand
}

// sameOnHost lets the host compare two files with what it has for that.
func (r *run) sameOnHost(a, b string) (bool, error) {
	code, err := r.command(r.to, fsys.Command{Args: []string{"cmp", "-s", "--", a, b}, Dir: "/"})
	if !errors.Is(err, fsys.ErrNotExist) {
		return code == 0, err
	}
	var out strings.Builder
	code, err = r.command(r.to, fsys.Command{Args: []string{"sha256sum", "--", a, b}, Dir: "/", Stdout: &out})
	// A backslash leads a line whose name needed one. Line breaks in names are written as such too.
	lines := strings.Split(out.String(), "\n")
	if errors.Is(err, fsys.ErrNotExist) || err == nil && (code != 0 || len(lines) < 2) {
		return false, errNoCommand
	}
	if err != nil {
		return false, err
	}
	sum := func(line string) string { word, _, _ := strings.Cut(strings.TrimPrefix(line, `\`), " "); return word }
	return len(sum(lines[0])) == 2*sha256.Size && sum(lines[0]) == sum(lines[1]), nil
}

// watch counts what a command has written to temp until the returned function is called.
func (r *run) watch(it *item, temp string) (stop func()) {
	ctx, cancel := context.WithCancel(r.ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
			if info, err := r.to.Lstat(ctx, temp); err == nil {
				r.progress.Add(info.Size - it.copied.Swap(info.Size))
			}
		}
	}()
	return func() { cancel(); <-done }
}

// blockSize is how much of a file is read at once. A way to a distant host splits it into several requests.
const blockSize = 1 << 20

// flow reads a file up to the size it had at the start, one block ahead of the one that is written.
type flow struct {
	blocks chan block
	used   chan []byte
	stop   context.CancelFunc
	rest   block
	count  func(n int)
	// sum takes what was read, nil for nothing.
	sum hash.Hash
}

type block struct {
	// data is what is left of buf.
	data, buf []byte
	err       error
}

func newFlow(ctx context.Context, f fsys.File, size int64, count func(int)) *flow {
	ctx, stop := context.WithCancel(ctx)
	w := &flow{blocks: make(chan block), used: make(chan []byte, 2), stop: stop, count: count}
	w.used <- make([]byte, min(size, blockSize))
	w.used <- make([]byte, min(max(size-blockSize, 0), blockSize))
	go func() {
		defer close(w.blocks)
		for off := int64(0); off < size; {
			var b block
			select {
			case b.buf = <-w.used:
			case <-ctx.Done():
				return
			}
			want := min(int64(len(b.buf)), size-off)
			n, err := f.ReadAt(ctx, b.buf[:want], off)
			if b.data = b.buf[:n]; int64(n) < want {
				if b.err = err; err == nil || errors.Is(err, io.EOF) {
					b.err = fsys.ErrChanged // it got shorter
				}
			}
			off += int64(n)
			select {
			case w.blocks <- b:
			case <-ctx.Done():
				return
			}
			if b.err != nil {
				return
			}
		}
	}()
	return w
}

// Read implements io.Reader.
func (w *flow) Read(p []byte) (int, error) {
	for len(w.rest.data) == 0 {
		if w.rest.err != nil {
			return 0, w.rest.err
		}
		if w.rest.buf != nil {
			w.used <- w.rest.buf
		}
		var ok bool
		if w.rest, ok = <-w.blocks; !ok {
			return 0, io.EOF
		}
	}
	n := copy(p, w.rest.data)
	w.rest.data = w.rest.data[n:]
	if w.sum != nil {
		w.sum.Write(p[:n])
	}
	w.count(n)
	return n, nil
}

// close ends the reading ahead, after which the file may be closed.
func (w *flow) close() {
	w.stop()
	for range w.blocks {
	}
}
