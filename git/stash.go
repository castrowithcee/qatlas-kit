package git

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Stash is an entry of the stash.
type Stash struct {
	// Ref is how the entry is named to git: stash@{n}, the newest first.
	Ref string
	// Message is what the person said, or what git made of it, such as "WIP on main: abc1234 first".
	Message string
	When    time.Time
}

// stashRef is the only form of a name the functions take: nothing else passes for a revision or an option.
var stashRef = regexp.MustCompile(`^stash@\{[0-9]+\}$`)

// Stashes lists the stash, the newest first. It changes nothing and runs nothing of the repository.
func Stashes(ctx context.Context, h Host, root string) ([]Stash, error) {
	out, err := run(ctx, h, root, "stash", "list", "--no-show-signature", "--encoding=UTF-8", "--format=%gd%x00%ct%x00%gs")
	if err != nil {
		return nil, err
	}
	var all []Stash
	for line := range strings.Lines(out) {
		f := strings.SplitN(strings.TrimSuffix(line, "\n"), "\x00", 3)
		if len(f) != 3 {
			continue
		}
		seconds, _ := strconv.ParseInt(f[1], 10, 64)
		all = append(all, Stash{Ref: f[0], When: time.Unix(seconds, 0), Message: f[2]})
	}
	return all, nil
}

// StashPush saves the changes of the working tree and index and puts the tree back to the commit. With untracked the
// new files go along. message may be empty. Where there is nothing to save, git says so and nothing changes. It runs
// the text filters of the repository, but no hook.
func StashPush(ctx context.Context, h Host, root, message string, untracked bool) error {
	off, err := hooksOff(ctx, h, root)
	if err != nil {
		return err
	}
	args := []string{"stash", "push", "--quiet"}
	if untracked {
		args = append(args, "--include-untracked")
	}
	if message != "" {
		args = append(args, "--message", message)
	}
	// Literal paths would keep git from taking the untracked files out of the working tree.
	return alterWith(ctx, h, root, nil, off, nil, args...)
}

// StashApply puts the entry ref on the working tree and keeps it. Git refuses where that would overwrite a change. It
// runs the text filters and merge drivers of the repository, but no hook.
func StashApply(ctx context.Context, h Host, root, ref string) error {
	return stashUse(ctx, h, root, "apply", ref)
}

// StashPop is StashApply that drops the entry once it applied. After a conflict the entry stays.
func StashPop(ctx context.Context, h Host, root, ref string) error {
	return stashUse(ctx, h, root, "pop", ref)
}

// StashDrop deletes the entry ref.
func StashDrop(ctx context.Context, h Host, root, ref string) error {
	return stashUse(ctx, h, root, "drop", ref)
}

func stashUse(ctx context.Context, h Host, root, verb, ref string) error {
	if !stashRef.MatchString(ref) {
		return &Error{Text: "the name of the stash " + strconv.Quote(ref) + " is not supported"}
	}
	off, err := hooksOff(ctx, h, root)
	if err != nil {
		return err
	}
	return alter(ctx, h, root, off, nil, "stash", verb, "--quiet", ref)
}
