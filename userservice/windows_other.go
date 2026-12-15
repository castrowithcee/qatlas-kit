//go:build !windows

package userservice

import (
	"errors"
	"fmt"
)

func newWindowsBackend(s *Service) (backend, error) {
	return nil, fmt.Errorf("user services on %s: %w", s.o.goos, errors.ErrUnsupported)
}
