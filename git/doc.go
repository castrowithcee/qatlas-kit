// Package git asks the installed Git about repositories: how a working tree stands (Status, FolderStatus, Head, Ignored),
// what a file changes (Compare), what the next commit holds and the last one says (Staged, LastCommit, MergeMessage), the
// history (Log, Count, Touched, CompareCommit), the branches (Branches), numbers for an overview (Brief, Counter, Stamp) and
// which repositories lie below a folder (Repos, Repo, IsRoot).
//
// The application passes a Host, which starts git and reaches the files next to it: Local is this device, and Over any host
// that an fsys.FS reaches. A Host of its own keeps the contract of the interface. Paths are those of fsys, so on Windows
// fsys.ParsePath reads one of the system. ReadCall makes the call for a reading command of the application with the same
// protection.
//
//	host := git.Local(git.LocalOptions{})
//	work, err := git.Status(ctx, host, root)
//
// Errors are told apart with errors.Is and errors.As: ErrMissing is a host without git, fsys.ErrNotExist a folder that is
// gone, *Error a refusal of git and ErrHeld an output that stayed open twice. The end of a context is its cause.
//
// A repository is untrusted, with its configuration. This package keeps it from running anything, but not from lying: names,
// messages and the texts of Error come as they are and can hold line breaks and terminal escape codes, so quote them before
// showing them. Its configuration can name another folder as its working tree. A change of the configuration between two
// starts of git can bring a program back. The git in the PATH and the configuration of the user and the system are trusted.
//
// # Always enforced
//
// Reading runs no hook, file system monitor, text filter, external diff, text conversion, pager or check of a signature, and
// looks into no submodule beyond its commit. A repository with a filter or hook that cannot be switched off, because its name
// holds "=", is refused. Reading takes no optional lock, so git writes nothing, fetches no missing object, reaches no remote and
// asks nothing. Paths count literally, and a revision is never an option. Variables that name another repository are not passed
// on.
//
// Git never gets more rights than the user has, see fsys.OwnRights. It ends with its context together with everything it
// started. Local gives it no terminal and, on Windows, no window. A git that has ended while another process holds its output
// open is not waited for longer than five seconds, over a slow connection a minute, and then runs once more. Over a host with
// fsys.WindowsNames such an output ends only with the context.
//
// A diff is read up to 4 MiB (Diff.Cut), a prepared message up to 64 KiB. Counter counts no lines of untracked files beyond
// 1 MiB each, 8 MiB together or 1000 files. Repos looks three folders deep and into at most 5000 folders, never into hidden
// ones, node_modules or links.
//
// # Options
//
//   - LocalOptions.LowPriority: lets git and what it starts give way to other programs. Default: the priority of the
//     application.
package git
