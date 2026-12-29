// Package winacl reads and changes what an fsys.Security holds: the access control list, the owner and the
// attributes of an entry on Windows.
//
// It works on the bytes as Windows stores them and calls nothing of the system, so it does the same on every
// platform. ParseDescriptor and Descriptor translate security descriptors, Entries lists a list, Change says what
// to change and TakeOver applies what a folder passes on. What a change does not touch stays as it is to the last
// bit.
//
// The package decides nothing about who may act and writes nothing to disk: the way that does so checks the
// entry again. Access is an estimate for warnings, never an access check; what a folder or a privilege allows on
// top is not in it, and where it cannot tell, as with a condition, it says less.
//
// # Always enforced
//
// A list is read as a whole or is ErrDamaged, so that no change loses a part of it. A list beyond the size
// Windows stores is ErrTooLong, and a text that is no SID is ErrSID. Change.Of removes no entry that comes from
// the folder unless Change.Inherit says so.
//
// # Options
//
// The package has no options.
package winacl
