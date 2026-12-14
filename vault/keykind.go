package vault

import (
	"bytes"
	"fmt"
	"strings"

	"filippo.io/age"
)

// KeyKind tells whether a key of the vault is current, stale or missing.
type KeyKind string

const (
	// KeyAbsent means the vault has no such key: its file name is not set, the file is missing, or the
	// vault is unencrypted.
	KeyAbsent KeyKind = "absent"
	// KeyCurrent is a hybrid post-quantum key.
	KeyCurrent KeyKind = "current"
	// KeyStale is an X25519 key. It still unlocks the vault, but a tool should ask for a new one.
	KeyStale KeyKind = "stale"
)

// keyKinds reads the kinds of the vault key, the recovery key and the machine key from the recipient file and
// the plain headers of the key files. It decrypts nothing.
func (v *Vault) keyKinds() (vaultKey, recoveryKey, machineKey KeyKind, err error) {
	text, err := v.readFile(v.recipientPath())
	if err != nil {
		return "", "", "", fmt.Errorf("cannot read %s: %w", v.recipientPath(), err)
	}
	recipient, err := parseRecipient(text)
	if err != nil {
		return "", "", "", err
	}
	vaultKey = KeyStale
	if strings.HasPrefix(recipient.String(), "age1pq1") {
		vaultKey = KeyCurrent
	}
	if recoveryKey, err = v.fileKeyKind(v.opts.Files.RecoveryKey); err != nil {
		return "", "", "", err
	}
	if machineKey, err = v.fileKeyKind(v.opts.Files.MachineKey); err != nil {
		return "", "", "", err
	}
	return vaultKey, recoveryKey, machineKey, nil
}

// fileKeyKind reads the kind of the key file name from its recipient stanzas. A header that is not age's, has
// a stanza of another type or mixes both kinds is ErrDamaged.
func (v *Vault) fileKeyKind(name string) (KeyKind, error) {
	if name == "" {
		return KeyAbsent, nil
	}
	path := v.path(name)
	if exists, err := v.fileExists(path); err != nil || !exists {
		return KeyAbsent, err
	}
	data, err := v.readFile(path)
	if err != nil {
		return "", fmt.Errorf("cannot read %s: %w", path, err)
	}
	header, err := age.ExtractHeader(bytes.NewReader(data))
	if err != nil {
		return "", fmt.Errorf("%s has no age header: %w", path, ErrDamaged)
	}
	var hybrid, classic bool
	for _, line := range strings.Split(string(header), "\n") {
		stanza, ok := strings.CutPrefix(line, "-> ")
		if !ok {
			continue
		}
		switch strings.Fields(stanza + " ")[0] {
		case "mlkem768x25519":
			hybrid = true
		case "X25519":
			classic = true
		default:
			return "", fmt.Errorf("%s has an unknown recipient type: %w", path, ErrDamaged)
		}
	}
	switch {
	case hybrid && classic:
		return "", fmt.Errorf("%s mixes recipient types: %w", path, ErrDamaged)
	case hybrid:
		return KeyCurrent, nil
	case classic:
		return KeyStale, nil
	}
	return "", fmt.Errorf("%s has no recipient: %w", path, ErrDamaged)
}
