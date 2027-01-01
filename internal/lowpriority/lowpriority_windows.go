package lowpriority

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	setThreadPriority = windows.NewLazySystemDLL("kernel32.dll").NewProc("SetThreadPriority")
	queryThread       = windows.NewLazySystemDLL("ntdll.dll").NewProc("NtQueryInformationThread")
)

const (
	// backgroundBegin is THREAD_MODE_BACKGROUND_BEGIN, which lowers processor, disk and memory.
	backgroundBegin = 0x00010000
	// threadIoPriority is the class of NtQueryInformationThread for an IO_PRIORITY_HINT, and ioNormal the usual one.
	threadIoPriority = 22
	ioNormal         = 2
)

func lower() { _, _, _ = setThreadPriority.Call(uintptr(windows.CurrentThread()), backgroundBegin) }

// Level says how far the system holds the calling thread back: the higher, the more it gives way. It is for tests. It
// asks for the priority of the disk, since GetThreadPriority does not show the background mode.
func Level() (int, error) {
	var hint uint32
	status, _, _ := queryThread.Call(uintptr(windows.CurrentThread()), threadIoPriority, uintptr(unsafe.Pointer(&hint)), unsafe.Sizeof(hint), 0)
	if status != 0 {
		return 0, fmt.Errorf("lowpriority: NtQueryInformationThread gives %#x", status)
	}
	return ioNormal - int(hint), nil
}
