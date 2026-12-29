package fsys

import (
	"path"
	"path/filepath"
	"runtime"
	"strings"
)

// A path on Windows has its drive or network share as the first element: "/C:/Users" is C:\Users, and
// `/\\server\share/x` is \\server\share\x. "/" holds the drives. No name on Windows has a backslash, so the two kinds
// never mix with anything else.

const onWindows = runtime.GOOS == "windows"

// Native writes name, a path that lies on host, as the system of this device does. Only Windows has a form of its own, and
// only for its own paths: ParseLocation and ParsePath read it back.
func Native(host, name string) string {
	if host == "" && onWindows {
		return toWindows(name)
	}
	return name
}

// Typed reads a path on host as a person types it on this device: one of this device as its system writes it, also a
// relative one, and any other as it is.
func Typed(host, s string) string {
	if host != "" || !onWindows {
		return s
	}
	if at := fromWindows(s); strings.HasPrefix(at, "/") {
		return at
	}
	return strings.ReplaceAll(s, `\`, "/")
}

// Separators are the characters that part a path as the system of this device writes it.
func Separators() string {
	if onWindows {
		return `/\`
	}
	return "/"
}

// ParsePath reads a path of this device as its system writes it. Anything else stays as it is.
func ParsePath(s string) string {
	if onWindows {
		return fromWindows(s)
	}
	return s
}

// AbsPath is the path on this device that s names, counted from the working directory.
func AbsPath(s string) (string, error) {
	if onWindows {
		at := fromWindows(s)
		if _, _, ok := Volume(at); ok || at == "/" {
			return path.Clean(at), nil
		}
	}
	at, err := filepath.Abs(s)
	return ParsePath(at), err
}

// Volume splits a path on Windows into the element that names its drive or share and the rest, which is empty or begins
// with a slash. ok is false for any other path.
func Volume(name string) (volume, rest string, ok bool) {
	after, ok := strings.CutPrefix(name, "/")
	if !ok {
		return "", "", false
	}
	volume, rest = cutElement(after)
	return volume, rest, isDrive(volume) || strings.HasPrefix(volume, `\\`) && len(volume) > 2
}

func isDrive(s string) bool { return len(s) == 2 && isLetter(s[0]) && s[1] == ':' }

func isLetter(c byte) bool { return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' }

func toWindows(name string) string {
	if name == "~" || strings.HasPrefix(name, "~/") {
		return strings.ReplaceAll(name, "/", `\`)
	}
	volume, rest, ok := Volume(name)
	if !ok {
		return name
	}
	if rest == "" {
		rest = "/"
	}
	return volume + strings.ReplaceAll(rest, "/", `\`)
}

// fromWindows reads an absolute path with slashes of either kind, also in the long form that begins with \\?\, and one
// that begins with "~". Anything else is returned as it is.
func fromWindows(s string) string {
	t := strings.ReplaceAll(s, `\`, "/")
	if long, ok := strings.CutPrefix(t, "//?/"); ok {
		if at := fromLong(long); at != "" {
			return at
		}
	}
	if strings.HasPrefix(t, "//") {
		if at := fromShare(t[2:]); at != "" {
			return at
		}
		return s
	}
	drive, rest := strings.TrimPrefix(t, "/"), ""
	if len(drive) > 2 {
		drive, rest = drive[:2], drive[2:]
	}
	switch {
	case isDrive(drive) && (rest == "" || rest[0] == '/'):
		return "/" + strings.ToUpper(drive) + rest
	case strings.HasPrefix(t, "~/"), t == "/":
		return t
	}
	return s
}

// fromLong reads what follows \\?\, which is a drive, a share or the name of a volume.
func fromLong(t string) string {
	if share, ok := strings.CutPrefix(t, "UNC/"); ok {
		return fromShare(share)
	}
	volume, rest := cutElement(t)
	if isDrive(volume) {
		return "/" + strings.ToUpper(volume) + rest
	}
	return `/\\?\` + volume + rest
}

// fromShare reads server/share and what follows, or returns "".
func fromShare(t string) string {
	server, rest := cutElement(t)
	if server == "" || server == "." || server == "?" || rest == "" {
		return ""
	}
	share, rest := cutElement(rest[1:])
	if share == "" {
		return ""
	}
	return `/\\` + server + `\` + share + rest
}

// cutElement splits t before its first slash.
func cutElement(t string) (element, rest string) {
	if i := strings.IndexByte(t, '/'); i >= 0 {
		return t[:i], t[i:]
	}
	return t, ""
}
