package vault

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"filippo.io/age"
)

const (
	recoveryName = "recovery.age"
	machineName  = "machine.age"
)

func keyOptions(dir string) Options {
	opts := testOptions(dir)
	opts.Files.RecoveryKey, opts.Files.MachineKey = recoveryName, machineName
	return opts
}

// withKeys returns an unlocked vault holding values with a recovery key and a machine key, and both keys.
func withKeys(t *testing.T, values map[string]string) (v *Vault, recoveryKey string, machineKey []byte) {
	t.Helper()
	v = newVault(t, keyOptions(filepath.Join(t.TempDir(), "vault")))
	if err := v.Create(testPassphrase, encodeDoc(t, values)); err != nil {
		t.Fatal(err)
	}
	return v, newRecoveryKey(t, v), newMachineKey(t, v)
}

func newRecoveryKey(t *testing.T, v *Vault) string {
	t.Helper()
	key, err := v.NewRecoveryKey()
	if err != nil {
		t.Fatalf("NewRecoveryKey() error = %v", err)
	}
	return key
}

func newMachineKey(t *testing.T, v *Vault) []byte {
	t.Helper()
	key, err := v.NewMachineKey()
	if err != nil {
		t.Fatalf("NewMachineKey() error = %v", err)
	}
	return key
}

// unlockEach opens a fresh value of the vault with each key alone and checks that all read one document.
func unlockEach(t *testing.T, opts Options, passphrase, recoveryKey string, machineKey []byte) {
	t.Helper()
	ways := map[string]func(*Vault) (int, error){
		"passphrase":   func(v *Vault) (int, error) { return v.Unlock(passphrase) },
		"recovery key": func(v *Vault) (int, error) { return v.UnlockWithRecoveryKey(recoveryKey) },
		"machine key":  func(v *Vault) (int, error) { return v.UnlockWithMachineKey(machineKey) },
	}
	var want []byte
	for name, unlock := range ways {
		v := newVault(t, opts)
		if _, err := unlock(v); err != nil {
			t.Fatalf("unlock with the %s error = %v", name, err)
		}
		doc, err := v.Document()
		if err != nil {
			t.Fatal(err)
		}
		if want != nil && !bytes.Equal(doc, want) {
			t.Fatalf("document with the %s = %s, want %s", name, doc, want)
		}
		want = doc
	}
}

// noKeyIn fails when err tells any part of a key.
func noKeyIn(t *testing.T, err error, keys ...string) {
	t.Helper()
	if err == nil {
		return
	}
	text := strings.ToUpper(err.Error())
	if strings.Contains(text, "AGE-SECRET-KEY") {
		t.Fatalf("error %q tells a key", err)
	}
	for _, key := range keys {
		// The data part of the key, past its fixed prefix.
		body := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(key), hybridKeyPrefix), x25519KeyPrefix)
		if strings.Contains(text, body[:16]) {
			t.Fatalf("error %q tells a key", err)
		}
	}
}

func TestEveryKeyUnlocksAlone(t *testing.T) {
	v, recoveryKey, machineKey := withKeys(t, map[string]string{"example": "value"})
	if !strings.HasPrefix(recoveryKey, "AGE-SECRET-KEY-PQ-1") || !bytes.HasPrefix(machineKey, []byte("AGE-SECRET-KEY-PQ-1")) {
		t.Fatal("the keys are not hybrid age identities")
	}
	if recoveryKey == strings.TrimSpace(string(machineKey)) {
		t.Fatal("the recovery key and the machine key are the same")
	}
	unlockEach(t, v.opts, testPassphrase, recoveryKey, machineKey)

	// A person may type the recovery key in lower case and in groups.
	typed := strings.ToLower(recoveryKey[:20]) + " " + strings.ToLower(recoveryKey[20:])
	if _, err := newVault(t, v.opts).UnlockWithRecoveryKey(typed); err != nil {
		t.Fatalf("UnlockWithRecoveryKey(typed) error = %v", err)
	}
	// An age identity file with comments, as age-keygen writes it, is a machine key as well.
	commented := append([]byte("# created: example\n# public key: example\n"), machineKey...)
	if _, err := newVault(t, v.opts).UnlockWithMachineKey(commented); err != nil {
		t.Fatalf("UnlockWithMachineKey(commented) error = %v", err)
	}
}

