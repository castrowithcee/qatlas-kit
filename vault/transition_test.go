package vault

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"filippo.io/age"
)

// transition is a vault in one of the six states of its move from an X25519 key to a hybrid key, written
// with age directly, and what opens it.
type transition struct {
	opts     Options
	earlier  *age.X25519Identity
	hybrid   *age.HybridIdentity
	recovery string
	machine  []byte
	// want are the values of the document once every pending entry is merged; doc those before.
	doc, want map[string]string
	pending   int
}

// transitionStates names, for each state, which files hold or are encrypted to the hybrid key; the rest
// hold or are encrypted to the X25519 key. bridge and previous tell whether those files exist.
var transitionStates = map[int]struct {
	keyFile, recovery, machine, recipient, document, sealed, bridge, previous bool
}{
	1: {},
	2: {bridge: true, previous: true},
	3: {document: true, bridge: true, previous: true},
	4: {recipient: true, document: true, sealed: true, bridge: true, previous: true},
	5: {keyFile: true, machine: true, recipient: true, document: true, sealed: true, bridge: true, previous: true},
	6: {keyFile: true, recovery: true, machine: true, recipient: true, document: true, sealed: true, previous: true},
}

func newTransition(t *testing.T, state int) *transition {
	t.Helper()
	s := transitionStates[state]
	opts := keyOptions(filepath.Join(t.TempDir(), "vault"))
	v := newVault(t, opts)
	tr := &transition{opts: opts, doc: map[string]string{"reader": "example-1"}}
	var err error
	if tr.earlier, err = age.GenerateX25519Identity(); err != nil {
		t.Fatal(err)
	}
	if tr.hybrid, err = age.GenerateHybridIdentity(); err != nil {
		t.Fatal(err)
	}
	pick := func(hybrid bool) age.Recipient {
		if hybrid {
			return tr.hybrid.Recipient()
		}
		return tr.earlier.Recipient()
	}
	keyFile := func(hybrid bool) []byte {
		if hybrid {
			return []byte("# vault key format 3\n" + tr.hybrid.String() + "\n")
		}
		return []byte("# vault key format 2\n" + tr.earlier.String() + "\n")
	}
	put := func(name string, plaintext []byte, recipients ...age.Recipient) {
		data, err := encryptTo(plaintext, recipients...)
		if err != nil {
			t.Fatal(err)
		}
		overwrite(t, v, v.path(name), data)
	}
	// own returns the recipient and the text of a new recovery or machine key of the kind of the key file it
	// opens.
	own := func(hybrid bool) (age.Recipient, string) {
		key, err := generateKey(hybrid)
		if err != nil {
			t.Fatal(err)
		}
		return key.Recipient(), key.Text()
	}

	scrypt, err := age.NewScryptRecipient(testPassphrase)
	if err != nil {
		t.Fatal(err)
	}
	scrypt.SetWorkFactor(4)
	if s.keyFile {
		put(opts.Files.Key, keyFile(true), scrypt)
	} else {
		put(opts.Files.Key, []byte(tr.earlier.String()), scrypt)
	}
	recovery, recoveryText := own(s.recovery)
	put(opts.Files.RecoveryKey, keyFile(s.recovery), recovery, pick(s.recovery))
	tr.recovery = recoveryText
	machine, machineText := own(s.machine)
	put(opts.Files.MachineKey, keyFile(s.machine), machine, pick(s.machine))
	tr.machine = []byte(machineText + "\n")
	if s.bridge {
		put(opts.Files.Bridge, keyFile(true), tr.earlier.Recipient())
	}
	if s.previous {
		put(opts.Files.PreviousKey, keyFile(false), tr.hybrid.Recipient())
	}
	overwrite(t, v, v.recipientPath(), []byte(pick(s.recipient).(fmt.Stringer).String()+"\n"))
	put(opts.Files.Document, encodeDoc(t, tr.doc), pick(s.document))
	put(sealedName, []byte("example settings"), pick(s.sealed))

	// An entry an earlier program wrote to the X25519 key, and one to the current recipient.
	tr.want = maps.Clone(tr.doc)
	entries := map[string]bool{"old-writer": false}
	if s.recipient {
		entries["new-writer"] = true
	}
	for name, hybrid := range entries {
		put(filepath.Join(opts.Files.Pending, name+pendingSuffix), encodeEntry(t, name), pick(hybrid))
		tr.want[name] = "example-" + name
		tr.pending++
	}
	return tr
}

