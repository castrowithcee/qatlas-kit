//go:build !linux

package hostmetrics

import (
	"errors"
	"fmt"
	"runtime"
)

const defaultFilesystem = "/"

func newPlatform(Options) (platform, error) {
	return nil, fmt.Errorf("hostmetrics: %s: %w", runtime.GOOS, errors.ErrUnsupported)
}
