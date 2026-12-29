package git

import (
	"context"
	"errors"
	"path"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// Worktree is a working tree of a repository, the one it was made with or one linked to it.
type Worktree struct {
	// Path is the root of the working tree.
	Path string
	// Head is the commit that is checked out, and Branch the branch without refs/heads/, empty where Detached.
	Head, Branch string
	Detached     bool
	// Main is the working tree of the repository itself, the first one git lists. Bare is a repository without one.
	Main, Bare bool
	// Locked and Prunable say that the state holds, LockedBy and PrunableBy carry the reason where git names one.
	Locked, Prunable     bool
	LockedBy, PrunableBy string
}

// ErrMainWorktree means a request to remove the working tree of the repository itself.
var ErrMainWorktree = errors.New("the main working tree cannot be removed")

// Worktrees lists the working trees of the repository root belongs to, the main one first. It changes nothing and runs
// nothing of the repository.
func Worktrees(ctx context.Context, h Host, root string) ([]Worktree, error) {
	out, err := run(ctx, h, root, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return nil, err
	}
	var all []Worktree
	var w *Worktree
	for field := range strings.SplitSeq(out, "\x00") {
		key, value, _ := strings.Cut(field, " ")
		if key == "worktree" {
			all = append(all, Worktree{Path: path.Clean(from(h, root, value)), Main: len(all) == 0})
			w = &all[len(all)-1]
			continue
		}
		if w == nil {
			continue
		}
		switch key {
		case "HEAD":
			w.Head = value
		case "branch":
			w.Branch = strings.TrimPrefix(value, heads)
		case "detached":
			w.Detached = true
		case "bare":
			w.Bare = true
		case "locked":
			w.Locked, w.LockedBy = true, value
		case "prunable":
			w.Prunable, w.PrunableBy = true, value
		}
	}
	return all, nil
}

// AddWorktree puts branch into a new working tree at dir, a path of h.Files(). With create the branch is new and starts
// at base, or without one at the commit that is checked out in root. Else it must exist and be free: git refuses a branch
// that another working tree has, and base is ignored. It runs the hooks and text filters of the repository.
func AddWorktree(ctx context.Context, h Host, root, dir, branch, base string, create bool) error {
	if err := fsys.CheckPath(fsys.OpRun, dir); err != nil {
		return err
	}
	if err := validBranch(ctx, h, root, branch); err != nil {
		return err
	}
	if strings.HasPrefix(base, "-") {
		return &Error{Text: "the base " + strconv.Quote(base) + " is not supported"}
	}
	args := []string{"worktree", "add"}
	if create {
		args = append(args, "-b", branch, "--", argPath(h, dir))
		if base != "" {
			args = append(args, base)
		}
	} else {
		args = append(args, "--", argPath(h, dir), branch)
	}
	return act(ctx, h, root, Report{}, nil, args...)
}

// RemoveWorktree removes the linked working tree at dir. Where it holds a change, tracked or not, git refuses and
// nothing is deleted, unless force says the person has been asked. Ignored files go with the tree. The branch stays in
// every case, and the main working tree is never removed. It runs the text filters of the repository, but no hook.
func RemoveWorktree(ctx context.Context, h Host, root, dir string, force bool) error {
	list, err := Worktrees(ctx, h, root)
	if err != nil {
		return err
	}
	for _, w := range list {
		if !SamePath(ctx, h, w.Path, dir) {
			continue
		}
		if w.Main {
			return ErrMainWorktree
		}
		off, err := hooksOff(ctx, h, root)
		if err != nil {
			return err
		}
		args := []string{"worktree", "remove"}
		if force {
			args = append(args, "--force")
		} else {
			// With "no" in the configuration git would not see untracked files and delete them.
			off = append(off, "-c", "status.showUntrackedFiles=normal")
		}
		return alter(ctx, h, root, off, nil, append(args, "--", argPath(h, w.Path))...)
	}
	return &Error{Text: "there is no working tree at " + strconv.Quote(dir)}
}

// SamePath reports whether a and b are one place on h, also where a link or, on this device, the case of a name tells
// them apart.
func SamePath(ctx context.Context, h Host, a, b string) bool {
	if path.Clean(a) == path.Clean(b) {
		return true
	}
	ctx = fsys.OwnRights(ctx)
	files := h.Files()
	if f, ok := files.(interface {
		SameFile(ctx context.Context, a, b string) (bool, error)
	}); ok {
		same, err := f.SameFile(ctx, a, b)
		return err == nil && same
	}
	x, err := fsys.RealPath(ctx, files, a)
	if err != nil {
		return false
	}
	y, err := fsys.RealPath(ctx, files, b)
	return err == nil && x == y
}

// Linked tells which working trees are linked to which repository. The key is the root in roots, such as one that Repos
// found, whose repository it is, else the path git lists. A root that is itself linked counts for its repository, and a
// submodule is a repository of its own, not a working tree of the one that holds it. Repositories without a linked
// working tree are keys too.
func Linked(ctx context.Context, h Host, roots []string) (map[string][]Worktree, error) {
	owners := map[string][]Worktree{}
	for _, root := range roots {
		list, err := Worktrees(ctx, h, root)
		if err != nil {
			return nil, err
		}
		if len(list) == 0 {
			continue
		}
		key := list[0].Path
		for _, r := range roots {
			if SamePath(ctx, h, r, key) {
				key = r
				break
			}
		}
		if _, done := owners[key]; !done {
			owners[key] = list[1:]
		}
	}
	return owners, nil
}