func encodeEntry(t *testing.T, name string) []byte {
	t.Helper()
	return []byte(`{"name":"` + name + `","value":"example-` + name + `"}`)
}

// wantKeys fails unless key is the one a vault in state holds: the X25519 key alone in state 1, the hybrid
// key with the X25519 key as its previous key in every later state.
func (tr *transition) wantKeys(t *testing.T, state int, key *Key) {
	t.Helper()
	if state == 1 {
		if key.text() != tr.earlier.String() || key.Previous() != nil {
			t.Fatal("state 1: the key is not the X25519 key alone")
		}
		return
	}
	if key.text() != tr.hybrid.String() || key.Previous() == nil || key.Previous().Text() != tr.earlier.String() {
		t.Fatalf("state %d: the key is not the hybrid key with the X25519 key as its previous key", state)
	}
}

// wantMoved fails unless key is the one a vault in state holds once an unlock moved it: a hybrid key with the
// X25519 key as its previous key, the vault's own hybrid key in every state after the first.
func (tr *transition) wantMoved(t *testing.T, state int, key *Key) {
	t.Helper()
	if !key.hybrid() || key.Previous() == nil || key.Previous().Text() != tr.earlier.String() {
		t.Fatalf("state %d: the key is not a hybrid key with the X25519 key as its previous key", state)
	}
	if state > 1 && key.text() != tr.hybrid.String() {
		t.Fatalf("state %d: the move chose another hybrid key", state)
	}
}

func TestTransitionStatesUnlock(t *testing.T) {
	for state := 1; state <= 6; state++ {
		for way, unlock := range map[string]func(*Vault, *transition) (int, error){
			"passphrase":   func(v *Vault, _ *transition) (int, error) { return v.Unlock(testPassphrase) },
			"recovery key": func(v *Vault, tr *transition) (int, error) { return v.UnlockWithRecoveryKey(tr.recovery) },
			"machine key":  func(v *Vault, tr *transition) (int, error) { return v.UnlockWithMachineKey(tr.machine) },
		} {
			tr := newTransition(t, state)
			v := newVault(t, tr.opts)
			merged, err := unlock(v, tr)
			if err != nil || merged != tr.pending {
				t.Fatalf("state %d, %s: unlock = %d, %v, want %d entries merged", state, way, merged, err, tr.pending)
			}
			doc, _ := v.Document()
			if got := decodeDoc(t, doc); !maps.Equal(got, tr.want) {
				t.Fatalf("state %d, %s: document = %v, want %v", state, way, got, tr.want)
			}
			if got, err := v.ReadSealed(sealedName); err != nil || string(got) != "example settings" {
				t.Fatalf("state %d, %s: ReadSealed() = %q, %v", state, way, got, err)
			}
			snap, err := v.Snapshot()
			if err != nil {
				t.Fatal(err)
			}
			tr.wantMoved(t, state, snap.Identity)

			// The key survives its text, as a process hands it over, and reopens the vault.
			key, err := ParseKey(snap.Identity.Text())
			if err != nil {
				t.Fatalf("state %d, %s: ParseKey(Text()) error = %v", state, way, err)
			}
			opened, err := OpenWithIdentity(tr.opts, key)
			if err != nil {
				t.Fatalf("state %d, %s: OpenWithIdentity() error = %v", state, way, err)
			}
			if again, _ := opened.Document(); string(again) != string(doc) {
				t.Fatalf("state %d, %s: reopened document = %s, want %s", state, way, again, doc)
			}
			if got, err := ReadSealedWithIdentity(tr.opts, key, sealedName); err != nil || string(got) != "example settings" {
				t.Fatalf("state %d, %s: ReadSealedWithIdentity() = %q, %v", state, way, got, err)
			}
		}
	}
}

