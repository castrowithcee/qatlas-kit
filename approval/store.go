package approval

import (
	"bytes"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/castrowithcee/qatlas-kit/filelock"
	"github.com/castrowithcee/qatlas-kit/vault"
)

var (
	// ErrNotApproved reports a name the vault holds no approval for.
	ErrNotApproved = errors.New("no state is approved under this name")
	// ErrDeviates reports a current state that differs from the approved one.
	ErrDeviates = errors.New("the state differs from the approved state")
	// ErrChanged reports a state that changed after it was shown to the person; nothing was approved.
	ErrChanged = errors.New("the state changed since it was shown")
	// ErrExists reports a name that already holds an approval; nothing was moved or copied onto it.
	ErrExists = errors.New("a state is already approved under this name")
	// ErrModified reports approvals that changed after the change an Undo reverts; nothing was undone.
	ErrModified = errors.New("the approvals changed since the change to undo")
)

// File schemas. A file is written as fileSchema unless an approval carries a Tag, which only
// taggedFileSchema holds, so a file without tags stays readable by an older kit.
const (
	fileSchema       = 1
	taggedFileSchema = 2
)

// Options configure a Store. Every field but the previous labels is required.
type Options struct {
	// Vault is the encrypted vault that holds the approvals.
	Vault *vault.Vault
	// File is the sealed file of the vault that holds them, one of its vault.Files.Sealed.
	File string
	// FingerprintLabel is the label of Fingerprint for every state of this store.
	FingerprintLabel string
	// MACLabel is the label the check value of the approvals file is keyed with (see vault.MAC). It is the
	// application's own and differs from every other label it derives a key with.
	MACLabel string
	// PreviousFingerprintLabels are the labels FingerprintLabel replaced, for the transition after a change of
	// label. An approval whose fingerprint is that of its state under one of them keeps holding, and a
	// current state matches it under any of them. They only verify and never write: the next change of the
	// store gives every such approval the fingerprint under FingerprintLabel. Remove them with the next
	// major release of the application, once its approvals have been rewritten.
	PreviousFingerprintLabels []string
	// PreviousMACLabels are the labels MACLabel replaced. An approvals file whose check value fails under
	// MACLabel is accepted when it verifies under one of them; it is only ever written under MACLabel.
	// Remove them with the next major release of the application.
	PreviousMACLabels []string
	// LockName is the file in the vault directory that every change of the approvals locks, so changes of
	// several processes follow one another. It holds no data and is not one of the vault's files.
	LockName string
	// UndoOnlyOwnChange makes every Undo revert, name by name, only what its own change altered and nobody
	// else has altered since, and leave every other approval as it is. Default: an Undo writes back the
	// replaced file only while the file is exactly as that change left it.
	UndoOnlyOwnChange bool
}

// Approval is one approved state.
type Approval struct {
	// Fingerprint is the Fingerprint of State under the store's label.
	Fingerprint string `json:"fingerprint"`
	// State is the canonical JSON of the state as it was approved, for showing what changed since.
	State json.RawMessage `json:"state"`
	// Approved is when a person approved it, in UTC.
	Approved time.Time `json:"approved"`
	// Tag is an opaque string the application records with the approval, for instance to tell which of its
	// own objects an approval left behind under another name belongs to. It is no part of the fingerprint
	// and never a trust anchor: Check and Compare ignore it, and the kit only compares it for equality
	// (see Store.Copy). It is covered by the check value of the file.
	Tag string `json:"tag,omitempty"`
}

// Item is one state a person approves.
type Item struct {
	Name  string
	State any
	// Shown is the fingerprint of the state as it was shown to the person, see Deviation.Fingerprint.
	Shown string
	// Tag is stored as Approval.Tag. An empty Tag stores none, also when the name was approved with one.
	Tag string
}

// Deviation is a current state that is not approved as it is.
type Deviation struct {
	Name string
	// Fingerprint is the fingerprint of the current state; hand it to Item.Shown to approve this state.
	Fingerprint string
	// New is true when nothing is approved under Name; Changes then lists the whole current state.
	New bool
	// Approved is when the approved state was approved, zero for a new one.
	Approved time.Time
	Changes  []Change
}

