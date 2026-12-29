//go:build unix

package git_test

import (
	"runtime"
	"syscall"
	"time"
)

// priority waits for the low one, which git gets right after its start.
func priority() string {
	for range 200 {
		nice, err := syscall.Getpriority(syscall.PRIO_PROCESS, 0)
		if runtime.GOOS == "linux" {
			nice = 20 - nice // the system call returns it so
		}
		if err == nil && nice >= 10 {
			return "low"
		}
		time.Sleep(50 * time.Millisecond)
	}
	return "normal"
}

func hasWindow() bool { return false }
