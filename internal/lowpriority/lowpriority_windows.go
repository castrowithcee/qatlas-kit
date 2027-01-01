package lowpriority

import (
	"errors"
	"math"

	"golang.org/x/sys/windows"
)

var (
	kernel            = windows.NewLazySystemDLL("kernel32.dll")
	setThreadPriority = kernel.NewProc("SetThreadPriority")
	getThreadPriority = kernel.NewProc("GetThreadPriority")
)

const (
	// lowest is THREAD_PRIORITY_LOWEST.
	lowest = -2
	// backgroundBegin is THREAD_MODE_BACKGROUND_BEGIN, which lowers processor, disk and memory.
	backgroundBegin = 0x00010000
)

// lower sets the processor on its own as well, since the background mode does not show in the priority of a thread and a
// system may refuse it.
func lower() { _ = setLow() }

func setLow() error {
	thread, err := windows.GetCurrentThread()
	if err != nil {
		return err
	}
	priority := int32(lowest)
	for _, value := range []uintptr{uintptr(priority), backgroundBegin} {
		if done, _, failed := setThreadPriority.Call(uintptr(thread), value); done == 0 {
			err = errors.Join(err, failed)
		}
	}
	return err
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
