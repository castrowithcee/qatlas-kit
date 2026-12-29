package extprogram

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	"github.com/castrowithcee/qatlas-kit/archive"
)

// unpackProgress is told how far unpacking is; a variable for tests.
var unpackProgress func(archive.Progress)

// unpack makes a folder of the archive in stage, checks it and returns its path.
func unpack(ctx context.Context, file *os.File, stage, program string) (string, error) {
	a, err := archive.Read(ctx, archive.OSFile(file), archive.Options{})
	if err != nil {
		return "", broken(err)
	}
	if format := a.Format(); format != "zip" && format != "tar.gz" {
		return "", fmt.Errorf("%w: %s is neither .zip nor .tar.gz", ErrArchive, format)
	}
	if err := checkNames(ctx, file, a.Format()); err != nil {
		return "", broken(err)
	}
	to, err := archive.OpenLocal(stage, archive.LocalOptions{})
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrStorage, err)
	}
	defer func() { _ = to.Close() }()
	made, err := a.Unpack(ctx, to, "out", archive.UnpackOptions{Progress: unpackProgress})
	if err != nil {
		return "", broken(err)
	}
	if len(made.Left) > 0 {
		left := made.Left[0]
		// Only a link the system does not let the user make is no fault of the archive.
		kind := ErrArchive
		if errors.Is(left.Err, errors.ErrUnsupported) || errors.Is(left.Err, fs.ErrPermission) || errors.Is(left.Err, fs.ErrInvalid) {
			kind = ErrStorage
		}
		return "", fmt.Errorf("%w: entry %q: %w", kind, left.Name, left.Err)
	}
	out := filepath.Join(stage, made.Name)
	st, err := os.Lstat(filepath.Join(out, filepath.FromSlash(program)))
	if err != nil || !startable(st) {
		return "", fmt.Errorf("%w: %q is no executable file of the archive", ErrArchive, program)
	}
	return out, nil
}

// broken tells a failure of this device from one of the archive.
func broken(err error) error {
	var system syscall.Errno
	// A taken name is two entries that the file system takes for one.
	if errors.As(err, &system) && !errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("%w: %w", ErrStorage, err)
	}
	return fmt.Errorf("%w: %w", ErrArchive, err)
}

// checkNames refuses names that package archive would tidy up or take over: what is not canonical, a backslash and two
// entries of one name. archive.Read has already held the archive to its limits.
func checkNames(ctx context.Context, file *os.File, format string) error {
	st, err := file.Stat()
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	check := func(raw string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		name, ok := entryPath(raw)
		if !ok {
			return fmt.Errorf("unsafe entry %q", raw)
		}
		if name != "" && seen[name] {
			return fmt.Errorf("duplicate entry %q", name)
		}
		seen[name] = true
		return nil
	}
	in := io.NewSectionReader(file, 0, st.Size())
	if format == "zip" {
		r, err := zip.NewReader(in, st.Size())
		if err != nil && (r == nil || !errors.Is(err, zip.ErrInsecurePath)) {
			return err
		}
		for _, f := range r.File {
			if err := check(f.Name); err != nil {
				return err
			}
		}
		return nil
	}
	gz, err := gzip.NewReader(in)
	if err != nil {
		return err
	}
	r := tar.NewReader(gz)
	for {
		h, err := r.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil && (h == nil || !errors.Is(err, tar.ErrInsecurePath)) {
			return err
		}
		if h.Typeflag == tar.TypeXGlobalHeader || h.Typeflag == 'V' {
			continue
		}
		if err := check(h.Name); err != nil {
			return err
		}
	}
}
