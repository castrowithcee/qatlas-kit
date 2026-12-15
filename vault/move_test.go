package vault

import (
	"bytes"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// wantOneHybrid fails unless every hybrid key in held is one and the same, the previous key file leads from
// it to the X25519 key and the bridge file, while there, from the X25519 key to it.
func (tr *transition) wantOneHybrid(t *testing.T, held ...*Key) {
	t.Helper()
	var hybrid *Key
	for _, key := range held {
		if !key.hybrid() {
			continue
		}
		if hybrid != nil && key.text() != hybrid.text() {
			t.Fatal("two values hold different hybrid keys")
		}
		hybrid = key
	}
	if hybrid == nil {
		t.Fatal("no value holds a hybrid key")
	}
	dir := tr.opts.Dir
	if got := decryptText(t, filepath.Join(dir, tr.opts.Files.PreviousKey), hybrid.withPrevious(nil)); got !=
		"# vault key format 2\n"+tr.earlier.String()+"\n" {
		t.Fatal("the previous key file does not lead from the hybrid key to the X25519 key")
	}
	bridge := filepath.Join(dir, tr.opts.Files.Bridge)
	if exists, _ := fileExists(bridge); exists {
		if got := decryptText(t, bridge, tr.earlier); got != "# vault key format 3\n"+hybrid.text()+"\n" {
			t.Fatal("the bridge file does not lead from the X25519 key to the hybrid key")
		}
	}
}

// wantMovedFiles fails unless the recipient, the document and the sealed file belong to a hybrid key, the
// key file holds the hybrid key or still the X25519 key, and the bridge file is there as bridge says.
func (tr *transition) wantMovedFiles(t *testing.T, hybridKeyFile, bridge bool) {
	t.Helper()
	v := newVault(t, tr.opts)
	if !strings.HasPrefix(string(readBytes(t, v.recipientPath())), "age1pq1") {
		t.Fatal("the recipient file holds no hybrid recipient")
	}
	wantStanzas(t, hybridStanza, v.documentPath(), v.path(sealedName))
	key := decryptText(t, v.keyPath(), scryptIdentity(t, testPassphrase))
	if hybridKeyFile != strings.HasPrefix(key, "# vault key format 3\n"+hybridKeyPrefix) ||
		!hybridKeyFile && key != tr.earlier.String() {
		t.Fatalf("the key file does not hold the key it should, hybrid %v", hybridKeyFile)
	}
	if exists, err := fileExists(v.path(tr.opts.Files.PreviousKey)); err != nil || !exists {
		t.Fatalf("the previous key file is missing: %v", err)
	}
	if st, err := v.Status(); err != nil || st.Bridge != bridge {
		t.Fatalf("Status() = %+v, %v, want Bridge %v", st, err, bridge)
	}
	if exists, err := fileExists(v.path(tr.opts.Files.Bridge)); err != nil || exists != bridge {
		t.Fatalf("the bridge file exists: %v, %v, want %v", exists, err, bridge)
	}
}

// wantReads fails unless v holds the merged document and reads the sealed file.
func (tr *transition) wantReads(t *testing.T, v *Vault) {
	t.Helper()
	doc, err := v.Document()
	if err != nil || !maps.Equal(decodeDoc(t, doc), tr.want) {
		t.Fatalf("Document() = %s, %v, want %v", doc, err, tr.want)
	}
	if got, err := v.ReadSealed(sealedName); err != nil || string(got) != "example settings" {
		t.Fatalf("ReadSealed() = %q, %v", got, err)
	}
}

// failNth fails the nth replace of the file target and passes every other one.
func failNth(target string, n int) func(string, string) error {
	count := 0
	return func(oldpath, newpath string) error {
		if filepath.Base(newpath) == target {
			if count++; count == n {
				return errExample
			}
		}
		return os.Rename(oldpath, newpath)
	}
}

func TestMoveOnUnlock(t *testing.T) {
	for name, c := range map[string]struct {
		unlock               func(*Vault, *transition) (int, error)
		withoutOtherKeyFiles bool
		hybridKeyFile        bool
	}{
		"passphrase": {func(v *Vault, _ *transition) (int, error) { return v.Unlock(testPassphrase) }, false, true},
		"passphrase without other key files": {func(v *Vault, _ *transition) (int, error) {
			return v.Unlock(testPassphrase)
		}, true, true},
		"recovery key": {func(v *Vault, tr *transition) (int, error) { return v.UnlockWithRecoveryKey(tr.recovery) },
			false, false},
		"machine key": {func(v *Vault, tr *transition) (int, error) { return v.UnlockWithMachineKey(tr.machine) },
			false, false},
	} {
		t.Run(name, func(t *testing.T) {
			tr := newTransition(t, 1)
			if c.withoutOtherKeyFiles {
				removeFile(t, tr.opts, tr.opts.Files.RecoveryKey)
				removeFile(t, tr.opts, tr.opts.Files.MachineKey)
			}
			v := newVault(t, tr.opts)
			if merged, err := c.unlock(v, tr); err != nil || merged != tr.pending {
				t.Fatalf("unlock = %d, %v, want %d entries merged", merged, err, tr.pending)
			}
			tr.wantReads(t, v)
			held, _ := v.Identity()
			tr.wantMoved(t, 1, held)
			tr.wantOneHybrid(t, held)
			// The bridge file stays while a key file holds the X25519 key.
			tr.wantMovedFiles(t, c.hybridKeyFile, !c.withoutOtherKeyFiles)
			if !c.withoutOtherKeyFiles {
				unlockEach(t, tr.opts, testPassphrase, tr.recovery, tr.machine)
			}
		})
	}
}

func TestMoveGoesOnAfterAnInterruption(t *testing.T) {
	for name, c := range map[string]struct {
		interrupt func(*Vault)
		// started tells that the bridge and previous key files were written, moved that the recipient was.
		started, moved bool
	}{
		"bridge file":       {func(v *Vault) { v.link = func(string, string) error { return errExample } }, false, false},
		"previous key file": {func(v *Vault) { v.rename = failRename(v.opts.Files.PreviousKey) }, true, false},
		"sealed file":       {func(v *Vault) { v.rename = failRename(sealedName) }, true, false},
		// The first write of the document is the merge of the pending entries.
		"document":       {func(v *Vault) { v.rename = failNth(v.opts.Files.Document, 2) }, true, false},
		"recipient file": {func(v *Vault) { v.rename = failRename(v.opts.Files.Recipient) }, true, false},
		"key file":       {func(v *Vault) { v.rename = failRename(v.opts.Files.Key) }, true, true},
	} {
		t.Run(name, func(t *testing.T) {
			tr := newTransition(t, 1)
			v := newVault(t, tr.opts)
			c.interrupt(v)
			if merged, err := v.Unlock(testPassphrase); err != nil || merged != tr.pending {
				t.Fatalf("interrupted Unlock() = %d, %v, want the vault open", merged, err)
			}
			tr.wantReads(t, v)
			held, _ := v.Identity()
			if moved := bytes.HasPrefix(readBytes(t, v.recipientPath()), []byte("age1pq1")); moved != c.moved {
				t.Fatalf("the interrupted move wrote the hybrid recipient: %v, want %v", moved, c.moved)
			}
			if c.started && !held.hybrid() || !c.started && held.hybrid() {
				t.Fatal("the value does not hold the key of the files")
			}
			if c.moved {
				tr.wantMovedFiles(t, false, true)
			}
			if !c.started {
				tr.wantKeys(t, 1, held)
				if exists, err := fileExists(v.path(tr.opts.Files.Bridge)); err != nil || exists {
					t.Fatalf("a bridge file is left after the failed create: %v", err)
				}
			}

			// The state the interruption left opens with the X25519 key alone and writes nothing.
			earlier, _ := ParseKey(tr.earlier.String())
			before := dirState(t, tr.opts.Dir)
			opened, err := OpenWithIdentity(tr.opts, earlier)
			if err != nil {
				t.Fatalf("OpenWithIdentity() error = %v", err)
			}
			tr.wantReads(t, opened)
			if !maps.Equal(dirState(t, tr.opts.Dir), before) {
				t.Fatal("OpenWithIdentity() changed the files")
			}

			next := newVault(t, tr.opts)
			if _, err := next.Unlock(testPassphrase); err != nil {
				t.Fatalf("next Unlock() error = %v", err)
			}
			tr.wantReads(t, next)
			key, _ := next.Identity()
			tr.wantOneHybrid(t, key, held)
			tr.wantMovedFiles(t, true, true)
			unlockEach(t, tr.opts, testPassphrase, tr.recovery, tr.machine)
		})
	}
}

func TestMoveGoesOnFromABridgeAlone(t *testing.T) {
	// A crash between the bridge and the previous key file leaves the bridge alone, with or without
	// Files.Lock, also beside a previous key file of an earlier start that its key does not open.
	for name, prepare := range map[string]func(*testing.T, *transition){
		"without the lock": func(t *testing.T, tr *transition) { removeFile(t, tr.opts, tr.opts.Files.PreviousKey) },
		"with the lock": func(t *testing.T, tr *transition) {
			removeFile(t, tr.opts, tr.opts.Files.PreviousKey)
			tr.opts.Files.Lock = "vault.lock"
		},
		"beside an earlier previous key file": func(t *testing.T, tr *transition) {
			earlier, err := generateKey(true)
			if err != nil {
				t.Fatal(err)
			}
			v := newVault(t, tr.opts)
			overwrite(t, v, v.path(tr.opts.Files.PreviousKey), encryptFor(t, earlier.Recipient(),
				[]byte("# vault key format 2\n"+tr.earlier.String()+"\n")))
		},
	} {
		t.Run(name, func(t *testing.T) {
			tr := newTransition(t, 2)
			prepare(t, tr)
			v := newVault(t, tr.opts)
			if _, err := v.Unlock(testPassphrase); err != nil {
				t.Fatal(err)
			}
			tr.wantReads(t, v)
			held, _ := v.Identity()
			tr.wantMoved(t, 2, held)
			tr.wantOneHybrid(t, held)
			tr.wantMovedFiles(t, true, true)
		})
	}
}

func TestMoveOfTwoValuesWithoutTheLock(t *testing.T) {
	t.Run("the second takes the key of the first", func(t *testing.T) {
		tr := newTransition(t, 1)
		first, second := newVault(t, tr.opts), newVault(t, tr.opts)
		// The first moves the whole vault while the second is about to create the bridge file.
		second.link = func(oldpath, newpath string) error {
			if _, err := first.UnlockWithMachineKey(tr.machine); err != nil {
				t.Errorf("UnlockWithMachineKey() error = %v", err)
			}
			return os.Link(oldpath, newpath)
		}
		if _, err := second.Unlock(testPassphrase); err != nil {
			t.Fatal(err)
		}
		a, _ := first.Identity()
		b, _ := second.Identity()
		if !a.hybrid() || !b.hybrid() {
			t.Fatal("a value holds no hybrid key")
		}
		tr.wantOneHybrid(t, a, b)
		tr.wantReads(t, first)
		tr.wantReads(t, second)
		tr.wantMovedFiles(t, true, true)
	})

	t.Run("at the same time", func(t *testing.T) {
		for range 10 {
			tr := newTransition(t, 1)
			// Two values merging the same entries without the lock is another race; this one is about the move.
			if err := os.RemoveAll(filepath.Join(tr.opts.Dir, tr.opts.Files.Pending)); err != nil {
				t.Fatal(err)
			}
			tr.want = tr.doc
			values := []*Vault{newVault(t, tr.opts), newVault(t, tr.opts)}
			errs := make([]error, len(values))
			var wg sync.WaitGroup
			for i, v := range values {
				wg.Go(func() { _, errs[i] = v.Unlock(testPassphrase) })
			}
			wg.Wait()
			var held []*Key
			for i, v := range values {
				if errs[i] != nil {
					t.Fatalf("Unlock() error = %v", errs[i])
				}
				tr.wantReads(t, v)
				key, _ := v.Identity()
				tr.wantMoved(t, 1, key)
				held = append(held, key)
			}
			tr.wantOneHybrid(t, held...)
			tr.wantMovedFiles(t, true, true)
		}
	})
}

func TestMoveWaitsForAnOpenCheckpoint(t *testing.T) {
	tr := newTransition(t, 1)
	tr.opts.Files.Lock = "vault.lock"
	v := newVault(t, tr.opts)
	recipient := readBytes(t, v.recipientPath())
	restore, err := v.Checkpoint()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.Unlock(testPassphrase); err != nil {
		t.Fatal(err)
	}
	held, _ := v.Identity()
	tr.wantKeys(t, 1, held)
	if !bytes.Equal(readBytes(t, v.recipientPath()), recipient) {
		t.Fatal("the recipient changed while a checkpoint is open")
	}
	for _, name := range []string{tr.opts.Files.Bridge, tr.opts.Files.PreviousKey} {
		if exists, err := fileExists(v.path(name)); err != nil || exists {
			t.Fatalf("%s exists while a checkpoint is open: %v", name, err)
		}
	}
	wantStanzas(t, x25519Stanza, v.documentPath(), v.path(sealedName))

	// The restore leaves a vault that opens, and the next unlock moves it.
	if err := restore(); err != nil {
		t.Fatal(err)
	}
	if merged, err := v.Unlock(testPassphrase); err != nil || merged != tr.pending {
		t.Fatalf("Unlock() after the restore = %d, %v", merged, err)
	}
	tr.wantReads(t, v)
	held, _ = v.Identity()
	tr.wantOneHybrid(t, held)
	tr.wantMovedFiles(t, true, true)
}

func TestMoveMergesAnEntryOfAnEarlierProgram(t *testing.T) {
	tr := newTransition(t, 1)
	v := newVault(t, tr.opts)
	if _, err := v.Unlock(testPassphrase); err != nil {
		t.Fatal(err)
	}
	// An earlier program read the recipient before the move and encrypts to the X25519 key.
	overwrite(t, v, filepath.Join(v.pendingPath(), "earlier"+pendingSuffix),
		encryptFor(t, tr.earlier.Recipient(), encodeEntry(t, "earlier")))
	again := newVault(t, tr.opts)
	if merged, err := again.UnlockWithMachineKey(tr.machine); err != nil || merged != 1 {
		t.Fatalf("UnlockWithMachineKey() = %d, %v, want the entry merged", merged, err)
	}
	doc, _ := again.Document()
	if decodeDoc(t, doc)["earlier"] != "example-earlier" {
		t.Fatalf("document = %s", doc)
	}
}

func TestMoveRemovesTheBridgeWithTheLastX25519KeyFile(t *testing.T) {
	bridge := func(t *testing.T, v *Vault) bool {
		t.Helper()
		st, err := v.Status()
		if err != nil {
			t.Fatal(err)
		}
		return st.Bridge
	}

	t.Run("renewed keys", func(t *testing.T) {
		tr := newTransition(t, 1)
		v := newVault(t, tr.opts)
		if _, err := v.Unlock(testPassphrase); err != nil {
			t.Fatal(err)
		}
		recoveryKey := newRecoveryKey(t, v)
		if !strings.HasPrefix(recoveryKey, hybridKeyPrefix) || !bridge(t, v) {
			t.Fatal("the new recovery key is not hybrid, or the bridge went while the machine key holds the X25519 key")
		}
		machineKey := newMachineKey(t, v)
		if !bytes.HasPrefix(machineKey, []byte(hybridKeyPrefix)) || bridge(t, v) {
			t.Fatal("the new machine key is not hybrid, or the bridge is left")
		}
		unlockEach(t, tr.opts, testPassphrase, recoveryKey, machineKey)
	})

	t.Run("removed key", func(t *testing.T) {
		tr := newTransition(t, 1)
		v := newVault(t, tr.opts)
		if _, err := v.Unlock(testPassphrase); err != nil {
			t.Fatal(err)
		}
		newRecoveryKey(t, v)
		if err := v.RemoveMachineKey(); err != nil {
			t.Fatal(err)
		}
		if bridge(t, v) {
			t.Fatal("the bridge is left after the last X25519 key file went")
		}
	})

	t.Run("passphrase change after the machine key", func(t *testing.T) {
		tr := newTransition(t, 1)
		v := newVault(t, tr.opts)
		if _, err := v.UnlockWithMachineKey(tr.machine); err != nil {
			t.Fatal(err)
		}
		recoveryKey, machineKey := newRecoveryKey(t, v), newMachineKey(t, v)
		if !bridge(t, v) {
			t.Fatal("the bridge went while the key file holds the X25519 key")
		}
		if err := v.ChangePassphrase(testPassphrase, "example new passphrase"); err != nil {
			t.Fatal(err)
		}
		if bridge(t, v) {
			t.Fatal("the bridge is left after the passphrase change")
		}
		unlockEach(t, tr.opts, "example new passphrase", recoveryKey, machineKey)
	})
}

func TestVerifyMACWithThePreviousKey(t *testing.T) {
	hybrid, _ := generateKey(true)
	earlier, _ := generateKey(false)
	other, _ := generateKey(false)
	key := hybrid.withPrevious(earlier)
	data := []byte("example data")
	before, err := MAC(earlier, "example label", data)
	if err != nil {
		t.Fatal(err)
	}
	current, err := MAC(key, "example label", data)
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		key   *Key
		label string
		mac   string
		allow bool
		want  error
	}{
		"current":                 {key, "example label", current, false, nil},
		"current, previous too":   {key, "example label", current, true, nil},
		"previous":                {key, "example label", before, false, ErrMACMismatch},
		"previous, allowed":       {key, "example label", before, true, nil},
		"previous, other label":   {key, "other label", before, true, ErrMACMismatch},
		"previous, no such key":   {hybrid, "example label", before, true, ErrMACMismatch},
		"previous of another key": {hybrid.withPrevious(other), "example label", before, true, ErrMACMismatch},
	} {
		var options []MACOption
		if c.allow {
			options = append(options, AllowPreviousKey())
		}
		if err := VerifyMACWithOptions(c.key, c.label, data, c.mac, options...); !errors.Is(err, c.want) {
			t.Fatalf("%s: VerifyMACWithOptions() error = %v, want %v", name, err, c.want)
		}
	}
	if err := VerifyMAC(key, "example label", data, before); !errors.Is(err, ErrMACMismatch) {
		t.Fatalf("VerifyMAC() with the previous key's check value error = %v, want ErrMACMismatch", err)
	}
}

