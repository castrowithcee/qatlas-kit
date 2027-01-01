package lowpriority

import (
	"os/exec"
	"path/filepath"
	"strconv"

	"golang.org/x/sys/unix"
)

// lower puts the thread in the background, which also slows its disk. A nice value would be that of the whole process.
func lower() { _ = unix.Setpriority(unix.PRIO_DARWIN_THREAD, 0, unix.PRIO_DARWIN_BG) }

func nice(which, who int) (int, error) { return unix.Getpriority(which, who) }

// Level says how far the system holds the calling thread back: 1 in the background and else 0. It is for tests.
func Level() (int, error) { return unix.Getpriority(unix.PRIO_DARWIN_THREAD, 0) }

// wrap has nice(1) start the program. exec.Cmd.Start returns while the system still replaces the process, and a nice
// value set in that moment can get lost. It says whether it did, since nice(1) would add to a value set meanwhile.
func wrap(cmd *exec.Cmd) bool {
	now, err := nice(unix.PRIO_PROCESS, 0)
	if err != nil || now >= step || cmd.Err != nil || !filepath.IsAbs(cmd.Path) {
		return false
	}
	// What cannot be started keeps its own error.
	if _, err := exec.LookPath(cmd.Path); err != nil {
		return false
	}
	cmd.Args = append([]string{"nice", "-n", strconv.Itoa(step - now), cmd.Path}, cmd.Args[1:]...)
	cmd.Path = "/usr/bin/nice"
	return true
}
