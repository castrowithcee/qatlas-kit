package vault

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"weak"
)

// Work factors of the scrypt wrapping of the vault key, as the base-2 logarithm of the scrypt cost.
const (
	// DefaultWorkFactor is used when Options.WorkFactor is zero.
	DefaultWorkFactor = 18
	// MaxWorkFactor is the highest work factor age decrypts without raising its own limit.
	MaxWorkFactor = 22
)

// State is what a vault currently is.
type State string

// The states a vault can be in.
const (
	// StateAbsent means the vault has not been created.
	StateAbsent State = "absent"
	// StateUnencrypted means the vault holds its document as plain JSON.
	StateUnencrypted State = "unencrypted"
	// StateLocked means the vault is encrypted and this value does not hold its private key.
	StateLocked State = "locked"
	// StateUnlocked means this value holds the private key and the decrypted document.
	StateUnlocked State = "unlocked"
)

var (
	// ErrAbsent reports an operation that needs a vault which has not been created.
	ErrAbsent = errors.New("the vault does not exist")
	// ErrExists reports an attempt to create a vault that exists already.
	ErrExists = errors.New("the vault exists already")
	// ErrLocked reports an operation that needs the private key, which this value does not hold.
	ErrLocked = errors.New("the vault is locked")
	// ErrEncrypted reports an attempt to encrypt a vault that is encrypted already.
	ErrEncrypted = errors.New("the vault is encrypted already")
	// ErrNotEncrypted reports an operation that needs an encrypted vault.
	ErrNotEncrypted = errors.New("the vault is not encrypted")
	// ErrUnencryptedDisabled reports an unencrypted operation while Files.Plain is empty.
	ErrUnencryptedDisabled = errors.New("the unencrypted vault mode is not enabled")
	// ErrEmptyPassphrase reports a new passphrase of "".
	ErrEmptyPassphrase = errors.New("a passphrase must not be empty")
	// ErrWrongPassphrase reports a passphrase that does not unlock the vault key.
	ErrWrongPassphrase = errors.New("the passphrase does not unlock the vault")
	// ErrKeyMismatch reports a private key that does not belong to the recipient of the vault.
	ErrKeyMismatch = errors.New("the vault key and the vault recipient do not match")
	// ErrDamaged reports a vault file that cannot be decrypted or decoded: it is damaged or was not
	// written for this vault.
	ErrDamaged = errors.New("a vault file is damaged or was not written for this vault")
	// ErrUnsupportedSchema reports a document whose schema version the application does not accept.
	ErrUnsupportedSchema = errors.New("the vault document has an unsupported schema version")
	// ErrPendingUnmerged reports pending entries the vault cannot merge, because no MergeFunc is set or
	// because the operation needs every entry merged.
	ErrPendingUnmerged = errors.New("the vault has pending entries that were not merged")
	// ErrSwitched reports a write with Files.Lock while the files on disk no longer belong to the key this
	// value holds: another writer switched the vault to unencrypted or replaced its key. Nothing is written.
	ErrSwitched = errors.New("another writer switched the vault or replaced its key")
	// ErrConflict reports an undo or a Checkpoint's restore with Files.Lock while another writer changed the
	// document since this value wrote it and no Options.Revert takes this value's change back. A
	// restore also reports it when another writer replaced the vault this value created, switched or gave a new
	// passphrase since the Checkpoint, or wrote to it while it is unencrypted. Nothing is written.
	ErrConflict = errors.New("another writer changed the document since, so nothing was taken back")
)

// Files names the files of a vault inside its directory. Every name is a single path element; the
// application chooses them.
type Files struct {
	// Key holds the private key, wrapped with the passphrase.
	Key string
	// RecoveryKey holds the private key encrypted to the recovery key. Empty disables the recovery key.
	RecoveryKey string
	// MachineKey holds the private key encrypted to the machine key. Empty disables the machine key.
	MachineKey string
	// Bridge holds the hybrid key of a vault that moves from its X25519 key to a hybrid one, encrypted to the
	// X25519 key, while a key file still holds that key.
	Bridge string
	// PreviousKey holds the X25519 key of a vault that moved to a hybrid key, encrypted to the hybrid key.
	PreviousKey string
	// Recipient holds the public recipient as age text.
	Recipient string
	// Document holds the document, encrypted to the recipient.
	Document string
	// Pending is the directory of entries added without the passphrase.
	Pending string
	// Plain holds the document of an unencrypted vault. Empty disables the unencrypted mode.
	Plain string
	// Sealed are further files encrypted to the recipient, read and written with ReadSealed and
	// WriteSealed and removed by Decrypt.
	Sealed []string
	// Lock, when set, names a lock file that every write of the document, the key or the recipient holds
	// across processes, and under which it reads what it changes from disk. Empty keeps writes serialized
	// within this value alone. The file is created by the first write and is never removed.
	Lock string
}

