package snippetlist

import (
	"regexp"
	"strings"
)

var (
	// secretForms are texts that are a secret by their form alone.
	secretForms = regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----` +
		`|\b(gh[pousr]_[A-Za-z0-9]{30,}|github_pat_[A-Za-z0-9_]{40,}|glpat-[A-Za-z0-9_-]{20,}|xox[abprs]-[A-Za-z0-9-]{10,}` +
		`|sk-[A-Za-z0-9_-]{20,}|AKIA[0-9A-Z]{16}|AIza[0-9A-Za-z_-]{35}|eyJ[A-Za-z0-9_-]{8,}\.eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,})`)
	// secretValues find a value by what stands before it. The value is the last group.
	secretValues = []*regexp.Regexp{
		regexp.MustCompile(`(?i)(?:password|passwd|secret|token|api[_-]?key|access[_-]?key)[A-Za-z0-9_]*["']?(?:[ \t]*=|:[ \t])[ \t]*["']?([^\s"']+)`),
		regexp.MustCompile(`(?i)--?(?:password|passwd|token|secret|api-key|client-secret|access-token)[ \t]+["']?([^\s"'-][^\s"']*)`),
		regexp.MustCompile(`(?i)\b(?:bearer|basic)[ \t]+([A-Za-z0-9._~+/=-]{16,})`),
		regexp.MustCompile(`\b[a-z][a-z0-9+.-]*://[^\s/:@"']*:([^\s/@"']+)@`),
	}
)

// LooksSecret reports whether text seems to hold a password or a token. A value that is only named, such as
// {{password}}, $TOKEN or a path, is none.
func LooksSecret(text string) bool {
	if secretForms.MatchString(text) {
		return true
	}
	for _, re := range secretValues {
		for _, m := range re.FindAllStringSubmatch(text, -1) {
			if value := m[1]; len(value) >= 3 && !strings.ContainsAny(value[:1], "${<*%/~.`\\") {
				return true
			}
		}
	}
	return false
}
