package fsys

import (
	"errors"
	"fmt"
	"strings"
)

// The kinds of failure every way reports alike; test for them with errors.Is.
var (
	ErrPermission = errors.New("permission denied")
	// ErrNotExist also covers a path through something that is no directory and symlinks that lead in a circle.
	ErrNotExist     = errors.New("no such file or directory")
	ErrExist        = errors.New("already exists")
	ErrNotEmpty     = errors.New("directory not empty")
	ErrInvalid      = errors.New("invalid path or argument")
	ErrDisconnected = errors.New("connection lost")
	ErrNoSpace      = errors.New("no space left")
	ErrUnsupported  = errors.New("not supported")
	// ErrChanged means that something else changed the file.
	ErrChanged = errors.New("changed by something else")
	// ErrInUse means that another program has the file open and keeps others away from it.
	ErrInUse = errors.New("open in another program")
	// ErrUnasked means that a call of Quiet would have needed an answer of the person.
	ErrUnasked = errors.New("needs an answer nobody was asked for")
	// ErrNotOnWindows comes with ErrUnsupported for what a way cannot do on Windows yet.
	ErrNotOnWindows = errors.New("not available on Windows yet")
	// ErrOnlyDrives comes with ErrUnsupported for a change of the list of drives or of a drive itself.
	ErrOnlyDrives = errors.New("only drives are here")
	// ErrIncomplete comes with another error when Replace leaves the file with a mix of old and new content.
	ErrIncomplete = errors.New("content incomplete")
)

// Op names a call of FS, Listing or File.
type Op string

const (
	OpHome        Op = "home"
	OpList        Op = "list"
	OpStat        Op = "stat"
	OpLstat       Op = "lstat"
	OpReadLink    Op = "read link"
	OpOpen        Op = "open"
	OpRead        Op = "read"
	OpSpace       Op = "space"
	OpCreate      Op = "create"
	OpReplace     Op = "replace"
	OpRename      Op = "rename"
	OpRemove      Op = "remove"
	OpMkdir       Op = "make directory"
	OpSymlink     Op = "link"
	OpHardLink    Op = "hard link"
	OpChmod       Op = "change mode"
	OpChown       Op = "change owner"
	OpSetModTime  Op = "set time"
	OpRun         Op = "run"
	OpSecurity    Op = "read rights"
	OpSetSecurity Op = "change rights"
	OpIdentity    Op = "look up the user"
	OpAccounts    Op = "look up accounts"
)

// Error is a failed call.
type Error struct {
	Op Op
	// Path is the path of the call, the program for OpRun.
	Path string
	// Kind is one of the kinds above, nil when none fits.
	Kind error
	// Incomplete makes the error ErrIncomplete as well.
	Incomplete bool
	// Err is the cause, nil when there is nothing to add to Kind.
	Err error
}

// Error quotes the path, which can hold anything.
func (e *Error) Error() string {
	var b strings.Builder
	if at := Native("", e.Path); at != e.Path {
		// Names on Windows hold no control characters, and %q would double every backslash.
		fmt.Fprintf(&b, `%s "%s"`, e.Op, at)
	} else {
		fmt.Fprintf(&b, "%s %q", e.Op, e.Path)
	}
	for _, err := range []error{e.Kind, e.Err} {
		if err != nil && !strings.HasSuffix(b.String(), ": "+err.Error()) {
			b.WriteString(": " + err.Error())
		}
	}
	if e.Incomplete {
		b.WriteString(" (" + ErrIncomplete.Error() + ")")
	}
	return b.String()
}

func (e *Error) Unwrap() []error {
	var out []error
	if e.Incomplete {
		out = append(out, ErrIncomplete)
	}
	for _, err := range []error{e.Kind, e.Err} {
		if err != nil {
			out = append(out, err)
		}
	}
	return out
}

// CheckPath returns ErrInvalid for a path that no call of FS takes. It is for the implementations.
func CheckPath(op Op, path string) error {
	if !strings.HasPrefix(path, "/") || strings.ContainsRune(path, 0) {
		return &Error{Op: op, Path: path, Kind: ErrInvalid}
	}
	return nil
}
