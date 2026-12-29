// Package sftp is the way of fsys to a host through the SFTP service of OpenSSH. Nothing gets installed there.
//
// New takes either a Host, which starts the service with the first call and again after it has ended and runs
// commands, or the Stream of a service that already runs, such as the one sudosftp.Open returns. A Stream is never
// replaced: once it has ended, every call on files fails with fsys.ErrDisconnected, also one in progress.
//
// The service knows the time of a change only in whole seconds and gives a reason for few failures; for the others
// this package looks at the host again.
//
// The package confines nothing: the service reaches whatever its user reaches, so the application decides which
// paths it passes on. It takes the host for one of Unix. What the host answers is untrusted and checked for its
// shape, not for its truth.
//
// # Always enforced
//
// Create fills a file of its own and renames it, so that nothing is replaced, and Replace reads back what it
// wrote. A packet of the service is at most 256 KiB, a listing at most five million entries without a name that is
// empty or holds a slash or NUL, and at most 100*32 requests of the package wait at once. An invalid TempPrefix is
// refused. A way with Options.Root fails every call on files with fsys.OwnRights with fsys.ErrUnsupported. Without
// a Runner a way over a Stream runs no command, fails Run with fsys.ErrUnsupported and leaves owners without names.
//
// # Options
//
//   - Host: starts the service and runs commands. Default: none; exactly one of Host and Stream is set.
//   - Stream: a service that already runs; Close closes it. Default: none.
//   - Runner: runs the commands of a way over a Stream, with its own rights, and looks up names of owners, also
//     after the Stream has ended. Default: none.
//   - Root: the service behind Stream has the rights of root; FS.Root reports it. The package cannot check it, so
//     leaving it out for such a service makes calls with fsys.OwnRights run as root. Default: false.
//   - TempPrefix: how the name of an intermediate file begins. Default: ".tmp-".
package sftp
