// Package recyclebin finds the Recycle Bins of Windows on this device and makes them. What lies in them is reached
// through fsys.FS like any other file; package trash does that. On any other system every call returns an error that
// is errors.ErrUnsupported.
//
// # Always enforced
//
// Only fixed drives with a file system that keeps who may read an entry have a Recycle Bin. A folder that is a link or
// belongs to somebody other than the user, the administrators or the system is ErrForeign. A folder made here is open
// to the user, the administrators and the system alone. A Recycle Bin the user or the administrator turned off is
// ErrOff.
//
// # Options
//
// There are none.
package recyclebin