func TestKeyFilesArePlainAgeFiles(t *testing.T) {
	v, recoveryKey, machineKey := withKeys(t, map[string]string{"example": "value"})
	vaultKey, _ := v.Identity()
	recovery, err := ParseKey(recoveryKey)
	if err != nil {
		t.Fatal(err)
	}
	machine, err := age.ParseIdentities(bytes.NewReader(machineKey))
	if err != nil {
		t.Fatal(err)
	}
	for name, id := range map[string]age.Identity{recoveryName: recovery, machineName: machine[0]} {
		// The age tool decrypts the key file with the key alone, and what it reads is an identity file of the
		// vault key, which decrypts the document.
		plain, err := decryptFrom(readBytes(t, filepath.Join(v.Dir(), name)), id)
		if err != nil {
			t.Fatalf("%s does not decrypt with its key: %v", name, err)
		}
		if !bytes.HasPrefix(plain, []byte("# vault key format 3\n")) {
			t.Fatalf("%s does not start with its format line", name)
		}
		ids, err := age.ParseIdentities(bytes.NewReader(plain))
		if err != nil || len(ids) != 1 {
			t.Fatalf("%s holds no identity file: %v", name, err)
		}
		if _, err := decryptFrom(readBytes(t, filepath.Join(v.Dir(), "secrets.age")), ids[0]); err != nil {
			t.Fatalf("the key in %s does not decrypt the document: %v", name, err)
		}
		if ids[0].(*age.HybridIdentity).String() != vaultKey.Text() {
			t.Fatalf("%s holds another key", name)
		}
	}
}

func TestPendingEntriesMergeWithTheMachineKey(t *testing.T) {
	v, _, machineKey := withKeys(t, map[string]string{"example": "value"})
	addPending(t, v, testEntry{Name: "added", Value: "example-added"})
	opened := newVault(t, v.opts)
	if merged, err := opened.UnlockWithMachineKey(machineKey); err != nil || merged != 1 {
		t.Fatalf("UnlockWithMachineKey() = %d, %v, want the entry merged", merged, err)
	}
	doc, _ := opened.Document()
	if decodeDoc(t, doc)["added"] != "example-added" {
		t.Fatalf("document = %s", doc)
	}
}

func TestExistingVaultTakesFurtherKeys(t *testing.T) {
	opts := copyExisting(t, "encrypted").opts
	opts.Files.RecoveryKey, opts.Files.MachineKey = recoveryName, machineName
	v := newVault(t, opts)
	if merged, err := v.Unlock(existingPassphrase); err != nil || merged != 1 {
		t.Fatalf("Unlock() = %d, %v", merged, err)
	}
	recoveryKey, machineKey := newRecoveryKey(t, v), newMachineKey(t, v)
	unlockEach(t, opts, existingPassphrase, recoveryKey, machineKey)
	// The unlock moved the vault to a hybrid key, so the new keys are hybrid.
	if !strings.HasPrefix(recoveryKey, hybridKeyPrefix) || !bytes.HasPrefix(machineKey, []byte(hybridKeyPrefix)) {
		t.Fatal("a new key of a moved vault is not hybrid")
	}
}

