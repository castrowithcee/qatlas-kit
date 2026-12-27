package snippetsync

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-kit/fileretry"
	"github.com/castrowithcee/qatlas-kit/snippets"
)

// Access is what the login may do with a remote.
type Access string

const (
	// Read says that the remote may be read and not changed. The empty Access says that it is not known.
	Read Access = "read"
	// Write says that the remote takes changes. A single branch may still be protected, which only a transfer shows.
	Write Access = "write"
)

// State is how a source stands to its remote. It is up to date if Err is nil, Pending is false and Transferred is set.
type State struct {
	// Address is the one of the remote, or empty for a source that has none.
	Address string
	// Pending says that the source has changes the remote did not have when it was last seen.
	Pending bool
	// Access was found out with the first transfer, and again with each one that had something for the remote and with
	// CheckAccess.
	Access Access
	// Transferred is when the last transfer ended without an error, or zero.
	Transferred time.Time
	// Err is why the last transfer failed, or why the state of the repository cannot be read. It is one of the errors
	// of this package, a *HostKeyError or one with the text of Git.
	Err error
	// LeftOut are the files of the repository that are not in the folder, as a system does not allow the name or the
	// file is not safe. For a source that is not the person's own they are the ones among the snippets and scripts.
	LeftOut []string
}

// State returns how the source called name stands to its remote. It asks no server and waits for no lock, so it returns
// at once, also during a transfer. What the last transfer found out is there after a restart too. The error says
// only that the list has no such source or cannot be read.
func (f *Folder) State(ctx context.Context, name string) (State, error) {
	m, err := f.member(ctx, name)
	if err != nil && !errors.Is(err, ErrNoGit) {
		return State{}, err
	}
	out := State{Address: m.Address}
	if m.Address != "" {
		last := m.readLast()
		out.Access, out.Transferred, out.Err = last.Access, last.Transferred, last.error()
	}
	if err == nil {
		err = m.compare(ctx, &out)
	}
	if out.Err == nil {
		out.Err = err
	}
	return out, nil
}

// compare fills in what the repository tells.
func (m member) compare(ctx context.Context, out *State) error {
	if !m.started() {
		return ErrNoRepository
	}
	r, err := m.open(ctx)
	if err != nil {
		return err
	}
	index, _, err := r.index(ctx, nil)
	if err != nil {
		return err
	}
	for at, in := range index {
		if in.absent && (!r.limited || inScope(at)) {
			out.LeftOut = append(out.LeftOut, at)
		}
	}
	slices.Sort(out.LeftOut)
	if m.Address == "" {
		return nil
	}
	changed, err := r.changes(ctx, nil, false)
	if err != nil {
		return err
	}
	if out.Pending = len(changed) > 0; out.Pending || r.known[branchKey] == "" {
		return nil
	}
	found, err := r.resolve(ctx, r.known[branchKey]+"^{commit}", remoteRef+"^{commit}")
	if err != nil {
		return err
	}
	switch here, there := found[0], found[1]; {
	case here == "" || here == there && r.known[addressKey] == m.Address:
	case there == "" || r.known[addressKey] != m.Address:
		out.Pending = true
	default:
		behind, err := r.contains(ctx, there, here)
		out.Pending = err == nil && !behind
		return err
	}
	return nil
}

// last is what a transfer found out, as a file in the folder for the work keeps it.
type last struct {
	Address     string    `json:"address"`
	Access      Access    `json:"access,omitempty"`
	Transferred time.Time `json:"transferred,omitzero"`
	// Kind names the error in kinds, and Message is its text.
	Kind    string   `json:"kind,omitempty"`
	Message string   `json:"message,omitempty"`
	HostKey *HostKey `json:"host_key,omitempty"`
}

const lastFile = "state"

var kinds = []struct {
	name string
	err  error
}{
	{"unreachable", ErrUnreachable}, {"no-access", ErrNoAccess}, {"token-store", ErrTokenStore}, {"read-only", ErrReadOnly}, {"rejected", ErrRejected},
	{"diverged", ErrDiverged}, {"unfinished", ErrUnfinished}, {"other-branch", ErrOtherBranch}, {"detached", ErrDetached}, {"busy", ErrBusy},
}

// pastError is an error of an earlier transfer.
type pastError struct {
	message string
	kind    error
}

func (e *pastError) Error() string { return e.message }
func (e *pastError) Unwrap() error { return e.kind }

func (l last) error() error {
	if l.HostKey != nil {
		return &HostKeyError{*l.HostKey}
	}
	if l.Message == "" {
		return nil
	}
	past := &pastError{message: l.Message}
	for _, k := range kinds {
		if k.name == l.Kind {
			past.kind = k.err
		}
	}
	return past
}

// next is what is known after a transfer that ended with err.
func (l last) next(access Access, err error) last {
	next := last{Address: l.Address, Access: access, Transferred: l.Transferred}
	if err == nil {
		next.Transferred = time.Now().UTC()
		return next
	}
	next.Message = err.Error()
	for _, k := range kinds {
		if errors.Is(err, k.err) {
			next.Kind = k.name
			break
		}
	}
	if key := (*HostKeyError)(nil); errors.As(err, &key) {
		next.HostKey = &key.HostKey
	}
	return next
}

// readLast returns what is known about the address of the source. A file that cannot be read is an error of the state
// until the next transfer writes it anew.
func (m member) readLast() last {
	none := last{Address: m.Address}
	data, err := os.ReadFile(filepath.Join(m.source.Dir(), snippets.WorkFolder, lastFile))
	if errors.Is(err, fs.ErrNotExist) {
		return none
	}
	var l last
	if err == nil {
		err = json.Unmarshal(data, &l)
	}
	if err != nil {
		none.Message = fmt.Sprintf("the state of the last transfer cannot be read: %v", err)
		return none
	}
	if l.Address != m.Address {
		return none
	}
	return l
}

// writeLast needs the lock for the transfer.
func (m member) writeLast(l last) error {
	data, err := json.Marshal(l)
	if err != nil {
		return err
	}
	at := filepath.Join(m.source.Dir(), snippets.WorkFolder, lastFile)
	if err := os.WriteFile(at+".new", data, 0o600); err != nil {
		return err
	}
	return fileretry.Do(func() error { return os.Rename(at+".new", at) }, fileretry.Options{Transient: fileretry.Transient})
}
