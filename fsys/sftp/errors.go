package sftp

import (
	"errors"
	"io"
	"io/fs"

	"github.com/pkg/sftp"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// The status codes of SFTP. A host has no more to say than these, so codeFailure stands for most reasons.
const (
	codeEOF         = 1
	codeNotExist    = 2
	codePermission  = 3
	codeFailure     = 4
	codeBadMessage  = 5 // OpenSSH says this for an invalid argument or a name that is too long.
	codeNoConn      = 6
	codeLostConn    = 7
	codeUnsupported = 8
)

var kinds = map[uint32]error{
	codeNotExist: fsys.ErrNotExist, codePermission: fsys.ErrPermission, codeBadMessage: fsys.ErrInvalid,
	codeNoConn: fsys.ErrDisconnected, codeLostConn: fsys.ErrDisconnected, codeUnsupported: fsys.ErrUnsupported,
}

// callerError carries an error of the reader the caller passed, which is returned as it is.
type callerError struct{ error }

func statusOf(err error) uint32 {
	var s *sftp.StatusError
	switch {
	case errors.As(err, &s):
		return s.Code
	case errors.Is(err, fs.ErrNotExist):
		return codeNotExist
	case errors.Is(err, fs.ErrPermission):
		return codePermission
	}
	return 0
}

// fail gives err its kind; nil stays nil. c is nil where no service answered.
func (c *conn) fail(op fsys.Op, name string, err error) error {
	if err == nil {
		return nil
	}
	var done *fsys.Error
	if errors.As(err, &done) {
		return err
	}
	switch {
	case c != nil && !c.alive() && (errors.Is(err, c.err) || errors.Is(err, io.EOF)):
		return &fsys.Error{Op: op, Path: name, Kind: fsys.ErrDisconnected}
	case errors.Is(err, fsys.ErrChanged):
		return &fsys.Error{Op: op, Path: name, Kind: fsys.ErrChanged}
	}
	kind := kinds[statusOf(err)]
	if kind != nil {
		return &fsys.Error{Op: op, Path: name, Kind: kind}
	}
	if statusOf(err) == codeFailure {
		err = errors.New("the host gives no reason")
	}
	return &fsys.Error{Op: op, Path: name, Err: err}
}

func unsupported(op fsys.Op, name string) error {
	return &fsys.Error{Op: op, Path: name, Kind: fsys.ErrUnsupported}
}