// Undo reverts one change of the approvals file to the bytes it replaced, under the same lock, and only
// while the file still holds exactly the bytes that change wrote. Otherwise, including a second call, it
// fails with ErrModified and writes nothing. With Options.UndoOnlyOwnChange it reverts per name instead,
// see there.
type Undo func() error

// Store keeps the approvals of an application in a sealed file of its vault. A Store is safe for
// concurrent use as far as its vault is; it reads the file anew for every call.
type Store struct {
	opts Options
}

// approvalsFile is the JSON form of the approvals file. MAC covers the schema and the exact bytes of
// Approvals.
type approvalsFile struct {
	Schema    int             `json:"schema"`
	Approvals json.RawMessage `json:"approvals"`
	MAC       string          `json:"mac"`
}

// New checks opts and returns the store they describe.
func New(opts Options) (*Store, error) {
	switch {
	case opts.Vault == nil:
		return nil, errors.New("approval: no vault")
	case opts.File == "":
		return nil, errors.New("approval: no approvals file")
	case opts.FingerprintLabel == "":
		return nil, errors.New("approval: no fingerprint label")
	case opts.MACLabel == "":
		return nil, errors.New("approval: no check value label")
	case opts.LockName == "" || opts.LockName != filepath.Base(opts.LockName) || opts.LockName == "." ||
		opts.LockName == ".." || strings.ContainsAny(opts.LockName, `/\:`):
		return nil, fmt.Errorf("approval: %q is not a single file name", opts.LockName)
	}
	if err := previousLabels("fingerprint", opts.FingerprintLabel, opts.PreviousFingerprintLabels); err != nil {
		return nil, err
	}
	if err := previousLabels("check value", opts.MACLabel, opts.PreviousMACLabels); err != nil {
		return nil, err
	}
	opts.PreviousFingerprintLabels = slices.Clone(opts.PreviousFingerprintLabels)
	opts.PreviousMACLabels = slices.Clone(opts.PreviousMACLabels)
	return &Store{opts: opts}, nil
}

// previousLabels refuses previous labels that are empty, repeated or equal to the current label.
func previousLabels(kind, current string, previous []string) error {
	seen := map[string]bool{current: true}
	for _, label := range previous {
		switch {
		case label == "":
			return fmt.Errorf("approval: a previous %s label is empty", kind)
		case seen[label]:
			return fmt.Errorf("approval: a previous %s label repeats another label", kind)
		}
		seen[label] = true
	}
	return nil
}

// Approvals returns every approval by name. A vault without an approvals file holds none. It fails with
// vault.ErrLocked, vault.ErrNotEncrypted or vault.ErrAbsent where there are no approvals to read, with
// vault.ErrMACMismatch for a file that was not written with the vault key, and with vault.ErrDamaged for
// one that does not decode or whose fingerprints do not match their states.
func (s *Store) Approvals() (map[string]Approval, error) {
	approvals, data, err := s.read()
	clear(data)
	return approvals, err
}

// read returns the verified approvals and the exact bytes of the file they were read from, nil for a
// missing file. The caller owns the bytes.
func (s *Store) read() (map[string]Approval, []byte, error) {
	state, err := s.opts.Vault.State()
	if err != nil {
		return nil, nil, err
	}
	if err := encrypted(state); err != nil {
		return nil, nil, err
	}
	data, err := s.opts.Vault.ReadSealed(s.opts.File)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]Approval{}, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	approvals, err := s.verified(data)
	return approvals, data, err
}

