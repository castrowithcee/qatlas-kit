//go:build !windows

package userservice

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// loginEntry reports whether the entry that starts the service at login exists: the link that enables the
// unit on Linux, the property list on macOS.
func loginEntry(t *testing.T, s *Service) bool {
	t.Helper()
	entry := s.Paths().Definition
	if runtime.GOOS == "linux" {
		entry = filepath.Join(filepath.Dir(entry), "default.target.wants", s.cfg.name()+".service")
	}
	_, err := os.Lstat(entry)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return err == nil
}