func wantFromX25519(t *testing.T, v *Vault, want bool) {
	t.Helper()
	if got := v.UnlockedFromX25519(); got != want {
		t.Fatalf("UnlockedFromX25519() = %v, want %v", got, want)
	}
}

func TestUnlockedFromX25519IsReportedOnce(t *testing.T) {
	for name, unlock := range map[string]func(*Vault, string) (int, error){
		"Unlock": (*Vault).Unlock, "UnlockVerified": (*Vault).UnlockVerified,
	} {
		t.Run(name, func(t *testing.T) {
			tr := newTransition(t, 1)
			v := newVault(t, tr.opts)
			wantFromX25519(t, v, false)
			if _, err := unlock(v, "not the passphrase"); !errors.Is(err, ErrWrongPassphrase) {
				t.Fatalf("unlock error = %v", err)
			}
			wantFromX25519(t, v, false)
			if _, err := unlock(v, testPassphrase); err != nil {
				t.Fatal(err)
			}
			wantFromX25519(t, v, true)
			// Neither another unlock nor a new passphrase changes how this value was opened.
			if _, err := unlock(v, testPassphrase); err != nil {
				t.Fatal(err)
			}
			if err := v.ChangePassphrase(testPassphrase, testPassphrase); err != nil {
				t.Fatal(err)
			}
			wantFromX25519(t, v, true)
			v.Forget()
			wantFromX25519(t, v, false)
			if _, err := unlock(v, testPassphrase); err != nil {
				t.Fatal(err)
			}
			wantFromX25519(t, v, false)
		})
	}
}

