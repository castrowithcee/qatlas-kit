package fsys

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"path"
	"strings"
)

// maxLinks is how many links a path may lead through.
const maxLinks = 40

// RealPath is name with every link in it followed.
func RealPath(ctx context.Context, files FS, name string) (string, error) {
	at, todo := "/", strings.Split(path.Clean(name), "/")
	for links := 0; len(todo) > 0; {
		elem := todo[0]
		todo = todo[1:]
		if elem == "" || elem == "." {
			continue
		}
		if elem == ".." {
			at = path.Dir(at)
			continue
		}
		next := path.Join(at, elem)
		info, err := files.Lstat(ctx, next)
		if err != nil {
			return "", err
		}
		if info.Mode&fs.ModeSymlink == 0 {
			at = next
			continue
		}
		if links++; links > maxLinks {
			return "", &Error{Op: OpReadLink, Path: name, Kind: ErrNotExist}
		}
		target := info.Link
		if target == "" {
			if target, err = files.ReadLink(ctx, next); err != nil {
				return "", err
			}
		}
		if strings.HasPrefix(target, "/") {
			at = "/"
		}
		todo = append(strings.Split(target, "/"), todo...)
	}
	return at, nil
}

// Entries reads a whole folder. What it holds is by name.
func Entries(ctx context.Context, files FS, dir string) (map[string]Info, error) {
	listing, err := files.List(ctx, dir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = listing.Close() }()
	out := map[string]Info{}
	for {
		part, err := listing.Next(ctx)
		for _, info := range part {
			// A host that sends a path for a name must not reach another folder with it.
			if info.Name == "" || info.Name == "." || info.Name == ".." || strings.ContainsAny(info.Name, "/\x00") {
				return nil, &Error{Op: OpList, Path: path.Join(dir, info.Name), Kind: ErrInvalid}
			}
			out[info.Name] = info
		}
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
	}
}

// RemoveAll deletes the folder at with everything in it, entry by entry. It follows no link.
func RemoveAll(ctx context.Context, files FS, at string) error {
	held, err := Entries(ctx, files, at)
	if err != nil {
		return err
	}
	for name, info := range held {
		one := path.Join(at, name)
		if !info.Mode.IsDir() {
			err = files.Remove(ctx, one)
		} else {
			if info.Mode&0o700 != 0o700 && files.Can(CanRights) {
				err = files.Chmod(ctx, one, 0o700)
			}
			if err == nil {
				err = RemoveAll(ctx, files, one)
			}
		}
		if err != nil {
			return err
		}
	}
	return files.Remove(ctx, at)
}
