// Package transition runs the transitions of a program release: the steps that bring the installation and
// the stored state of any earlier installable release to the current one. The application calls Run with
// the same register when it updates and when its services start. Whichever comes first makes the
// transitions, and every later call finds nothing to do and changes nothing.
//
// A Transition has a stable ID, Done, which reports whether the host already has it, Apply, which makes it,
// the Paths it changes, the MetadataPaths below which it changes only owners and permissions, and,
// optionally, Undo for what it changes outside files, such as accounts, groups or services. The register is
// the list of transitions in the order they run. Transitions migrate forward only and in steps: a released
// transition keeps its ID and meaning for good, and it changes only what belongs to it. A path that no
// transition names is not backed up and not taken back. IDs, the locations of log and backups, and what a
// transition does belong to the application.
//
// Done, Apply and Undo receive a Host with the root and report of the run and with file helpers (Lstat,
// ReadFile, atomic WriteFile, MkdirAll, RemoveAll) that prepend the root to a host path and never follow a
// link at its last component.
//
// # Run
//
// Run(ctx, register, options) checks the register and the options before it touches anything, takes the
// lock and reads the log. A transition the log names is skipped without calling Done. For every other
// transition in order, Run checks ctx and calls Done. A transition the host already has is recorded in the
// log without Apply. Otherwise Run backs up the transition's paths, calls Apply and records the transition.
// The log is written after every transition, so a run that ends without finishing, for example through a
// crash, is continued forward by the next run, and Done recognizes a transition that was applied but not yet
// recorded. A run with nothing to do writes no log and no backup. Each transition gets one line on
// Options.Report, and so does each transition that a rollback reaches.
//
// Run returns nil when every transition of the register is recorded. An error before the first transition
// begins, such as an ErrInvalid, ErrLink, ErrLogDamaged or ErrLogNewer error or a lock that cannot be taken,
// is returned as it is; no transition has run and the log is unchanged. A failed transition makes Run return
// a *RunError, and a failed removal of the backups after every transition is recorded an ErrBackupsKept
// error.
//
// # Rollback
//
// Run stops at the first failure of a transition, which is an error of Done, of its backup, including an
// ErrSpecialFile error, of Apply or of writing the log, or a cancelled ctx. It then takes back every
// transition of this run in reverse order, the failed one first: it restores the transition's backup where
// a complete one was made, calls its Undo where Apply was called in this run, with the values of ctx but
// without its cancellation, and finally puts the log back byte for byte as it was before the run, or removes
// it if there was none.
//
// The *RunError holds the ID of the failed transition and the cause, which errors.Is and errors.As reach.
// Its RolledBack field is true when every backup is restored, every Undo called and the log put back, and
// only then may the application treat the host as it was before the run, apart from the entries in Created
// and Removed. These list the host paths of entries below MetadataPaths that the run created or removed and
// the rollback left as they are, each without the entries below it, and each gets a line on Options.Report.
// If a part of the rollback fails, Run stops there and keeps the backups; RollbackErr holds that failure, and
// NotRolledBack lists the transitions of the run that were not taken back, the last being the one whose
// rollback failed. The log then lists the transitions recorded before the run and those of this run that
// come before that one; the transition whose rollback failed is left out, so that the next run asks its Done
// again. Whether a service starts after a failed run is the application's decision.
//
// # Update
//
// On update, the application calls Run in the transition step that package selfupdate runs after every
// installation and maps the result to the step's exit code: nil to 0; a *RunError with RolledBack, and an
// error before the first transition began, which changed nothing, to selfupdate.ExitTransitionReverted, so
// that the previous program is put back; any other error, a *RunError without RolledBack or an
// ErrBackupsKept error, to another non-zero code, so that the new program stays and the step can run again.
// Because the previous program is put back on RolledBack, a metadata path is meant only for an Apply that
// changes nothing but owners and permissions below it; Undo must take back any other change there itself.
//
// # Backups
//
// Before Apply, Run copies the Paths of the transition into a directory of the run below Options.Backups:
// regular files and directories recursively with their contents and permissions, including the setuid, setgid
// and sticky bits, and with their owners and groups on Linux and macOS; links as links, without following
// them; a missing path as missing. On Windows, the DACL with its protection from inheritance and the
// read-only attribute are kept, the owner is not. A device, socket, FIFO or other kind of file anywhere under
// a path is an ErrSpecialFile error before anything is copied or created. Restoring a path removes what is
// there now, without following a link, and recreates the backed-up tree, whose files and directories stay
// private to the current user until their permissions are set. It does not create a missing parent directory:
// a transition that removes the parent of a path names the parent as its path. Backups are removed only at
// the end of a successful run, and then all of them, including those that an earlier run left; a successful
// run cannot be taken back later. If that removal fails, the transitions stay made and recorded, and the next
// successful run removes the backups.
//
// MetadataPaths are backed up without contents: for every entry below them, without following a link, the
// owner, the group and the mode, or on Windows the DACL with its protection and the read-only attribute, and
// a special file is refused as above. Restoring such a path reads its tree again, without following a link,
// and compares it with the backup. Where an entry of the same kind is still there, it gets back its owner and
// group, its mode and its DACL in this order, a link only its owner and group, and nothing is replaced. An
// entry that the run created, including a special file, stays; an entry that the run removed is not brought
// back; an entry whose kind changed counts as both. Such an entry and everything below it are left as they
// are. The manifest of a backup is built and read in memory, a few hundred bytes to a kilobyte per entry,
// which carries trees of some hundred thousand entries.
//
// # Always enforced
//
// The register and the options are checked before anything is touched, and a violation is an ErrInvalid
// error. An ID is 1 to 64 lower-case letters and digits, in groups separated by single dots or hyphens, for
// example "v1.4.0-move-state", and is unique in the register. Done and Apply are set. A host path, which
// every path of a transition, Options.Log and Options.Backups is, is absolute, clean (filepath.Clean leaves
// it unchanged) and not the root of a file system. The Paths and MetadataPaths of one transition together do
// not repeat or contain one another, and none of them is, contains or lies inside the log, its lock file or
// the backup directory; neither do the backup directory and the log overlap. Options.Version is not empty.
// A failed transition is always followed by the rollback of its run.
//
// The log is a JSON document with the format number and, for each recorded transition, its ID, the UTC time
// it was recorded and the program version that recorded it. This program writes format 1. A log of a newer
// format is an ErrLogNewer error and stays unchanged. Another format, invalid JSON, an unknown field, an
// invalid or repeated ID, or an entry without UTC time or version is an ErrLogDamaged error. An entry whose
// ID the register does not know, for example after a return to an earlier release, is no error and is kept
// when the log is written. A missing log records no transition. The log is replaced atomically through a
// temporary file beside it. The log and every file of the backups are private to the current user (0600, a
// user-only ACL on Windows), and so is every directory the package creates for the log or the backups
// (0700, a user-only ACL on Windows).
//
// Every run holds an exclusive lock (see package filelock) on the stable lock file <log>.lock from reading
// the log until its end, so a second run, in the same or another process, waits until the first is done.
// The lock file is never removed. On Linux and macOS a lock file that is not private is refused; on Windows
// the lock file gets the user-only ACL through its open handle.
//
// The log, the lock file, the backups, the directory of the log, Options.Backups and the paths of the Host
// helpers are opened, read and written without following a link at their last component: a link there is an
// ErrLink error. Directories above these paths and the root are trusted, and so is the tree under the paths
// of a transition while Run backs it up or restores it: nobody else changes it then.
//
// # Options
//
//   - Options.Root: is prepended to every host path, including the log and the backups; under a root, a
//     Windows volume name is dropped. Default: empty, the host paths themselves, as in production.
//   - Options.Log: the host path of the log; the lock file lies beside it. Default: none, an empty value is
//     refused.
//   - Options.Backups: the host path of the directory that holds the backups. Default: none, an empty value
//     is refused.
//   - Options.Version: the program version recorded with each transition. Default: none, an empty value is
//     refused.
//   - Options.Report: receives one line per transition, one per transition that a rollback reaches, one per
//     entry in Created and Removed of a *RunError and the lines the transitions write to Host.Report.
//     Default: nothing is reported.
package transition
