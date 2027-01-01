package lowpriority

import (
	"testing"

	"golang.org/x/sys/unix"
)

func TestDiskIsIdle(t *testing.T) {
	class := make(chan uintptr)
	go func() {
		Thread()
		got, _, _ := unix.Syscall(unix.SYS_IOPRIO_GET, ioWhoProcess, 0, 0)
		class <- got >> ioClassShift
	}()
	if got := <-class; got != ioClassIdle {
		t.Errorf("the class for the disk is %d", got)
	}
}