// verified decodes the approvals file data and checks its schema, check value and fingerprints.
func (s *Store) verified(data []byte) (map[string]Approval, error) {
	var file approvalsFile
	if err := strictDecode(data, &file); err != nil {
		return nil, fmt.Errorf("approval: the approvals file does not decode: %w", vault.ErrDamaged)
	}
	if file.Schema != fileSchema && file.Schema != taggedFileSchema {
		return nil, fmt.Errorf("approval: approvals file schema %d: %w", file.Schema, vault.ErrUnsupportedSchema)
	}
	key, err := s.opts.Vault.Identity()
	if err != nil {
		return nil, err
	}
	if err := s.verifyMAC(key, macData(file.Schema, file.Approvals), file.MAC); err != nil {
		return nil, fmt.Errorf("approval: the approvals file: %w", err)
	}
	approvals := map[string]Approval{}
	if err := strictDecode(file.Approvals, &approvals); err != nil {
		return nil, fmt.Errorf("approval: the approvals do not decode: %w", vault.ErrDamaged)
	}
	for name, a := range approvals {
		if err := s.consistent(name, a); err != nil {
			return nil, err
		}
		if a.Tag != "" && file.Schema == fileSchema {
			return nil, fmt.Errorf("approval: %s carries a tag in a file without them: %w", name, vault.ErrDamaged)
		}
	}
	return approvals, nil
}

// Check reports whether state is approved under name exactly as it is: nil when it is, ErrNotApproved
// when nothing is approved under name, and ErrDeviates when the approved state differs.
func (s *Store) Check(name string, state any) error {
	data, _, err := encode(s.opts.FingerprintLabel, state)
	if err != nil {
		return err
	}
	approvals, err := s.Approvals()
	if err != nil {
		return err
	}
	approved, ok := approvals[name]
	switch {
	case !ok:
		return fmt.Errorf("%s: %w", name, ErrNotApproved)
	case !s.holds(approved.Fingerprint, data):
		return fmt.Errorf("%s: %w", name, ErrDeviates)
	}
	return nil
}

// Compare returns how state differs from what is approved under name, or nil when it is approved as it
// is.
func (s *Store) Compare(name string, state any) (*Deviation, error) {
	current, fingerprint, err := encode(s.opts.FingerprintLabel, state)
	if err != nil {
		return nil, err
	}
	approvals, err := s.Approvals()
	if err != nil {
		return nil, err
	}
	approved, ok := approvals[name]
	if ok && s.holds(approved.Fingerprint, current) {
		return nil, nil
	}
	changes, err := Diff(approved.State, current)
	if err != nil {
		return nil, err
	}
	return &Deviation{Name: name, Fingerprint: fingerprint, New: !ok, Approved: approved.Approved,
		Changes: changes}, nil
}

// Approve approves every item as its state is now. Every item must carry the fingerprint of the state
// that was shown; a state that differs from it fails with ErrChanged, and then nothing is approved.
func (s *Store) Approve(admin Admin, items ...Item) error {
	if err := s.authorized(admin); err != nil {
		return err
	}
	return s.approve(nil, items)
}

// approve is the writing of Approve; covers, when set, is asked for every item before anything is written.
func (s *Store) approve(covers coverage, items []Item) error {
	now := time.Now().UTC()
	next := map[string]Approval{}
	for _, item := range items {
		if item.Name == "" {
			return errors.New("approval: an item has no name")
		}
		if _, twice := next[item.Name]; twice {
			return fmt.Errorf("approval: %s is listed twice", item.Name)
		}
		state, fingerprint, err := encode(s.opts.FingerprintLabel, item.State)
		if err != nil {
			return err
		}
		if item.Shown != fingerprint {
			return fmt.Errorf("%s: %w", item.Name, ErrChanged)
		}
		if err := covers.check(item.Name, state); err != nil {
			return err
		}
		next[item.Name] = Approval{Fingerprint: fingerprint, State: state, Approved: now, Tag: item.Tag}
	}
	_, err := s.update(func(approvals map[string]Approval) (bool, error) {
		maps.Copy(approvals, next)
		return len(next) > 0, nil
	})
	return err
}

// Revoke removes the approvals of names and reports how many it removed, with an Undo that puts them
// back. It adds no approved use, so it needs no Admin; an application decides when to offer it. The Undo is
// nil when nothing was removed.
func (s *Store) Revoke(names ...string) (int, Undo, error) {
	removed := 0
	undo, err := s.update(func(approvals map[string]Approval) (bool, error) {
		for _, name := range names {
			if _, ok := approvals[name]; ok {
				delete(approvals, name)
				removed++
			}
		}
		return removed > 0, nil
	})
	if err != nil {
		return 0, nil, err
	}
	return removed, undo, nil
}

