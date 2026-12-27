//go:build !windows

package snippetsync

import (
	"os"
	"testing"
)

// private checks that nobody but the user may read path.
func private(t *testing.T, path string) {
	t.Helper()
	if info, err := os.Stat(path); err != nil || info.Mode().Perm()&0o077 != 0 {
		t.Errorf("%s: %v, %v", path, info, err)
	}
}
