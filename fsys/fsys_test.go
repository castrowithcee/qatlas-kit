package fsys

import (
	"errors"
	"io"
	"strings"
	"testing"
	"time"
)

func TestParseLocation(t *testing.T) {
	cases := []struct{ in, host, path string }{
		{"/etc/hosts", "", "/etc/hosts"},
		{"notes.txt", "", "notes.txt"},
		{"web:/etc/hosts", "web", "/etc/hosts"},
		{"web:", "web", ""},
		{"web:logs", "web", "logs"},
		{"me@web:/a:b", "me@web", "/a:b"},
		{"[me@web:2222]:/srv", "me@web:2222", "/srv"},
		{"[::1]:/srv", "::1", "/srv"},
		{"[web]:/srv", "web", "/srv"},
		{"./a:b", "", "./a:b"},
		{"/a:b/c", "", "/a:b/c"},
		{"dir/a:b", "", "dir/a:b"},
		{":x", "", ":x"},
		{"[x]", "", "[x]"},
		{"web:/a\xff\nb", "web", "/a\xff\nb"},
	}
	for _, c := range cases {
		got, err := ParseLocation(c.in)
		if err != nil || got != (Location{Host: c.host, Path: c.path}) {
			t.Errorf("ParseLocation(%q) = %+v, %v", c.in, got, err)
			continue
		}
		if again, err := ParseLocation(got.String()); err != nil || again != got {
			t.Errorf("%q does not survive String %q: %+v, %v", c.in, got.String(), again, err)
		}
	}
	for _, in := range []string{"", "-oProxyCommand=x:/a", "a b:/c", "a\nb:/c", "[-x]:/a", "[]a:b", "/a\x00b"} {
		if got, err := ParseLocation(in); !errors.Is(err, ErrInvalid) {
			t.Errorf("ParseLocation(%q) = %+v, %v, want ErrInvalid", in, got, err)
		}
	}
}

func TestLocalPathNeverReadsAsHost(t *testing.T) {
	for _, path := range []string{"a:b", "[a]:b", "-x:y", "a b:c", "[a:b", "a", "a/b:c"} {
		// Windows allows no colon in a name.
		s := Location{Path: path}.format(false)
		got, err := parseLocation(s, false)
		if err != nil || !got.Local() || strings.TrimPrefix(got.Path, "./") != path {
			t.Errorf("%q written as %q reads as %+v, %v", path, s, got, err)
		}
	}
}

func TestVersionSame(t *testing.T) {
	at := time.Unix(1000, 500)
	v := Version{Size: 3, ModTime: at}
	cases := []struct {
		o    Version
		want bool
	}{
		{v, true},
		{Version{3, time.Unix(1000, 0)}, true},
		{Version{3, time.Unix(1001, 0)}, false},
		{Version{3, time.Unix(1000, 501)}, false},
		{Version{4, at}, false},
	}
	for _, c := range cases {
		if v.Same(c.o) != c.want || c.o.Same(v) != c.want {
			t.Errorf("%v and %v: want same = %v", v, c.o, c.want)
		}
	}
}

func TestError(t *testing.T) {
	err := error(&Error{Op: OpReplace, Path: "/a\x1b[2J", Kind: ErrNoSpace, Incomplete: true, Err: io.ErrShortWrite})
	for _, want := range []error{ErrNoSpace, ErrIncomplete, io.ErrShortWrite} {
		if !errors.Is(err, want) {
			t.Errorf("%v is not %v", err, want)
		}
	}
	if errors.Is(err, ErrChanged) {
		t.Errorf("%v is ErrChanged", err)
	}
	if want := `replace "/a\x1b[2J": no space left: short write (content incomplete)`; err.Error() != want {
		t.Errorf("text %s, want %s", err, want)
	}
	same := &Error{Op: OpOpen, Path: "/a", Kind: ErrPermission, Err: errors.New("permission denied")}
	if want := `open "/a": permission denied`; same.Error() != want {
		t.Errorf("text %s, want %s", same, want)
	}
}