func TestUnlockedFromX25519IsRepeatedUntilTheKeyFileMoved(t *testing.T) {
	for _, target := range []string{"previous key file", "recipient file", "key file"} {
		t.Run(target, func(t *testing.T) {
			tr := newTransition(t, 1)
			v := newVault(t, tr.opts)
			v.rename = failRename(map[string]string{"previous key file": tr.opts.Files.PreviousKey,
				"recipient file": tr.opts.Files.Recipient, "key file": tr.opts.Files.Key}[target])
			for range 2 {
				if _, err := v.Unlock(testPassphrase); err != nil {
					t.Fatal(err)
				}
				wantFromX25519(t, v, true)
				v.Forget()
			}
			v.rename = os.Rename
			for _, want := range []bool{true, false} {
				if _, err := v.Unlock(testPassphrase); err != nil {
					t.Fatal(err)
				}
				wantFromX25519(t, v, want)
				v.Forget()
			}
		})
	}
}

// Whoever can write the directory can replace every file that needs no secret. A vault that then no longer
// opens reports nothing either.
func TestUnlockedFromX25519IgnoresFilesWithoutASecret(t *testing.T) {
	tr := newTransition(t, 1)
	files := []string{tr.opts.Files.Recipient, tr.opts.Files.Bridge, tr.opts.Files.PreviousKey}
	old := map[string][]byte{tr.opts.Files.Recipient: readBytes(t, filepath.Join(tr.opts.Dir, tr.opts.Files.Recipient))}
	v := newVault(t, tr.opts)
	v.rename = failRename(tr.opts.Files.Recipient)
	if _, err := v.Unlock(testPassphrase); err != nil {
		t.Fatal(err)
	}
	for _, name := range files[1:] {
		old[name] = readBytes(t, v.path(name))
	}
	v.Forget()
	v.rename = os.Rename
	if _, err := v.Unlock(testPassphrase); err != nil {
		t.Fatal(err)
	}
	v.Forget()
	moved := map[string][]byte{}
	for _, name := range files {
		moved[name] = readBytes(t, v.path(name))
	}

	const keep, remove, restore = 0, 1, 2
	opened := 0
	for combination := range 27 {
		for i, name := range files {
			switch combination / []int{1, 3, 9}[i] % 3 {
			case keep:
				overwrite(t, v, v.path(name), moved[name])
			case remove:
				if err := os.Remove(v.path(name)); err != nil && !os.IsNotExist(err) {
					t.Fatal(err)
				}
			case restore:
				overwrite(t, v, v.path(name), old[name])
			}
		}
		next := newVault(t, tr.opts)
		if _, err := next.Unlock(testPassphrase); err == nil {
			opened++
		}
		wantFromX25519(t, next, false)
	}
	if opened == 0 {
		t.Fatal("no combination opened the vault")
	}
}

