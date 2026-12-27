package snippetsync

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/castrowithcee/qatlas-kit/configfile"
	"github.com/castrowithcee/qatlas-kit/filelock"
	"github.com/castrowithcee/qatlas-kit/fileretry"
	"github.com/castrowithcee/qatlas-kit/snippets"
)

var (
	// ErrNoRemote means that the source has no address, so there is nothing to transfer.
	ErrNoRemote = errors.New("the source has no remote")
	// ErrHasRemote means that the source has another address already. Disconnect takes it away.
	ErrHasRemote = errors.New("the source has another remote")
	// ErrOwn means that the source belongs to the person, so it is not removed.
	ErrOwn = errors.New("the own source cannot be removed")
	// ErrNotTransferred means that something in the source is nowhere else.
	ErrNotTransferred = errors.New("the source holds changes that were not transferred")
)

// rounds is how often a transfer looks again because the folder or the remote changed in the meantime.
const rounds = 4

// Sync records the folder of the source called name and brings it and its remote to the same state: it gets what is new
// there, merges it with what is new here, and transfers the result. A source that has no repository yet gets one. The
// error, if any, stays available as State.Err. It may take as long as the network does, so call it in the background and cancel ctx to end
// it. Reading and changing the source wait only for the moments in which files are written.
func (f *Folder) Sync(ctx context.Context, name string) error {
	m, err := f.member(ctx, name)
	if err != nil {
		return err
	}
	if m.Address == "" {
		return ErrNoRemote
	}
	if err := configfile.MkdirPrivate(filepath.Join(m.source.Dir(), snippets.WorkFolder)); err != nil {
		return err
	}
	return m.alone(ctx, func() error {
		// Another program may have disconnected the source meanwhile.
		if entries, err := f.Load(); err != nil {
			return err
		} else if at := find(entries, m.Name); at < 0 || entries[at].Address != m.Address {
			return ErrNoRemote
		}
		last := m.readLast()
		access, err := m.transfer(ctx, last.Access)
		if ctx.Err() != nil {
			return err // the person ended it, which says nothing about the remote
		}
		return errors.Join(err, m.writeLast(last.next(access, err)))
	})
}

// transfer is Sync under the lock for it. It returns the right the remote gives, or the one known where it is not seen.
func (m member) transfer(ctx context.Context, known Access) (Access, error) {
	var r *repo
	var at head
	if err := m.locked(ctx, func(root *os.Root, in *repo) (err error) {
		r = in
		if err := r.init(ctx, root, true); err != nil {
			return err
		}
		at, _, err = r.commit(ctx, root)
		return err
	}); err != nil {
		return known, err
	}
	for range rounds {
		branch, tip, err := r.tip(ctx, m.Address, at.branch)
		if err != nil {
			return known, err
		}
		// What was seen of another remote, or of one that was emptied, is not there.
		if at.remote != "" && (r.known[addressKey] != m.Address || tip == "") {
			if _, err := r.run(ctx, call{args: []string{"update-ref", "-d", remoteRef}}); err != nil {
				return known, err
			}
			at.remote = ""
		}
		if err := errors.Join(r.remember(ctx, addressKey, m.Address), r.remember(ctx, remoteBranchKey, branch)); err != nil {
			return known, err
		}
		if tip != at.remote {
			if tip, err = r.fetch(ctx, m.Address, branch); err != nil {
				return known, err
			}
			at.remote = tip
		}
		ahead := tip == "" || tip == at.commit
		if !ahead && at.commit != "" {
			if ahead, err = r.contains(ctx, at.commit, tip); err != nil {
				return known, err
			}
		}
		if !ahead {
			if err := m.source.Locked(func(root *os.Root) error {
				at, err = r.advance(ctx, root, tip)
				return err
			}); errors.Is(err, errAgain) {
				continue
			} else if err != nil {
				return known, err
			}
		}
		if tip == at.commit {
			if known != "" || tip == "" {
				return known, nil
			}
			// To ask with the commit the remote has cannot fail for another reason than the right.
			switch err := r.push(ctx, m.Address, tip, branch, true); {
			case err == nil:
				return Write, nil
			case errors.Is(err, ErrReadOnly):
				return Read, nil
			}
			return known, ctx.Err() // it is asked again with the next transfer
		}
		err = r.push(ctx, m.Address, at.commit, branch, false)
		switch {
		case errors.Is(err, errAgain):
			continue
		case errors.Is(err, ErrReadOnly):
			return Read, err
		case errors.Is(err, ErrRejected):
			return Write, err
		case err != nil:
			return known, err
		}
		_, err = r.run(ctx, call{args: []string{"update-ref", remoteRef, at.commit}})
		return Write, err
	}
	return known, errAgain
}

