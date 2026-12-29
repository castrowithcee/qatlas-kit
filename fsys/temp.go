package fsys

import (
	"crypto/rand"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// TempPrefix begins the name of the intermediate file a way fills before a new file appears under its own name. It
// lies in the folder of that file, and a random part and ".tmp" follow the prefix. The zero value is ".tmp-". Any
// other value begins with a dot, so that the file stays hidden, and holds no "/", "\", control character or invalid
// UTF-8, and on a host with WindowsNames nothing Windows refuses in a name.
type TempPrefix string

const defaultTempPrefix = ".tmp-"

// Check returns ErrInvalid for a prefix no way takes. windowsNames is true for a host with WindowsNames.
func (p TempPrefix) Check(windowsNames bool) error {
	_, err := p.Name(windowsNames)
	return err
}

// Name is a new name for an intermediate file, or the error of Check. It is for the implementations.
func (p TempPrefix) Name(windowsNames bool) (string, error) {
	prefix := string(p)
	if prefix == "" {
		prefix = defaultTempPrefix
	}
	bad := !strings.HasPrefix(prefix, ".") || !utf8.ValidString(prefix) ||
		strings.ContainsFunc(prefix, func(r rune) bool { return r == '/' || r == '\\' || unicode.IsControl(r) })
	if bad {
		return "", fmt.Errorf("%w: temporary file prefix %q", ErrInvalid, prefix)
	}
	name := prefix + rand.Text() + ".tmp"
	if windowsNames {
		if err := WindowsName(name); err != nil {
			return "", fmt.Errorf("%w: temporary file prefix %q: %w", ErrInvalid, prefix, err)
		}
	}
	return name, nil
}