func TestUnlockedFromX25519IsFalseForEveryOtherWay(t *testing.T) {
	for name, open := range map[string]func(*testing.T, *transition) (*Vault, error){
		"recovery key": func(t *testing.T, tr *transition) (*Vault, error) {
			v := newVault(t, tr.opts)
			_, err := v.UnlockWithRecoveryKey(tr.recovery)
			return v, err
		},
		"machine key, then the passphrase on the unlocked vault": func(t *testing.T, tr *transition) (*Vault, error) {
			v := newVault(t, tr.opts)
			if _, err := v.UnlockWithMachineKey(tr.machine); err != nil {
				return nil, err
			}
			_, err := v.UnlockVerified(testPassphrase)
			return v, err
		},
		"OpenWithIdentity": func(t *testing.T, tr *transition) (*Vault, error) {
			key, err := ParseKey(tr.earlier.String())
			if err != nil {
				return nil, err
			}
			return OpenWithIdentity(tr.opts, key)
		},
		"Create": func(t *testing.T, _ *transition) (*Vault, error) {
			v := newVault(t, testOptions(filepath.Join(t.TempDir(), "vault")))
			return v, v.Create(testPassphrase, encodeDoc(t, nil))
		},
	} {
		t.Run(name, func(t *testing.T) {
			v, err := open(t, newTransition(t, 1))
			if err != nil {
				t.Fatal(err)
			}
			wantState(t, v, StateUnlocked)
			wantFromX25519(t, v, false)
		})
	}
	unlocked, locked := created(t, nil)
	wantFromX25519(t, unlocked, false)
	if _, err := locked.Unlock(testPassphrase); err != nil {
		t.Fatal(err)
	}
	wantFromX25519(t, locked, false)
}
