package fsys

import (
	"errors"
	"path"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// The reasons why Windows does not allow a name; CheckName gives them with ErrInvalid.
var (
	ErrNameDevice    = errors.New("Windows keeps this name for a device")
	ErrNameEnd       = errors.New("on Windows a name must not end with a dot or a space")
	ErrNameCharacter = errors.New(`on Windows a name must not hold < > : " / \ | ? * or control characters`)
	ErrNameLength    = errors.New("the name is too long for Windows")
)

// CheckName returns why files cannot make an entry with the path name, for what would otherwise notice it late, such
// as a copy after it has read the content. It looks at the last element alone.
func CheckName(files FS, op Op, name string) error {
	if !files.Can(WindowsNames) {
		return nil
	}
	if err := WindowsName(path.Base(name)); err != nil {
		return &Error{Op: op, Path: name, Kind: ErrInvalid, Err: err}
	}
	return nil
}

// maxWindowsName is the limit of the file systems of Windows in UTF-16 units.
const maxWindowsName = 255

// WindowsName returns why Windows does not allow name for an entry, or nil.
func WindowsName(name string) error {
	if !utf8.ValidString(name) || strings.ContainsFunc(name, func(r rune) bool { return r < ' ' || strings.ContainsRune(`<>:"/\|?*`, r) }) {
		return ErrNameCharacter
	}
	if strings.HasSuffix(name, ".") || strings.HasSuffix(name, " ") {
		return ErrNameEnd
	}
	if len(utf16.Encode([]rune(name))) > maxWindowsName {
		return ErrNameLength
	}
	// An ending does not make it another name.
	stem, _, _ := strings.Cut(name, ".")
	stem = strings.ToUpper(strings.TrimRight(stem, " "))
	switch stem {
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
		return ErrNameDevice
	}
	if port, ok := strings.CutPrefix(stem, "COM"); ok && isPort(port) {
		return ErrNameDevice
	}
	if port, ok := strings.CutPrefix(stem, "LPT"); ok && isPort(port) {
		return ErrNameDevice
	}
	return nil
}

// isPort also knows the raised digits, which Windows takes for the same ports.
func isPort(s string) bool {
	return utf8.RuneCountInString(s) == 1 && strings.Contains("123456789¹²³", s)
}

// NotOnWindows is the failure of a call that a way cannot do on Windows yet.
func NotOnWindows(op Op, name string) error {
	return &Error{Op: op, Path: name, Kind: ErrUnsupported, Err: ErrNotOnWindows}
}
