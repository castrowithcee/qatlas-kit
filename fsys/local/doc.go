// Package local is the way of fsys.FS to this device, with the rights of the current user.
//
// New returns it. Beyond fsys.FS it makes hard links (Link), compares files (SameFile), runs programs at the
// terminal (NewTerminal, Shell) and, on Unix, speaks with a service over its input and output (Start), which on
// Windows returns fsys.ErrNotOnWindows. A system call cannot be interrupted, so a context ends a call between two
// blocks or entries.
//
// NetworkDrives returns where network drives are below a folder, for a search that leaves them out.
//
// On Windows the way offers no fsys.CanRights, so Chmod and Chown fail with fsys.ErrNotOnWindows, and it offers
// fsys.WindowsNames and fsys.CanSecurity instead. "/" holds the drives.
//
// Move moves an entry between two folders that the caller holds open, each as an os.Root. It is for whoever has to be
// sure of the folders, since the calls of FS look up their paths anew. An os.Root needs the right to read its folder.
// A Folder of OpenFolder does without: its Move needs only the rights to search the folder and to write in it, as a
// rename by path does. FolderOf takes an os.Root for a move between the two.
//
// The package confines no path and no command: it reaches all the user reaches, and Stat, List, Open, Replace,
// Space, Chmod, Chown and SetModTime follow a symlink at the end of a path. It does not protect against another
// process of the same user or of an administrator that changes entries meanwhile. Only the folders of Move and
// Folder.Move stay the opened ones, while the names in them stand for whatever they name at that moment. On a file
// system without an exclusive rename, Create, Rename and both Moves can replace a name that appears right after their
// look, and so can Rename and both Moves when they change only the letter case. An intermediate file of Create can stay
// behind when the process ends in the middle.
//
// # Always enforced
//
// Create fills a new intermediate file, opened exclusively in the folder of the target, and gives it its name only
// when it is complete. Replace writes only into a regular file in the expected state, keeps its inode, reads the
// content back and reports fsys.ErrIncomplete when a mix may be left. Open takes only regular files and List only
// folders, without blocking on a pipe or device. OpenFolder refuses a link in the place of the folder. Move and
// Folder.Move take only single names, move a link itself and never look up a path, also where the file system has no
// exclusive rename. A command of Run ends with its context together with its process group, on Windows its job. On
// Windows Run and Call never look a program up in the present folder and pass over scripts of cmd.exe, a new name must
// be one Windows allows, a path element with a backslash or colon is refused, SetSecurity does not follow a link,
// verifies a written owner or list and refuses a file system that keeps no rights, and only the thread that changes an
// owner takes the privileges for that, where the process holds them.
//
// # Options
//
//   - Options.TempPrefix: how the name of the intermediate file of Create begins, see fsys.TempPrefix. New
//     refuses an invalid one with fsys.ErrInvalid. Default: ".tmp-".
//   - fsys.Command.LowPriority: the command and what takes its output give way to other programs. Default: no.
//   - MoveOptions.Replace: Move and Folder.Move put the entry in the place of another one, where neither is a folder.
//     Default: a name that is taken is fsys.ErrExist.
package local