// Pending is one pending entry handed to a MergeFunc.
type Pending struct {
	// Name is the file name in the pending directory.
	Name string
	// Payload is the decrypted entry. It is cleared after the MergeFunc returns.
	Payload []byte
}

// MergeFunc merges pending entries into document, which is nil while the vault has no document file. It
// returns the merged document and the names of the entries it merged; those files are removed once the
// merged document is written. An entry it leaves out stays pending.
type MergeFunc func(document []byte, pending []Pending) (merged []byte, done []string, err error)

// RevertFunc takes one write back from the document another writer changed since: before is the document
// the write replaced, after the one it wrote and current the one on disk now, each nil where the document
// file did not exist. It returns current without the change from before to after, which must pass the
// schema check; an error writes nothing. It may return current itself.
type RevertFunc func(before, after, current []byte) ([]byte, error)

// Options configures a vault. The zero value of every optional field is the safe choice.
type Options struct {
	// Dir is the vault directory itself.
	Dir string
	// Files names the vault files. Every name except RecoveryKey, MachineKey, Plain, Sealed and Lock is
	// required.
	Files Files
	// Schemas are the schema versions of the document the application accepts. The document is a JSON
	// object whose integer member "schema" is one of them.
	Schemas []int
	// EmptyDocument is the document a document file of 0 bytes, plain or decrypted, reads as. It must pass
	// the schema check, or New fails. Without it such a file is ErrDamaged. Writes never accept 0 bytes.
	EmptyDocument []byte
	// SwitchFilter, when set, receives the document on Encrypt (plain to encrypted) and Decrypt (encrypted
	// to plain) and returns what is carried over. It runs on a copy that is cleared afterwards and may
	// return it. A filter error or a result that fails the schema check writes nothing.
	SwitchFilter func(document []byte) ([]byte, error)
	// Merge merges pending entries on unlock. Without it, a vault with pending entries does not unlock.
	Merge MergeFunc
	// Revert, with Files.Lock, takes this value's change out of a document another writer changed since,
	// for an undo or a Checkpoint's restore. Without it those refuse in that case with ErrConflict.
	Revert RevertFunc
	// WorkFactor is the scrypt work factor of a newly wrapped key. Zero is DefaultWorkFactor. Values below
	// it are accepted only in test binaries, values above MaxWorkFactor never.
	WorkFactor int
	// RetryFiles repeats a file operation that fails because another process holds the file for a moment,
	// such as a sharing violation on Windows, with fileretry.DefaultDelays. It covers stat, read, listing
	// the pending directory, replace and remove, never the lock file or a missing file. Without it every
	// such failure is returned at once.
	RetryFiles bool
}

// Status describes a vault without any secret.
type Status struct {
	State State
	Dir   string
	// Pending is the number of pending entries.
	Pending int
	// Key, RecoveryKey and MachineKey tell whether the vault key, the recovery key and the machine key are
	// current (hybrid), stale (X25519) or absent. They are absent for an absent or unencrypted vault.
	Key, RecoveryKey, MachineKey KeyKind
	// Bridge tells that the bridge file of a vault moving to a hybrid key is still there, because a key file
	// holds the X25519 key. Until it is gone, the vault is only as safe as that key.
	Bridge bool
}

// Vault is one vault directory. A Vault is safe for concurrent use.
type Vault struct {
	opts Options

	// rename replaces a file atomically; a test replaces it to simulate an interrupted write.
	rename func(oldpath, newpath string) error
	// remove deletes a pending entry an Update merged; a test replaces it to simulate a failed removal.
	remove func(path string) error
	// link creates a file that must not exist; a test replaces it to simulate an interrupted or lost create.
	link func(oldpath, newpath string) error

	mu       sync.Mutex
	unlocked bool
	identity *identity
	doc      []byte
	// journals are the open checkpoints with Files.Lock; each lives as long as its restore.
	journals []weak.Pointer[journal]
	// unjournaled are the open checkpoints without Files.Lock, which keep no journal; each lives as long as its
	// restore.
	unjournaled []weak.Pointer[checkpoint]
}

// New checks opts and returns the vault it describes. The vault does not have to exist.
func New(opts Options) (*Vault, error) {
	if err := opts.check(); err != nil {
		return nil, err
	}
	opts.Files.Sealed = append([]string(nil), opts.Files.Sealed...)
	opts.Schemas = append([]int(nil), opts.Schemas...)
	opts.EmptyDocument = slices.Clone(opts.EmptyDocument)
	if opts.WorkFactor == 0 {
		opts.WorkFactor = DefaultWorkFactor
	}
	return &Vault{opts: opts, rename: os.Rename, remove: os.Remove, link: os.Link}, nil
}

