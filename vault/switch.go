package vault

import (
	"errors"
	"fmt"
	"path/filepath"
)

// Encrypt turns an unencrypted vault into an encrypted one with passphrase. The plain document is removed
// only once the encrypted vault is complete. The vault is unlocked afterwards.
func (v *Vault) Encrypt(passphrase string) error {
	p := []byte(passphrase)
	defer clear(p)
	return v.EncryptBytes(p)
}

// EncryptBytes is Encrypt with the passphrase as bytes. The caller keeps passphrase, which the vault neither
// changes nor retains; its own copies are overwritten after use.
func (v *Vault) EncryptBytes(passphrase []byte) error {
	if len(passphrase) == 0 {
		return ErrEmptyPassphrase
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	release, err := v.lockWrites(false)
	if err != nil {
		return err
	}
	defer release()
	state, err := v.state()
	if err != nil {
		return err
	}
	switch state {
	case StateAbsent:
		return ErrAbsent
	case StateLocked, StateUnlocked:
		return ErrEncrypted
	}
	doc, err := v.loadPlain()
	if err != nil {
		return err
	}
	defer clear(doc)
	out, err := v.filterDocument(v.plainPath(), doc)
	if err != nil {
		return err
	}
	defer clear(out)
	if err := v.encryptNew(passphrase, out); err != nil {
		return err
	}
	defer v.noteSwitch()()
	if err := v.removeAll(v.plainPath()); err != nil {
		v.forget()
		return err
	}
	return nil
}

// Decrypt turns an encrypted vault into an unencrypted one. passphrase is verified fresh, every pending
// entry must merge, and the key files of the recovery key and the machine key, the bridge and previous key
// files and the sealed files are removed with the key. Once the plain document is written the switch is
// done: a file that cannot be removed is reported but stops nothing, and a merged pending entry left behind
// is not reported. It needs Files.Plain.
func (v *Vault) Decrypt(passphrase string) error {
	p := []byte(passphrase)
	defer clear(p)
	return v.DecryptBytes(p)
}

// DecryptBytes is Decrypt with the passphrase as bytes, handled as EncryptBytes does.
func (v *Vault) DecryptBytes(passphrase []byte) error {
	if v.opts.Files.Plain == "" {
		return ErrUnencryptedDisabled
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	release, err := v.lockWrites(false)
	if err != nil {
		return err
	}
	defer release()
	state, err := v.state()
	if err != nil {
		return err
	}
	switch state {
	case StateAbsent:
		return ErrAbsent
	case StateUnencrypted:
		return ErrNotEncrypted
	}
	id, err := v.unwrapIdentity(passphrase)
	if err != nil {
		return err
	}
	doc, err := v.loadDocument(id)
	if err != nil {
		return err
	}
	// The merge stays in memory: the encrypted files are removed anyway, and every failure before the plain
	// document is written leaves them untouched.
	merged, done, err := v.planMerge(id, doc, true)
	if err != nil {
		clear(doc)
		return err
	}
	if len(done) > 0 {
		clear(doc)
		doc = merged
	}
	defer clear(doc)
	if doc == nil {
		return fmt.Errorf("%s is missing: %w", v.documentPath(), ErrDamaged)
	}
	out, err := v.filterDocument(v.plainPath(), doc)
	if err != nil {
		return err
	}
	defer clear(out)
	defer v.noteSwitch()()
	if err := v.write(v.plainPath(), out); err != nil {
		return err
	}
	v.forget()
	// The switch is done once the plain document is written, so no removal stops it: every encrypted file is
	// tried, the key first, and the failures are reported together.
	paths := []string{v.keyPath()}
	for _, name := range []string{v.opts.Files.RecoveryKey, v.opts.Files.MachineKey} {
		if name != "" {
			paths = append(paths, v.path(name))
		}
	}
	paths = append(paths, v.path(v.opts.Files.Bridge), v.path(v.opts.Files.PreviousKey), v.recipientPath(),
		v.documentPath())
	for _, name := range v.opts.Files.Sealed {
		paths = append(paths, v.path(name))
	}
	var failed []error
	for _, path := range paths {
		if err := v.retry(func() error { return v.remove(path) }); err != nil && !isNotExist(err) {
			failed = append(failed, err)
		}
	}
	// An entry left behind is encrypted to the recipient and already merged. RemovePending removes it.
	for _, name := range done {
		_ = v.removeEntry(v.remove, filepath.Join(v.pendingPath(), name), false)
	}
	_ = v.removeAll(v.pendingPath())
	return errors.Join(failed...)
}

// ChangePassphrase wraps the vault key with newPassphrase after verifying oldPassphrase fresh against the
// key file. Only the key file changes.
func (v *Vault) ChangePassphrase(oldPassphrase, newPassphrase string) error {
	o, n := []byte(oldPassphrase), []byte(newPassphrase)
	defer clear(o)
	defer clear(n)
	return v.ChangePassphraseBytes(o, n)
}

// ChangePassphraseBytes is ChangePassphrase with both passphrases as bytes, handled as EncryptBytes does.
func (v *Vault) ChangePassphraseBytes(oldPassphrase, newPassphrase []byte) error {
	return v.rewrapPassphrase(newPassphrase, func() (*identity, error) { return v.unwrapIdentity(oldPassphrase) })
}

// rewrapPassphrase wraps the key that unwrap recovers from the files on disk with newPassphrase.
func (v *Vault) rewrapPassphrase(newPassphrase []byte, unwrap func() (*identity, error)) error {
	if len(newPassphrase) == 0 {
		return ErrEmptyPassphrase
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	release, err := v.lockWrites(false)
	if err != nil {
		return err
	}
	defer release()
	if err := v.requireEncrypted(); err != nil {
		return err
	}
	id, err := unwrap()
	if err != nil {
		return err
	}
	keyData, err := wrapKey(id, newPassphrase, v.opts.WorkFactor)
	if err != nil {
		return err
	}
	defer v.noteSwitch()()
	if err := v.write(v.keyPath(), keyData); err != nil {
		return err
	}
	if !id.own().hybrid() {
		return nil
	}
	id = &identity{key: id.key, recipient: id.recipient, hybridKeyFile: true}
	if v.unlocked && v.identity.recipient.String() == id.recipient.String() {
		held := *v.identity
		held.hybridKeyFile = true
		v.identity = &held
	}
	v.dropBridge(id)
	return nil
}

// VerifyPassphrase checks passphrase against the key and recipient files without any other effect.
func (v *Vault) VerifyPassphrase(passphrase string) error {
	p := []byte(passphrase)
	defer clear(p)
	return v.VerifyPassphraseBytes(p)
}

// VerifyPassphraseBytes is VerifyPassphrase with the passphrase as bytes, handled as EncryptBytes does.
func (v *Vault) VerifyPassphraseBytes(passphrase []byte) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if err := v.requireEncrypted(); err != nil {
		return err
	}
	_, err := v.unwrapIdentity(passphrase)
	return err
}

func (v *Vault) requireEncrypted() error {
	state, err := v.state()
	if err != nil {
		return err
	}
	switch state {
	case StateAbsent:
		return ErrAbsent
	case StateUnencrypted:
		return ErrNotEncrypted
	}
	return nil
}
