package vault

import (
	"errors"
	"fmt"
	"strings"

	"filippo.io/age"
)

const (
	hybridKeyPrefix = "AGE-SECRET-KEY-PQ-1"
	x25519KeyPrefix = "AGE-SECRET-KEY-1"
)

var (
	errKeyText       = errors.New("vault: the text is not a vault key")
	errRecipientText = errors.New("vault: the text is not a vault recipient")
)

// Key is the private key of a vault: a hybrid post-quantum key (ML-KEM-768 with X25519) for every vault
// created by this version, an X25519 key for a vault created by an earlier one. The hybrid key of a vault
// that moves from its X25519 key to a hybrid one carries that earlier key as Previous. It decrypts age files
// as an age.Identity, with its previous key too. Only Text returns its secret; formatting a Key with the fmt
// package shows none of it. The zero Key is no key: GenerateKey and ParseKey return one.
type Key struct {
	identity  age.Identity // *age.HybridIdentity or *age.X25519Identity
	recipient *Recipient
	previous  *Key // an X25519 key without a previous key of its own, or nil
}

// GenerateKey returns a new hybrid key.
func GenerateKey() (*Key, error) { return generateKey(true) }

// generateKey returns a new hybrid key or, for a key that must match an X25519 vault, a new X25519 key.
func generateKey(hybrid bool) (*Key, error) {
	if !hybrid {
		id, err := age.GenerateX25519Identity()
		if err != nil {
			return nil, errors.New("vault: cannot generate a vault key")
		}
		return &Key{identity: id, recipient: &Recipient{id.Recipient()}}, nil
	}
	id, err := age.GenerateHybridIdentity()
	if err != nil {
		return nil, errors.New("vault: cannot generate a vault key")
	}
	return &Key{identity: id, recipient: &Recipient{id.Recipient()}}, nil
}

// ParseKey reads the age text of a key, as Text returns it: AGE-SECRET-KEY-PQ-1 for a hybrid key,
// AGE-SECRET-KEY-1 for an X25519 key, and for a hybrid key with a previous key that key on a second line.
// Its error never quotes text.
func ParseKey(text string) (*Key, error) {
	if first, second, ok := strings.Cut(text, "\n"); ok {
		key, err := parseSingleKey(first)
		if err != nil || !key.hybrid() {
			return nil, errKeyText
		}
		previous, err := parseSingleKey(second)
		if err != nil || previous.hybrid() {
			return nil, errKeyText
		}
		return key.withPrevious(previous), nil
	}
	return parseSingleKey(text)
}

func parseSingleKey(text string) (*Key, error) {
	switch {
	case strings.HasPrefix(text, hybridKeyPrefix):
		if id, err := age.ParseHybridIdentity(text); err == nil {
			return &Key{identity: id, recipient: &Recipient{id.Recipient()}}, nil
		}
	case strings.HasPrefix(text, x25519KeyPrefix):
		if id, err := age.ParseX25519Identity(text); err == nil {
			return &Key{identity: id, recipient: &Recipient{id.Recipient()}}, nil
		}
	}
	return nil, errKeyText
}

// Text returns the age text of the key, which ParseKey reads, followed by the previous key's on a second
// line when the key has one. It is as secret as the vault.
func (k *Key) Text() string {
	if k.previous != nil {
		return k.text() + "\n" + k.previous.text()
	}
	return k.text()
}

// text is the age text of the key alone.
func (k *Key) text() string {
	return k.identity.(fmt.Stringer).String()
}

// Recipient returns the public recipient of the key.
func (k *Key) Recipient() *Recipient { return k.recipient }

// Previous returns the X25519 key the vault had before its hybrid key, for what the application derived from
// that key, or nil when there is none. It is as secret as the vault.
func (k *Key) Previous() *Key { return k.previous }

// Unwrap implements age.Identity. A file the key does not open is tried with its previous key.
func (k *Key) Unwrap(stanzas []*age.Stanza) ([]byte, error) {
	fileKey, err := k.identity.Unwrap(stanzas)
	if errors.Is(err, age.ErrIncorrectIdentity) && k.previous != nil {
		return k.previous.Unwrap(stanzas)
	}
	return fileKey, err
}

func (k *Key) withPrevious(previous *Key) *Key {
	return &Key{identity: k.identity, recipient: k.recipient, previous: previous}
}

func (k *Key) hybrid() bool {
	_, ok := k.identity.(*age.HybridIdentity)
	return ok
}

// Recipient is the public recipient of a vault key. It encrypts age files as an age.Recipient, and a hybrid
// recipient keeps age's refusal to share a file with a classic one.
type Recipient struct {
	recipient age.Recipient // *age.HybridRecipient or *age.X25519Recipient
}

// ParseRecipient reads the age text of a recipient, as String returns it: age1pq1 for a hybrid recipient,
// age1 for an X25519 recipient.
func ParseRecipient(text string) (*Recipient, error) {
	if strings.HasPrefix(text, "age1pq1") {
		if r, err := age.ParseHybridRecipient(text); err == nil {
			return &Recipient{r}, nil
		}
	} else if r, err := age.ParseX25519Recipient(text); err == nil {
		return &Recipient{r}, nil
	}
	return nil, errRecipientText
}

// String returns the age text of the recipient.
func (r *Recipient) String() string {
	return r.recipient.(fmt.Stringer).String()
}

// Wrap implements age.Recipient.
func (r *Recipient) Wrap(fileKey []byte) ([]*age.Stanza, error) {
	stanzas, _, err := r.WrapWithLabels(fileKey)
	return stanzas, err
}

// WrapWithLabels implements age.RecipientWithLabels.
func (r *Recipient) WrapWithLabels(fileKey []byte) ([]*age.Stanza, []string, error) {
	if l, ok := r.recipient.(age.RecipientWithLabels); ok {
		return l.WrapWithLabels(fileKey)
	}
	stanzas, err := r.recipient.Wrap(fileKey)
	return stanzas, nil, err
}
