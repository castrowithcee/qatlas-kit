package transition

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/castrowithcee/qatlas-kit/fileretry"
)

const (
	fileMode = 0o600
	dirMode  = 0o700
)

var errNotRegular = errors.New("not a regular file")

// fileOps is every file access of the package on resolved paths. None of them follows a link at the last
// component. It is an interface only so that tests can make single operations fail.
type fileOps interface {
	lstat(path string) (fs.FileInfo, error)
	readFile(path string) ([]byte, error)
	// writeFile replaces path atomically. private makes the file 0600 with a user-only ACL on Windows and
	// ignores perm.
	writeFile(path string, data []byte, perm fs.FileMode, private bool) error
	// mkdirAll creates path and missing parents with perm, or 0700 with a user-only ACL on Windows when
	// private.
	mkdirAll(path string, perm fs.FileMode, private bool) error
	// mkdir creates the single directory path like mkdirAll and fails if anything is at path.
	mkdir(path string, perm fs.FileMode, private bool) error
	removeAll(path string) error
	// readDir returns the sorted names in the directory path.
	readDir(path string) ([]string, error)
	symlink(target, path string) error
	readlink(path string) (string, error)
	// chmod follows a link, so it is only used on what the caller has just created or found not to be a link.
	chmod(path string, mode fs.FileMode) error
	lchown(path string, uid, gid int) error
	// security returns the DACL of the file or directory path with its protection from inheritance, as
	// SDDL, without following a link; empty where permissions are the mode alone (Linux and macOS).
	security(path string) (string, error)
	// setSecurity sets the DACL that security returned, without following a link.
	setSecurity(path, sddl string) error
}

type osOps struct{}

func (osOps) lstat(path string) (fs.FileInfo, error) { return os.Lstat(path) }

func (osOps) readFile(path string) ([]byte, error) {
	f, err := openRead(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}

func (osOps) writeFile(path string, data []byte, perm fs.FileMode, private bool) error {
	if info, err := os.Lstat(path); err == nil {
		if err := regularOnly(path, info); err != nil {
			return err
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	dir, base := filepath.Split(path)
	tmp, err := os.CreateTemp(dir, "."+base+"-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	moved := false
	defer func() {
		if !moved {
			_ = os.Remove(name)
		}
	}()
	if private {
		err = restrictFile(name)
	} else {
		err = os.Chmod(name, perm)
	}
	if err == nil {
		_, err = tmp.Write(data)
	}
	if err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	// Rename replaces whatever is at path by then and never follows it.
	if err := fileretry.Do(func() error { return os.Rename(name, path) },
		fileretry.Options{Transient: fileretry.Transient}); err != nil {
		return err
	}
	moved = true
	return nil
}

func (osOps) mkdirAll(path string, perm fs.FileMode, private bool) error {
	var missing []string
	for p := path; ; p = filepath.Dir(p) {
		info, err := os.Lstat(p)
		if err == nil {
			if p == path {
				return dirOnly(p, info)
			}
			break
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		missing = append(missing, p)
		if filepath.Dir(p) == p {
			return fmt.Errorf("no existing parent for %s", path)
		}
	}
	for i := len(missing) - 1; i >= 0; i-- {
		err := (osOps{}).mkdir(missing[i], perm, private)
		if errors.Is(err, fs.ErrExist) {
			// A concurrent caller created it after the check; a real directory is as good as ours.
			var info fs.FileInfo
			if info, err = os.Lstat(missing[i]); err == nil {
				err = dirOnly(missing[i], info)
			}
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (osOps) mkdir(path string, perm fs.FileMode, private bool) error {
	if err := os.Mkdir(path, perm); err != nil {
		return err
	}
	var err error
	if private {
		err = restrictDir(path)
	} else {
		err = os.Chmod(path, perm)
	}
	if err != nil {
		return fmt.Errorf("set permissions of %s: %w", path, err)
	}
	return nil
}

func (osOps) removeAll(path string) error { return os.RemoveAll(path) }

func (osOps) readDir(path string) ([]string, error) {
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Name()
	}
	return names, nil
}

func (osOps) symlink(target, path string) error { return os.Symlink(target, path) }

func (osOps) readlink(path string) (string, error) { return os.Readlink(path) }

func (osOps) chmod(path string, mode fs.FileMode) error { return os.Chmod(path, mode) }

func (osOps) lchown(path string, uid, gid int) error { return os.Lchown(path, uid, gid) }

func (osOps) security(path string) (string, error) { return readSecurity(path) }

func (osOps) setSecurity(path, sddl string) error { return writeSecurity(path, sddl) }

func regularOnly(path string, info fs.FileInfo) error {
	switch {
	case info.Mode()&fs.ModeSymlink != 0:
		return &fs.PathError{Op: "open", Path: path, Err: ErrLink}
	case !info.Mode().IsRegular():
		return &fs.PathError{Op: "open", Path: path, Err: errNotRegular}
	}
	return nil
}

func dirOnly(path string, info fs.FileInfo) error {
	switch {
	case info.Mode()&fs.ModeSymlink != 0:
		return &fs.PathError{Op: "mkdir", Path: path, Err: ErrLink}
	case !info.IsDir():
		return &fs.PathError{Op: "mkdir", Path: path, Err: errors.New("not a directory")}
	}
	return nil
}

// Host gives Done, Apply and Undo the root and report of their run and file access that prepends the root
// and never follows a link at the last component. Every path is a host path in the form the package
// documentation requires; any other is an ErrInvalid error.
type Host struct {
	root   string
	report io.Writer
	ops    fileOps
}

func (h Host) files() fileOps {
	if h.ops == nil {
		return osOps{}
	}
	return h.ops
}

// Path returns where the host path p lies, with the root prepended, for access the helpers do not cover.
func (h Host) Path(p string) (string, error) { return hostPath(h.root, p) }

// Report receives the transition's own lines.
func (h Host) Report() io.Writer {
	if h.report == nil {
		return io.Discard
	}
	return h.report
}

// Lstat describes p itself, also when it is a link.
func (h Host) Lstat(p string) (fs.FileInfo, error) {
	path, err := h.Path(p)
	if err != nil {
		return nil, err
	}
	return h.files().lstat(path)
}

// ReadFile reads the regular file p. A link at p is an ErrLink error.
func (h Host) ReadFile(p string) ([]byte, error) {
	path, err := h.Path(p)
	if err != nil {
		return nil, err
	}
	return h.files().readFile(path)
}

// WriteFile replaces p atomically with a file of perm, through a temporary file beside it. A link at p is an
// ErrLink error, and anything else than a regular file at p is an error; the parent must exist.
func (h Host) WriteFile(p string, data []byte, perm fs.FileMode) error {
	path, err := h.Path(p)
	if err != nil {
		return err
	}
	return h.files().writeFile(path, data, perm, false)
}

// MkdirAll creates the directory p and its missing parents with perm. An existing directory at p is left as
// it is; a link at p is an ErrLink error.
func (h Host) MkdirAll(p string, perm fs.FileMode) error {
	path, err := h.Path(p)
	if err != nil {
		return err
	}
	return h.files().mkdirAll(path, perm, false)
}

// RemoveAll removes p and everything inside it. A link is removed, not followed, and a missing p is no
// error.
func (h Host) RemoveAll(p string) error {
	path, err := h.Path(p)
	if err != nil {
		return err
	}
	return h.files().removeAll(path)
}
