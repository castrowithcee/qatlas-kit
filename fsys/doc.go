// Package fsys is the contract for the files and commands of a host. Code written against FS names a place as
// host and path and does not know which way leads there.
//
// FS is the contract of every way; package fsystest checks it. Package local is the way to this device and
// package memfs a host in memory for tests. Package sftp is the way over the SFTP service of OpenSSH, which it
// starts on a host or is handed while it runs, also with the rights of root (Rooted). What a way cannot do, it
// reports through Can. A way may also ask the person before a change (Asker), lead into archives (Archiver), as
// package archivefs does over any way, or compute checksums on its host (Summer). Every failed call of a way returns
// an *Error, whose kind errors.Is finds, except for io.EOF and what a reader or writer of the caller returned.
// Security describes the rights of Windows, which package winacl reads and changes.
//
// The package confines nothing: a way reaches whatever the user it acts as reaches, so the application decides
// which paths and commands it passes on. Another process can change entries between two calls. Names and paths
// are bytes: they may hold a line break, terminal escape codes or invalid UTF-8, so quote them before showing
// them.
//
// # Always enforced
//
// A way takes only absolute paths without NUL (CheckPath), and its contract never replaces an entry except
// through Replace and RenameOver. Entries refuses a listed name that is empty, ".", ".." or holds a slash or
// NUL. RealPath follows at most 40 links, and RemoveAll follows none. ParseLocation refuses a host that begins
// with "-" or holds a space, a control character, "[", "]" or "/", and a path with NUL. WindowsName and CheckName
// refuse device names, a dot or space at the end, the characters Windows forbids and more than 255 UTF-16 units.
// A TempPrefix that could leave the folder of the file or show the file is refused. Error quotes its path.
//
// # Options
//
//   - TempPrefix: how the name of an intermediate file begins. Default: ".tmp-".
//   - AsOne: makes the calls with a context one operation, so a way asks for more rights once. Default: every
//     call on its own.
//   - Quiet: marks calls nobody asked for; a way asks no question for them and fails with ErrUnasked where that
//     leaves no way. Default: a way may ask.
//   - OwnRights: keeps calls to the rights of the user; a way that has only those of root fails them. Default: a
//     way decides.
//   - AsRoot: makes calls use the rights of root at once, where a way offers CanRoot. Default: only where those
//     of the user do not do, as the way decides.
//   - NameOnly: keeps a listing from asking about some entries, such as drives in the network. Default: it tells all.
//   - Command.LowPriority: the command gives way to other programs, where the way can do that. Default: no.
package fsys
