package snippetsync

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/fileretry"
	"github.com/castrowithcee/qatlas-kit/snippets"
)

// The errors below mean that nothing in the folder was touched, as a person has to decide or to finish something.
var (
	// ErrNoRepository means that Init was not called for the source, or did not finish.
	ErrNoRepository = errors.New("the source has no repository yet")
	// ErrUnfinished means that a merge, rebase, cherry-pick, revert or bisect was begun, or a conflict is left.
	ErrUnfinished = errors.New("work in the repository is not finished")
	// ErrOtherBranch means that the repository is on another branch than the one Init found or made.
	ErrOtherBranch = errors.New("the repository is on another branch")
	// ErrDetached means that the repository is on no branch.
	ErrDetached = errors.New("the repository is on no branch")
	// ErrBusy means that another Git works in the repository, or was interrupted and left its lock file.
	ErrBusy = errors.New("another git works in the repository")
)

const (
	// branchKey is the setting in the repository that names the branch this package works on. Init writes it last, so
	// it also says that the repository is complete.
	branchKey = "snippets.branch"

	gitFolder = ".git"
	gitIndex  = ".git/index"
	indexLock = ".git/index.lock"
	// workIndex is the index a commit is made with. The one of the repository changes only with the commit.
	workIndex = snippets.WorkFolder + "/index"
	// lockMark is the content of an index.lock of this package.
	lockMark = "held with " + snippets.WorkFolder + "\n"

	// busyWait is how long to wait for another Git, as editors run one every few seconds for a moment.
	busyWait = 2 * time.Second
	// finishTime limits the last step of a commit, which a cancelled context does not stop.
	finishTime = 30 * time.Second
)

// leftovers are the files that editors and systems leave beside others. No commit takes them up.
var leftovers = []string{".DS_Store", "._*", "Thumbs.db", "[Dd]esktop.ini", "*~", "#*#", ".#*", ".*.sw?", "4913"}

// unfinished are the files Git keeps while an operation is not finished.
var unfinished = []struct{ file, name string }{
	{"rebase-merge", "a rebase"}, {"rebase-apply", "a rebase or am"}, {"MERGE_HEAD", "a merge"}, {"CHERRY_PICK_HEAD", "a cherry-pick"},
	{"REVERT_HEAD", "a revert"}, {"BISECT_LOG", "a bisect"}, {"sequencer", "a cherry-pick or revert of several commits"},
}

// Init makes the source called name a repository of its own on this device, on the branch main. It makes no commit. A
// folder that is a repository already stays one, on the branch it is on. A further call changes nothing. The source
// must be in the list, and one with an address must have its repository.
func (f *Folder) Init(ctx context.Context, name string) error {
	source, err := f.Source(name)
	if err != nil {
		return err
	}
	entries, err := f.Load()
	if err != nil {
		return err
	}
	at := find(entries, name)
	if at < 0 {
		return fmt.Errorf("%w: %q", ErrUnknown, name)
	}
	program, err := findGit(ctx)
	if err != nil {
		return err
	}
	return source.Locked(func(root *os.Root) error {
		r, err := openRepo(ctx, program, source.Dir())
		if err != nil {
			return err
		}
		switch err := checkGitFolder(root); {
		case errors.Is(err, ErrNoRepository) && entries[at].Address != "":
			return fmt.Errorf("%w, and it has to come from its address", err)
		case err != nil && !errors.Is(err, ErrNoRepository):
			return err
		}
		if _, err := root.Lstat(gitFolder + "/HEAD"); errors.Is(err, fs.ErrNotExist) {
			// Templates may hold hooks. The formats are the ones every server knows.
			_, err = r.run(ctx, call{outside: true, args: []string{"init", "--quiet", "--template="},
				config: []string{"init.defaultBranch=main", "init.defaultObjectFormat=sha1", "init.defaultRefFormat=files"}})
			if err != nil {
				return err
			}
		}
		if known, err := r.branch(ctx); err != nil || known != "" {
			return err
		}
		branch, err := r.answer(ctx, call{args: []string{"symbolic-ref", "--quiet", "HEAD"}})
		if err != nil {
			return err
		}
		if branch == "" {
			return ErrDetached
		}
		_, err = r.run(ctx, call{args: []string{"config", "--local", branchKey, branch}})
		return err
	})
}

// Commit records the folder of the source called name as it is now, whoever changed it, as one commit, and reports
// whether there was something to record. So a program that calls it after each change gets a commit for each. The lock
// file, the work of this package and what editors leave behind stay out, and so does what Git ignores. While the user
// works in the repository, nothing is touched and the error says why.
func (f *Folder) Commit(ctx context.Context, name string) (bool, error) {
	source, err := f.Source(name)
	if err != nil {
		return false, err
	}
	program, err := findGit(ctx)
	if err != nil {
		return false, err
	}
	if _, err := os.Lstat(source.Dir() + "/" + gitFolder); errors.Is(err, fs.ErrNotExist) {
		return false, ErrNoRepository // before the lock, which would make the folder
	}
	made := false
	err = source.Locked(func(root *os.Root) error {
		if err := checkGitFolder(root); err != nil {
			return err
		}
		r, err := openRepo(ctx, program, source.Dir())
		if err == nil {
			made, err = r.commit(ctx, root)
		}
		return err
	})
	return made, err
}

