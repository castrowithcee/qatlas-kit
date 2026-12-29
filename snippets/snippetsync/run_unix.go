//go:build !windows

package snippetsync

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// termAgain is the time between two requests to end while a cancelled call still runs.
const termAgain = 50 * time.Millisecond

// runContained runs cmd and ends it with every process it started when its context ends. The session of its own has no
// terminal, so neither Git nor ssh can ask a person there.
func runContained(cmd *exec.Cmd) error {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cancelled, done := false, make(chan struct{})
	cmd.Cancel = func() error {
		cancelled = true
		err := unix.Kill(-cmd.Process.Pid, unix.SIGTERM) // Git removes its lock files
		if errors.Is(err, unix.ESRCH) {
			return os.ErrProcessDone
		}
		go func() {
			// A process that is just being started can miss a signal to its group.
			for {
				select {
				case <-done:
					return
				case <-time.After(termAgain):
				}
				if errors.Is(unix.Kill(-cmd.Process.Pid, unix.SIGTERM), unix.ESRCH) {
					return
				}
			}
		}()
		return err
	}
	err := cmd.Run()
	close(done)
	if cancelled {
		_ = unix.Kill(-cmd.Process.Pid, unix.SIGKILL)
	}
	return err
}
