package vault

import (
	"bytes"
	"errors"
	"fmt"

	"filippo.io/age"
)

var (
	// ErrKeyDisabled reports an operation on the recovery key or the machine key while its name in Files is
	// empty.
	ErrKeyDisabled = errors.New("this kind of vault key is not enabled")
	// ErrNoKey reports an unlock with a recovery key or a machine key the vault does not have.
	ErrNoKey = errors.New("the vault has no key of this kind")
	// ErrWrongRecoveryKey reports a recovery key that does not unlock the vault.
	ErrWrongRecoveryKey = errors.New("the recovery key does not unlock the vault")
	// ErrWrongMachineKey reports a machine key that does not unlock the vault.
	ErrWrongMachineKey = errors.New("the machine key does not unlock the vault")
	// ErrUnsupportedKeyFormat reports a key file in a format newer than this version reads. Such a file is
	// never replaced or removed.
	ErrUnsupportedKeyFormat = errors.New("a vault key file has a newer format than this version reads")
)

// NewRecoveryKey gives the unlocked vault a new recovery key, replacing the one it had, and returns it once
// for the application to show. A person types it like the passphrase, for UnlockWithRecoveryKey or
// ResetPassphrase. It needs Files.RecoveryKey.
func (v *Vault) NewRecoveryKey() (recoveryKey string, err error) {
	return v.newKey(v.opts.Files.RecoveryKey)
}

// NewMachineKey gives the unlocked vault a new machine key, replacing the one it had, and returns it once
// as an age identity file for the application to store where only its service reads it. It needs
// Files.MachineKey.
func (v *Vault) NewMachineKey() (machineKey []byte, err error) {
	key, err := v.newKey(v.opts.Files.MachineKey)
	if err != nil {
		return nil, err
	}
	return append([]byte(key), '\n'), nil
}

// RemoveRecoveryKey removes the recovery key of the unlocked vault. A vault without one is left as it is.
func (v *Vault) RemoveRecoveryKey() error { return v.removeKey(v.opts.Files.RecoveryKey, false) }

// RemoveMachineKey removes the machine key of the vault, unlocked or locked, so no earlier machine key opens
// it any more. A locked vault needs no key for this, since taking a way in away gives none, and the
// passphrase and a recovery key stay as they are. A vault without one is left as it is.
func (v *Vault) RemoveMachineKey() error { return v.removeKey(v.opts.Files.MachineKey, true) }

// UnlockWithRecoveryKey is Unlock with the recovery key instead of the passphrase. Blanks in recoveryKey
// and its case do not count.
func (v *Vault) UnlockWithRecoveryKey(recoveryKey string) (merged int, err error) {
	k := []byte(recoveryKey)
	defer clear(k)
	return v.UnlockWithRecoveryKeyBytes(k)
}

// UnlockWithRecoveryKeyBytes is UnlockWithRecoveryKey with the recovery key as bytes. The caller keeps
// recoveryKey, which the vault neither changes nor retains; its own copies are overwritten after use.
func (v *Vault) UnlockWithRecoveryKeyBytes(recoveryKey []byte) (merged int, err error) {
	if v.opts.Files.RecoveryKey == "" {
		return 0, ErrKeyDisabled
	}
	return v.unlock(func() (*identity, error) { return v.unwrapRecoveryKey(recoveryKey) }, nil)
}

// UnlockWithMachineKey is Unlock with machineKey, the age identity file NewMachineKey returned, instead of
// the passphrase. It needs no terminal.
func (v *Vault) UnlockWithMachineKey(machineKey []byte) (merged int, err error) {
	if v.opts.Files.MachineKey == "" {
		return 0, ErrKeyDisabled
	}
	return v.unlock(func() (*identity, error) {
		key, err := parseMachineKey(machineKey)
		if err != nil {
			return nil, err
		}
		return v.unwrapWith(v.opts.Files.MachineKey, key, ErrWrongMachineKey)
	}, nil)
}

// ResetPassphrase wraps the vault key with newPassphrase after verifying recoveryKey fresh against its key
// file, for a person who forgot the passphrase. Like ChangePassphrase it changes only the key file.
func (v *Vault) ResetPassphrase(recoveryKey, newPassphrase string) error {
	k, p := []byte(recoveryKey), []byte(newPassphrase)
	defer clear(k)
	defer clear(p)
	return v.ResetPassphraseBytes(k, p)
}

