package docker

import "unicode/utf8"

// cutAtRune shortens s to at most limit bytes without splitting a multi-byte character and reports whether
// it cut. s must be valid UTF-8.
func cutAtRune(s string, limit int) (string, bool) {
	if len(s) <= limit {
		return s, false
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut], true
}
