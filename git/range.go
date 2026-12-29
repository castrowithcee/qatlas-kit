package git

import (
	"context"
	"errors"
	"strconv"
	"strings"
)

// ErrNoBase means that two commits have no common ancestor, and ErrShallow that this may be because the clone has only
// the newest part of its history.
var (
	ErrNoBase  = errors.New("the commits have no common ancestor")
	ErrShallow = errors.New("the clone is shallow, so a common ancestor may lie beyond its history")
)

// Ref is the full name of the branch, which no option of git can be mistaken for.
func (b Branch) Ref() string {
	if b.Remote {
		return remotes + b.Name
	}
	return heads + b.Name
}

// Resolve returns the commit a name stands for, as the full ID. A name beginning with "-" is refused, since git would
// read it as an option: a branch is passed by Ref, and a tag as "refs/tags/<name>". It changes nothing and runs nothing
// of the repository.
func Resolve(ctx context.Context, h Host, root, name string) (string, error) {
	if strings.HasPrefix(name, "-") {
		return "", &Error{Text: "the name " + strconv.Quote(name) + " is not supported"}
	}
	out, err := run(ctx, h, root, "rev-parse", "--verify", "--quiet", name+"^{commit}")
	var refused *Error
	if errors.As(err, &refused) && refused.code == 1 {
		return "", &Error{Text: "no commit is named " + strconv.Quote(name), code: 1}
	}
	return strings.TrimSpace(out), err
}

// MergeBase returns the best common ancestor of two commits, or ErrNoBase, or ErrShallow in a clone that lacks the
// rest of its history. To compare two commits since then, pass it to Touched, CountLines and CompareCommit as the parent,
// and to compare them as they are, pass the other commit.
func MergeBase(ctx context.Context, h Host, root, a, b string) (string, error) {
	out, err := run(ctx, h, root, "merge-base", "--end-of-options", a, b)
	var refused *Error
	if !errors.As(err, &refused) || refused.code != 1 {
		return strings.TrimSpace(out), err
	}
	if isShallow(ctx, h, root) {
		return "", ErrShallow
	}
	return "", ErrNoBase
}

// isShallow reports whether the clone lacks the older part of its history, as far as git tells.
func isShallow(ctx context.Context, h Host, root string) bool {
	out, err := run(ctx, h, root, "rev-parse", "--is-shallow-repository")
	return err == nil && strings.TrimSpace(out) == "true"
}

// Lines is how many lines of a file a comparison adds and removes.
type Lines struct{ Added, Removed int }

// CountLines returns the lines the commit id adds and removes against parent, all of it where parent is empty, by the
// path at id. A binary file has no entry.
func CountLines(ctx context.Context, h Host, root, id, parent string) (map[string]Lines, error) {
	out, err := run(ctx, h, root, treeArgs(id, parent, append([]string{"-z", "--numstat"}, compareOptions...)...)...)
	if err != nil {
		return nil, err
	}
	all := map[string]Lines{}
	records := strings.Split(out, "\x00")
	for i := 0; i < len(records); i++ {
		f := strings.SplitN(records[i], "\t", 3)
		if len(f) != 3 {
			break
		}
		name := f[2]
		// A renamed file leaves its name empty, and the old and the new one follow.
		if name == "" && i+2 < len(records) {
			name = records[i+2]
			i += 2
		}
		added, errAdded := strconv.Atoi(f[0])
		removed, errRemoved := strconv.Atoi(f[1])
		if errAdded == nil && errRemoved == nil {
			all[name] = Lines{Added: added, Removed: removed}
		}
	}
	return all, nil
}