func TestTransitionStatesOpenWithIdentity(t *testing.T) {
	for state := 1; state <= 6; state++ {
		tr := newTransition(t, state)
		earlier, err := ParseKey(tr.earlier.String())
		if err != nil {
			t.Fatal(err)
		}
		hybrid, err := ParseKey(tr.hybrid.String())
		if err != nil {
			t.Fatal(err)
		}
		// The X25519 key opens every state that has a bridge to the hybrid key or none yet, the hybrid key
		// every state that has a previous key file.
		keys := map[string]*Key{}
		if state <= 5 {
			keys["X25519 key"] = earlier
		}
		if state >= 2 {
			keys["hybrid key"] = hybrid
		}
		before := dirState(t, tr.opts.Dir)
		for name, key := range keys {
			v, err := OpenWithIdentity(tr.opts, key)
			if err != nil {
				t.Fatalf("state %d, %s: OpenWithIdentity() error = %v", state, name, err)
			}
			doc, _ := v.Document()
			if got := decodeDoc(t, doc); !maps.Equal(got, tr.doc) {
				t.Fatalf("state %d, %s: document = %v, want %v", state, name, got, tr.doc)
			}
			held, _ := v.Identity()
			tr.wantKeys(t, state, held)
			if got, err := ReadSealedWithIdentity(tr.opts, key, sealedName); err != nil || string(got) != "example settings" {
				t.Fatalf("state %d, %s: ReadSealedWithIdentity() = %q, %v", state, name, got, err)
			}
		}
		if got := dirState(t, tr.opts.Dir); !maps.Equal(got, before) {
			t.Fatalf("state %d: opening with a key changed the files", state)
		}
	}
}

func TestTransitionStatesOutsideRefuse(t *testing.T) {
	cases := map[string]struct {
		state  int
		change func(t *testing.T, tr *transition)
		want   error
	}{
		"hybrid recipient without a bridge": {4, func(t *testing.T, tr *transition) {
			removeFile(t, tr.opts, tr.opts.Files.Bridge)
		}, ErrKeyMismatch},
		"hybrid recipient with a bridge alone": {4, func(t *testing.T, tr *transition) {
			removeFile(t, tr.opts, tr.opts.Files.PreviousKey)
		}, ErrDamaged},
		"previous key file of another key": {4, func(t *testing.T, tr *transition) {
			other, err := age.GenerateX25519Identity()
			if err != nil {
				t.Fatal(err)
			}
			v := newVault(t, tr.opts)
			overwrite(t, v, v.path(tr.opts.Files.PreviousKey),
				encryptFor(t, tr.hybrid.Recipient(), []byte("# vault key format 2\n"+other.String()+"\n")))
		}, ErrDamaged},
		"bridge to an X25519 key": {3, func(t *testing.T, tr *transition) {
			v := newVault(t, tr.opts)
			overwrite(t, v, v.path(tr.opts.Files.Bridge),
				encryptFor(t, tr.earlier.Recipient(), []byte("# vault key format 2\n"+tr.earlier.String()+"\n")))
		}, ErrDamaged},
	}
	for name, c := range cases {
		tr := newTransition(t, c.state)
		c.change(t, tr)
		before := dirState(t, tr.opts.Dir)
		v := newVault(t, tr.opts)
		_, err := v.Unlock(testPassphrase)
		if !errors.Is(err, c.want) {
			t.Fatalf("%s: Unlock() error = %v, want %v", name, err, c.want)
		}
		noKeyIn(t, err, tr.earlier.String(), tr.hybrid.String())
		wantState(t, v, StateLocked)
		earlier, _ := ParseKey(tr.earlier.String())
		if _, err := OpenWithIdentity(tr.opts, earlier); !errors.Is(err, c.want) {
			t.Fatalf("%s: OpenWithIdentity() error = %v, want %v", name, err, c.want)
		}
		if got := dirState(t, tr.opts.Dir); !maps.Equal(got, before) {
			t.Fatalf("%s: a refused unlock changed the files", name)
		}
	}

	// A recovery key file that still holds the X25519 key once the bridge is gone opens nothing.
	tr := newTransition(t, 6)
	v := newVault(t, tr.opts)
	recovery, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	overwrite(t, v, v.path(tr.opts.Files.RecoveryKey), encryptFor(t, recovery.Recipient(),
		[]byte("# vault key format 2\n"+tr.earlier.String()+"\n")))
	if _, err := v.UnlockWithRecoveryKey(recovery.String()); !errors.Is(err, ErrKeyMismatch) {
		t.Fatalf("UnlockWithRecoveryKey() of an X25519 key without a bridge error = %v, want ErrKeyMismatch", err)
	}
}

