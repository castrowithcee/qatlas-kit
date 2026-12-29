package git

import (
	"context"
	"errors"
	"slices"
	"strings"
)

// State is the state of an entry of a folder, the weakest first. A folder has the strongest one of what lies in it.
type State uint8

const (
	// StateClean is tracked and unchanged.
	StateClean State = iota
	// StateIgnored is left out by an ignore rule. It never counts for the folder above.
	StateIgnored
	// StateNew is not in the last commit.
	StateNew
	// StateChanged differs from the last commit, or something in it is gone.
	StateChanged
	// StateConflict waits for someone to finish a merge.
	StateConflict
)

// Folder is the state of the entries of one folder in a working tree.
type Folder struct {
	// Branch is the branch, or the short commit where none is checked out.
	Branch string
	// Detached says that Branch is a commit.
	Detached bool
	// all is the state of the whole folder where git names only a folder above.
	all     State
	entries map[string]State
}

// State is the state of the entry name of the folder.
func (f Folder) State(name string) State { return max(f.all, f.entries[name]) }

// ErrOutside means that the folder is in no working tree, although one lies above its path.
var ErrOutside = errors.New("not in a working tree")

// FolderStatus asks for the state of the entries of dir, which lies in or is the working tree root. A submodule counts as
// changed only when another commit is checked out: a look into it would follow the configuration of that repository.
func FolderStatus(ctx context.Context, h Host, root, dir string) (Folder, error) {
	out, err := run(ctx, h, dir, "rev-parse", "--is-inside-work-tree", "--show-prefix")
	if err != nil {
		var refused *Error
		if errors.As(err, &refused) && root != dir {
			// A link can lead out of the working tree that lies above it.
			if _, rootErr := run(ctx, h, root, "rev-parse", "--is-inside-work-tree"); rootErr == nil {
				return Folder{}, ErrOutside
			}
		}
		return Folder{}, err
	}
	prefix, inside := strings.CutPrefix(out, "true\n")
	if !inside {
		return Folder{}, ErrOutside
	}
	settings, err := noPrograms(ctx, h, dir)
	if err != nil {
		return Folder{}, err
	}
	out, err = run(ctx, h, dir, append(slices.Clone(settings), "status", "--porcelain=v2", "-z", "--branch", "--no-ahead-behind",
		"--no-renames", "--untracked-files=normal", "--ignored=matching", "--ignore-submodules=dirty", "--", ".")...)
	if err != nil {
		return Folder{}, err
	}
	return parseFolder(out, strings.TrimSuffix(prefix, "\n")), nil
}

// parseFolder reads the output of git status for the folder prefix, which is empty or ends with a slash.
func parseFolder(out, prefix string) Folder {
	w, ignored := parseWork(out)
	f := Folder{Branch: w.Branch, Detached: w.Detached, entries: map[string]State{}}
	for _, name := range ignored {
		f.add(prefix, name, StateIgnored)
	}
	for _, c := range w.Changes {
		switch {
		case c.Unmerged:
			f.add(prefix, c.Path, StateConflict)
		case c.Untracked, c.Index == Added, c.Index == Same && c.Tree == Added:
			f.add(prefix, c.Path, StateNew)
		default:
			f.add(prefix, c.Path, StateChanged)
		}
	}
	return f
}

func (f *Folder) add(prefix, name string, state State) {
	if strings.HasSuffix(name, "/") && strings.HasPrefix(prefix, name) {
		f.all = max(f.all, state)
		return
	}
	name, below := strings.CutPrefix(name, prefix)
	if !below {
		return
	}
	name, rest, _ := strings.Cut(name, "/")
	if state == StateIgnored && rest != "" {
		return
	}
	f.entries[name] = max(f.entries[name], state)
}
