package snippetsync

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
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
	// remoteRef is where the branch of the remote stood when it was last seen. It is no branch of a remote that a
	// person set up.
	remoteRef = "refs/snippets/remote"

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
// must be in the list. One with an address gets its repository from Sync.
func (f *Folder) Init(ctx context.Context, name string) error {
	m, err := f.member(ctx, name)
	if err != nil {
		return err
	}
	return m.locked(ctx, func(root *os.Root, r *repo) error { return r.init(ctx, root, m.Address == "") })
}

// init makes the repository. alone says that it need not come from an address.
func (r *repo) init(ctx context.Context, root *os.Root, alone bool) error {
	switch err := checkGitFolder(root); {
	case errors.Is(err, ErrNoRepository) && !alone:
		return fmt.Errorf("%w, and it has to come from its address", err)
	case err != nil && !errors.Is(err, ErrNoRepository):
		return err
	}
	if r.known[branchKey] != "" {
		return nil
	}
	if _, err := root.Lstat(gitFolder + "/HEAD"); errors.Is(err, fs.ErrNotExist) {
		// Templates may hold hooks. The formats are the ones every server knows.
		_, err = r.run(ctx, call{outside: true, args: []string{"init", "--quiet", "--template="},
			config: []string{"init.defaultBranch=main", "init.defaultObjectFormat=sha1", "init.defaultRefFormat=files"}})
		if err != nil {
			return err
		}
	}
	branch, err := r.answer(ctx, call{args: []string{"symbolic-ref", "--quiet", "HEAD"}})
	if err != nil {
		return err
	}
	if branch == "" {
		return ErrDetached
	}
	return r.remember(ctx, branchKey, branch)
}

// remember writes a setting of this package into the repository.
func (r *repo) remember(ctx context.Context, key, value string) error {
	if r.known[key] == value {
		return nil
	}
	_, err := r.run(ctx, call{args: []string{"config", "--local", key, value}})
	if err == nil {
		r.known[key] = value
	}
	return err
}

// Commit records the folder of the source called name as it is now, whoever changed it, as one commit, and reports
// whether there was something to record. So a program that calls it after each change gets a commit for each. The lock
// file, the work of this package and what editors leave behind stay out, and so does what Git ignores. While the user
// works in the repository, nothing is touched and the error says why.
func (f *Folder) Commit(ctx context.Context, name string) (bool, error) {
	m, err := f.member(ctx, name)
	if err != nil {
		return false, err
	}
	if !m.started() {
		return false, ErrNoRepository // before the lock, which would make the folder
	}
	made := false
	err = m.locked(ctx, func(root *os.Root, r *repo) error {
		err := checkGitFolder(root)
		if err == nil {
			_, made, err = r.commit(ctx, root)
		}
		return err
	})
	return made, err
}

// member is a source of the list with what a call of Git for it needs.
type member struct {
	Entry
	source  *snippets.Source
	program string
	keyFile string
	tokens  TokenStore
}

// member returns the source called name. Where Git is missing, only the program is, and the error is an ErrNoGit.
func (f *Folder) member(ctx context.Context, name string) (member, error) {
	if err := CheckName(name); err != nil {
		return member{}, err
	}
	entries, err := f.Load()
	if err != nil {
		return member{}, err
	}
	at := find(entries, name)
	if at < 0 {
		return member{}, fmt.Errorf("%w: %q", ErrUnknown, name)
	}
	m := member{Entry: entries[at], keyFile: f.keyPath(name), tokens: f.tokens}
	if m.source, err = f.Source(m.Name); err != nil {
		return member{}, err
	}
	m.program, err = findGit(ctx)
	return m, err
}

// started reports whether something is where the repository belongs.
func (m member) started() bool {
	_, err := os.Lstat(filepath.Join(m.source.Dir(), gitFolder))
	return err == nil
}

func (m member) open(ctx context.Context) (*repo, error) {
	r, err := openRepo(ctx, m.program, m.source.Dir(), !m.Own)
	if err == nil {
		r.keyFile, r.tokens = m.keyFile, m.tokens
	}
	return r, err
}