// Move files the approval under from under to, with the same state, fingerprint and approval time, and
// removes it from from in the same write. It fails with ErrNotApproved when nothing is approved under
// from and with ErrExists when something is approved under to, and then writes nothing. The fingerprint
// covers the state only, never the name, so a moved approval holds exactly for the state it was given
// for. Like Revoke, it adds no approved state and needs no Admin.
func (s *Store) Move(from, to string) (Undo, error) {
	if from == "" || to == "" {
		return nil, errors.New("approval: a name is empty")
	}
	return s.update(func(approvals map[string]Approval) (bool, error) {
		a, ok := approvals[from]
		switch {
		case !ok:
			return false, fmt.Errorf("%s: %w", from, ErrNotApproved)
		case from == to:
			return false, nil
		}
		if _, taken := approvals[to]; taken {
			return false, fmt.Errorf("%s: %w", to, ErrExists)
		}
		delete(approvals, from)
		approvals[to] = a
		return true, nil
	})
}

// Copy files a copy of the approval under from under to, with the same state, fingerprint and approval
// time, and keeps from. Both carry tag afterwards, so an empty tag removes the one from had. An approval
// under to is replaced only when its Tag is not empty and equals tag, otherwise Copy fails with ErrExists;
// it fails with ErrNotApproved when nothing is approved under from, and then writes nothing. Copying onto
// the name it copies from is only allowed when that approval has tag already and then writes nothing. It
// adds no approved state for the same reason as Move and needs no Admin; the application revokes from
// itself when it no longer needs it. The Undo reverts like that of Move.
func (s *Store) Copy(from, to, tag string) (Undo, error) {
	if from == "" || to == "" {
		return nil, errors.New("approval: a name is empty")
	}
	return s.update(func(approvals map[string]Approval) (bool, error) {
		a, ok := approvals[from]
		if !ok {
			return false, fmt.Errorf("%s: %w", from, ErrNotApproved)
		}
		if taken, ok := approvals[to]; ok && (taken.Tag == "" || taken.Tag != tag) {
			return false, fmt.Errorf("%s: %w", to, ErrExists)
		}
		if from == to {
			return false, nil
		}
		a.Tag = tag
		approvals[from], approvals[to] = a, a
		return true, nil
	})
}

// Adopt takes over approvals a person gave before, such as those an application kept elsewhere, and
// replaces any held under the same names. Each must carry the fingerprint of its state under the store's
// label and the time it was approved; one that does not is refused, and then nothing is adopted. An
// approval keeps holding exactly when its fingerprint matches, so adopting needs no new approval.
func (s *Store) Adopt(admin Admin, approvals map[string]Approval) error {
	if err := s.authorized(admin); err != nil {
		return err
	}
	return s.adopt(nil, approvals)
}

// adopt is the writing of Adopt; covers, when set, is asked for every approval before anything is written.
func (s *Store) adopt(covers coverage, approvals map[string]Approval) error {
	next := make(map[string]Approval, len(approvals))
	for name, a := range approvals {
		if name == "" {
			return errors.New("approval: an approval has no name")
		}
		if a.Approved.IsZero() {
			return fmt.Errorf("approval: %s has no approval time", name)
		}
		var compact bytes.Buffer
		if err := json.Compact(&compact, a.State); err != nil {
			return fmt.Errorf("approval: the state of %s is not JSON: %w", name, err)
		}
		a.State = compact.Bytes()
		a.Approved = a.Approved.UTC()
		if err := s.consistent(name, a); err != nil {
			return err
		}
		if err := covers.check(name, a.State); err != nil {
			return err
		}
		next[name] = a
	}
	_, err := s.update(func(current map[string]Approval) (bool, error) {
		maps.Copy(current, next)
		return len(next) > 0, nil
	})
	return err
}