func TestReplaceAndRemoveKeys(t *testing.T) {
	v, recoveryKey, machineKey := withKeys(t, map[string]string{"example": "value"})
	newRecovery, newMachine := newRecoveryKey(t, v), newMachineKey(t, v)
	if _, err := newVault(t, v.opts).UnlockWithRecoveryKey(recoveryKey); !errors.Is(err, ErrWrongRecoveryKey) {
		t.Fatalf("the replaced recovery key: %v, want ErrWrongRecoveryKey", err)
	}
	if _, err := newVault(t, v.opts).UnlockWithMachineKey(machineKey); !errors.Is(err, ErrWrongMachineKey) {
		t.Fatalf("the replaced machine key: %v, want ErrWrongMachineKey", err)
	}
	unlockEach(t, v.opts, testPassphrase, newRecovery, newMachine)

	if err := v.RemoveRecoveryKey(); err != nil {
		t.Fatal(err)
	}
	if err := v.RemoveMachineKey(); err != nil {
		t.Fatal(err)
	}
	if err := v.RemoveMachineKey(); err != nil {
		t.Fatalf("a second RemoveMachineKey() error = %v", err)
	}
	if _, err := newVault(t, v.opts).UnlockWithRecoveryKey(newRecovery); !errors.Is(err, ErrNoKey) {
		t.Fatalf("UnlockWithRecoveryKey() after the removal = %v, want ErrNoKey", err)
	}
	if _, err := newVault(t, v.opts).UnlockWithMachineKey(newMachine); !errors.Is(err, ErrNoKey) {
		t.Fatalf("UnlockWithMachineKey() after the removal = %v, want ErrNoKey", err)
	}
	// The passphrase stays the way of a person.
	if _, err := newVault(t, v.opts).Unlock(testPassphrase); err != nil {
		t.Fatalf("Unlock() after the removals error = %v", err)
	}
}

func TestAPersonAlwaysKeepsAWayIn(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "vault")
	v := newVault(t, keyOptions(dir))
	// No vault arises without a passphrase, nor from a machine key alone.
	if err := v.Create("", encodeDoc(t, nil)); !errors.Is(err, ErrEmptyPassphrase) {
		t.Fatalf("Create(\"\") = %v, want ErrEmptyPassphrase", err)
	}
	if _, err := v.NewMachineKey(); !errors.Is(err, ErrAbsent) {
		t.Fatalf("NewMachineKey() of an absent vault = %v, want ErrAbsent", err)
	}
	if _, err := v.NewRecoveryKey(); !errors.Is(err, ErrAbsent) {
		t.Fatalf("NewRecoveryKey() of an absent vault = %v, want ErrAbsent", err)
	}
	if exists, _ := fileExists(dir); exists {
		t.Fatal("a refused key left the vault directory behind")
	}
	if err := v.CreateUnencrypted(encodeDoc(t, nil)); err != nil {
		t.Fatal(err)
	}
	if _, err := v.NewMachineKey(); !errors.Is(err, ErrNotEncrypted) {
		t.Fatalf("NewMachineKey() of an unencrypted vault = %v, want ErrNotEncrypted", err)
	}
	if err := v.Encrypt(""); !errors.Is(err, ErrEmptyPassphrase) {
		t.Fatalf("Encrypt(\"\") = %v, want ErrEmptyPassphrase", err)
	}
	if exists, _ := fileExists(filepath.Join(dir, machineName)); exists {
		t.Fatal("a refused machine key left its key file behind")
	}

	// Nothing removes the passphrase or sets it empty.
	v, recoveryKey, machineKey := withKeys(t, nil)
	if err := v.ChangePassphrase(testPassphrase, ""); !errors.Is(err, ErrEmptyPassphrase) {
		t.Fatalf("ChangePassphrase(_, \"\") = %v, want ErrEmptyPassphrase", err)
	}
	if err := v.ResetPassphrase(recoveryKey, ""); !errors.Is(err, ErrEmptyPassphrase) {
		t.Fatalf("ResetPassphrase(_, \"\") = %v, want ErrEmptyPassphrase", err)
	}
	locked := newVault(t, v.opts)
	for name, call := range map[string]func() error{
		"NewRecoveryKey":    func() error { _, err := locked.NewRecoveryKey(); return err },
		"NewMachineKey":     func() error { _, err := locked.NewMachineKey(); return err },
		"RemoveRecoveryKey": locked.RemoveRecoveryKey,
	} {
		if err := call(); !errors.Is(err, ErrLocked) {
			t.Fatalf("%s() of a locked vault = %v, want ErrLocked", name, err)
		}
	}
	unlockEach(t, v.opts, testPassphrase, recoveryKey, machineKey)
}