// checkGitFolder refuses a repository that lies elsewhere.
func checkGitFolder(root *os.Root) error {
	info, err := root.Lstat(gitFolder)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return ErrNoRepository
	case err != nil:
		return err
	case !info.IsDir():
		return errors.New(".git is no folder: a repository that lies elsewhere is not supported")
	}
	return nil
}

// branch returns the branch this package works on as Init recorded it, or an empty text.
func (r *repo) branch(ctx context.Context) (string, error) {
	return r.answer(ctx, call{args: []string{"config", "--local", "--get", branchKey}})
}

// head is where the branch stands. commit and tree are empty while it has no commit.
type head struct{ branch, commit, tree string }

// ready returns where the branch stands, or why the repository is not to be touched. The caller holds the lock of the
// index, so no other Git changes the answer.
func (r *repo) ready(ctx context.Context, root *os.Root) (head, error) {
	for _, u := range unfinished {
		if _, err := root.Lstat(gitFolder + "/" + u.file); !errors.Is(err, fs.ErrNotExist) {
			return head{}, fmt.Errorf("%w: %s was begun", ErrUnfinished, u.name)
		}
	}
	known, err := r.branch(ctx)
	if err != nil {
		return head{}, err
	}
	if known == "" {
		return head{}, ErrNoRepository
	}
	current, err := r.answer(ctx, call{args: []string{"symbolic-ref", "--quiet", "HEAD"}})
	if err != nil {
		return head{}, err
	}
	if current == "" {
		return head{}, ErrDetached
	}
	if current != known {
		return head{}, fmt.Errorf("%w: %s instead of %s", ErrOtherBranch, shortBranch(current), shortBranch(known))
	}
	if conflicts, err := r.run(ctx, call{args: []string{"ls-files", "--unmerged", "-z"}}); err != nil {
		return head{}, err
	} else if len(conflicts) > 0 {
		return head{}, fmt.Errorf("%w: a conflict is left", ErrUnfinished)
	}
	// A repository may keep these two in another place than files.
	asked := []string{known + "^{commit}", known + "^{tree}", "CHERRY_PICK_HEAD", "REVERT_HEAD"}
	out, err := r.run(ctx, call{args: []string{"cat-file", "--batch-check=%(objectname)"}, stdin: strings.Join(asked, "\n") + "\n"})
	if err != nil {
		return head{}, err
	}
	found := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(found) != len(asked) {
		return head{}, errors.New("git cat-file: the answer is not complete")
	}
	for i, line := range found {
		if strings.Contains(line, " ") { // missing
			found[i] = ""
		}
	}
	if found[2]+found[3] != "" {
		return head{}, fmt.Errorf("%w: a cherry-pick or revert was begun", ErrUnfinished)
	}
	return head{branch: known, commit: found[0], tree: found[1]}, nil
}

func shortBranch(ref string) string { return clean(strings.TrimPrefix(ref, "refs/heads/")) }

// commit records the whole folder. The caller holds the lock of the source.
func (r *repo) commit(ctx context.Context, root *os.Root) (bool, error) {
	index, err := lockIndex(ctx, root)
	if err != nil {
		return false, err
	}
	defer index.release()
	from, err := r.ready(ctx, root)
	if err != nil {
		return false, err
	}
	if err := index.copy(); err != nil {
		return false, err
	}
	tree, err := r.snapshot(ctx)
	if err != nil {
		return false, err
	}
	before := from.tree
	if before == "" {
		if before, err = r.answer(ctx, call{args: []string{"hash-object", "-t", "tree", "--stdin"}}); err != nil {
			return false, err
		}
	}
	if tree == before {
		return false, nil
	}
	message, err := r.message(ctx, before, tree)
	if err != nil {
		return false, err
	}
	err = r.record(ctx, index, from, tree, message)
	return err == nil, err
}

// snapshot returns the tree of the folder as it is now, made with the workIndex.
func (r *repo) snapshot(ctx context.Context) (string, error) {
	env := []string{"GIT_INDEX_FILE=" + r.inWork("index")}
	others, err := r.run(ctx, call{env: env, args: []string{"ls-files", "-z", "--others", "--exclude-standard"}})
	if err != nil {
		return "", err
	}
	add := []string{"add", "--all", "--", ".", ":(exclude,literal)" + snippets.WorkFolder}
	for _, name := range leftovers {
		add = append(add, ":(exclude,glob)**/"+name)
	}
	for _, name := range splitNUL(others) {
		if folder, nested := strings.CutSuffix(name, "/"); nested {
			add = append(add, ":(exclude,literal)"+folder) // a repository in the folder would become a submodule
		}
	}
	for _, args := range [][]string{
		{"rm", "-r", "--cached", "--force", "--quiet", "--ignore-unmatch", "--", snippets.WorkFolder},
		add,
	} {
		if _, err := r.run(ctx, call{env: env, args: args}); err != nil {
			return "", err
		}
	}
	return r.answer(ctx, call{env: env, args: []string{"write-tree"}})
}

