package preview

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"slices"
)

const maxKeys = 64

// newSecret returns at least 128 random bits as text that is safe in a URL and a cookie.
func newSecret() string { return rand.Text() }

// keys are the digests of the unused one-time keys, oldest first. The caller locks.
type keys [][sha256.Size]byte

func (k *keys) add(key string) {
	if len(*k) == maxKeys {
		*k = slices.Delete(*k, 0, 1)
	}
	*k = append(*k, sha256.Sum256([]byte(key)))
}

// check reports whether key is unused and, with use, takes it away. It compares every digest, so the time
// does not tell which one matched.
func (k *keys) check(key string, use bool) bool {
	digest := sha256.Sum256([]byte(key))
	found := -1
	for i := range *k {
		found = subtle.ConstantTimeSelect(subtle.ConstantTimeCompare(digest[:], (*k)[i][:]), i, found)
	}
	if found >= 0 && use {
		*k = slices.Delete(*k, found, found+1)
	}
	return found >= 0
}
