//go:build !windows

package winservice

import (
	"context"
	"errors"
	"fmt"
)

var errUnsupported = fmt.Errorf("Windows services run on Windows only: %w", errors.ErrUnsupported)

func knownFolders() (string, string, error) { return "", "", errUnsupported }

func install(context.Context, string, []string, Paths, Definition, string) error {
	return errUnsupported
}

func start(context.Context, string, Definition) error { return errUnsupported }

func stop(context.Context, string) error { return errUnsupported }

func restart(context.Context, string, Definition) error { return errUnsupported }

func remove(context.Context, string, Paths, Definition) error { return errUnsupported }

func runService(func(ctx context.Context) error) error { return errUnsupported }
