package lowpriority

import (
	"math"

	"golang.org/x/sys/windows"
)

var (
	kernel            = windows.NewLazySystemDLL("kernel32.dll")
	setThreadPriority = kernel.NewProc("SetThreadPriority")
	getThreadPriority = kernel.NewProc("GetThreadPriority")
)

// backgroundBegin is THREAD_MODE_BACKGROUND_BEGIN, which lowers processor, disk and memory.
const backgroundBegin = 0x00010000

func lower() {
	if thread, err := windows.GetCurrentThread(); err == nil {
		_, _, _ = setThreadPriority.Call(uintptr(thread), backgroundBegin)
	}
}

// Level says how far the system holds the calling thread back: the higher, the more it gives way. It is for tests.
func Level() (int, error) {
	thread, err := windows.GetCurrentThread()
	if err != nil {
		return 0, err
	}
	got, _, err := getThreadPriority.Call(uintptr(thread))
	if int32(got) == math.MaxInt32 {
		return 0, err
	}
	return -int(int32(got)), nil
}
