//go:build !windows

package snippetsync

import (
	"errors"
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/unix"
)

// runContained runs cmd and ends it with every process it started when its context ends. The session of its own has no
// terminal, so neither Git nor ssh can ask a person there.
func runContained(cmd *exec.Cmd) error {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cancelled := false
	cmd.Cancel = func() error {
		cancelled = true
		err := unix.Kill(-cmd.Process.Pid, unix.SIGTERM) // Git removes its lock files
		if errors.Is(err, unix.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}
	err := cmd.Run()
	if cancelled {
		_ = unix.Kill(-cmd.Process.Pid, unix.SIGKILL)
	}
	return err
}
