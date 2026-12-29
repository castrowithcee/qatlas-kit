package local

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"syscall"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// begin checks what every call needs before it touches anything.
func begin(ctx context.Context, op fsys.Op, name string) error {
	if err := fsys.CheckPath(op, name); err != nil {
		return err
	}
	return fail(op, name, ctx.Err())
}

// do runs change on the path of the system that at makes of name.
func do(ctx context.Context, op fsys.Op, name string, at func(string) (string, error), change func(at string) error) error {
	if err := begin(ctx, op, name); err != nil {
		return err
	}
	path, err := at(name)
	if err == nil {
		err = change(path)
	}
	return fail(op, name, err)
}

// fail gives err its kind; nil stays nil.
func fail(op fsys.Op, name string, err error) error {
	if err == nil {
		return nil
	}
	var done *fsys.Error
	if errors.As(err, &done) {
		return err
	}
	return &fsys.Error{Op: op, Path: name, Kind: kindOf(err), Err: cause(err)}
}

// cause drops the wrappers that only repeat operation and path.
func cause(err error) error {
	var p *fs.PathError
	var l *os.LinkError
	var s *os.SyscallError
	switch {
	case errors.As(err, &p):
		return cause(p.Err)
	case errors.As(err, &l):
		return cause(l.Err)
	case errors.As(err, &s):
		return cause(s.Err)
	}
	return err
}

func kindOf(err error) error {
	if kind := systemKind(err); kind != nil {
		return kind
	}
	var no syscall.Errno
	if !errors.As(err, &no) {
		return nil
	}
	switch no {
	case syscall.EPERM, syscall.EACCES:
		return fsys.ErrPermission
	case syscall.ENOENT, syscall.ENOTDIR, syscall.ELOOP:
		return fsys.ErrNotExist
	case syscall.EEXIST:
		return fsys.ErrExist
	case syscall.ENOTEMPTY:
		return fsys.ErrNotEmpty
	case syscall.EINVAL, syscall.ENAMETOOLONG, syscall.EILSEQ:
		return fsys.ErrInvalid
	case syscall.ENOSPC, syscall.EDQUOT:
		return fsys.ErrNoSpace
	case syscall.ENOTCONN, syscall.ESTALE:
		return fsys.ErrDisconnected
	case syscall.EXDEV:
		return fsys.ErrUnsupported
	}
	if errors.Is(no, errors.ErrUnsupported) {
		return fsys.ErrUnsupported
	}
	return nil
}

// retry repeats a raw system call that a signal interrupted.
func retry(call func() error) error {
	for {
		if err := call(); !errors.Is(err, syscall.EINTR) {
			return err
		}
	}
}
