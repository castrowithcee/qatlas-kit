package vault

import (
	"crypto/subtle"
	"errors"
	"io/fs"
	"slices"
	"weak"
)

// moveToHybrid moves the X25519 vault that id opens to a hybrid key, one write per step: it creates the
// bridge file or takes the hybrid key from it, writes the previous key file, encrypts the sealed files and
// doc, the document, to the hybrid key, writes the hybrid recipient and, with passphrase, the key file, and
// removes the bridge file once no key file holds the X25519 key. A step that fails ends the move there, in a state every key opens, and the next unlock goes
// on from it. It returns the identity of the files afterwards. The caller holds the mutex and the write lock.
func (v *Vault) moveToHybrid(id *identity, doc []byte, passphrase string) *identity {
	// A restore would put the key, recipient and document files back beside sealed files of the hybrid key.
	if v.checkpointOpen() {
		return id
	}
	if !id.key.hybrid() {
		hybrid, err := v.startMove(id.key)
		if err != nil || hybrid == nil {
			return id
		}
		id = &identity{key: hybrid.withPrevious(id.key), recipient: id.recipient, hybridKeyFile: id.hybridKeyFile}
	}
	key, earlier := id.key, id.key.previous
	if earlier == nil {
		return id
	}
	if id.recipient.String() == earlier.recipient.String() {
		if err := v.confirmBridge(key); err != nil {
			return id
		}
		for _, name := range v.opts.Files.Sealed {
			if err := v.reseal(v.path(name), key); err != nil {
				return id
			}
		}
		if doc != nil {
			data, err := encryptTo(doc, key.recipient)
			if err != nil {
				return id
			}
			if err := v.putDocument(savedFile{path: v.documentPath(), data: data, exists: true}, false); err != nil {
				return id
			}
		}
		if err := v.write(v.recipientPath(), []byte(key.recipient.String()+"\n")); err != nil {
			return id
		}
		id = &identity{key: key, recipient: key.recipient, hybridKeyFile: id.hybridKeyFile}
	}
	if passphrase != "" && !id.hybridKeyFile {
		keyData, err := wrapKey(id, passphrase, v.opts.WorkFactor)
		if err != nil {
			return id
		}
		if err := v.write(v.keyPath(), keyData); err != nil {
			return id
		}
		id = &identity{key: key, recipient: id.recipient, hybridKeyFile: true}
	}
	v.dropBridge(id)
	return id
}

// startMove creates the bridge file to a new hybrid key for the vault of the X25519 key earlier and returns
// that key. Only one process can create it, so a vault gets one hybrid key: a process that finds it created
// meanwhile takes the key from it.
func (v *Vault) startMove(earlier *Key) (*Key, error) {
	hybrid, err := generateKey(true)
	if err != nil {
		return nil, err
	}
	if err := v.writeKeyFile(v.path(v.opts.Files.Bridge), hybrid, earlier.recipient, true); err != nil {
		if errors.Is(err, fs.ErrExist) {
			hybrid, _, err = v.bridgeKey(earlier)
			return hybrid, err
		}
		return nil, err
	}
	return hybrid, nil
}

// confirmBridge writes the previous key file for key, the hybrid key with its previous key, unless it holds
// that previous key already. A file the hybrid key does not open belongs to an earlier start and is replaced,
// as is a missing one; every other failure stops the move.
func (v *Vault) confirmBridge(key *Key) error {
	path := v.path(v.opts.Files.PreviousKey)
	back, err := v.openKeyFile(v.opts.Files.PreviousKey, key.withPrevious(nil), false)
	switch {
	case err == nil && back != nil &&
		subtle.ConstantTimeCompare([]byte(back.text()), []byte(key.previous.text())) == 1:
		return nil
	case err != nil && !errors.Is(err, ErrKeyMismatch):
		return err
	}
	return v.writeKeyFile(path, key.previous, key.recipient, false)
}

// writeKeyFile writes key as a key file encrypted to recipient and, with exclusive, only when path is missing.
func (v *Vault) writeKeyFile(path string, key *Key, recipient *Recipient, exclusive bool) error {
	secret := keyText(key, false)
	defer clear(secret)
	data, err := encryptTo(secret, recipient)
	if err != nil {
		return err
	}
	return v.writeFile(path, data, exclusive)
}

// reseal encrypts the sealed file path to key. A missing file stays missing, and one that key does not
// decrypt stays as it is, since no key of the vault reads it.
func (v *Vault) reseal(path string, key *Key) error {
	data, err := v.readFile(path)
	if err != nil {
		if isNotExist(err) {
			return nil
		}
		return err
	}
	plain, err := decryptFrom(data, key)
	if err != nil {
		return nil
	}
	defer clear(plain)
	data, err = encryptTo(plain, key.recipient)
	if err != nil {
		return err
	}
	return v.write(path, data)
}

// dropBridge removes the bridge file once no key file holds the X25519 key: the recipient is the hybrid
// key's, id knows the passphrase's key file to hold the hybrid key, and the recovery and machine key files
// hold it too or are missing. A key file it cannot read counts as one that holds the X25519 key. The caller
// holds the mutex and the write lock.
func (v *Vault) dropBridge(id *identity) {
	if !id.hybridKeyFile || id.own() != id.key || !id.key.hybrid() || v.checkpointOpen() {
		return
	}
	bridgePath := v.path(v.opts.Files.Bridge)
	if exists, err := v.fileExists(bridgePath); err != nil || !exists {
		return
	}
	for _, name := range []string{v.opts.Files.RecoveryKey, v.opts.Files.MachineKey} {
		if name == "" {
			continue
		}
		data, err := v.readFile(v.path(name))
		if isNotExist(err) {
			continue
		}
		if err != nil {
			return
		}
		plain, err := decryptFrom(data, id.key)
		if err != nil {
			return
		}
		key, err := parseKeyText(plain)
		clear(plain)
		if err != nil || !key.hybrid() {
			return
		}
	}
	_ = v.removeAll(bridgePath)
}

// checkpointOpen reports an open Checkpoint of this value. The caller holds the mutex.
func (v *Vault) checkpointOpen() bool {
	v.unjournaled = slices.DeleteFunc(v.unjournaled, func(p weak.Pointer[checkpoint]) bool {
		return p.Value() == nil
	})
	return len(v.unjournaled) > 0 || len(v.liveJournals()) > 0
}
