package codelimits

import (
	"context"
	"errors"
	"path"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/git"
)

// ProjectRoot returns the folder that names the project of dir, a folder on the host h: the main working tree of
// its git repository, which all working trees share, and dir itself, with links resolved, outside of a
// repository and on a host without git. For a bare repository, and one whose git folder lies elsewhere, such as
// a submodule, it is that git folder.
func ProjectRoot(ctx context.Context, h git.Host, dir string) (string, error) {
	files := h.Files()
	info, err := files.Stat(ctx, dir)
	if err != nil {
		return "", err
	}
	if !info.Mode.IsDir() {
		return "", &fsys.Error{Op: fsys.OpList, Path: dir, Kind: fsys.ErrInvalid}
	}
	dir, err = fsys.RealPath(ctx, files, dir)
	if err != nil {
		return "", err
	}
	list, err := git.Worktrees(ctx, h, dir)
	var refused *git.Error
	switch {
	case err == nil && len(list) > 0:
		return list[0].Path, nil
	case errors.Is(err, git.ErrMissing):
		return dir, nil
	case errors.As(err, &refused) && !inRepository(ctx, h, dir):
		return dir, nil
	}
	return "", err
}

// inRepository tells a folder outside of any repository from one that git refuses.
func inRepository(ctx context.Context, h git.Host, dir string) bool {
	for {
		if git.IsRoot(ctx, h, dir) {
			return true
		}
		up := path.Dir(dir)
		if up == dir {
			return false
		}
		dir = up
	}
}
