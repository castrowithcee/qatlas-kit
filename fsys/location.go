package fsys

import (
	"context"
	"fmt"
	"path"
	"strings"
)

// Location is a place on a host.
type Location struct {
	// Host is a host name with user and port where needed, as ssh takes it; empty means this device.
	Host string
	// Path may be relative: to the home directory on a host, to the working directory on this device.
	Path string
}

// Local reports whether the place is on this device.
func (l Location) Local() bool { return l.Host == "" }

// String writes the place so that ParseLocation returns it again: "host:path", "[user@host:port]:path", or the
// path alone on this device, with "./" in front where it would read as a host. On Windows a path of this device has the
// form of that system, and a host of one letter stands in brackets, since it would read as a drive.
func (l Location) String() string { return l.format(onWindows) }

func (l Location) format(windows bool) string {
	if windows && l.Host == "" {
		return toWindows(l.Path)
	}
	switch {
	case strings.Contains(l.Host, ":"), windows && isDrive(l.Host+":"):
		return "[" + l.Host + "]:" + l.Path
	case l.Host != "":
		return l.Host + ":" + l.Path
	}
	if host, _ := splitHost(l.Path); host != "" {
		return "./" + l.Path
	}
	return l.Path
}

// ParseLocation reads what String writes. As with scp, a colon before the first slash ends a host, so a local
// name with a colon needs "./" in front. Brackets around the host keep a port or an IPv6 address together.
func ParseLocation(s string) (Location, error) { return parseLocation(s, onWindows) }

func parseLocation(s string, windows bool) (Location, error) {
	host, path := splitHost(s)
	if windows {
		if at := fromWindows(s); at != s || strings.HasPrefix(at, "/") {
			host, path = "", at
		} else if isDrive(host+":") && !strings.HasPrefix(s, "[") {
			return Location{}, fmt.Errorf("%w: %q needs a backslash behind the drive", ErrInvalid, s)
		}
	}
	if host == "" && path == "" {
		return Location{}, fmt.Errorf("%w: empty location", ErrInvalid)
	}
	if strings.ContainsRune(path, 0) {
		return Location{}, fmt.Errorf("%w: %q", ErrInvalid, path)
	}
	if host != "" {
		if err := checkHost(host); err != nil {
			return Location{}, err
		}
	}
	return Location{Host: host, Path: path}, nil
}

// splitHost returns an empty host for a path of this device.
func splitHost(s string) (host, path string) {
	head, _, _ := strings.Cut(s, "/")
	if strings.HasPrefix(head, "[") {
		if i := strings.Index(head, "]:"); i > 1 {
			return s[1:i], s[i+2:]
		}
	}
	if i := strings.IndexByte(head, ':'); i > 0 {
		return s[:i], s[i+1:]
	}
	return "", s
}

// checkHost refuses what a connecting program could take for an option and what no host name holds.
func checkHost(host string) error {
	bad := strings.HasPrefix(host, "-") || strings.ContainsFunc(host, func(r rune) bool {
		return r <= ' ' || r == 0x7f || strings.ContainsRune("[]/", r)
	})
	if bad {
		return fmt.Errorf("%w: host %q (put ./ in front of a local name with a colon)", ErrInvalid, host)
	}
	return nil
}

// ExpandHome is the absolute form of name, which may be relative to home with or without "~".
func ExpandHome(home, name string) string {
	if strings.HasPrefix(name, "/") {
		return path.Clean(name)
	}
	if rest, ok := strings.CutPrefix(name, "~"); ok && (rest == "" || rest[0] == '/') {
		name = rest
	}
	return path.Join(home, name)
}

// Absolute is ExpandHome for the home of the user of files, which it asks for only where name needs it.
func Absolute(ctx context.Context, files FS, name string) (string, error) {
	if files.Can(WindowsNames) {
		name = fromWindows(name) // such as from a file somebody has edited
	}
	if strings.HasPrefix(name, "/") {
		return path.Clean(name), nil
	}
	home, err := files.Home(ctx)
	if err != nil {
		return "", err
	}
	return ExpandHome(home, name), nil
}

// ShortenHome writes the absolute path name with "~" where it is home or lies in it.
func ShortenHome(home, name string) string {
	if home == "" || home == "/" {
		return name
	}
	if rest, ok := strings.CutPrefix(name, strings.TrimSuffix(home, "/")); ok && (rest == "" || rest[0] == '/') {
		return "~" + rest
	}
	return name
}
