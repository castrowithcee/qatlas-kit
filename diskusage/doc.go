// Package diskusage finds out what takes the room below a folder of any host of fsys. On another host its own du
// counts, so that only the result comes over the connection. Everywhere else, and where a host has no du, the
// package reads the folders itself.
//
// New returns an empty Usage and Usage.Read fills it. Meanwhile Usage.Status and Usage.Folder return what is
// counted so far, and Usage.Remove takes out what was deleted. An entry that could not be read is marked, and so is
// every folder above it: their sums are only the least. A way that does not know the room an entry takes, such as
// the one to this device on Windows, gives the size of a file, and Status.Sizes says so. Such a way does not tell the
// names of a hard link apart either.
//
// The package only reads. Names come from the host as bytes and may hold a line break or terminal escape codes, so
// quote them before showing them.
//
// # Always enforced
//
// A count follows no symlink. It stays on the file system of its root where the way knows that, and leaves out
// /proc, /sys and /dev where it does not. Names that would lead out of the tree are skipped. Beyond
// 200,000 entries it adds up the smallest files and finished folders; a folder it still has to read stays on its own.
// It tells up to 4,000,000 files with several names apart. A du that does not come to its end is no result: the package reads the folders instead.
//
// # Options
//
//   - Tree.Remote: the host is another device, so its du counts. Default: the package reads the folders.
//   - Tree.All: also reads what only root may, never through du. Default: only the rights of the user.
package diskusage
