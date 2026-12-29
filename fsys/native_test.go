package fsys

import (
	"errors"
	"strings"
	"testing"
)

func TestPathsOfWindows(t *testing.T) {
	for typed, want := range map[string]string{
		`C:\Users\me`: "/C:/Users/me", "c:/Users/me": "/C:/Users/me", "C:": "/C:", `C:\`: "/C:/", "/c:/Users": "/C:/Users", "/d:": "/D:",
		`\\server\share`: `/\\server\share`, `\\server\share\a\b`: `/\\server\share/a/b`, "//server/share/a": `/\\server\share/a`,
		`\\?\C:\long`: "/C:/long", `\\?\UNC\server\share\a`: `/\\server\share/a`, `\\?\Volume{1-2}\a`: `/\\?\Volume{1-2}/a`,
		`~\a\b`: "~/a/b", "/": "/", `\`: "/",
		// None of these names a place by itself.
		"C:file": "C:file", `\\server`: `\\server`, `\\.\pipe\x`: `\\.\pipe\x`, `a\b`: `a\b`, "web1:/srv": "web1:/srv", "": "",
	} {
		got := fromWindows(typed)
		if got != want {
			t.Errorf("%q is %q, want %q", typed, got, want)
		}
		if again := fromWindows(got); strings.HasPrefix(got, "/") && again != got {
			t.Errorf("%q became %q when read again", got, again)
		}
	}
	for path, want := range map[string]string{
		"/C:": `C:\`, "/C:/": `C:\`, "/C:/Users/me": `C:\Users\me`, "/C:/pack.zip/": `C:\pack.zip\`, `/\\server\share`: `\\server\share\`,
		`/\\server\share/a`: `\\server\share\a`, "~/a/b": `~\a\b`, "~": "~", "/": "/", "/home/me": "/home/me", "a/b": "a/b",
	} {
		if got := toWindows(path); got != want {
			t.Errorf("%q shows as %q, want %q", path, got, want)
		}
	}
}

func TestTypedPathOfAnotherHost(t *testing.T) {
	for _, typed := range []string{`a\b`, `C:\x`, "/srv"} {
		if got := Typed("web1", typed); got != typed {
			t.Errorf("%q on another host became %q", typed, got)
		}
	}
}

func TestLocationsOnWindows(t *testing.T) {
	for typed, want := range map[string]Location{
		`C:\Users`: {Path: "/C:/Users"}, "C:": {Path: "/C:"}, "d:/x": {Path: "/D:/x"}, "web1:/srv": {Host: "web1", Path: "/srv"},
		"[c]:/srv": {Host: "c", Path: "/srv"}, `\\server\share\a`: {Path: `/\\server\share/a`}, "work": {Path: "work"},
	} {
		got, err := parseLocation(typed, true)
		if err != nil || got != want {
			t.Errorf("%q is %+v, %v, want %+v", typed, got, err, want)
		}
		if again, err := parseLocation(got.format(true), true); err != nil || strings.TrimSuffix(again.Path, "/") != strings.TrimSuffix(want.Path, "/") || again.Host != want.Host {
			t.Errorf("%q became %+v, %v", got.format(true), again, err)
		}
	}
	if _, err := parseLocation("C:file", true); !errors.Is(err, ErrInvalid) {
		t.Errorf("error %v", err)
	}
	// Elsewhere such a name is a host, as with scp.
	if got, err := parseLocation("C:/Users", false); err != nil || got.Host != "C" {
		t.Errorf("%+v, %v", got, err)
	}
}

func TestNamesOnWindows(t *testing.T) {
	for name, want := range map[string]error{
		"notes.txt": nil, ".profile": nil, " x": nil, "console": nil, "COM10": nil, "com": nil, "größe": nil, strings.Repeat("ö", 255): nil,
		"CON": ErrNameDevice, "con.tar.gz": ErrNameDevice, "NUL .txt": ErrNameDevice, "LPT³": ErrNameDevice, "com0": nil,
		"a.": ErrNameEnd, "a ": ErrNameEnd, "a:b": ErrNameCharacter, "a\tb": ErrNameCharacter, `a"b`: ErrNameCharacter,
		strings.Repeat("ö", 256): ErrNameLength,
	} {
		if got := WindowsName(name); !errors.Is(got, want) || want == nil && got != nil {
			t.Errorf("%q: %v, want %v", name, got, want)
		}
	}
}
