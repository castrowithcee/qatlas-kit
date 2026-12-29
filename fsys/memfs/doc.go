// Package memfs is a host in memory for the tests of code that uses fsys. It keeps the contract of fsys.FS and
// can be told to fail, to be slow or to be full.
//
// New returns it with an empty home directory and 1 GiB of room; SetFree, Link, Inode and Fill arrange a test.
// The user owns every new entry and has the rights of the owner, never those of group and others.
//
// It is a test double and no security boundary: it reaches no file of this device and runs no program unless
// Command does.
//
// # Always enforced
//
// The contract of fsys.FS, a umask of 022, names of at most 255 bytes and paths through at most 40 links.
//
// # Options
//
// The fields are set before the first call.
//
//   - FS.Before: runs before every call and every part or block of one and may fail it. Default: nothing.
//   - FS.Command: answers Run. Default: the host has no program.
//   - FS.Lacks: the capabilities this way does not offer. Default: none.
//   - FS.Windows: behaves like a host with Windows, whose kept rights stop nobody and which refuses no name by
//     itself. Default: like Unix.
//   - FS.SizesOnly: leaves fsys.Info.Disk empty, as some ways do. Default: filled.
package memfs
