package archive

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// ErrName is the reason for an entry with a name that Windows does not allow or takes for something else.
var ErrName = errors.New("Windows does not allow the name")

// maxWindowsName is the limit of the file systems of Windows in UTF-16 units.
const maxWindowsName = 255

// windowsName returns why Windows does not allow name, one element of a path, for an entry.
func windowsName(name string) error {
	why := ""
	switch {
	case !utf8.ValidString(name) || strings.ContainsFunc(name, func(r rune) bool { return r < ' ' || strings.ContainsRune(`<>:"/\|?*`, r) }):
		why = `it holds < > : " / \ | ? * or control characters`
	case strings.HasSuffix(name, ".") || strings.HasSuffix(name, " "):
		why = "it ends with a dot or a space"
	case len(utf16.Encode([]rune(name))) > maxWindowsName:
		why = "it is too long"
	case isDevice(name):
		why = "it is kept for a device"
	default:
		return nil
	}
	return fmt.Errorf("%w: %s", ErrName, why)
}

func isDevice(name string) bool {
	// An ending does not make it another name.
	stem, _, _ := strings.Cut(name, ".")
	stem = strings.ToUpper(strings.TrimRight(stem, " "))
	switch stem {
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
		return true
	}
	for _, kind := range []string{"COM", "LPT"} {
		// Windows takes the raised digits for the same ports.
		port, ok := strings.CutPrefix(stem, kind)
		if ok && utf8.RuneCountInString(port) == 1 && strings.Contains("123456789¹²³", port) {
			return true
		}
	}
	return false
}
