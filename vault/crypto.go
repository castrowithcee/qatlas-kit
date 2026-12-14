package vault

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strconv"

	"filippo.io/age"
)

// identity is the vault key pair: the key that decrypts the document and the pending entries, and its
// recipient, the content of the recipient file.
type identity struct {
	key       *Key
	recipient *Recipient
}

func generateIdentity() (*identity, error) {
	key, err := GenerateKey()
	if err != nil {
		return nil, err
	}
	return &identity{key: key, recipient: key.Recipient()}, nil
}

// wrapKey encrypts the private key to passphrase with age's scrypt recipient, the content of the key file.
func wrapKey(id *identity, passphrase string, workFactor int) ([]byte, error) {
	recipient, err := age.NewScryptRecipient(passphrase)
	if err != nil {
		return nil, err
	}
	recipient.SetWorkFactor(workFactor)
	secret := keyText(id.key, true)
	defer clear(secret)
	return encryptTo(secret, recipient)
}

// unwrapKey recovers the identity from the key file and checks that it belongs to the recipient file. The
// age library's own messages are never passed on.
func unwrapKey(keyData []byte, passphrase string, recipientText []byte) (*identity, error) {
	if passphrase == "" {
		return nil, ErrWrongPassphrase
	}
	scrypt, err := age.NewScryptIdentity(passphrase)
	if err != nil {
		return nil, ErrWrongPassphrase
	}
	return openKey(keyData, scrypt, ErrWrongPassphrase, recipientText)
}

// openKey decrypts a key file with secret, reports wrong when secret does not open it and binds the key to
// the recipient file.
func openKey(keyData []byte, secret age.Identity, wrong error, recipientText []byte) (*identity, error) {
	plain, err := decryptFrom(keyData, secret)
	if err != nil {
		if errors.Is(err, age.ErrIncorrectIdentity) {
			return nil, wrong
		}
		return nil, fmt.Errorf("cannot decrypt the vault key: %w", ErrDamaged)
	}
	defer clear(plain)
	key, err := parseKeyText(plain)
	if err != nil {
		return nil, err
	}
	return bindIdentity(key, recipientText)
}

// A key file other than the passphrase's of an X25519 vault is an age identity file whose first line, a
// comment to age, names the format: 2 for an X25519 key, 3 for a hybrid key. The passphrase's key file of an
// X25519 vault keeps the bare key that earlier versions read, and an earlier version refuses format 3 as
// newer.
const (
	x25519KeyFormat = 2
	hybridKeyFormat = 3
	keyFormatPrefix = "# vault key format "
)

// keyText returns the plaintext of a key file for key; bare is the passphrase's key file. The caller clears
// it.
func keyText(key *Key, bare bool) []byte {
	text, format := key.Text(), x25519KeyFormat
	if key.hybrid() {
		format = hybridKeyFormat
	} else if bare {
		return []byte(text)
	}
	header := keyFormatPrefix + strconv.Itoa(format) + "\n"
	// Sized up front, so no copy of the key is left behind by a growing buffer.
	secret := make([]byte, 0, len(header)+len(text)+1)
	return append(append(append(secret, header...), text...), '\n')
}

// wrapKeyTo encrypts the private key to recipient and to the vault's own recipient, so the unlocked vault
// reads the format of a key file before it replaces it.
func wrapKeyTo(id *identity, recipient age.Recipient) ([]byte, error) {
	secret := keyText(id.key, false)
	defer clear(secret)
	return encryptTo(secret, recipient, id.recipient)
}

// parseKeyText reads the plaintext of a key file: the bare X25519 key, or the key after the line of its
// format, which must match the key's kind. A newer format is ErrUnsupportedKeyFormat.
func parseKeyText(plain []byte) (*Key, error) {
	text, format := bytes.TrimSpace(plain), 0
	if rest, ok := bytes.CutPrefix(text, []byte(keyFormatPrefix)); ok {
		line, key, _ := bytes.Cut(rest, []byte("\n"))
		var err error
		format, err = strconv.Atoi(string(bytes.TrimSpace(line)))
		switch {
		case err != nil || format < x25519KeyFormat:
			return nil, fmt.Errorf("cannot read the vault key: %w", ErrDamaged)
		case format > hybridKeyFormat:
			return nil, ErrUnsupportedKeyFormat
		}
		text = bytes.TrimSpace(key)
	}
	key, err := ParseKey(string(text))
	if err != nil || key.hybrid() != (format == hybridKeyFormat) {
		return nil, fmt.Errorf("cannot read the vault key: %w", ErrDamaged)
	}
	return key, nil
}

// bindIdentity pairs key with the recipient file and refuses a key that is not the recipient's.
func bindIdentity(key *Key, recipientText []byte) (*identity, error) {
	recipient, err := parseRecipient(recipientText)
	if err != nil {
		return nil, err
	}
	if key.Recipient().String() != recipient.String() {
		return nil, ErrKeyMismatch
	}
	return &identity{key: key, recipient: recipient}, nil
}

func parseRecipient(text []byte) (*Recipient, error) {
	recipient, err := ParseRecipient(string(bytes.TrimSpace(text)))
	if err != nil {
		return nil, fmt.Errorf("cannot read the vault recipient: %w", ErrDamaged)
	}
	return recipient, nil
}

func encryptTo(plaintext []byte, recipients ...age.Recipient) ([]byte, error) {
	var buf bytes.Buffer
	w, err := age.Encrypt(&buf, recipients...)
	if err != nil {
		return nil, fmt.Errorf("cannot encrypt vault data: %w", err)
	}
	if _, err := w.Write(plaintext); err != nil {
		return nil, fmt.Errorf("cannot encrypt vault data: %w", err)
	}
	if err := w.Close(); err != nil {
		return nil, fmt.Errorf("cannot encrypt vault data: %w", err)
	}
	return buf.Bytes(), nil
}

func decryptFrom(data []byte, id age.Identity) ([]byte, error) {
	r, err := age.Decrypt(bytes.NewReader(data), id)
	if err != nil {
		return nil, err
	}
	plain, err := io.ReadAll(r)
	if err != nil {
		// A stream that fails its authentication may have released plaintext already.
		clear(plain)
		return nil, err
	}
	return plain, nil
}
