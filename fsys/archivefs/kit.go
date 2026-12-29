package archivefs

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"strings"

	kit "github.com/castrowithcee/qatlas-kit/archive"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// File is an open file of the file access as the kit reads it.
func File(f fsys.File) kit.File { return kitFile{f} }

type kitFile struct{ fsys.File }

func (f kitFile) Stat(ctx context.Context) (kit.Info, error) {
	info, err := f.File.Stat(ctx)
	return ToKit(info), err
}

// ToKit is info as the kit has it.
func ToKit(i fsys.Info) kit.Info {
	return kit.Info{Name: i.Name, Size: i.Size, Mode: i.Mode, ModTime: i.ModTime, UID: i.UID, GID: i.GID, User: i.User, Group: i.Group, Link: i.Link}
}

// FromKit is an info of the kit as the file access has it.
func FromKit(i kit.Info) fsys.Info {
	return fsys.Info{Name: i.Name, Size: i.Size, Mode: i.Mode, ModTime: i.ModTime, UID: i.UID, GID: i.GID, User: i.User, Group: i.Group, Link: i.Link}
}

// Named returns the entry that an error of the kit is about, if it names one.
func Named(err error) (name string, ok bool) {
	quoted, bad := strconv.QuotedPrefix(err.Error())
	if bad != nil {
		return "", false
	}
	name, bad = strconv.Unquote(quoted)
	return name, bad == nil
}

// Translate turns an error of the kit into the one of a call op about the path at. An error of the file access stays
// as it is.
func Translate(op fsys.Op, at string, err error) error {
	var done *fsys.Error
	if errors.As(err, &done) {
		return done
	}
	cause := err
	if _, ok := Named(err); ok && errors.Unwrap(err) != nil {
		cause = errors.Unwrap(err)
	}
	out := &fsys.Error{Op: op, Path: at, Err: cause}
	switch {
	case errors.Is(cause, ErrTooLarge), errors.Is(cause, ErrUnsafe), errors.Is(cause, ErrEncrypted):
		out.Kind = fsys.ErrUnsupported
	case cause == errors.ErrUnsupported:
		out.Kind, out.Err = fsys.ErrUnsupported, nil
	case errors.Is(cause, errors.ErrUnsupported):
		out.Kind, out.Err = fsys.ErrUnsupported, fmt.Errorf("%w%s", fsys.ErrUnsupported, strings.TrimPrefix(cause.Error(), errors.ErrUnsupported.Error()))
	case errors.Is(cause, fs.ErrNotExist):
		out.Kind, out.Err = fsys.ErrNotExist, nil
	case errors.Is(cause, fs.ErrInvalid):
		out.Kind, out.Err = fsys.ErrInvalid, nil
	case errors.Is(cause, kit.ErrChanged):
		out.Kind, out.Err = fsys.ErrChanged, nil
	}
	return out
}
