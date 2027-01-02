// Package git asks the installed Git about repositories: how a working tree stands (Status, FolderStatus, Head, Ignored),
// what a file changes (Compare), what the next commit holds and the last one says (Staged, LastCommit, MergeMessage), the
// history (Log, Count, Touched, CompareCommit), who last changed each line (Blame, Content), how two commits, branches or
// tags differ (Resolve, MergeBase, CountLines), the branches (Branches), the stash (Stashes), the working trees
// (Worktrees, Linked), numbers for an overview (Brief, Counter, Stamp), which repositories lie below a folder (Repos,
// Repo, IsRoot) and where they come from (Origins, PlaceOf). It changes them too: the index (Stage, Unstage, MoveLines),
// the working tree (Discard), commits (Commit, Amend), branches (Switch, NewBranch), the stash (StashPush, StashApply,
// StashPop, StashDrop), working trees (AddWorktree, RemoveWorktree) and remotes (Fetch, Pull, Push). It clones from a
// checked address (ParseSource, Clone).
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
// gone, *Error a refusal of git and ErrHeld an output that stayed open twice. The end of a context is its cause. The reasons
// to refuse a change, such as ErrStale, ErrBlocked or ErrRejected, are variables of their own.
//
// A repository is untrusted, with its configuration. Reading it runs nothing of it, but does not keep it from lying: names,
// messages and the texts of Error come as they are and can hold line breaks and terminal escape codes, so quote them before
// showing them. Its configuration can name another folder as its working tree. A change of the configuration between two
// starts of git can bring a program back. The git in the PATH and the configuration of the user and the system are trusted.
//
// Changing a repository runs what it names, as git in a shell does, so change only one whose programs may run:
//
//   - Stage, Unstage, MoveLines, Discard, StashPush, StashDrop and RemoveWorktree may run its text filters, but no hook.
//     StashApply and StashPop may also run its merge drivers.
//   - Commit, Amend, Switch, NewBranch, AddWorktree, Pull and Push run its hooks, and with them filters, the signing
//     program, merge drivers and whatever else its configuration names for the command.
//   - Fetch, Pull and Push use the addresses, the ssh command, the credential helpers and the remote programs of the
//     configuration.
//   - Clone runs the hooks and text filters of the configuration of the host, and with an Account none of them. It uses
//     the ssh command, the credential helpers, without an Account, and the rewritten addresses of that configuration.
//
// None of them runs a file system monitor. A change starts the git that changes exactly once, also with ErrHeld: that git
// has done its work, and its exit code counts. Reading calls that prepare a change may come before it.
//
// # Always enforced
//
// Reading runs no hook, file system monitor, text filter, external diff, text conversion, pager or check of a signature, and
// looks into no submodule beyond its commit. A repository with a filter or hook that cannot be switched off, because its name
// holds "=", is refused. Reading takes no optional lock, so git writes nothing, fetches no missing object, reaches no remote and
// asks nothing.
//
// A change asks nothing either: no password, passphrase or editor. Credentials come from what the host has, such as a
// helper or an agent. On this device ssh also runs in batch mode unless GIT_SSH_COMMAND, GIT_SSH or core.sshCommand name a
// command. Push never forces. A name of a branch that git does not take as such is refused, so none passes for an option.
// Discard changes nothing unless trash has taken what the working tree holds, and never deletes what took the place of the
// file or of a folder above it. RemoveWorktree never removes the main working tree, and without force none with a
// change or an untracked file, whatever the configuration says about showing those; ignored files go with it. A stash is
// named as "stash@{n}" only. MoveLines changes the index only, and only while the diff still is the one shown. User
// names, passwords and queries of addresses are masked in every Error, in Report and in what Commit and Amend pass on.
//
// ParseSource takes https, ssh and user@host:path only, refuses a password, a query or a fragment and every name that
// could pass for an option, takes the user name out of an https address and repeats no address in its errors. Clone
// checks the address again and lets git use https and ssh only, so no rewritten address starts a transport program or
// reaches a local path. It never replaces an entry, and removes only the hidden folder it made itself. An Account counts
// for the host and port of the checked address over https only; it stands in no list of processes, in no configuration,
// in no message and in no progress, no credential helper of the user gets it, and git then uses https only. Over a host
// with fsys.WindowsNames it is refused. In the text of an error the address is replaced.
//
// Paths count literally, and a revision is never an option. Variables that name another repository are not passed on.
//
// Git never gets more rights than the user has, see fsys.OwnRights. It ends with its context together with everything it
// started. Local gives it no terminal and, on Windows, no window. A git that has ended while another process holds its output
// open is not waited for longer than five seconds, over a slow connection a minute, and then runs once more. Over a host with
// fsys.WindowsNames such an output ends only with the context.
//
// Blame takes a commit only as a full ID, and no file of revisions to skip or mailmap elsewhere changes what it says.
//
// A diff is read up to 4 MiB (Diff.Cut), a prepared message up to 64 KiB. Counter counts no lines of untracked files beyond
// 1 MiB each, 8 MiB together or 1000 files. Repos looks three folders deep and into at most 5000 folders, never into hidden
// ones, node_modules or links.
//
// # Options
//
//   - LocalOptions.LowPriority: lets git and what it starts give way to other programs. Default: the priority of the
//     application.
//   - Call.LowPriority: the same for one call of a Host. Over hands it on to the way, which may ignore it. Default: off.
//   - CloneSpec.Account: logs in at an https address with a user and a password or token. Default: off.
//   - CloneSpec.TempPrefix: begins the name of the hidden folder of an unfinished clone. Default: that of fsys.
package git
