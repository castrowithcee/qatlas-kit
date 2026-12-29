//go:build unix

package local

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

func inode(path string) (uint64, error) {
	st, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	return st.Sys().(*syscall.Stat_t).Ino, nil
}

func TestErrorKinds(t *testing.T) {
	for no, want := range map[syscall.Errno]error{
		syscall.EPERM: fsys.ErrPermission, syscall.EACCES: fsys.ErrPermission, syscall.ENOENT: fsys.ErrNotExist,
		syscall.ELOOP: fsys.ErrNotExist, syscall.EEXIST: fsys.ErrExist, syscall.ENOTEMPTY: fsys.ErrNotEmpty,
		syscall.ENOSPC: fsys.ErrNoSpace, syscall.EDQUOT: fsys.ErrNoSpace, syscall.ENOTCONN: fsys.ErrDisconnected,
		syscall.ENOTSUP: fsys.ErrUnsupported, syscall.EXDEV: fsys.ErrUnsupported, syscall.EIO: nil,
	} {
		err := fail(fsys.OpOpen, "/x", &os.PathError{Op: "open", Path: "/x", Err: no})
		var e *fsys.Error
		if !errors.As(err, &e) || e.Kind != want || e.Err != no {
			t.Errorf("%v became %#v, want kind %v", no, err, want)
		}
	}
}

// TestFullDevice gets the error from the system itself.
func TestFullDevice(t *testing.T) {
	h, err := os.OpenFile("/dev/full", os.O_WRONLY, 0)
	if err != nil {
		t.Skip("no /dev/full on this system")
	}
	defer h.Close()
	err = newFS(t).fill(t.Context(), h, strings.NewReader("x"))
	if err := fail(fsys.OpCreate, "/dev/full", err); !errors.Is(err, fsys.ErrNoSpace) {
		t.Fatalf("error %v, want no space", err)
	}
}

// TestPipeDoesNotBlock opens a pipe without a writer, which would wait for one.
func TestPipeDoesNotBlock(t *testing.T) {
	pipe := filepath.Join(t.TempDir(), "pipe")
	if err := syscall.Mkfifo(pipe, 0o600); err != nil {
		t.Fatal(err)
	}
	f := newFS(t)
	_, openErr := f.Open(t.Context(), pipe)
	_, replaceErr := f.Replace(t.Context(), pipe, strings.NewReader(""), fsys.Version{})
	for _, err := range []error{openErr, replaceErr} {
		if !errors.Is(err, fsys.ErrUnsupported) {
			t.Errorf("error %v, want not supported", err)
		}
	}
	if _, err := f.List(t.Context(), pipe); !errors.Is(err, fsys.ErrNotExist) {
		t.Errorf("error %v, want no directory", err)
	}
}
