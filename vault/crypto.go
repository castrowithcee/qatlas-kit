package vault

import (
	"bytes"
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"filippo.io/age"
)

// identity is the vault key pair: the key that decrypts the document and the pending entries, and the
// recipient file's recipient, which belongs to the key or, while a vault moves to a hybrid key, to its
// previous key.
type identity struct {
	key       *Key
	recipient *Recipient
	// hybridKeyFile tells that the passphrase's key file holds the hybrid key, as this value read or wrote it.
	hybridKeyFile bool
	// openedX25519 is the answer of UnlockedFromX25519 for the unlock that yielded this identity.
	openedX25519 bool
}

// own returns the key of the recipient, which key files hold and new keys of the vault match.
func (id *identity) own() *Key {
	if p := id.key.previous; p != nil && p.recipient.String() == id.recipient.String() {
		return p
	}
	return id.key
}

func generateIdentity() (*identity, error) {
	key, err := GenerateKey()
	if err != nil {
		return nil, err
	}
	return &identity{key: key, recipient: key.Recipient()}, nil
}

// wrapKey encrypts the private key to passphrase with age's scrypt recipient, the content of the key file.
// age takes the passphrase as a string, so the copy it makes there is the one the kit cannot overwrite.
func wrapKey(id *identity, passphrase []byte, workFactor int) ([]byte, error) {
	recipient, err := age.NewScryptRecipient(string(passphrase))
	if err != nil {
		return nil, err
	}
	recipient.SetWorkFactor(workFactor)
	secret := keyText(id.own(), true)
	defer clear(secret)
	return encryptTo(secret, recipient)
}

// unwrapKey recovers the identity from the key file and checks that it belongs to the recipient file. The
// age library's own messages are never passed on.
func (v *Vault) unwrapKey(keyData []byte, passphrase []byte, recipientText []byte) (*identity, error) {
	if len(passphrase) == 0 {
		return nil, ErrWrongPassphrase
	}
	scrypt, err := age.NewScryptIdentity(string(passphrase))
	if err != nil {
		return nil, ErrWrongPassphrase
	}
	key, err := openKey(keyData, scrypt, ErrWrongPassphrase)
	if err != nil {
		return nil, err
	}
	id, err := v.bindIdentity(key, recipientText)
	if err != nil {
		return nil, err
	}
	id.hybridKeyFile = key.hybrid()
	return id, nil
}

// openKey decrypts a key file with secret, reports wrong when secret does not open it and returns the key it
// holds.
func openKey(keyData []byte, secret age.Identity, wrong error) (*Key, error) {
	plain, err := decryptFrom(keyData, secret)
	if err != nil {
		if errors.Is(err, age.ErrIncorrectIdentity) {
			return nil, wrong
		}
		return nil, fmt.Errorf("cannot decrypt the vault key: %w", ErrDamaged)
	}
	defer clear(plain)
	return parseKeyText(plain)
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
	text, format := key.text(), x25519KeyFormat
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
	secret := keyText(id.own(), false)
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
	if err != nil || key.previous != nil || key.hybrid() != (format == hybridKeyFormat) {
		return nil, fmt.Errorf("cannot read the vault key: %w", ErrDamaged)
	}
	return key, nil
}

// bindIdentity pairs key with the recipient file and refuses a key that is not the recipient's. While a
// vault moves from its X25519 key X to a hybrid key H, it completes the pair: X leads through the bridge
// file to H, and H leads through the previous key file to X. It reads both files and writes nothing.
func (v *Vault) bindIdentity(key *Key, recipientText []byte) (*identity, error) {
	recipient, err := parseRecipient(recipientText)
	if err != nil {
		return nil, err
	}
	hybrid, earlier := key, key.previous
	if !key.hybrid() {
		hybrid, earlier = nil, key
	}
	if hybrid == nil {
		var confirmed bool
		if hybrid, confirmed, err = v.bridgeKey(earlier); err != nil {
			return nil, err
		}
		// A bridge file alone is an interrupted start, while the recipient is still X's: the move writes the
		// previous key file before it encrypts anything to H.
		if hybrid != nil && !confirmed && earlier.recipient.String() != recipient.String() {
			return nil, fmt.Errorf("%s: %w", v.path(v.opts.Files.Bridge), errBridgeAlone)
		}
	} else if earlier == nil {
		if earlier, err = v.openKeyFile(v.opts.Files.PreviousKey, hybrid, false); err != nil {
			return nil, err
		}
	}
	want := recipient.String()
	switch {
	case hybrid != nil && hybrid.recipient.String() == want:
	case earlier != nil && earlier.recipient.String() == want:
	case hybrid == nil && strings.HasPrefix(want, "age1pq1"):
		return nil, fmt.Errorf("no bridge file %s leads from the X25519 key to the hybrid recipient: %w",
			v.path(v.opts.Files.Bridge), ErrKeyMismatch)
	default:
		return nil, ErrKeyMismatch
	}
	if hybrid == nil {
		return &identity{key: earlier, recipient: recipient}, nil
	}
	return &identity{key: hybrid.withPrevious(earlier), recipient: recipient}, nil
}

// errBridgeAlone reports a bridge file that no previous key file confirms beside a recipient file of the
// hybrid key.
var errBridgeAlone = fmt.Errorf("no previous key file confirms the bridge: %w", ErrDamaged)

// bridgeKey returns the hybrid key the bridge file holds for the X25519 key earlier, or nil without a bridge
// file, and whether the previous key file confirms it. A previous key file that the hybrid key opens must
// hold earlier itself, or it is ErrDamaged; one it does not open belongs to an earlier start and confirms
// nothing. Anyone can encrypt to the earlier recipient, so an unconfirmed bridge file is no proof; the vault
// does not protect against a deliberate attacker with the user's rights.
func (v *Vault) bridgeKey(earlier *Key) (hybrid *Key, confirmed bool, err error) {
	hybrid, err = v.openKeyFile(v.opts.Files.Bridge, earlier, true)
	if err != nil || hybrid == nil {
		return nil, false, err
	}
	back, err := v.openKeyFile(v.opts.Files.PreviousKey, hybrid, false)
	if errors.Is(err, ErrKeyMismatch) {
		return hybrid, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if back == nil {
		return hybrid, false, nil
	}
	if subtle.ConstantTimeCompare([]byte(back.text()), []byte(earlier.text())) != 1 {
		return nil, false, fmt.Errorf("%s does not lead back from %s: %w", v.path(v.opts.Files.PreviousKey),
			v.path(v.opts.Files.Bridge), ErrDamaged)
	}
	return hybrid, true, nil
}

// openKeyFile decrypts the bridge or previous key file name with key and returns the key it holds, which must
// be hybrid or X25519 as asked. A missing file is no key, and one that key does not open is ErrKeyMismatch.
func (v *Vault) openKeyFile(name string, key *Key, hybrid bool) (*Key, error) {
	path := v.path(name)
	data, err := v.readFile(path)
	if err != nil {
		if isNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("cannot read %s: %w", path, err)
	}
	plain, err := decryptFrom(data, key)
	if err != nil {
		if errors.Is(err, age.ErrIncorrectIdentity) {
			return nil, ErrKeyMismatch
		}
		return nil, fmt.Errorf("cannot decrypt %s: %w", path, ErrDamaged)
	}
	defer clear(plain)
	found, err := parseKeyText(plain)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if found.hybrid() != hybrid {
		return nil, fmt.Errorf("%s holds a key of the wrong kind: %w", path, ErrDamaged)
	}
	return found, nil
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