func TestALockedVaultLosesItsMachineKey(t *testing.T) {
	v, recoveryKey, machineKey := withKeys(t, map[string]string{"example": "value"})
	// Another value, as in a process that never unlocked the vault, which stays unlocked in v.
	locked := newVault(t, v.opts)
	if err := locked.RemoveMachineKey(); err != nil {
		t.Fatalf("RemoveMachineKey() of a locked vault = %v", err)
	}
	if exists, _ := fileExists(filepath.Join(v.Dir(), machineName)); exists {
		t.Fatal("the machine key file is still there")
	}
	if _, err := newVault(t, v.opts).UnlockWithMachineKey(machineKey); !errors.Is(err, ErrNoKey) && !errors.Is(err, ErrWrongMachineKey) {
		t.Fatalf("UnlockWithMachineKey() with the earlier key = %v, want ErrNoKey or ErrWrongMachineKey", err)
	}
	if state, err := locked.State(); err != nil || state != StateLocked {
		t.Fatalf("State() after the removal = %v, %v, want locked", state, err)
	}
	// Without a machine key file it is no error either, and passphrase and recovery key still open the vault.
	if err := locked.RemoveMachineKey(); err != nil {
		t.Fatalf("a second RemoveMachineKey() of a locked vault = %v", err)
	}
	if _, err := newVault(t, v.opts).UnlockWithRecoveryKey(recoveryKey); err != nil {
		t.Fatalf("UnlockWithRecoveryKey() after the removal = %v", err)
	}
	if _, err := newVault(t, v.opts).Unlock(testPassphrase); err != nil {
		t.Fatalf("Unlock() after the removal = %v", err)
	}
}

func TestKeysAreOptIn(t *testing.T) {
	v := newVault(t, testOptions(filepath.Join(t.TempDir(), "vault")))
	if err := v.Create(testPassphrase, encodeDoc(t, nil)); err != nil {
		t.Fatal(err)
	}
	for name, call := range map[string]func() error{
		"NewRecoveryKey":        func() error { _, err := v.NewRecoveryKey(); return err },
		"NewMachineKey":         func() error { _, err := v.NewMachineKey(); return err },
		"RemoveRecoveryKey":     v.RemoveRecoveryKey,
		"RemoveMachineKey":      v.RemoveMachineKey,
		"UnlockWithRecoveryKey": func() error { _, err := v.UnlockWithRecoveryKey("example"); return err },
		"UnlockWithMachineKey":  func() error { _, err := v.UnlockWithMachineKey([]byte("example")); return err },
		"ResetPassphrase":       func() error { return v.ResetPassphrase("example", "example new passphrase") },
	} {
		if err := call(); !errors.Is(err, ErrKeyDisabled) {
			t.Fatalf("%s() without its file name = %v, want ErrKeyDisabled", name, err)
		}
	}
	for name, change := range map[string]func(*Options){
		"recovery key as key file":     func(o *Options) { o.Files.RecoveryKey = "key.age" },
		"machine key as recovery key":  func(o *Options) { o.Files.MachineKey = o.Files.RecoveryKey },
		"machine key with a directory": func(o *Options) { o.Files.MachineKey = "sub/machine.age" },
	} {
		opts := keyOptions(t.TempDir())
		change(&opts)
		if _, err := New(opts); err == nil {
			t.Fatalf("New() with %s error = nil", name)
		}
	}
}

