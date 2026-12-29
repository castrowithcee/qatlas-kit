package git

import (
	"context"
	"errors"
	"slices"
	"strings"
)

// Staged is what the next commit changes against the last one: a record with the modes and hashes for every path.
func Staged(ctx context.Context, h Host, root string) (map[string]string, error) {
	out, err := run(ctx, h, root, "diff", "--cached", "--raw", "--no-renames", "--no-ext-diff", "--abbrev=64", "--ignore-submodules=dirty", "-z")
	if err != nil {
		return nil, err
	}
	all := map[string]string{}
	records := strings.Split(out, "\x00")
	for i := 0; i+1 < len(records); i += 2 {
		all[records[i+1]] = records[i]
	}
	return all, nil
}

// Last is the last commit of a repository.
type Last struct {
	ID, Message string
	// Remote says that a branch of a remote holds it, as far as this repository knows.
	Remote bool
}

// LastCommit reads what an amended commit replaces. Before the first commit it is ErrNoCommit.
func LastCommit(ctx context.Context, h Host, root string) (Last, error) {
	out, err := run(ctx, h, root, "log", "-1", "--no-show-signature", "--encoding=UTF-8", "--format=%H%x00%B")
	var refused *Error
	if errors.As(err, &refused) {
		if has, hasErr := hasCommit(ctx, h, root); hasErr == nil && !has {
			return Last{}, &Error{Text: ErrNoCommit.Error(), Kind: ErrNoCommit, code: refused.code}
		}
	}
	if err != nil {
		return Last{}, err
	}
	id, message, _ := strings.Cut(out, "\x00")
	on, err := run(ctx, h, root, "for-each-ref", "--count=1", "--contains="+id, "--format=%(refname)", remotes)
	return Last{ID: id, Message: strings.TrimRight(message, "\n"), Remote: on != ""}, err
}

// maxMessage is the longest prepared message that is read.
const maxMessage = 64 << 10

// MergeMessage is the message git prepared for the merge that the next commit ends, and fsys.ErrNotExist without one.
func MergeMessage(ctx context.Context, h Host, root string) (string, error) {
	name, err := run(ctx, h, root, "rev-parse", "--git-path", "MERGE_MSG")
	if err != nil {
		return "", err
	}
	text, err := readFile(ctx, h, from(h, root, strings.TrimSuffix(name, "\n")), maxMessage)
	if err != nil {
		return "", err
	}
	// Git itself drops its comments when it opens an editor.
	lines := slices.DeleteFunc(strings.Split(string(text), "\n"), func(l string) bool { return strings.HasPrefix(l, "#") })
	return strings.TrimSpace(strings.Join(lines, "\n")), nil
}
