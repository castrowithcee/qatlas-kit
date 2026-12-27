//go:build !windows

package browser

import (
	"errors"
	"testing"
)

func TestMissingOpenerIsNoBrowser(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if err := start("https://example.invalid/"); !errors.Is(err, ErrNoBrowser) {
		t.Fatalf("start() without an opener error = %v, want ErrNoBrowser", err)
	}
}
