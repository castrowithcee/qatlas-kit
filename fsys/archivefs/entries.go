package archivefs

import (
	"context"
	"errors"
	"strings"

	kit "github.com/castrowithcee/qatlas-kit/archive"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// Kind tells by the content what the file at name is, as "zip", "tar", "tar.gz", the Format of a compression or ""
// for no archive.
func (f *FS) Kind(ctx context.Context, name string) (string, error) {
	file, err := f.FS.Open(ctx, name)
	if err != nil {
		return "", err
	}
	defer func() { _ = file.Close() }()
	kind, err := kit.Detect(ctx, File(file), f.kit())
	if err != nil {
		return "", Translate(fsys.OpOpen, name, err)
	}
	return kind, nil
}

// Entry is something an archive holds.
type Entry struct {
	// Name is the path below the archive.
	Name string
	Info fsys.Info
	// Implied marks a folder that only the names of others tell of.
	Implied bool
	// Odd says that another program may see it under another name or with other content.
	Odd bool
	// Same is the entry before this one that has the same content, as for a hard link, or "".
	Same string
	// Err says why it cannot be read.
	Err error
}

// Entries returns all the archive at name holds, a folder before what is in it, and then everything else in the order
// that reads the archive only once.
func (f *FS) Entries(ctx context.Context, name string) ([]Entry, error) {
	v, err := f.enter(ctx, fsys.OpList, name, name)
	if errors.Is(err, errNone) {
		return nil, &fsys.Error{Op: fsys.OpList, Path: name, Kind: fsys.ErrUnsupported, Err: err}
	}
	if err != nil {
		return nil, err
	}
	defer v.close()
	found, err := v.ar.Entries(ctx)
	if err != nil {
		var done *fsys.Error
		switch {
		case errors.As(err, &done):
			return nil, done
		case ctx.Err() != nil:
			return nil, v.fail(nil, err)
		}
		return nil, v.fail(fsys.ErrUnsupported, err) // a path that is too long
	}
	out := make([]Entry, len(found))
	for i, e := range found {
		out[i] = Entry{Name: e.Name, Info: FromKit(e.Info), Implied: e.Implied, Odd: e.Odd, Same: e.Same}
		if e.Err != nil {
			op := fsys.OpOpen
			if errors.Is(e.Err, ErrDamaged) {
				op = fsys.OpReadLink
			}
			out[i].Err = Translate(op, name+"/"+e.Name, e.Err)
		}
	}
	return out, nil
}

// ArchiveOf implements fsys.Archiver.
func (f *FS) ArchiveOf(ctx context.Context, name string) string {
	if fsys.CheckPath(fsys.OpStat, name) != nil {
		return ""
	}
	if _, err := f.FS.Lstat(ctx, name); !errors.Is(err, fsys.ErrNotExist) {
		return ""
	}
	at := f.file(ctx, name, false)
	if at == "" {
		return ""
	}
	v, err := f.enter(ctx, fsys.OpStat, name, at)
	if err != nil {
		return ""
	}
	v.close()
	return at
}

// Sequence implements fsys.Archiver. Only a packed tar has to be read from its start.
func (f *FS) Sequence(ctx context.Context, at string, names []string) []string {
	v, err := f.enter(ctx, fsys.OpStat, at, at)
	if err != nil {
		return nil
	}
	defer v.close()
	rests := make([]string, len(names))
	for i, name := range names {
		rests[i] = strings.TrimPrefix(name, at)
	}
	out := v.ar.Sequence(ctx, rests)
	for i := range out {
		out[i] = at + out[i]
	}
	return out
}
