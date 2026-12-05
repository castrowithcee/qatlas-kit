package vault

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strconv"

	"filippo.io/age"
)

// identity is the vault key pair: the X25519 identity that decrypts the document and the pending
// entries, and its recipient, the content of the recipient file.
type identity struct {
	key       *age.X25519Identity
	recipient *age.X25519Recipient
}

func generateIdentity() (*identity, error) {
	key, err := age.GenerateX25519Identity()
	if err != nil {
		return nil, fmt.Errorf("cannot generate a vault key: %w", err)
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
	secret := []byte(id.key.String())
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

// keyFormat is the format of the key files of the recovery key and the machine key: an age identity file
// whose first line, a comment to age, names the format. The key file of the passphrase keeps the bare key
// that earlier versions read.
const (
	keyFormat       = 2
	keyFormatPrefix = "# vault key format "
)

// wrapKeyTo encrypts the private key in keyFormat to recipient and to the vault's own recipient, so the
// unlocked vault reads the format of a key file before it replaces it.
func wrapKeyTo(id *identity, recipient age.Recipient) ([]byte, error) {
	header, key := keyFormatPrefix+strconv.Itoa(keyFormat)+"\n", id.key.String()
	// Sized up front, so no copy of the key is left behind by a growing buffer.
	secret := make([]byte, 0, len(header)+len(key)+1)
	secret = append(append(append(secret, header...), key...), '\n')
	defer clear(secret)
	return encryptTo(secret, recipient, id.recipient)
}

// parseKeyText reads the plaintext of a key file: the bare key, or the key after the line of its format.
// A newer format is ErrUnsupportedKeyFormat.
func parseKeyText(plain []byte) (*age.X25519Identity, error) {
	text := bytes.TrimSpace(plain)
	if rest, ok := bytes.CutPrefix(text, []byte(keyFormatPrefix)); ok {
		line, key, _ := bytes.Cut(rest, []byte("\n"))
		format, err := strconv.Atoi(string(bytes.TrimSpace(line)))
		switch {
		case err != nil || format < keyFormat:
			return nil, fmt.Errorf("cannot read the vault key: %w", ErrDamaged)
		case format > keyFormat:
			return nil, ErrUnsupportedKeyFormat
		}
		text = bytes.TrimSpace(key)
	}
	key, err := age.ParseX25519Identity(string(text))
	if err != nil {
		return nil, fmt.Errorf("cannot read the vault key: %w", ErrDamaged)
	}
	return key, nil
}

// bindIdentity pairs key with the recipient file and refuses a key that is not the recipient's.
func bindIdentity(key *age.X25519Identity, recipientText []byte) (*identity, error) {
	recipient, err := parseRecipient(recipientText)
	if err != nil {
		return nil, err
	}
	if key.Recipient().String() != recipient.String() {
		return nil, ErrKeyMismatch
	}
	return &identity{key: key, recipient: recipient}, nil
}

func parseRecipient(text []byte) (*age.X25519Recipient, error) {
	recipient, err := age.ParseX25519Recipient(string(bytes.TrimSpace(text)))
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