func TestWrongKeysAreRefusedWithoutTheirContent(t *testing.T) {
	v, recoveryKey, machineKey := withKeys(t, nil)
	vaultKey, _ := v.Identity()
	foreign := foreignIdentity(t).Text()
	secrets := []string{recoveryKey, string(machineKey), vaultKey.Text(), foreign}
	// The key is random, so a fixed ending would sometimes be the right one.
	mistyped := recoveryKey[:len(recoveryKey)-1] + "Q"
	if mistyped == recoveryKey {
		mistyped = recoveryKey[:len(recoveryKey)-1] + "P"
	}
	for name, test := range map[string]struct {
		unlock func(*Vault) (int, error)
		want   error
	}{
		"foreign recovery key": {func(v *Vault) (int, error) { return v.UnlockWithRecoveryKey(foreign) }, ErrWrongRecoveryKey},
		"machine key as recovery key": {func(v *Vault) (int, error) {
			return v.UnlockWithRecoveryKey(string(machineKey))
		}, ErrWrongRecoveryKey},
		"mistyped recovery key": {func(v *Vault) (int, error) {
			return v.UnlockWithRecoveryKey(mistyped)
		}, ErrWrongRecoveryKey},
		"no recovery key":     {func(v *Vault) (int, error) { return v.UnlockWithRecoveryKey("") }, ErrWrongRecoveryKey},
		"foreign machine key": {func(v *Vault) (int, error) { return v.UnlockWithMachineKey([]byte(foreign)) }, ErrWrongMachineKey},
		"recovery key as machine key": {func(v *Vault) (int, error) {
			return v.UnlockWithMachineKey([]byte(recoveryKey))
		}, ErrWrongMachineKey},
		"damaged machine key": {func(v *Vault) (int, error) {
			return v.UnlockWithMachineKey([]byte(foreign[:30] + "!" + foreign[31:]))
		}, ErrWrongMachineKey},
		"two machine keys": {func(v *Vault) (int, error) {
			return v.UnlockWithMachineKey(append(append([]byte{}, machineKey...), foreign...))
		}, ErrWrongMachineKey},
		"empty machine key": {func(v *Vault) (int, error) { return v.UnlockWithMachineKey(nil) }, ErrWrongMachineKey},
		"recovery key as passphrase": {func(v *Vault) (int, error) {
			return v.Unlock(recoveryKey)
		}, ErrWrongPassphrase},
	} {
		t.Run(name, func(t *testing.T) {
			locked := newVault(t, v.opts)
			_, err := test.unlock(locked)
			if !errors.Is(err, test.want) {
				t.Fatalf("unlock = %v, want %v", err, test.want)
			}
			noKeyIn(t, err, secrets...)
			wantState(t, locked, StateLocked)
		})
	}
	err := v.ResetPassphrase(foreign, "example new passphrase")
	if !errors.Is(err, ErrWrongRecoveryKey) {
		t.Fatalf("ResetPassphrase() with a foreign recovery key = %v", err)
	}
	noKeyIn(t, err, secrets...)
}

func TestAKeyFileOfAnotherVaultIsAMismatch(t *testing.T) {
	a, _, machineKey := withKeys(t, nil)
	b, _, _ := withKeys(t, nil)
	overwrite(t, b, filepath.Join(b.Dir(), machineName), readBytes(t, filepath.Join(a.Dir(), machineName)))
	if _, err := newVault(t, b.opts).UnlockWithMachineKey(machineKey); !errors.Is(err, ErrKeyMismatch) {
		t.Fatalf("UnlockWithMachineKey() = %v, want ErrKeyMismatch", err)
	}
	// The unlocked vault replaces a key file that holds no key of its own.
	unlockEach(t, b.opts, testPassphrase, newRecoveryKey(t, b), newMachineKey(t, b))
}

func TestKeysSurviveAPassphraseChange(t *testing.T) {
	v, recoveryKey, machineKey := withKeys(t, map[string]string{"example": "value"})
	if err := v.ChangePassphrase(testPassphrase, "example changed passphrase"); err != nil {
		t.Fatal(err)
	}
	unlockEach(t, v.opts, "example changed passphrase", recoveryKey, machineKey)
	if _, err := newVault(t, v.opts).Unlock(testPassphrase); !errors.Is(err, ErrWrongPassphrase) {
		t.Fatalf("the old passphrase: %v, want ErrWrongPassphrase", err)
	}

	// A person who forgot the passphrase sets a new one with the recovery key.
	locked := newVault(t, v.opts)
	if err := locked.ResetPassphrase(recoveryKey, "example reset passphrase"); err != nil {
		t.Fatalf("ResetPassphrase() error = %v", err)
	}
	wantState(t, locked, StateLocked)
	unlockEach(t, v.opts, "example reset passphrase", recoveryKey, machineKey)
}

func TestDecryptRemovesTheKeyFiles(t *testing.T) {
	v, _, _ := withKeys(t, map[string]string{"example": "value"})
	if err := v.Decrypt(testPassphrase); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"key.age", recoveryName, machineName} {
		if exists, _ := fileExists(filepath.Join(v.Dir(), name)); exists {
			t.Fatalf("Decrypt() left %s behind", name)
		}
	}
}

