//go:build !darwin

package launchd

import (
	"context"
	"errors"
	"fmt"
)

func runCommand(context.Context, string, ...string) ([]byte, error) {
	return nil, fmt.Errorf("launchd runs on macOS only: %w", errors.ErrUnsupported)
}