// advance records the folder and leads it on to tip, a commit of the remote that the source does not have, or to a merge
// with it where the source has commits of its own. The caller holds the lock of the source.
func (r *repo) advance(ctx context.Context, root *os.Root, tip string) (head, error) {
	at, _, err := r.commit(ctx, root)
	if err != nil {
		return at, err
	}
	behind := at.commit == ""
	if !behind {
		if behind, err = r.contains(ctx, tip, at.commit); err != nil {
			return at, err
		}
	}
	index, err := lockIndex(ctx, root)
	if err != nil {
		return at, err
	}
	defer index.release()
	// A person may have used Git or an editor since the commit.
	now, err := r.ready(ctx, root)
	if err != nil {
		return at, err
	}
	if changed, err := r.changes(ctx, nil, false); err != nil {
		return at, err
	} else if len(changed) > 0 || now.commit != at.commit {
		return at, errAgain
	}
	to := tip
	if !behind {
		if to, err = r.merge(ctx, root, now, tip); err != nil {
			return at, err
		}
	}
	if err := r.forward(ctx, root, index, now, to); err != nil {
		return at, err
	}
	at.commit = to
	return at, nil
}

// CheckAccess asks the remote of the source called name whether the login of the person, the deploy key and the token
// together suffice to read it and to change it. It changes nothing there. The answer is State.Access from then on. Where
// not even reading works, the error says why, as with Sync.
func (f *Folder) CheckAccess(ctx context.Context, name string) (Access, error) {
	m, err := f.member(ctx, name)
	if err != nil {
		return "", err
	}
	if m.Address == "" {
		return "", ErrNoRemote
	}
	if err := configfile.MkdirPrivate(filepath.Join(m.source.Dir(), snippets.WorkFolder)); err != nil {
		return "", err
	}
	var access Access
	err = m.alone(ctx, func() error {
		var r *repo
		if err := m.locked(ctx, func(root *os.Root, in *repo) error {
			r = in
			return r.init(ctx, root, true)
		}); err != nil {
			return err
		}
		var err error
		access, err = r.access(ctx, m.Address)
		if err != nil && !errors.Is(err, ErrNoAccess) {
			return err // it says nothing about the right
		}
		last := m.readLast()
		last.Access = access
		return errors.Join(err, m.writeLast(last))
	})
	return access, err
}

// access finds out what the remote allows, with a push that changes nothing.
func (r *repo) access(ctx context.Context, address string) (Access, error) {
	branch, _, err := r.tip(ctx, address, r.known[branchKey])
	if err != nil {
		return "", err
	}
	// Any object will do, as it never leaves the device. The remote may have commits that are not here.
	object, err := r.answer(ctx, call{args: []string{"hash-object", "-w", "--stdin"}})
	if err != nil {
		return "", err
	}
	switch err := r.push(ctx, address, object, branch, true); {
	case err == nil, errors.Is(err, errAgain), errors.Is(err, ErrRejected):
		return Write, nil
	case errors.Is(err, ErrReadOnly):
		return Read, nil
	default:
		return "", err
	}
}

// contains reports whether commit has other among the ones before it.
func (r *repo) contains(ctx context.Context, commit, other string) (bool, error) {
	_, err := r.run(ctx, call{args: []string{"merge-base", "--is-ancestor", other, commit}})
	if saidNo(err) {
		return false, nil
	}
	return err == nil, err
}

// Connect gives the source called name the remote at address and transfers both ways, as Sync does. The remote may be
// empty or hold snippets. While it cannot be reached or does not let the person in, the list stays as it is. A source
// that has another remote is an ErrHasRemote.
func (f *Folder) Connect(ctx context.Context, name, address string) error {
	if err := CheckAddress(address); err != nil {
		return err
	}
	m, err := f.member(ctx, name)
	if err != nil {
		return err
	}
	switch m.Address {
	case address:
		return f.Sync(ctx, name)
	case "":
	default:
		return ErrHasRemote
	}
	if err := f.Init(ctx, name); err != nil {
		return err
	}
	if err := m.alone(ctx, func() error {
		r, err := m.open(ctx)
		if err != nil {
			return err
		}
		if _, _, err := r.tip(ctx, address, r.known[branchKey]); err != nil {
			return err
		}
		return f.setAddress(m.Name, address)
	}); err != nil {
		return err
	}
	return f.Sync(ctx, name)
}

// Disconnect takes the remote away from the source called name. Its snippets and its history stay, and it goes on as a
// source of this device. Its deploy key stays too, until RemoveKey deletes it. It waits for a transfer that is under way.
func (f *Folder) Disconnect(ctx context.Context, name string) error {
	m, err := f.member(ctx, name)
	if err != nil && !errors.Is(err, ErrNoGit) {
		return err
	}
	set := func() error { return f.setAddress(m.Name, "") }
	if !m.started() {
		return set()
	}
	return m.alone(ctx, set)
}

