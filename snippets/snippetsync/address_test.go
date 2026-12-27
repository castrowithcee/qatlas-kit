package snippetsync

import (
	"errors"
	"strings"
	"testing"
)

func TestCheckAddress(t *testing.T) {
	for _, address := range []string{
		"https://example.com/a/b.git", "https://example.com:8443/a b", "https://[2001:db8::1]/a",
		"ssh://git@example.com/a.git", "ssh://git@example.com:2222/~/a", "ssh://example.com/a",
		"git@example.com:a/b.git", "example.com:a", "work:a/b.git", "git@[::1]:a", "/srv/a.git",
	} {
		if err := checkAddress(address, "linux"); err != nil {
			t.Errorf("%q: %v", address, err)
		}
	}
	for _, address := range []string{
		"", " ", "a", "./a", "../a", "a/b:c", "//host/share", "-oProxyCommand=x", "--upload-pack=x", "-a@example.com:b",
		"http://example.com/a", "git://example.com/a", "file:///srv/a", "HTTPS://example.com/a", "ftp://example.com/a",
		"ext::sh -c x", "fd::17/a", "https::a", "://example.com/a",
		"https:///a", "https://example.com", "https://example.com/", "ssh://example.com",
		"ssh://-oProxyCommand=x/a", "ssh://%2doProxyCommand=x@example.com/a", "ssh://git@example.com/-a", "ssh://a b@example.com/a",
		"-x:a", "git@-x:a", "git@example.com:-a", "git@example.com:", "@example.com:a", "https://example.com/%0ahost=x",
		"https://example.com/a\nb", "https://example.com/a\x1b[31m", "https://example.com/\u202ea", "https://example.com/\xff",
		"https://example.com/" + strings.Repeat("a", maxAddress),
	} {
		if checkAddress(address, "linux") == nil {
			t.Errorf("%q is allowed", address)
		}
	}
	for address, allowed := range map[string]bool{
		`C:\a\b.git`: true, "c:/a": true, `C:a`: false, `\\host\share`: false, "//host/share": false, "/a": false, "git@example.com:a": true,
	} {
		if err := checkAddress(address, "windows"); (err == nil) != allowed {
			t.Errorf("%q on Windows: %v", address, err)
		}
	}
}

func TestNoErrorRepeatsALogin(t *testing.T) {
	for _, address := range []string{
		"https://hunter2@example.com/a", "https://user:hunter2@example.com/a", "ssh://git:hunter2@example.com/a",
		"https://example.com/a?token=hunter2", "https://example.com/a#hunter2", "user:hunter2@example.com:a",
	} {
		err := CheckAddress(address)
		if !errors.Is(err, ErrCredentials) || strings.Contains(err.Error(), "hunter2") {
			t.Errorf("%q: %v", address, err)
		}
	}
	for _, address := range []string{"https://user:hunter2@exa mple.com/%zz", "ext::hunter2", "http://user:hunter2@example.com/"} {
		if err := CheckAddress(address); err == nil || strings.Contains(err.Error(), "hunter2") {
			t.Errorf("%q: %v", address, err)
		}
	}
}

func TestClean(t *testing.T) {
	for text, want := range map[string]string{
		"fatal: unable to access 'https://user:hunter2@example.com/a?token=hunter2': no\n": "fatal: unable to access 'https://example.com/a': no",
		"https://hun\x00ter2@example.com/a ssh://git:p@ss@example.com/a":                   "https://example.com/a ssh://example.com/a",
		"a\x1b[2Jb\r\nc\td\u202ee\xff":                                                     "a[2Jb\nc de\uFFFD",
	} {
		if got := clean(text); got != want {
			t.Errorf("%q gives %q, not %q", text, got, want)
		}
	}
}