func (o Options) check() error {
	if o.Dir == "" {
		return errors.New("vault: no directory")
	}
	names := []string{o.Files.Key, o.Files.Bridge, o.Files.PreviousKey, o.Files.Recipient, o.Files.Document,
		o.Files.Pending}
	for _, name := range []string{o.Files.RecoveryKey, o.Files.MachineKey, o.Files.Plain, o.Files.Lock} {
		if name != "" {
			names = append(names, name)
		}
	}
	names = append(names, o.Files.Sealed...)
	seen := map[string]bool{}
	for _, name := range names {
		if !isFileName(name) {
			return fmt.Errorf("vault: %q is not a single file name", name)
		}
		folded := strings.ToLower(name)
		if seen[folded] {
			return fmt.Errorf("vault: the file name %q is used twice", name)
		}
		seen[folded] = true
	}
	if len(o.Schemas) == 0 {
		return errors.New("vault: no document schema version")
	}
	for _, schema := range o.Schemas {
		if schema <= 0 {
			return fmt.Errorf("vault: schema version %d is not positive", schema)
		}
	}
	switch {
	case o.WorkFactor < 0 || o.WorkFactor > MaxWorkFactor:
		return fmt.Errorf("vault: work factor %d is outside 1 to %d", o.WorkFactor, MaxWorkFactor)
	case o.WorkFactor > 0 && o.WorkFactor < DefaultWorkFactor && !testing.Testing():
		return fmt.Errorf("vault: work factor %d is below %d", o.WorkFactor, DefaultWorkFactor)
	}
	if o.EmptyDocument != nil {
		if err := checkSchema("", o.EmptyDocument, o.Schemas); err != nil {
			return errors.New("vault: the empty document is not a valid document")
		}
	}
	return nil
}

func isFileName(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, `/\:`) &&
		filepath.Base(name) == name
}

// Dir returns the vault directory.
func (v *Vault) Dir() string { return v.opts.Dir }

func (v *Vault) path(name string) string { return filepath.Join(v.opts.Dir, name) }
func (v *Vault) keyPath() string         { return v.path(v.opts.Files.Key) }
func (v *Vault) recipientPath() string   { return v.path(v.opts.Files.Recipient) }
func (v *Vault) documentPath() string    { return v.path(v.opts.Files.Document) }
func (v *Vault) pendingPath() string     { return v.path(v.opts.Files.Pending) }
func (v *Vault) plainPath() string       { return v.path(v.opts.Files.Plain) }

// State reports what the vault currently is. It reads no secret.
func (v *Vault) State() (State, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.state()
}

func (v *Vault) state() (State, error) {
	if v.unlocked {
		return StateUnlocked, nil
	}
	if v.opts.Files.Plain != "" {
		// An interrupted Encrypt leaves the plain document beside a new key; the plain one still counts.
		if exists, err := v.fileExists(v.plainPath()); err != nil {
			return "", err
		} else if exists {
			return StateUnencrypted, nil
		}
	}
	if exists, err := v.fileExists(v.keyPath()); err != nil {
		return "", err
	} else if exists {
		return StateLocked, nil
	}
	return StateAbsent, nil
}

// Status reports the state, the number of pending entries and the kinds of the keys without a passphrase. It
// reads the recipient file and the plain headers of the key files, and fails with ErrDamaged for a header
// that is unknown or mixes key kinds.
func (v *Vault) Status() (Status, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	state, err := v.state()
	if err != nil {
		return Status{}, err
	}
	names, err := v.pendingFiles()
	if err != nil {
		return Status{}, err
	}
	st := Status{State: state, Dir: v.opts.Dir, Pending: len(names),
		Key: KeyAbsent, RecoveryKey: KeyAbsent, MachineKey: KeyAbsent}
	if state == StateLocked || state == StateUnlocked {
		if st.Key, st.RecoveryKey, st.MachineKey, err = v.keyKinds(); err != nil {
			return Status{}, err
		}
	}
	if st.Bridge, err = v.fileExists(v.path(v.opts.Files.Bridge)); err != nil {
		return Status{}, err
	}
	return st, nil
}

// Forget drops the key and document this value holds, so the vault is locked again. It touches no file.
func (v *Vault) Forget() {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.forget()
}

func (v *Vault) forget() {
	clear(v.doc)
	v.unlocked, v.identity, v.doc = false, nil, nil
}

// Identity returns the private key of the unlocked vault. It is as secret as the document.
func (v *Vault) Identity() (*Key, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.unlocked {
		return nil, ErrLocked
	}
	return v.identity.key, nil
}

func (v *Vault) fileExists(path string) (bool, error) {
	_, err := v.stat(path)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, os.ErrNotExist):
		return false, nil
	default:
		return false, err
	}
}

func isNotExist(err error) bool { return errors.Is(err, os.ErrNotExist) }