// message says what changed between two trees.
func (r *repo) message(ctx context.Context, before, after string) (string, error) {
	out, err := r.run(ctx, call{args: []string{"diff-tree", "-r", "-z", "--no-renames", "--name-status", before, after}})
	if err != nil {
		return "", err
	}
	changed := splitNUL(out)
	if len(changed) != 2 {
		return fmt.Sprintf("Change %d files\n", len(changed)/2), nil
	}
	verb := map[string]string{"A": "Add", "D": "Remove"}[changed[0]]
	if verb == "" {
		verb = "Change"
	}
	return verb + " " + strings.ReplaceAll(clean(changed[1]), "\n", " ") + "\n", nil
}

// record makes a commit of tree on top of from and moves the branch to it, unless it has moved since.
func (r *repo) record(ctx context.Context, index *heldIndex, from head, tree, message string) error {
	env, err := r.identity(ctx)
	if err != nil {
		return err
	}
	args := []string{"commit-tree", "--no-gpg-sign", "-F", "-"}
	if from.commit != "" {
		args = append(args, "-p", from.commit)
	}
	commit, err := r.answer(ctx, call{env: env, args: append(args, tree), stdin: message})
	if err != nil {
		return err
	}
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	// From here on it takes moments, and to stop in between would leave the lock files of Git behind.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), finishTime)
	defer cancel()
	subject, _, _ := strings.Cut(message, "\n")
	if _, err := r.run(ctx, call{env: env, args: []string{"update-ref", "-m", "commit: " + subject, from.branch, commit, from.commit}}); err != nil {
		return err
	}
	return index.install()
}

// identity returns the variables for the author of a commit: none where the user has set a name and an address in the
// configuration of Git, else a neutral identity, as Git would take the names of the account and the computer.
func (r *repo) identity(ctx context.Context) ([]string, error) {
	var env []string
	missing := false
	for _, who := range []string{"AUTHOR", "COMMITTER"} {
		_, err := r.run(ctx, call{args: []string{"var", "GIT_" + who + "_IDENT"}})
		var failed *gitError
		if err != nil && !errors.As(err, &failed) {
			return nil, err
		}
		missing = missing || err != nil
		env = append(env, "GIT_"+who+"_NAME=Snippets", "GIT_"+who+"_EMAIL=snippets@invalid")
	}
	if !missing {
		return nil, nil
	}
	return env, nil
}

// heldIndex is the lock Git takes for the index of a repository. While it is held, no other Git adds, commits, merges
// or switches the branch.
type heldIndex struct {
	root *os.Root
	held bool
}

// lockIndex takes the lock. It removes one that an interrupted program left in this package, as the caller holds the
// lock of the source, and nobody else's.
func lockIndex(ctx context.Context, root *os.Root) (*heldIndex, error) {
	for end := time.Now().Add(busyWait); ; {
		f, err := root.OpenFile(indexLock, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err == nil {
			_, err = f.WriteString(lockMark)
			index := &heldIndex{root: root, held: true}
			if err = errors.Join(err, f.Close()); err != nil {
				index.release()
				return nil, err
			}
			return index, nil
		}
		if !errors.Is(err, fs.ErrExist) && !fileretry.Transient(err) {
			return nil, err
		}
		if data, err := root.ReadFile(indexLock); err == nil && string(data) == lockMark {
			if err := root.Remove(indexLock); err != nil {
				return nil, err
			}
			continue
		}
		if time.Now().After(end) {
			return nil, fmt.Errorf("%w. If none does, one was interrupted, and %s has to be deleted", ErrBusy, indexLock)
		}
		select {
		case <-ctx.Done():
			return nil, context.Cause(ctx)
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// copy makes the workIndex from the index of the repository.
func (h *heldIndex) copy() error {
	for _, name := range []string{workIndex, workIndex + ".lock"} { // left by an interrupted commit
		if err := h.root.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	info, err := h.root.Lstat(gitIndex)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	data, err := h.root.ReadFile(gitIndex)
	if err != nil {
		return err
	}
	if err := h.root.WriteFile(workIndex, data, 0o600); err != nil {
		return err
	}
	// Git reads a file again that is not older than the index. With a later time it would miss a change.
	return h.root.Chtimes(workIndex, info.ModTime(), info.ModTime())
}

// install puts the workIndex in the place of the index over the place of the lock, as Git does, which ends the lock.
func (h *heldIndex) install() error {
	if err := h.rename(workIndex, indexLock); err != nil {
		return err
	}
	err := h.rename(indexLock, gitIndex)
	h.held = err != nil
	return err
}

func (h *heldIndex) rename(from, to string) error {
	return fileretry.Do(func() error { return h.root.Rename(from, to) }, fileretry.Options{Transient: fileretry.Transient})
}

func (h *heldIndex) release() {
	if h.held {
		_ = fileretry.Do(func() error { return h.root.Remove(indexLock) }, fileretry.Options{Transient: fileretry.Transient})
		h.held = false
	}
}
