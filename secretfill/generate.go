package secretfill

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math/big"
)

// Format is the kind of a value.
type Format uint8

// The formats. UUID is a random UUID of version 4.
const (
	Password Format = iota
	Hex
	Base64
	UUID
)

// The length in force where Options.Length is zero, and the bounds of a given one.
const (
	DefaultLength = 32
	MinLength     = 8
	MaxLength     = 1024
)

const (
	alphanumeric = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
	// Nothing Compose, env files, YAML or a shell reads in an unquoted value.
	symbols = "-_.+=^/"
)

// random is a variable for tests only.
var random io.Reader = rand.Reader

// Options says which value Generate makes.
type Options struct {
	Format  Format
	Length  int
	Symbols bool
}

// Generate returns a new random value.
func Generate(o Options) (string, error) {
	if o.Format > UUID {
		return "", fmt.Errorf("secretfill: unknown format %d", o.Format)
	}
	if o.Symbols && o.Format != Password {
		return "", errors.New("secretfill: symbols belong to a password only")
	}
	if o.Format == UUID {
		if o.Length != 0 {
			return "", errors.New("secretfill: a UUID takes no length")
		}
		return uuid()
	}
	n := o.Length
	if n == 0 {
		n = DefaultLength
	}
	if n < MinLength || n > MaxLength {
		return "", fmt.Errorf("secretfill: the length is %d; it must be from %d to %d", n, MinLength, MaxLength)
	}
	if o.Format == Password {
		alphabet := alphanumeric
		if o.Symbols {
			alphabet += symbols
		}
		return password(n, alphabet)
	}
	b, err := randomBytes(n)
	if err != nil {
		return "", err
	}
	if o.Format == Hex {
		return hex.EncodeToString(b), nil
	}
	return base64.StdEncoding.EncodeToString(b), nil
}

func password(n int, alphabet string) (string, error) {
	out := make([]byte, n)
	size := big.NewInt(int64(len(alphabet)))
	for i := range out {
		// Int draws again where a plain remainder would favour the first characters.
		at, err := rand.Int(random, size)
		if err != nil {
			return "", sourceError(err)
		}
		out[i] = alphabet[at.Int64()]
	}
	return string(out), nil
}

func uuid() (string, error) {
	b, err := randomBytes(16)
	if err != nil {
		return "", err
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:]), nil
}

func randomBytes(n int) ([]byte, error) {
	b := make([]byte, n)
	if _, err := io.ReadFull(random, b); err != nil {
		return nil, sourceError(err)
	}
	return b, nil
}

func sourceError(err error) error { return fmt.Errorf("secretfill: reading random data: %w", err) }
