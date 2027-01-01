//go:build unix

package lowpriority

import "golang.org/x/sys/unix"

// step is how much nicer work gets. At 19 a thread could hold a lock of the whole program for long on a busy device.
const step = 10

// Group lowers the processes of a process group, unless they are already.
func Group(id int) {
	if now, err := nice(unix.PRIO_PGRP, id); err == nil && now < step {
		_ = unix.Setpriority(unix.PRIO_PGRP, id, step)
	}
}
