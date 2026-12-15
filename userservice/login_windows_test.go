//go:build windows

package userservice

import (
	"errors"
	"testing"

	"golang.org/x/sys/windows/registry"
)

// loginEntry reports whether the Run value of the service exists.
func loginEntry(t *testing.T, s *Service) bool {
	t.Helper()
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	defer k.Close()
	_, _, err = k.GetStringValue(s.cfg.name())
	if err != nil && !errors.Is(err, registry.ErrNotExist) {
		t.Fatal(err)
	}
	return err == nil
}
