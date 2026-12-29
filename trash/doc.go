// Package trash puts entries into the trash of the host they lie on, lists what is there, takes it out again and
// deletes it for good. It works over fsys.FS, so the host may be this device or another one.
//
// On Linux it follows the trash specification of freedesktop.org, so that other programs share the trash. On macOS it
// uses ~/.Trash and keeps in ~/.Trash/.trash-origins where each entry came from. On Windows, which only a way to this
// device reaches, it keeps the Recycle Bin in the form of the Explorer; package recyclebin finds it.
//
// Open gives the trash of the user and OpenRoot that of root. Put moves an entry in and List shows all of them, then
// Restore and Delete take an Item. An error of Put that is ErrNone names why no trash takes the entry, which then
// stays where it is. Whether it is then deleted for good, with Erase, is for the application and the person to decide.
//
// What a trash says about the origin of an entry may be written by somebody else, such as on a disk that was lent.
// Show Item.From and ask before restoring to it.
//
// # Always enforced
//
// An entry only ever moves within its file system, and Put deletes nothing. A trash that is a link, no folder or
// belongs to somebody else is never used, also with the rights of root. A trash made here is open to its owner alone,
// and the shared .Trash of a file system is used only with the sticky bit. The trash, what lies in it and what holds
// it cannot be put into it. An origin that holds "..", or leads out of the file system of its trash, is left empty. Of an
// information at most 64 KiB are read. Delete and Erase delete a link and never what it leads to. The Recycle Bin of
// Windows never gets the rights of an administrator, and an entry larger than it keeps is refused.
//
// # Options
//
//   - local of Open and OpenRoot: files is the way to this device, so that times are written in its time zone and
//     Windows uses its Recycle Bin. Default: false, the time zone of the host and no trash on Windows.
//   - over of Restore: replace a file at the target. Default: false, a taken name is fsys.ErrExist.
package trash