// Remove takes a source that is not the person's own out of the list and deletes its folder and its deploy key. If the
// folder holds anything that was not transferred, or that cannot be found out, nothing is removed and the error is an
// ErrNotTransferred, unless discard says that it may be lost. The own source is an ErrOwn.
func (f *Folder) Remove(ctx context.Context, name string, discard bool) error {
	m, err := f.member(ctx, name)
	if err != nil && !errors.Is(err, ErrNoGit) {
		return err
	}
	if m.Own {
		return ErrOwn
	}
	dir := m.source.Dir()
	// The key goes last, so a source that stays keeps it. RemoveKey takes one that could not be deleted.
	forget := func() error {
		if err := f.RemoveKey(m.Name); err != nil && !errors.Is(err, ErrNoKey) {
			return fmt.Errorf("the source is removed, but not its deploy key: %w", err)
		}
		return nil
	}
	if _, err := os.Lstat(dir); errors.Is(err, os.ErrNotExist) {
		if err := f.drop(m.Name); err != nil {
			return err
		}
		return forget()
	}
	check := func() error {
		if discard {
			return nil
		}
		return m.checkTransferred(ctx)
	}
	err = m.alone(ctx, check)
	if errors.Is(err, ErrNoRepository) { // without a folder for the work nothing was ever transferred
		err = check()
	}
	if err != nil {
		return err
	}
	// No source has such a name, so what an interrupted call leaves is never taken for one.
	gone := filepath.Join(f.dir, ".removed-"+m.Name)
	move := func(from, to string) error {
		return fileretry.Do(func() error { return os.Rename(from, to) }, fileretry.Options{Transient: fileretry.Transient})
	}
	if err := os.RemoveAll(gone); err != nil {
		return err
	}
	if err := move(dir, gone); err != nil {
		return err
	}
	if err := f.drop(m.Name); err != nil {
		return errors.Join(err, move(gone, dir))
	}
	return errors.Join(forget(), os.RemoveAll(gone))
}

// Unsent returns nil if the remote had everything in the source called name when it was last seen, else an
// ErrNotTransferred, as also where that cannot be found out. It changes nothing and asks no server, but waits for a
// transfer that is under way. It tells before Disconnect or Remove what would be on this device alone or lost.
func (f *Folder) Unsent(ctx context.Context, name string) error {
	m, err := f.member(ctx, name)
	if err != nil && !errors.Is(err, ErrNoGit) {
		return err
	}
	check := func() error { return m.checkTransferred(ctx) }
	err = m.alone(ctx, check)
	if errors.Is(err, ErrNoRepository) { // without a folder for the work nothing was ever transferred
		err = check()
	}
	return err
}

// checkTransferred returns an ErrNotTransferred if the folder holds something that the remote did not have when it was
// last seen.
func (m member) checkTransferred(ctx context.Context) error {
	unknown := func(err error) error {
		return fmt.Errorf("%w, or that cannot be found out: %w", ErrNotTransferred, err)
	}
	if m.program == "" {
		return unknown(ErrNoGit)
	}
	if !m.started() {
		return unknown(ErrNoRepository)
	}
	r, err := m.open(ctx)
	if err != nil {
		return unknown(err)
	}
	changed, err := r.changes(ctx, nil, true)
	if err != nil {
		return unknown(err)
	}
	index, _, err := r.index(ctx, nil)
	if err != nil {
		return unknown(err)
	}
	// Git says nothing of a file a person put where one is absent on purpose.
	names := map[string]bool{}
	for at := range present(index) {
		names[strings.ToLower(at)] = true
	}
	for at, in := range index {
		if _, err := os.Lstat(filepath.Join(r.dir, filepath.FromSlash(at))); in.absent && err == nil && !names[strings.ToLower(at)] {
			changed = append(changed, change{path: at})
		}
	}
	// Other branches and what a person stashed count too.
	args := []string{"rev-list", "--max-count=1", "--all"}
	if found, err := r.resolve(ctx, remoteRef+"^{commit}"); err != nil {
		return unknown(err)
	} else if found[0] != "" {
		args = append(args, "--not", remoteRef)
	}
	ahead, err := r.run(ctx, call{args: args})
	if err != nil {
		return unknown(err)
	}
	if len(changed) > 0 {
		return fmt.Errorf("%w, such as %q", ErrNotTransferred, changed[0].path)
	}
	if len(ahead) > 0 {
		return ErrNotTransferred
	}
	return nil
}

// alone runs work while no other program transfers the source. The lock is not the one of the source, so it may be held
// for as long as the network takes.
func (m member) alone(ctx context.Context, work func() error) error {
	f, err := os.OpenFile(filepath.Join(m.source.Dir(), snippets.WorkFolder, "sync"), os.O_RDWR|os.O_CREATE, 0o600)
	if errors.Is(err, os.ErrNotExist) {
		return ErrNoRepository
	}
	if err != nil {
		return err
	}
	locked := make(chan error, 1)
	go func() { locked <- filelock.Lock(f) }()
	select {
	case err = <-locked:
	case <-ctx.Done():
		go func() { // the wait itself cannot be ended
			<-locked
			_ = f.Close()
		}()
		return context.Cause(ctx)
	}
	defer func() { _ = f.Close() }()
	if err != nil {
		return err
	}
	defer func() { _ = filelock.Unlock(f) }()
	return work()
}
