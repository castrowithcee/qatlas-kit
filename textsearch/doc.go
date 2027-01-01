// Package textsearch finds text in the files below a folder of any host of fsys, up to the whole host, and gives
// matches while it still searches.
//
// Start searches a Tree for a Query and returns a Search. Search.Since returns the matches and how far the search is
// (Status), and ends with Status.Done. Which files are searched is read by package filesearch, so the same folders are
// left out. The package reads the files over fsys; where the Tree allows it, rg or grep of the host search instead, and
// then no file is copied from the host.
//
// Tree.NetworkDrives and Tree.LowPriority do for a search what package filesearch describes, with the same limits.
// Search.NetworkDrives names the network drives left out; no program gets a file from one. With LowPriority the
// goroutines that read the files have low priority as well, and so do rg and grep.
//
// The package only reads. Paths and text come from the host unmasked and may hold terminal escape codes, as may
// SyntaxError.Detail, so quote them before showing them.
//
// # Always enforced
//
// No program is started unless Tree.UseRg, UseGrep, UseFind or UseGit asks for it, and none on a host with
// fsys.WindowsNames. Programs get their arguments without a shell, and neither the text nor a name from the host
// becomes an option. A text with a line break or a zero byte goes to no program. rg runs without its configuration.
//
// Only regular files are searched, and links are not followed. A file with a zero byte anywhere is not text and gives
// no match. Lines are matched without the carriage return of CRLF. A match keeps at most 400 bytes of its line.
// Tree.MaxLine is at most 16 MiB.
//
// # What Status counts
//
// Files is how many files are listed. Unreadable is how many files and folders gave nothing. Large is how many files
// are left out for Tree.MaxFileSize and LongLines how many lines for Tree.MaxLine. The package reading itself counts
// every such file and line; rg and grep count only those in which they found something, and grep also long lines of
// files that are not text.
//
// # The same matches in every way
//
// A regular expression is always one of Go. Every way gives the same matches, in another order of the files; the
// package checks each line a program finds. It reads the files itself although a program is allowed
//
//   - where the host lacks the program or xargs, or the program refuses the search;
//   - for an expression with more than letters, signs, groups, choices, repetitions, classes of ASCII letters and
//     digits and the ends of a line, for example with ".", a negated class or \b, which programs read differently;
//   - for a text with characters that do not show, other than the tab, or that is no UTF-8;
//   - where grep fails a short trial, as that of macOS does, which misses lines that are no UTF-8.
//
// That is slower for a host that is another device, since every file then comes over the connection. Status.Tool tells
// which way a search takes.
//
// # Options
//
//   - Tree.UseRg: rg of the host searches. Default: no.
//   - Tree.UseGrep: grep of the host searches where rg does not. Default: no; the package reads the files itself.
//   - Tree.UseFind, Tree.UseGit: as in filesearch.Tree. Default: off.
//   - Tree.Hidden, Tree.All: as in filesearch.Tree. Default: left out.
//   - Tree.MaxEntries, Tree.MaxBytes: as in filesearch.Tree.
//   - Tree.LowPriority: as in filesearch.Tree, also for the content of files. Default: usual priority.
//   - Tree.NetworkDrives: as in filesearch.Tree. Default: network drives are searched like any folder.
//   - Tree.MaxFileSize: the largest file that is searched; negative means no limit. Default: 100 MiB.
//   - Tree.MaxMatches: how many matching lines end the search. Default: 10,000.
//   - Tree.MaxLine: the longest line that is searched. Default: 1 MiB.
package textsearch
