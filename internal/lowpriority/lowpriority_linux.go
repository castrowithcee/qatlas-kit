package lowpriority

import (
	"os/exec"

	"golang.org/x/sys/unix"
)

// See ioprio_set(2).
const (
	ioWhoProcess = 1
	ioClassShift = 13
	ioClassIdle  = 3
)

// lower takes 0 for the calling thread, which alone it changes on Linux.
func lower() {
	if now, err := nice(unix.PRIO_PROCESS, 0); err == nil {
		_ = unix.Setpriority(unix.PRIO_PROCESS, 0, min(now+step, 19))
	}
	_, _, _ = unix.Syscall(unix.SYS_IOPRIO_SET, ioWhoProcess, 0, ioClassIdle<<ioClassShift)
}

// nice undoes the form of the kernel, which has no negative results.
func nice(which, who int) (int, error) {
	raw, err := unix.Getpriority(which, who)
	return 20 - raw, err
}

// Level says how far the system holds the calling thread back: the higher, the more it gives way. It is for tests.
func Level() (int, error) { return nice(unix.PRIO_PROCESS, 0) }

// wrap has nothing to do, as Linux keeps the nice value while a process becomes another program.
func wrap(*exec.Cmd) bool { return false }
