package snippetsync

import (
	"errors"
	"net/url"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ErrCredentials means that an address holds a user name for https, a password or a query. They would be stored and
// shown, and the login of Git takes care of them.
var ErrCredentials = errors.New("the address must not hold a login: the login of Git is used")

const maxAddress = 2048

var (
	hostName = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9._-]*|\[[0-9A-Fa-f:.]+\])$`)
	userName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._+-]*$`)
	// helperForm is the address of a program that Git would start, such as ext::command.
	helperForm = regexp.MustCompile(`^[^@/\[]*::`)
	scpForm    = regexp.MustCompile(`^([^@:/\\]*@)?([^@:/\\\[\]]+|\[[^\]/\\]*\]):(.*)$`)
)

// CheckAddress returns why Git may not get address, or nil. Allowed are https://host/path, ssh://user@host/path,
// user@host:path and an absolute path on this device. No error repeats the address, as it may hold a password.
func CheckAddress(address string) error { return checkAddress(address, runtime.GOOS) }

func checkAddress(address, system string) error {
	scheme, _, isURL := strings.Cut(address, "://")
	switch {
	case address == "":
		return errors.New("the address is empty")
	case len(address) > maxAddress:
		return errors.New("the address is too long")
	case hasControl(address):
		return errors.New("the address holds control characters")
	case strings.HasPrefix(address, "-"):
		return errors.New("the address begins with -, so Git would take it for an option")
	case isAbsolute(address, system):
		return nil
	case isURL && (scheme == "https" || scheme == "ssh"):
		return checkURL(address)
	case isURL || helperForm.MatchString(address):
		return errors.New("only https and ssh are allowed")
	}
	m := scpForm.FindStringSubmatch(address)
	if m == nil || system == "windows" && len(m[2]) == 1 { // C:name is a path there, and no absolute one
		return errors.New("the address must be https://host/path, ssh://user@host/path, user@host:path or an absolute path")
	}
	user, host, path := m[1], m[2], m[3]
	switch {
	case user == "" && strings.Contains(path, "@"):
		return ErrCredentials // user:password@host:path
	case user != "" && !userName.MatchString(strings.TrimSuffix(user, "@")):
		return errors.New("the user in the address is not allowed")
	}
	return checkPlace(host, path)
}

// isAbsolute reports whether address is a path on this device. A path that begins with two slashes may name another
// computer.
func isAbsolute(address, system string) bool {
	if system == "windows" {
		return len(address) > 3 && address[1] == ':' && (address[2] == '\\' || address[2] == '/') &&
			unicode.IsLetter(rune(address[0]))
	}
	return filepath.IsAbs(address) && !strings.HasPrefix(address, "//")
}

func checkURL(address string) error {
	u, err := url.Parse(address)
	if err != nil {
		return errors.New("the address is no valid URL") // err repeats it
	}
	_, password := u.User.Password()
	switch {
	case password, u.Scheme == "https" && u.User != nil, u.RawQuery != "", u.ForceQuery, u.Fragment != "", strings.HasSuffix(address, "#"):
		return ErrCredentials
	case u.User != nil && !userName.MatchString(u.User.Username()):
		return errors.New("the user in the address is not allowed")
	case hasControl(u.Path):
		return errors.New("the address holds control characters")
	}
	host := u.Hostname()
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	return checkPlace(host, strings.TrimLeft(u.Path, "/"))
}

func checkPlace(host, path string) error {
	switch {
	case !hostName.MatchString(host):
		return errors.New("the host in the address is not allowed")
	case path == "":
		return errors.New("the address names no repository")
	case strings.HasPrefix(path, "-"):
		return errors.New("the path in the address begins with -, so a program could take it for an option")
	}
	return nil
}

func hasControl(s string) bool { return strings.ContainsFunc(s, unsafeRune) || !utf8.ValidString(s) }

// unsafeRune also finds the characters that change the direction or hide text, so an address looks like what it is.
func unsafeRune(r rune) bool {
	return unicode.IsControl(r) || unicode.In(r, unicode.Zl, unicode.Zp, unicode.Cf)
}

var (
	loginInURL = regexp.MustCompile(`([A-Za-z][A-Za-z0-9+.-]*://)[^/\s]*@`)
	queryInURL = regexp.MustCompile(`([A-Za-z][A-Za-z0-9+.-]*://[^\s?#'"]*)[?#][^\s'"]*`)
)

// clean returns a text of Git or of a file for a person to read: line breaks stay, other control characters go, and
// addresses lose their login and their query.
func clean(text string) string {
	text = strings.Map(func(r rune) rune {
		switch {
		case r == '\n':
			return r
		case r == '\t':
			return ' '
		case unsafeRune(r):
			return -1
		}
		return r
	}, strings.ToValidUTF8(text, "\uFFFD"))
	text = loginInURL.ReplaceAllString(text, "$1")
	return strings.TrimSpace(queryInURL.ReplaceAllString(text, "$1"))
}
