package git

import (
	"errors"
	"net/url"
	"path"
	"regexp"
	"strings"
	"unicode"
)

// Source is a checked address to clone from.
type Source struct {
	// URL is what git gets and keeps. It never holds a password.
	URL string
	// Name is the name git would give the folder, empty where the address tells none that can be used.
	Name string
	// Login says that an https address named who logs in. URL lacks that.
	Login bool
}

// The reasons ParseSource refuses an address.
var (
	// ErrSource is a form this package does not clone from. Some forms of git start programs.
	ErrSource = errors.New("the address must begin with https:// or ssh://, or read user@host:path")
	// ErrSourceExtra is an address with a query or a fragment.
	ErrSourceExtra = errors.New("the address must not hold ? or #")
	// ErrSourcePassword is an address with a password, which would end up in lists of processes and in the clone.
	ErrSourcePassword = errors.New("the address must not hold a password")
)

// shortForm is user@host:path, with an IPv6 address in brackets. Nothing in it can pass for an option.
var shortForm = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._+-]*@(\[[0-9A-Fa-f:.]+\]|[A-Za-z0-9_][A-Za-z0-9._-]*):([^-:].*)$`)

// hostName is the host of a URL, without its port.
var hostName = regexp.MustCompile(`^([A-Za-z0-9_][A-Za-z0-9._-]*|[0-9A-Fa-f:.]+)$`)

// ParseSource checks an address a person typed: https, ssh or the short form user@host:path. The errors never repeat
// it, since it may hold a password.
func ParseSource(typed string) (Source, error) {
	typed = strings.TrimSpace(typed)
	if strings.ContainsFunc(typed, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) }) {
		return Source{}, ErrSource
	}
	if m := shortForm.FindStringSubmatch(typed); m != nil && !strings.Contains(typed, "://") {
		return named(Source{URL: typed}, m[2])
	}
	u, err := url.Parse(typed)
	if err != nil || u.Opaque != "" || u.Scheme != "https" && u.Scheme != "ssh" || !hostName.MatchString(u.Hostname()) {
		return Source{}, ErrSource
	}
	if u.RawQuery != "" || u.ForceQuery || strings.Contains(typed, "#") {
		return Source{}, ErrSourceExtra
	}
	if _, has := u.User.Password(); has {
		return Source{}, ErrSourcePassword
	}
	s := Source{}
	switch {
	case u.Scheme == "https":
		// A name alone may be a token, so git does not get it either.
		s.Login, u.User = u.User != nil, nil
	case u.User != nil && !shortForm.MatchString(u.User.Username()+"@host:path"):
		return Source{}, ErrSource
	}
	s.URL = u.String()
	return named(s, u.EscapedPath())
}

// named finds the name for the folder in the path of the repository.
func named(s Source, at string) (Source, error) {
	at = strings.TrimSuffix(strings.TrimRight(at, "/"), "/.git")
	s.Name = strings.TrimSuffix(path.Base(at), ".git")
	if strings.Trim(at, "/") == "" {
		return Source{}, ErrSource
	}
	if s.Name == "." || s.Name == ".." || s.Name == "/" || s.Name == "~" {
		s.Name = ""
	}
	return s, nil
}
