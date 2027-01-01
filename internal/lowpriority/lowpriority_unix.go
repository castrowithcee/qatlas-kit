//go:build unix

package lowpriority

import (
	"os/exec"

	"golang.org/x/sys/unix"
)

// step is how much nicer work gets. At 19 a thread could hold a lock of the whole program for long on a busy device.
const step = 10

// Start starts cmd, which has a process group of its own, so that it and what it starts give way. Where the system
// refuses, cmd runs as usual.
func Start(cmd *exec.Cmd) error {
	wrapped := wrap(cmd)
	if err := cmd.Start(); err != nil || wrapped {
		return err
	}
	group := cmd.Process.Pid
	if now, err := nice(unix.PRIO_PGRP, group); err == nil && now < step {
		_ = unix.Setpriority(unix.PRIO_PGRP, group, step)
	}
	return nil
}
