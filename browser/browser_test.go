package browser

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// environment returns a Getenv in which exactly the variables of names are set.
func environment(names string) func(string) string {
	return func(name string) string {
		if slices.Contains(strings.Fields(names), name) {
			return "x"
		}
		return ""
	}
}

func TestOpenStartsOnlyWebAddresses(t *testing.T) {
	open := func(address string) (started []string, err error) {
		err = Open(address, Options{
			Getenv: environment("DISPLAY"),
			Start:  func(address string) error { started = append(started, address); return nil },
		})
		return started, err
	}
	const site = "https://example.invalid/"
	for _, address := range []string{
		site + "a?b=c&d=%20#e", "http://127.0.0.1:8080/", "http://[::1]:8080/", site + "ü",
		site + strings.Repeat("a", maxAddress-len(site)),
	} {
		if started, err := open(address); err != nil || !slices.Equal(started, []string{address}) {
			t.Errorf("Open(%q) = %v and started %q", address, err, started)
		}
	}
	for _, address := range []string{
		"", "-h", "--help", "file:///etc/passwd", "javascript:alert(1)", "HTTPS://example.invalid", "https://",
		"https:///path", "https://:443/", "https:example.invalid", " " + site, site + "a b", site + "\u00a0",
		site + "\x1b]52", site + "\n", site + "\x00", site + "\u202e", site + "\u200b", site + "\u3164", site + "\xff",
		site + strings.Repeat("a", maxAddress-len(site)+1),
	} {
		if started, err := open(address); !errors.Is(err, ErrAddress) || started != nil {
			t.Errorf("Open(%q) = %v and started %q, want ErrAddress and nothing", address, err, started)
		}
	}
}

func TestOpenWithoutABrowserInSight(t *testing.T) {
	opts := Options{
		Getenv: environment("SSH_TTY"),
		Start:  func(string) error { t.Error("Open started a browser nobody sees"); return nil },
	}
	if err := Open("https://example.invalid/", opts); !errors.Is(err, ErrNoBrowser) {
		t.Errorf("Open() error = %v, want ErrNoBrowser", err)
	}
	if err := Reachable(opts); !errors.Is(err, ErrNoBrowser) {
		t.Errorf("Reachable() error = %v, want ErrNoBrowser", err)
	}
	if err := Reachable(Options{Getenv: environment("SSH_TTY DISPLAY")}); err != nil {
		t.Errorf("Reachable() with a forwarded display error = %v", err)
	}
}

func TestReachable(t *testing.T) {
	for _, tt := range []struct {
		goos, env string
		want      bool
	}{
		{"linux", "", false},
		{"linux", "DISPLAY", true},
		{"linux", "WAYLAND_DISPLAY", true},
		{"linux", "SSH_TTY", false},
		{"linux", "SSH_CONNECTION WAYLAND_DISPLAY", true},
		{"darwin", "", true},
		{"darwin", "SSH_CONNECTION", false},
		{"darwin", "SSH_CONNECTION DISPLAY", true},
		{"windows", "", true},
		{"windows", "SSH_CONNECTION", false},
		{"windows", "SSH_TTY DISPLAY", true},
	} {
		if got := reachable(tt.goos, environment(tt.env)); got != tt.want {
			t.Errorf("reachable(%s, %q) = %t, want %t", tt.goos, tt.env, got, tt.want)
		}
	}
}
