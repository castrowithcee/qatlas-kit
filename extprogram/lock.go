package extprogram

import (
	"context"
	"fmt"
	"os"

	"github.com/castrowithcee/qatlas-kit/filelock"
)

// lock takes the lock on file and gives up when ctx ends.
func lock(ctx context.Context, file string) (unlock func(), err error) {
	f, err := os.OpenFile(file, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrStorage, err)
	}
	release := func() {
		_ = filelock.Unlock(f)
		_ = f.Close()
	}
	got := make(chan error)
	go func() {
		err := filelock.Lock(f)
		select {
		case got <- err:
		case <-ctx.Done():
			// Nobody waits any more, so the lock must not be kept.
			release()
		}
	}()
	select {
	case err := <-got:
		if err != nil {
			_ = f.Close()
			return nil, fmt.Errorf("%w: lock: %w", ErrStorage, err)
		}
		if err := ctx.Err(); err != nil {
			release()
			return nil, err
		}
		return release, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