func TestAKeyFileOfANewerFormatIsKept(t *testing.T) {
	v, _, machineKey := withKeys(t, nil)
	vaultKey, _ := v.Identity()
	machine, err := ParseKey(strings.TrimSpace(string(machineKey)))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(v.Dir(), machineName)
	newer, err := encryptTo([]byte("# vault key format 4\n"+vaultKey.Text()+"\n"),
		machine.Recipient(), vaultKey.Recipient())
	if err != nil {
		t.Fatal(err)
	}
	overwrite(t, v, path, newer)
	if _, err := newVault(t, v.opts).UnlockWithMachineKey(machineKey); !errors.Is(err, ErrUnsupportedKeyFormat) {
		t.Fatalf("UnlockWithMachineKey() = %v, want ErrUnsupportedKeyFormat", err)
	}
	if _, err := v.NewMachineKey(); !errors.Is(err, ErrUnsupportedKeyFormat) {
		t.Fatalf("NewMachineKey() = %v, want ErrUnsupportedKeyFormat", err)
	}
	if err := v.RemoveMachineKey(); !errors.Is(err, ErrUnsupportedKeyFormat) {
		t.Fatalf("RemoveMachineKey() = %v, want ErrUnsupportedKeyFormat", err)
	}
	if !bytes.Equal(readBytes(t, path), newer) {
		t.Fatal("the key file of a newer format was changed")
	}

	// A format line that does not read, or that names the other kind of key, is damage, not a newer format.
	for _, line := range []string{"# vault key format x\n", "# vault key format 2\n", ""} {
		damaged, err := encryptTo([]byte(line+vaultKey.Text()+"\n"), machine.Recipient())
		if err != nil {
			t.Fatal(err)
		}
		overwrite(t, v, path, damaged)
		if _, err := newVault(t, v.opts).UnlockWithMachineKey(machineKey); !errors.Is(err, ErrDamaged) {
			t.Fatalf("UnlockWithMachineKey() with format line %q = %v, want ErrDamaged", line, err)
		}
	}

	// The key file of the passphrase in a newer format neither unlocks nor changes.
	scrypt, err := age.NewScryptRecipient(testPassphrase)
	if err != nil {
		t.Fatal(err)
	}
	scrypt.SetWorkFactor(4)
	newerKey, err := encryptTo([]byte("# vault key format 4\n"+vaultKey.Text()+"\n"), scrypt)
	if err != nil {
		t.Fatal(err)
	}
	overwrite(t, v, v.keyPath(), newerKey)
	if _, err := newVault(t, v.opts).Unlock(testPassphrase); !errors.Is(err, ErrUnsupportedKeyFormat) {
		t.Fatalf("Unlock() = %v, want ErrUnsupportedKeyFormat", err)
	}
	if err := v.ChangePassphrase(testPassphrase, "example new passphrase"); !errors.Is(err, ErrUnsupportedKeyFormat) {
		t.Fatalf("ChangePassphrase() = %v, want ErrUnsupportedKeyFormat", err)
	}
	if !bytes.Equal(readBytes(t, v.keyPath()), newerKey) {
		t.Fatal("the key file of a newer format was changed")
	}
}

func TestKeysWithLockRefuseASwitchedVault(t *testing.T) {
	opts := keyOptions(filepath.Join(t.TempDir(), "vault"))
	opts.Files.Lock = "lock"
	v := newVault(t, opts)
	if err := v.Create(testPassphrase, encodeDoc(t, nil)); err != nil {
		t.Fatal(err)
	}
	if err := newVault(t, opts).Decrypt(testPassphrase); err != nil {
		t.Fatal(err)
	}
	if _, err := v.NewMachineKey(); !errors.Is(err, ErrSwitched) {
		t.Fatalf("NewMachineKey() after another writer's Decrypt = %v, want ErrSwitched", err)
	}
	if _, err := os.Stat(filepath.Join(opts.Dir, machineName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a refused machine key left its key file behind: %v", err)
	}
}