// authorized refuses a change without a valid admin proof for this store's vault.
func (s *Store) authorized(admin Admin) error {
	if admin.vault == nil || admin.vault != s.opts.Vault {
		return ErrNotAdmin
	}
	if admin.expired() {
		return ErrAdminExpired
	}
	return nil
}

// verifyMAC verifies mac under the current label and, only when that reports a mismatch, under each
// previous one, each with the vault key and its previous key. Any other error is final.
func (s *Store) verifyMAC(key *vault.Key, data []byte, mac string) error {
	err := vault.VerifyMACWithOptions(key, s.opts.MACLabel, data, mac, vault.AllowPreviousKey())
	for _, label := range s.opts.PreviousMACLabels {
		if !errors.Is(err, vault.ErrMACMismatch) {
			break
		}
		err = vault.VerifyMACWithOptions(key, label, data, mac, vault.AllowPreviousKey())
	}
	return err
}

// holds reports whether fingerprint is that of state under the current or a previous label. It compares
// in constant time and with every label, whichever matches first.
func (s *Store) holds(fingerprint string, state []byte) bool {
	labels := append([]string{s.opts.FingerprintLabel}, s.opts.PreviousFingerprintLabels...)
	match := 0
	for _, label := range labels {
		_, candidate, err := encode(label, json.RawMessage(state))
		if err != nil {
			return false
		}
		match |= subtle.ConstantTimeCompare([]byte(candidate), []byte(fingerprint))
	}
	return match == 1
}

// consistent refuses an approval whose fingerprint is not that of its own state under the current or a
// previous label. The state is the approval's own, never the one being checked, so a previous label cannot
// vouch for a state it was not computed from.
func (s *Store) consistent(name string, a Approval) error {
	if !s.holds(a.Fingerprint, a.State) {
		return fmt.Errorf("approval: the fingerprint of %s does not match its state: %w", name, vault.ErrDamaged)
	}
	return nil
}

// update applies change to the approvals and, when it reports a change, writes them with a new check
// value. It returns an Undo for that write, nil when nothing was written.
func (s *Store) update(change func(map[string]Approval) (bool, error)) (Undo, error) {
	state, err := s.opts.Vault.State()
	if err != nil {
		return nil, err
	}
	if err := encrypted(state); err != nil {
		return nil, err
	}
	unlock, err := s.lock()
	if err != nil {
		return nil, err
	}
	defer unlock()
	approvals, before, err := s.read()
	if err != nil {
		clear(before)
		return nil, err
	}
	var base map[string]Approval
	if s.opts.UndoOnlyOwnChange {
		base = maps.Clone(approvals)
		if err := s.renew(base); err != nil {
			clear(before)
			return nil, err
		}
	}
	changed, err := change(approvals)
	if err != nil || !changed {
		clear(before)
		return nil, err
	}
	if err := s.renew(approvals); err != nil {
		return nil, err
	}
	data, err := s.seal(approvals)
	if err != nil {
		return nil, err
	}
	if err := s.opts.Vault.WriteSealed(s.opts.File, data); err != nil {
		return nil, err
	}
	if before == nil {
		// There was no file; undoing means a file that holds no approvals.
		if before, err = s.seal(map[string]Approval{}); err != nil {
			return nil, err
		}
	}
	if s.opts.UndoOnlyOwnChange {
		return s.undoOwn(base, approvals), nil
	}
	return s.undo(before, data), nil
}

// renew gives every approval the fingerprint of its own state under the current label. Only the current
// label writes: an approval that holds under a previous label is renewed from its own state, which
// consistent has verified.
func (s *Store) renew(approvals map[string]Approval) error {
	for name, a := range approvals {
		_, fingerprint, err := encode(s.opts.FingerprintLabel, a.State)
		if err != nil {
			return err
		}
		if fingerprint != a.Fingerprint {
			a.Fingerprint = fingerprint
			approvals[name] = a
		}
	}
	return nil
}