// locked runs work under the lock of the source.
func (m member) locked(ctx context.Context, work func(root *os.Root, r *repo) error) error {
	return m.source.Locked(func(root *os.Root) error {
		r, err := m.open(ctx)
		if err != nil {
			return err
		}
		return work(root, r)
	})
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

// head is where the branch stands. commit and tree are empty while it has no commit.
type head struct {
	branch, commit, tree string
	// remote is where the branch of the remote stood when it was last seen, or empty.
	remote string
	index  map[string]indexed
}

// ready returns where the branch stands, or why the repository is not to be touched. The caller holds the lock of the
// index, so no other Git changes the answer.
func (r *repo) ready(ctx context.Context, root *os.Root) (head, error) {
	for _, u := range unfinished {
		if _, err := root.Lstat(gitFolder + "/" + u.file); !errors.Is(err, fs.ErrNotExist) {
			return head{}, fmt.Errorf("%w: %s was begun", ErrUnfinished, u.name)
		}
	}
	known := r.known[branchKey]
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
	index, conflict, err := r.index(ctx, nil)
	if err != nil {
		return head{}, err
	}
	if conflict {
		return head{}, fmt.Errorf("%w: a conflict is left", ErrUnfinished)
	}
	// A repository may keep the last two in another place than files.
	found, err := r.resolve(ctx, known+"^{commit}", known+"^{tree}", remoteRef+"^{commit}", "CHERRY_PICK_HEAD", "REVERT_HEAD")
	if err != nil {
		return head{}, err
	}
	if found[3]+found[4] != "" {
		return head{}, fmt.Errorf("%w: a cherry-pick or revert was begun", ErrUnfinished)
	}
	return head{branch: known, commit: found[0], tree: found[1], remote: found[2], index: index}, nil
}

// resolve returns the ID each name stands for, or an empty text for one that is missing.
func (r *repo) resolve(ctx context.Context, names ...string) ([]string, error) {
	out, err := r.run(ctx, call{args: []string{"cat-file", "--batch-check=%(objectname)"}, stdin: strings.Join(names, "\n") + "\n"})
	if err != nil {
		return nil, err
	}
	found := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(found) != len(names) {
		return nil, errors.New("git cat-file: the answer is not complete")
	}
	for i, line := range found {
		if strings.Contains(line, " ") { // missing
			found[i] = ""
		}
	}
	return found, nil
}

func shortBranch(ref string) string { return clean(strings.TrimPrefix(ref, "refs/heads/")) }

// commit records the whole folder, and returns where the branch stands then and whether that is a new commit. The caller
// holds the lock of the source.
func (r *repo) commit(ctx context.Context, root *os.Root) (head, bool, error) {
	if r.limited {
		if err := dropAttributes(root); err != nil {
			return head{}, false, err
		}
	}
	if err := r.recover(ctx, root); err != nil {
		return head{}, false, err
	}
	index, err := lockIndex(ctx, root)
	if err != nil {
		return head{}, false, err
	}
	defer index.release()
	from, err := r.ready(ctx, root)
	if err != nil {
		return head{}, false, err
	}
	if err := index.copy(); err != nil {
		return head{}, false, err
	}
	tree, kept, err := r.snapshot(ctx, from)
	if err != nil {
		return head{}, false, err
	}
	before := from.tree
	if before == "" {
		if before, err = r.answer(ctx, call{args: []string{"hash-object", "-t", "tree", "--stdin"}}); err != nil {
			return head{}, false, err
		}
	}
	if tree == "" || tree == before {
		return from, false, nil
	}
	message, err := r.message(ctx, before, tree, kept)
	if err != nil {
		return head{}, false, err
	}
	if message == "" { // Git spells modes of old versions in another way
		return from, false, nil
	}
	commit, err := r.record(ctx, index, from, tree, message)
	if err != nil {
		return head{}, false, err
	}
	from.commit, from.tree = commit, tree
	return from, true, nil
}

// snapshot returns the tree of the folder as it is now, made with the workIndex, or an empty text if nothing changed.
// kept are the files of the last commit that are not in the folder on purpose. They stay as they are.
func (r *repo) snapshot(ctx context.Context, from head) (tree string, kept map[string]bool, err error) {
	env := []string{"GIT_INDEX_FILE=" + r.inWork("index")}
	files, err := r.files(ctx, from.commit)
	if err != nil {
		return "", nil, err
	}
	// The marks in the index tell what is absent. Without them, as after a new index, the rules do.
	have := present(from.index)
	out := leftOut(files, have, r.limited, runtime.GOOS)
	kept = map[string]bool{}
	var gone, set []file
	var absent []string
	lost := map[string]file{} // not in the index, although it should be
	for _, f := range files {
		foreign := r.limited && !inScope(f.path)
		onPurpose := foreign || from.index[f.path].absent || !have[f.path] && out[f.path] != ""
		if !onPurpose || !r.limited && inWorkFolder(f.path) {
			if _, ok := from.index[f.path]; !ok && !inWorkFolder(f.path) && isRegular(f) {
				lost[f.path] = f // Windows knows from the index alone that a file is a program
				set = append(set, f)
			}
			continue
		}
		kept[f.path] = true
		in := from.index[f.path]
		if in.id != f.id || in.mode != f.mode {
			set = append(set, f)
		}
		if in.id != f.id || in.mode != f.mode || !in.absent {
			absent = append(absent, f.path)
		}
	}
	for at, in := range from.index {
		if !kept[at] && (in.absent || r.limited && !inScope(at) || !r.limited && inWorkFolder(at)) {
			gone = append(gone, in.file)
		}
	}
	if err := r.setIndex(ctx, env, gone, set, absent, nil); err != nil {
		return "", nil, err
	}
	changed, err := r.changes(ctx, env, false)
	if err != nil {
		return "", nil, err
	}
	var there []string
	var missing []file
	for _, c := range changed {
		if in, ok := from.index[c.path]; !c.gone {
			there = append(there, c.path)
		} else if ok {
			missing = append(missing, in.file)
		} else if f, ok := lost[c.path]; ok {
			missing = append(missing, f)
		}
	}
	if err := r.setIndex(ctx, env, missing, nil, nil, nil); err != nil {
		return "", nil, err
	}
	if len(there) > 0 {
		args := []string{"update-index", "-z", "--add", "--remove", "--replace", "--stdin"}
		if _, err := r.run(ctx, call{env: env, args: args, stdin: joinNUL(there)}); err != nil {
			return "", nil, err
		}
	}
	if len(gone)+len(set)+len(changed) == 0 {
		return "", kept, nil
	}
	tree, err = r.answer(ctx, call{env: env, args: []string{"write-tree"}})
	return tree, kept, err
}

// message says what changed between two trees, with an empty text for nothing. It refuses a change of a file that is not
// in the folder on purpose.
func (r *repo) message(ctx context.Context, before, after string, kept map[string]bool) (string, error) {
	out, err := r.run(ctx, call{args: []string{"diff-tree", "-r", "-z", "--no-renames", "--name-status", before, after}})
	if err != nil {
		return "", err
	}
	changed := splitNUL(out)
	for i := 1; i < len(changed); i += 2 {
		if kept[changed[i]] || r.limited && !inScope(changed[i]) {
			return "", fmt.Errorf("the commit would change %q, which is not in the folder", changed[i])
		}
	}
	if len(changed) == 0 {
		return "", nil
	}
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
func (r *repo) record(ctx context.Context, index *heldIndex, from head, tree, message string) (string, error) {
	var parents []string
	if from.commit != "" {
		parents = append(parents, from.commit)
	}
	commit, err := r.commitTree(ctx, tree, message, parents...)
	if err != nil {
		return "", err
	}
	if ctx.Err() != nil {
		return "", context.Cause(ctx)
	}
	// From here on it takes moments, and to stop in between would leave the lock files of Git behind.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), finishTime)
	defer cancel()
	subject, _, _ := strings.Cut(message, "\n")
	if _, err := r.run(ctx, call{env: r.identity(), args: []string{"update-ref", "-m", "commit: " + subject, from.branch, commit, from.commit}}); err != nil {
		return "", err
	}
	return commit, index.install()
}

// commitTree makes a commit of tree without moving a branch.
func (r *repo) commitTree(ctx context.Context, tree, message string, parents ...string) (string, error) {
	args := []string{"commit-tree", "--no-gpg-sign", "-F", "-"}
	for _, parent := range parents {
		args = append(args, "-p", parent)
	}
	return r.answer(ctx, call{env: r.identity(), args: append(args, tree), stdin: message})
}

// identity returns the variables for the author of a commit: none where the user has set a name and an address in the
// configuration of Git, else a neutral identity, as Git would take the names of the account and the computer.
func (r *repo) identity() []string {
	set := func(role, key string) bool {
		value := r.known[role+"."+key]
		if value == "" {
			value = r.known["user."+key]
		}
		return strings.Trim(value, " .,:;<>\"\\'") != "" // Git drops these
	}
	if set("author", "name") && set("author", "email") && set("committer", "name") && set("committer", "email") {
		return nil
	}
	return neutral
}

var neutral = []string{
	"GIT_AUTHOR_NAME=Snippets", "GIT_AUTHOR_EMAIL=snippets@invalid", "GIT_COMMITTER_NAME=Snippets", "GIT_COMMITTER_EMAIL=snippets@invalid",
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
