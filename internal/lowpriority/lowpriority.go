// Package lowpriority lets work nobody waits for give way to other programs.
//
// Every system sets this for a thread, while a goroutine moves between threads and Linux lets nobody without rights
// raise a thread again. So Thread ties the goroutine to its thread for good, and both end together. Go starts no other
// thread from a tied one, so nothing else becomes slow. Go keeps the first thread of a program when its goroutine ends,
// but runs nothing on it any more.
package lowpriority

import "runtime"

// Thread lowers the thread of the calling goroutine for processor and disk. The goroutine must not call
// runtime.UnlockOSThread and has to end once its work is done. Where the system refuses, the work runs as before.
func Thread() {
	runtime.LockOSThread()
	lower()
}
