package lowpriority

import "golang.org/x/sys/unix"

// lower puts the thread in the background, which also slows its disk. A nice value would be that of the whole process.
func lower() { _ = unix.Setpriority(unix.PRIO_DARWIN_THREAD, 0, unix.PRIO_DARWIN_BG) }

func nice(which, who int) (int, error) { return unix.Getpriority(which, who) }

// Level says how far the system holds the calling thread back: 1 in the background and else 0. It is for tests.
func Level() (int, error) { return unix.Getpriority(unix.PRIO_DARWIN_THREAD, 0) }