// seal encodes approvals as the approvals file with a check value under the current label.
func (s *Store) seal(approvals map[string]Approval) ([]byte, error) {
	body, err := json.Marshal(approvals)
	if err != nil {
		return nil, fmt.Errorf("approval: cannot encode the approvals: %w", err)
	}
	key, err := s.opts.Vault.Identity()
	if err != nil {
		return nil, err
	}
	schema := fileSchema
	for _, a := range approvals {
		if a.Tag != "" {
			schema = taggedFileSchema
			break
		}
	}
	mac, err := vault.MAC(key, s.opts.MACLabel, macData(schema, body))
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(approvalsFile{Schema: schema, Approvals: body, MAC: mac})
	if err != nil {
		return nil, fmt.Errorf("approval: cannot encode the approvals: %w", err)
	}
	return data, nil
}

// undo returns the Undo of a change that replaced before with written. It compares bytes rather than
// times, so any other write, even one that restores the same approvals, is detected.
func (s *Store) undo(before, written []byte) Undo {
	return func() error {
		state, err := s.opts.Vault.State()
		if err != nil {
			return err
		}
		if err := encrypted(state); err != nil {
			return err
		}
		unlock, err := s.lock()
		if err != nil {
			return err
		}
		defer unlock()
		current, err := s.opts.Vault.ReadSealed(s.opts.File)
		defer clear(current)
		if errors.Is(err, fs.ErrNotExist) {
			return ErrModified
		}
		if err != nil {
			return err
		}
		if !bytes.Equal(current, written) {
			return ErrModified
		}
		return s.opts.Vault.WriteSealed(s.opts.File, before)
	}
}

// undoOwn returns the Undo of a change that turned base into result, both under the current label. It
// reverts a name only where the change altered it and the file still holds what the change left. The
// current approvals are renewed before the comparison, so that a write under a previous label by someone
// else, which differs in nothing but the fingerprints, does not count as a foreign change. It runs as a
// change itself, so it takes the lock and checks and seals like every other. It reports nothing to undo as
// success; once it has succeeded, the Undo is spent and fails with ErrModified, which a flag tells apart
// from a name that was changed by someone else because nothing in the file shows that it ran.
func (s *Store) undoOwn(base, result map[string]Approval) Undo {
	var spent atomic.Bool
	return func() error {
		if spent.Load() {
			return ErrModified
		}
		changed := false
		_, err := s.update(func(current map[string]Approval) (bool, error) {
			changed = false
			if err := s.renew(current); err != nil {
				return false, err
			}
			for name := range unionNames(base, result) {
				b, bok := base[name]
				r, rok := result[name]
				c, cok := current[name]
				if sameApproval(b, bok, r, rok) || !sameApproval(c, cok, r, rok) {
					continue
				}
				if bok {
					current[name] = b
				} else {
					delete(current, name)
				}
				changed = true
			}
			return changed, nil
		})
		if err == nil {
			spent.Store(true)
		}
		return err
	}
}

func unionNames(a, b map[string]Approval) map[string]struct{} {
	names := make(map[string]struct{}, len(a)+len(b))
	for name := range a {
		names[name] = struct{}{}
	}
	for name := range b {
		names[name] = struct{}{}
	}
	return names
}

// sameApproval compares the JSON of whole approvals, so the tag counts; two missing ones are the same.
func sameApproval(a Approval, aok bool, b Approval, bok bool) bool {
	if !aok || !bok {
		return aok == bok
	}
	ja, errA := json.Marshal(a)
	jb, errB := json.Marshal(b)
	return errA == nil && errB == nil && bytes.Equal(ja, jb)
}

// lock opens, creating if needed, and exclusively locks the lock file.
func (s *Store) lock() (func(), error) {
	path := filepath.Join(s.opts.Vault.Dir(), s.opts.LockName)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("approval: cannot open the lock %s: %w", path, err)
	}
	if err := filelock.Lock(f); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("approval: cannot lock %s: %w", path, err)
	}
	return func() {
		_ = filelock.Unlock(f)
		_ = f.Close()
	}, nil
}

// macData is what the check value of the approvals file covers.
func macData(schema int, approvals []byte) []byte {
	return append(fmt.Appendf(nil, "%d\n", schema), approvals...)
}

func strictDecode(data []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if dec.More() {
		return errors.New("trailing data")
	}
	return nil
}
