//go:build !windows

package browser

import (
	"errors"
	"fmt"
	"os/exec"
	"runtime"
)

func start(address string) error {
	opener := "xdg-open"
	if runtime.GOOS == "darwin" {
		opener = "open"
	}
	cmd := exec.Command(opener, address)
	if err := cmd.Start(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return fmt.Errorf("%w: %w", ErrNoBrowser, err)
		}
		return fmt.Errorf("cannot start %s: %w", opener, err)
	}
	go func() { _ = cmd.Wait() }() // an opener nobody waits for would stay as a zombie
	return nil
}
