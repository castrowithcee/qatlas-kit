package snippetsync

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"strings"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-kit/configfile"
)

var (
	// ErrNoKey means that the source has no deploy key on this device.
	ErrNoKey = errors.New("the source has no deploy key on this device")
	// ErrKeyExists means that the source has a deploy key already. RemoveKey takes it away.
	ErrKeyExists = errors.New("the source has a deploy key on this device already")
)

const (
	keyPrefix = "key-"
	// keyComment stands behind each public key. It tells nothing of the account or the computer.
	keyComment = "snippets"
)

// keyPath is the file with the private key of a source. Two names that differ only in capital letters are the same.
func (f *Folder) keyPath(name string) string { return f.localPath(keyPrefix + strings.ToLower(name)) }

// MakeKey makes a deploy key for the source called name, and returns the public one in the form in which a person gives
// it to the server. The private one never leaves this device. The source must be in the list, and needs no address yet. A
// key that is there stays, and the error is an ErrKeyExists.
func (f *Folder) MakeKey(name string) (string, error) {
	if err := CheckName(name); err != nil {
		return "", err
	}
	entries, err := f.Load()
	if err != nil {
		return "", err
	}
	if find(entries, name) < 0 {
		return "", fmt.Errorf("%w: %q", ErrUnknown, name)
	}
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", err
	}
	defer clear(private)
	block, err := ssh.MarshalPrivateKey(private, keyComment)
	if err != nil {
		return "", err
	}
	defer clear(block.Bytes)
	data := pem.EncodeToMemory(block)
	defer clear(data)
	if err := f.makeLocal(); err != nil {
		return "", err
	}
	err = configfile.WriteNewPrivateFile(f.keyPath(name), data)
	if errors.Is(err, os.ErrExist) {
		return "", ErrKeyExists
	}
	if err != nil {
		return "", err
	}
	return publicKey(private)
}

// PublicKey returns the public part of the deploy key of the source called name, as MakeKey did. Without one the error
// is an ErrNoKey.
func (f *Folder) PublicKey(name string) (string, error) {
	if err := CheckName(name); err != nil {
		return "", err
	}
	data, err := os.ReadFile(f.keyPath(name))
	if errors.Is(err, os.ErrNotExist) {
		return "", ErrNoKey
	}
	if err != nil {
		return "", err
	}
	defer clear(data)
	raw, err := ssh.ParseRawPrivateKey(data)
	private, ok := raw.(*ed25519.PrivateKey)
	if err != nil || !ok {
		return "", errors.New("the file with the deploy key is damaged")
	}
	defer clear(*private)
	return publicKey(*private)
}

func publicKey(private ed25519.PrivateKey) (string, error) {
	public, err := ssh.NewPublicKey(private.Public())
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(public))) + " " + keyComment, nil
}

// RemoveKey deletes the deploy key of the source called name from this device, also if the list does not have the source
// any more. Without one the error is an ErrNoKey. The server knows the public part until the person takes it away there.
func (f *Folder) RemoveKey(name string) error {
	if err := CheckName(name); err != nil {
		return err
	}
	err := removeFile(f.keyPath(name))
	if errors.Is(err, os.ErrNotExist) {
		return ErrNoKey
	}
	return err
}

// Keys returns the names of the sources that have a deploy key on this device. One that the list does not have any more
// comes in small letters.
func (f *Folder) Keys() ([]string, error) {
	entries, err := f.Load()
	if err != nil {
		return nil, err
	}
	found, err := f.localNames(keyPrefix)
	var names []string
	for _, name := range found {
		if at := find(entries, name); at >= 0 {
			name = entries[at].Name
		}
		if CheckName(name) == nil {
			names = append(names, name)
		}
	}
	return names, err
}

// hasKey reports whether there is a deploy key. One that cannot be read counts, and ssh tells why.
func (r *repo) hasKey() bool {
	if r.keyFile == "" {
		return false
	}
	_, err := os.Lstat(r.keyFile)
	return !errors.Is(err, os.ErrNotExist)
}
