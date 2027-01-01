// Package filesearch finds files and folders below a folder of any host of fsys by a part of their path or by their
// name, up to the whole host, and gives matches while the tree is still read.
//
// Read starts to read a Tree and returns an Index, which fills until the reading ends or its context does.
// Index.Status says how far it is and whether a limit was reached (Status.Cut); Index.Wait returns once it has
// ended. A Finder matches the index against a query at any time, also while it fills, and Marks tells which bytes
// of a path the query matches. Finder.FindName matches only the name of each entry, without regard to case, against
// a NamePattern: Wildcard takes a text with *, Expression a regular expression of Go. A folder that cannot be read
// is counted in Status.Unreadable and is no failure; a root that cannot be read and a lost connection end the
// reading with Status.Err.
//
// The package only reads. Names come from the host as bytes and may hold a line break or terminal escape codes, so
// quote them before showing them.
//
// # Network drives
//
// Tree.NetworkDrives leaves out the network drives below the root. They are never listed, no file in them is read, and
// Index.NetworkDrives names those the reading has come to. The package cannot know what the host of Tree.Files is, so
// the application hands over a function that does: local.NetworkDrives of package fsys/local for this device, also where
// Tree.Files is an access of its own with the same paths. What the function does not return, such as a drive of a kind
// it does not know, is read. So is the root, also on a network drive. The function runs once before the first folder is
// listed, so a drive that comes later is read.
//
// A drive that no longer answers can hold up whoever asks for it. The package hands over its path with fsys.NameOnly,
// so package fsys/local does not ask about it while it lists the folder around; another way that asks can still hang,
// and so can find. Git would enter a drive, so it is not asked about a repository with one in it, of which then nothing
// is left out for Git.
//
// # Low priority
//
// With Tree.LowPriority every goroutine of the package that reads folders has a thread of its own with low priority for
// processor and disk, which ends with it: a nice value 10 higher and the idle class for the disk on Linux, the
// background state on macOS and the background mode on Windows. No other goroutine gets slower. Where the system
// refuses, the reading goes on as usual. Programs are started with fsys.Command.LowPriority, which a way may ignore.
// Goroutines and threads that Tree.Files starts itself to read keep their priority, and a Finder has that of its caller.
//
// # Always enforced
//
// No program is started unless Tree.UseFind or Tree.UseGit asks for it. Programs get their arguments without a
// shell, and no name from the host becomes an option; Git runs with core.fsmonitor off, so that a repository
// names no program to start.
//
// Links are entries and are never followed below the root. A root that is itself a link to a folder is read
// through it. A search from above leaves out the folders of System, also with All and UseFind. They are
// recognised by their path: a root that is one of them or lies below one is read as asked, and a link as root is
// judged by its own path, not by its target.
//
// The reading keeps to the rights of the user (fsys.OwnRights). Names that would lead out of the tree are
// skipped. Git may say up to 16 MiB about one repository, beyond which nothing of it is left out, and a name from
// find may have up to 64 KiB, beyond which the reading fails.
//
// # Options
//
//   - Tree.UseFind: the find of the host reads the tree, for a host that is another device. Default: the folders
//     are listed. They are listed as well without find and on a host with fsys.WindowsNames.
//   - Tree.UseGit: Git says what it ignores, which is left out. Default: nothing is left out for Git.
//   - Tree.Hidden: also entries whose name begins with a dot or that the system hides. Default: left out.
//   - Tree.All: also the folders of Excluded and, with UseGit, what Git ignores. Default: left out.
//   - Tree.Regular: only folders and regular files. Default: every entry.
//   - Tree.MaxEntries: how many entries the index takes. Default: 1,000,000.
//   - Tree.MaxBytes: how long all paths together may be. Default: 200 MiB.
//   - Tree.LowPriority: the reading and its programs give way to others, see above. Default: usual priority.
//   - Tree.NetworkDrives: says which network drives to leave out, see above. Default: they are read like any folder.
//   - Wildcard's text: with a * the whole name has to match, * standing for any characters; without one the name
//     has to contain the text. An empty text and one of only stars match every name, as the zero NamePattern does.
//   - Expression's expr: matches anywhere in the name unless anchored; an invalid one is ErrExpression.
//   - NewFinder's limit: how many of the best matches a Finder keeps. There is no default.
package filesearch
