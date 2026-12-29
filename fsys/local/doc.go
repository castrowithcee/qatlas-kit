// Package local is the way of fsys.FS to this device, with the rights of the current user.
//
// New returns it. Beyond fsys.FS it makes hard links (Link), compares files (SameFile), runs programs at the
// terminal (NewTerminal, Shell) and, on Unix, speaks with a service over its input and output (Start), which on
// Windows returns fsys.ErrNotOnWindows. A system call cannot be interrupted, so a context ends a call between two
// blocks or entries.
//
// On Windows the way offers no fsys.CanRights, so Chmod and Chown fail with fsys.ErrNotOnWindows, and it offers
// fsys.WindowsNames and fsys.CanSecurity instead. "/" holds the drives.
//
// The package confines no path and no command: it reaches all the user reaches, and Stat, List, Open, Replace,
// Space, Chmod, Chown and SetModTime follow a symlink at the end of a path. It does not protect
// against another process of the same user or of an administrator that changes entries meanwhile. On a file
// system without an exclusive rename, Create and Rename can replace a name that appears right after their look.
// An intermediate file of Create can stay behind when the process ends in the middle.
//
// # Always enforced
//
// Create fills a new intermediate file, opened exclusively in the folder of the target, and gives it its name
// only when it is complete. Replace writes only into a regular file in the expected state, keeps its inode, reads
// the content back and reports fsys.ErrIncomplete when a mix may be left. Open takes only regular files and List
// only folders, without blocking on a pipe or device. A command of Run ends with its context together with its process
// group, on Windows its job. On Windows Run and Call never look a program up in the present folder and pass over
// scripts of cmd.exe, a new name must be one Windows allows, a path element with a backslash or colon is refused,
// SetSecurity does not follow a link, verifies a written owner or list and refuses a file system that keeps no rights, and
// only the thread that changes an owner takes the privileges for that, where the process holds them.
//
// # Options
//
//   - Options.TempPrefix: how the name of the intermediate file of Create begins, see fsys.TempPrefix. New
//     refuses an invalid one with fsys.ErrInvalid. Default: ".tmp-".
package local