// ResetPassphraseBytes is ResetPassphrase with both secrets as bytes, handled as UnlockWithRecoveryKeyBytes
// does.
func (v *Vault) ResetPassphraseBytes(recoveryKey, newPassphrase []byte) error {
	if v.opts.Files.RecoveryKey == "" {
		return ErrKeyDisabled
	}
	return v.rewrapPassphrase(newPassphrase, func() (*identity, error) { return v.unwrapRecoveryKey(recoveryKey) })
}

func (v *Vault) unwrapRecoveryKey(recoveryKey []byte) (*identity, error) {
	joined := bytes.Join(bytes.Fields(recoveryKey), nil)
	defer clear(joined)
	text := bytes.ToUpper(joined)
	defer clear(text)
	// ParseKey takes a string, so this copy is the one the kit cannot overwrite.
	key, err := ParseKey(string(text))
	if err != nil {
		return nil, ErrWrongRecoveryKey
	}
	return v.unwrapWith(v.opts.Files.RecoveryKey, key, ErrWrongRecoveryKey)
}

// parseMachineKey reads an age identity file that holds exactly one hybrid or X25519 identity. Its content
// never reaches an error.
func parseMachineKey(machineKey []byte) (age.Identity, error) {
	ids, err := age.ParseIdentities(bytes.NewReader(machineKey))
	if err != nil || len(ids) != 1 {
		return nil, ErrWrongMachineKey
	}
	switch ids[0].(type) {
	case *age.HybridIdentity, *age.X25519Identity:
		return ids[0], nil
	}
	return nil, ErrWrongMachineKey
}

// unwrapWith reads the key file name and the recipient file fresh and opens the key file with key.
func (v *Vault) unwrapWith(name string, key age.Identity, wrong error) (*identity, error) {
	path := v.path(name)
	keyData, err := v.readFile(path)
	if err != nil {
		if isNotExist(err) {
			return nil, ErrNoKey
		}
		return nil, fmt.Errorf("cannot read %s: %w", path, err)
	}
	recipientText, err := v.readFile(v.recipientPath())
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", v.recipientPath(), err)
	}
	opened, err := openKey(keyData, key, wrong)
	if err != nil {
		return nil, err
	}
	return v.bindIdentity(opened, recipientText)
}

// newKey writes the key file name for a fresh key of the recipient's kind and returns its age text: age
// refuses to encrypt a file to a hybrid and an X25519 recipient together.
func (v *Vault) newKey(name string) (string, error) {
	if name == "" {
		return "", ErrKeyDisabled
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	release, err := v.lockWrites(false)
	if err != nil {
		return "", err
	}
	defer release()
	if err := v.checkReplaceable(name); err != nil {
		return "", err
	}
	key, err := generateKey(v.identity.own().hybrid())
	if err != nil {
		return "", err
	}
	data, err := wrapKeyTo(v.identity, key.Recipient())
	if err != nil {
		return "", err
	}
	if err := v.write(v.path(name), data); err != nil {
		return "", err
	}
	v.dropBridge(v.identity)
	return key.Text(), nil
}

// removeKey removes the key file name. With whileLocked, a locked vault removes it too, unread, since without
// the vault key there is no format to check and no bridge to drop.
func (v *Vault) removeKey(name string, whileLocked bool) error {
	if name == "" {
		return ErrKeyDisabled
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	release, err := v.lockWrites(false)
	if err != nil {
		return err
	}
	defer release()
	if whileLocked {
		state, err := v.writeState()
		if err != nil {
			return err
		}
		if state == StateLocked {
			return v.removeAll(v.path(name))
		}
	}
	if err := v.checkReplaceable(name); err != nil {
		return err
	}
	if err := v.removeAll(v.path(name)); err != nil {
		return err
	}
	v.dropBridge(v.identity)
	return nil
}

// checkReplaceable refuses unless this value is unlocked and the key file name is missing or in a format
// this version reads. A file the vault key does not open belongs to no key of this vault and may go. The
// caller holds the mutex and the write lock.
func (v *Vault) checkReplaceable(name string) error {
	state, err := v.writeState()
	if err != nil {
		return err
	}
	switch state {
	case StateAbsent:
		return ErrAbsent
	case StateUnencrypted:
		return ErrNotEncrypted
	case StateLocked:
		return ErrLocked
	}
	path := v.path(name)
	data, err := v.readFile(path)
	if err != nil {
		if isNotExist(err) {
			return nil
		}
		return fmt.Errorf("cannot read %s: %w", path, err)
	}
	plain, err := decryptFrom(data, v.identity.key)
	if err != nil {
		return nil
	}
	defer clear(plain)
	if _, err := parseKeyText(plain); errors.Is(err, ErrUnsupportedKeyFormat) {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}
