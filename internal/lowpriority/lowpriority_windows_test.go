package lowpriority

import (
	"runtime"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// TestDiskIsInTheBackground asks the system how it treats what the thread reads.
func TestDiskIsInTheBackground(t *testing.T) {
	// See THREADINFOCLASS and IO_PRIORITY_HINT.
	const threadIoPriority, veryLow = 22, 0
	query := windows.NewLazySystemDLL("ntdll.dll").NewProc("NtQueryInformationThread")
	done := make(chan struct{})
	go func() {
		defer close(done)
		runtime.LockOSThread()
		if err := setLow(); err != nil {
			t.Errorf("the system refused: %v", err)
		}
		thread, err := windows.GetCurrentThread()
		if err != nil {
			t.Error(err)
			return
		}
		hint := uint32(99)
		status, _, _ := query.Call(uintptr(thread), threadIoPriority, uintptr(unsafe.Pointer(&hint)), unsafe.Sizeof(hint), 0)
		if status != 0 || hint != veryLow {
			t.Errorf("the priority for the disk is %d, status %#x", hint, status)
		}
	}()
	<-done
}
