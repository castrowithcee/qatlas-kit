package browser

import (
	"errors"
	"net/url"
	"os"
	"runtime"
	"strings"
	"unicode"
	"unicode/utf8"
)

// maxAddress is far more than browsers take.
const maxAddress = 8 << 10

var (
	// ErrAddress reports an address that is no web address or holds characters it may not. It does not repeat
	// the address, which is untrusted.
	ErrAddress = errors.New("not a web address that may be opened")
	// ErrNoBrowser reports that no browser can be shown to the person.
	ErrNoBrowser = errors.New("no browser to open the address with")
)

// Options replaces what Open and Reachable use of the system. The zero value uses the system itself.
type Options struct {
	Getenv func(string) string
	Start  func(address string) error
}

// Open shows address in the person's browser and does not wait for it.
func Open(address string, opts Options) error {
	if err := Check(address); err != nil {
		return err
	}
	if err := Reachable(opts); err != nil {
		return err
	}
	if opts.Start != nil {
		return opts.Start(address)
	}
	return start(address)
}

// Check returns ErrAddress unless Open may open address.
func Check(address string) error {
	if len(address) > maxAddress || !utf8.ValidString(address) || strings.ContainsFunc(address, hidden) ||
		!strings.HasPrefix(address, "http://") && !strings.HasPrefix(address, "https://") {
		return ErrAddress
	}
	if u, err := url.Parse(address); err != nil || u.Hostname() == "" {
		return ErrAddress
	}
	return nil
}

func hidden(r rune) bool {
	return !unicode.IsGraphic(r) || unicode.IsSpace(r) ||
		unicode.In(r, unicode.Other_Default_Ignorable_Code_Point, unicode.Variation_Selector)
}

// Reachable returns ErrNoBrowser when nobody would see a browser started here. It starts nothing.
func Reachable(opts Options) error {
	getenv := opts.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	if !reachable(runtime.GOOS, getenv) {
		return ErrNoBrowser
	}
	return nil
}

func reachable(goos string, getenv func(string) string) bool {
	if getenv("DISPLAY") != "" || getenv("WAYLAND_DISPLAY") != "" {
		return true
	}
	if getenv("SSH_CONNECTION") != "" || getenv("SSH_TTY") != "" {
		return false
	}
	return goos == "windows" || goos == "darwin"
}
