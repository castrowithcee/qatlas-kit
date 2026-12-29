// Package fileops changes files and folders over fsys.FS, on this device or another one, and records most changes so
// that they can be taken back.
//
// Host creates files, folders and links and renames one entry. NewRenaming renames several, also where they swap
// names. NewTransfer copies and moves, within a host or between two. NewDeletion puts entries into the trash of their
// host, NewRestoration takes them out and NewErasure deletes them there for good. NewAttributes changes rights, owner
// and group, and NewSecurityChange those Windows keeps with its attributes. NewUndo takes back a Record of a
// Journal. What NewAttributes, NewRestoration and NewErasure do is not recorded and so
// cannot be undone. Those with a Run method are jobs of package jobs, with progress, failures, stop and retry.
//
// Everything also works over a way that is fsys.Rooted with the rights of root, where deletions go to the trash of
// root.
//
// The package is as trusted as the way it is given: it does not confine paths to a folder, so what an application
// takes from others it checks before it passes it on. Names of entries and errors of a host are untrusted text when
// they are shown.
//
// # Always enforced
//
// Nothing is replaced or merged without an answer of TransferSpec.Ask or RestoreSpec.Ask. A file appears under its
// name only when it is complete, and a stop or failure leaves no half one; only a host out of reach may keep an
// intermediate one. A move that has to copy deletes its sources after everything is at the destination and was read
// back there. An undo changes nothing where an entry has changed since or its old place is taken. A change of rights
// or owner through a tree never follows a link. Nothing is deleted for good unless DeleteSpec.Ask says yes or
// NewErasure is called on entries that already lie in the trash; the undo of a copy or creation asks UndoSpec.Ask
// likewise. A way that asks before a change, see fsys.Asker, is asked before anything changes. A Journal keeps the
// last 100 operations in memory. At most 8 files or calls of one operation are under way at once, and 2 commands.
//
// # Options
//
//   - TempPrefix of TransferSpec, RenameSpec and UndoSpec: begins the name of a file until it is complete, and of an
//     entry for the time of a swap. An invalid one is an error before anything changes. Default: that of
//     fsys.TempPrefix.
//   - DeleteSpec.Ask: decides whether what no trash takes is deleted for good. It must be set; a false keeps the entry.
//   - TransferSpec.Ask: decides about a taken name. It must be set where one can be taken.
//   - RestoreSpec.Ask: decides about a taken name. Default: nil leaves such an entry in the trash.
//   - TransferSpec.Move: move instead of copy. Default: false, copy.
//   - TransferSpec.Dir: the folder the entries go to. Default: empty, a copy under another name in their folder.
//   - AttributesSpec.Below and SecuritySpec.Below: take in everything the folders hold. Default: false.
package fileops
