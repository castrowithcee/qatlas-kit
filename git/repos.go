package git

import (
	"context"
	"errors"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// The bounds of the search for repositories.
const (
	repoDepth   = 3
	repoFolders = 5000
)

// IsRoot reports whether dir is the root of a working tree. As for git itself, a folder .git counts only with a HEAD,
// and a file .git, as in a linked worktree or a submodule, counts as it is.
func IsRoot(ctx context.Context, h Host, dir string) bool {
	info, err := stat(ctx, h, path.Join(dir, ".git"))
	if err != nil {
		return false
	}
	if !info.Mode.IsDir() {
		return info.Mode.IsRegular()
	}
	// A folder the user may not read counts too: git then says why.
	_, err = lstat(ctx, h, path.Join(dir, ".git/HEAD"))
	return err == nil || errors.Is(err, fsys.ErrPermission)
}

// skipped reports whether the search looks into no folder of this name.
func skipped(name string) bool {
	return name == "" || strings.HasPrefix(name, ".") || name == "node_modules"
}

// Repo returns the root of the working tree at rel below root, "/" between the names and empty for root itself. It
// takes only what Repos would find, so rel leads neither out of root nor through a link, and no .git that is a link.
func Repo(ctx context.Context, h Host, root, rel string) (string, bool) {
	dir := path.Clean(root)
	if rel != "" {
		names := strings.Split(rel, "/")
		if len(names) > repoDepth {
			return "", false
		}
		for _, name := range names {
			if skipped(name) || fsys.CheckName(h.Files(), fsys.OpLstat, name) != nil {
				return "", false
			}
			dir = path.Join(dir, name)
			if info, err := lstat(ctx, h, dir); err != nil || !info.Mode.IsDir() {
				return "", false
			}
		}
	}
	if info, err := lstat(ctx, h, path.Join(dir, ".git")); err != nil || info.Mode&fs.ModeSymlink != 0 || !IsRoot(ctx, h, dir) {
		return "", false
	}
	return dir, true
}

// Repos returns the roots of all working trees in root, itself first, then by path. It looks three folders deep and into
// at most 5000 folders, also into those git ignores, but not into hidden ones, node_modules or links. A folder it cannot
// read is left out.
func Repos(ctx context.Context, h Host, root string) ([]string, error) {
	var repos []string
	level, seen := []string{path.Clean(root)}, 0
	for depth := 0; depth <= repoDepth && len(level) > 0; depth++ {
		level = level[:min(len(level), repoFolders-seen)]
		seen += len(level)
		var next []string
		for _, dir := range level {
			held, _ := entries(ctx, h, dir)
			if ctx.Err() != nil {
				return nil, context.Cause(ctx)
			}
			if _, has := held[".git"]; has && IsRoot(ctx, h, dir) {
				repos = append(repos, dir)
			}
			if depth == repoDepth {
				continue
			}
			for name, info := range held {
				// The mode is that of the entry itself, so a link to a folder is no folder here.
				if info.Mode.IsDir() && !skipped(name) {
					next = append(next, path.Join(dir, name))
				}
			}
		}
		slices.Sort(next) // so that the bound cuts off the same ones each time
		level = next
	}
	slices.Sort(repos)
	return repos, nil
}
