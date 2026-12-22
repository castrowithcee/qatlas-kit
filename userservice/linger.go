package userservice

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// LingerRefusedError reports that the login manager answers but did not enable lingering, as a rule because the
// system leaves that to an administrator.
type LingerRefusedError struct {
	Command string // command with which an administrator enables it
	err     error
}

func (e *LingerRefusedError) Error() string {
	return fmt.Sprintf("the system did not enable lingering, an administrator can run %q: %v", e.Command, e.err)
}

func (e *LingerRefusedError) Unwrap() error { return e.err }

// Linger reports whether lingering is enabled for the user running the calling process, also while the user is
// not logged in. With lingering, systemd starts the services of the user at boot and keeps them after the last
// logout. On macOS and Windows the error wraps errors.ErrUnsupported.
func (s *Service) Linger(ctx context.Context) (bool, error) {
	if err := s.lingerSupported(); err != nil {
		return false, err
	}
	uid := strconv.Itoa(s.o.uid)
	out, showErr := s.o.run(ctx, "loginctl", "show-user", uid, "--property=Linger")
	if showErr == nil {
		switch strings.TrimSpace(string(out)) {
		case "Linger=yes":
			return true, nil
		case "Linger=no":
			return false, nil
		}
		return false, errors.New("loginctl show-user reported no readable state")
	}
	// show-user also fails for a user who neither is logged in nor lingers. The list of the users tells that
	// from a failure, because it holds everyone who does.
	out, err := s.o.run(ctx, "loginctl", "list-users", "--no-legend")
	if err != nil {
		return false, fmt.Errorf("loginctl list-users failed: %w", err)
	}
	for line := range strings.Lines(string(out)) {
		if f := strings.Fields(line); len(f) > 0 && f[0] == uid {
			return false, fmt.Errorf("loginctl show-user failed: %w", showErr)
		}
	}
	return false, nil
}

// EnableLinger enables lingering for the user running the calling process. It affects every service of the
// user, so ask before calling it. If the system does not enable it, the error is a [*LingerRefusedError]. On macOS and
// Windows the error wraps errors.ErrUnsupported.
func (s *Service) EnableLinger(ctx context.Context) error {
	if err := s.lingerSupported(); err != nil {
		return err
	}
	uid := strconv.Itoa(s.o.uid)
	_, err := s.o.run(ctx, "loginctl", "--no-ask-password", "enable-linger", uid)
	if err == nil {
		return nil
	}
	err = fmt.Errorf("loginctl enable-linger failed: %w", err)
	// Without a readable state the login manager did not answer, so it refused nothing.
	enabled, stateErr := s.Linger(ctx)
	switch {
	case stateErr != nil:
		return err
	case enabled:
		return nil
	}
	return &LingerRefusedError{Command: "loginctl enable-linger " + uid, err: err}
}

func (s *Service) lingerSupported() error {
	if s.o.goos != "linux" {
		return fmt.Errorf("lingering on %s: %w", s.o.goos, errors.ErrUnsupported)
	}
	return nil
}