func removeFile(t *testing.T, opts Options, name string) {
	t.Helper()
	if err := os.Remove(filepath.Join(opts.Dir, name)); err != nil {
		t.Fatal(err)
	}
}

func TestTransitionInterruptedStartOpens(t *testing.T) {
	// An interrupted start leaves the bridge or the previous key file alone while the recipient is still the
	// X25519 key and every file is still encrypted to it. A bridge file alone leads to its hybrid key, and an
	// unlock goes on with that key; after a previous key file alone it starts anew.
	for _, alone := range []string{"bridge", "previous key"} {
		for way, open := range map[string]func(*transition) (*Vault, error){
			"passphrase": func(tr *transition) (*Vault, error) {
				v := newVault(t, tr.opts)
				_, err := v.Unlock(testPassphrase)
				return v, err
			},
			"recovery key": func(tr *transition) (*Vault, error) {
				v := newVault(t, tr.opts)
				_, err := v.UnlockWithRecoveryKey(tr.recovery)
				return v, err
			},
			"machine key": func(tr *transition) (*Vault, error) {
				v := newVault(t, tr.opts)
				_, err := v.UnlockWithMachineKey(tr.machine)
				return v, err
			},
			"identity": func(tr *transition) (*Vault, error) {
				key, err := ParseKey(tr.earlier.String())
				if err != nil {
					return nil, err
				}
				return OpenWithIdentity(tr.opts, key)
			},
		} {
			tr := newTransition(t, 2)
			if alone == "bridge" {
				removeFile(t, tr.opts, tr.opts.Files.PreviousKey)
			} else {
				removeFile(t, tr.opts, tr.opts.Files.Bridge)
			}
			v, err := open(tr)
			if err != nil {
				t.Fatalf("%s alone, %s: open error = %v", alone, way, err)
			}
			key, _ := v.Identity()
			switch {
			case alone == "bridge":
				tr.wantKeys(t, 2, key)
			case way == "identity":
				tr.wantKeys(t, 1, key)
			default:
				tr.wantMoved(t, 1, key)
			}
			if got, err := v.ReadSealed(sealedName); err != nil || string(got) != "example settings" {
				t.Fatalf("%s alone, %s: ReadSealed() = %q, %v", alone, way, got, err)
			}
		}
	}
}

func TestTransitionDecryptRemovesBridgeAndPreviousKey(t *testing.T) {
	for _, state := range []int{5, 6} {
		tr := newTransition(t, state)
		v := newVault(t, tr.opts)
		if err := v.Decrypt(testPassphrase); err != nil {
			t.Fatalf("state %d: Decrypt() error = %v", state, err)
		}
		for _, name := range []string{tr.opts.Files.Bridge, tr.opts.Files.PreviousKey} {
			if exists, err := fileExists(v.path(name)); err != nil || exists {
				t.Fatalf("state %d: %s is left after Decrypt: %v", state, name, err)
			}
		}
		doc, err := v.Document()
		if err != nil || !maps.Equal(decodeDoc(t, doc), tr.want) {
			t.Fatalf("state %d: plain document = %s, %v", state, doc, err)
		}
	}
}

func TestTransitionWritesKeepTheRecipientsKey(t *testing.T) {
	// In state 3 the recipient is still the X25519 key, so a new recovery key and a passphrase change wrap
	// that key and leave a state that opens as before. The open checkpoint keeps the unlock from moving on.
	tr := newTransition(t, 3)
	v := newVault(t, tr.opts)
	restore, err := v.Checkpoint()
	if err != nil {
		t.Fatal(err)
	}
	defer runtime.KeepAlive(restore)
	if _, err := v.Unlock(testPassphrase); err != nil {
		t.Fatal(err)
	}
	recovery := newRecoveryKey(t, v)
	if err := v.ChangePassphrase(testPassphrase, "example new passphrase"); err != nil {
		t.Fatal(err)
	}
	if got := decryptText(t, v.keyPath(), scryptIdentity(t, "example new passphrase")); got != tr.earlier.String() {
		t.Fatal("the passphrase change did not wrap the X25519 key bare")
	}
	unlockEach(t, tr.opts, "example new passphrase", recovery, tr.machine)
}
