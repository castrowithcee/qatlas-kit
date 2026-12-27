// Package winname says which names Windows does not allow, on every system: what is written on one device may be
// read on another.
//
// # Always enforced
//
// Problem looks at one element of a path. It refuses the characters Windows reserves, control characters, a dot or
// a space at the end, more than 255 UTF-16 units, text that is no UTF-8 and the names kept for devices, also with an
// ending, as in aux.c.
//
// # Options
//
// The package has no options.
package winname

import (
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// maxLength is the limit of the file systems of Windows in UTF-16 units.
const maxLength = 255

// Problem returns why Windows does not allow name, one element of a path, or an empty text.
func Problem(name string) string {
	switch {
	case !utf8.ValidString(name) || strings.ContainsFunc(name, func(r rune) bool { return r < ' ' || strings.ContainsRune(`<>:"/\|?*`, r) }):
		return `it holds < > : " / \ | ? * or control characters`
	case strings.HasSuffix(name, ".") || strings.HasSuffix(name, " "):
		return "it ends with a dot or a space"
	case len(utf16.Encode([]rune(name))) > maxLength:
		return "it is too long"
	case isDevice(name):
		return "it is kept for a device"
	}
	return ""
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
