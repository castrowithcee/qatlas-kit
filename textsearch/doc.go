// Package textsearch finds text in the files below a folder of any host of fsys, up to the whole host, and gives
// matches while it still searches.
//
// Start searches a Tree for a Query and returns a Search. Search.Since returns the matches and how far the search is
// (Status), and ends with Status.Done. Which files are searched is read by package filesearch, so the same folders are
// left out. The package reads the files over fsys; where the Tree allows it, rg or grep of the host search instead, and
// then no file is copied from the host except where that program is missing.
//
// The package only reads. Paths, text and messages of a program (SyntaxError.Detail) come from the host unmasked and
// may hold terminal escape codes, so quote them before showing them.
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
// # Where the ways differ
//
// The ways give the same matches for plain text, apart from the order of the files and from these cases:
//
//   - A regular expression is that of the way which searches (Status.Tool): the syntax of Go, of rg or the extended
//     one of grep. \d, for example, is unknown to grep. Only Go lets "." match bytes that are no UTF-8. On a CRLF line
//     grep also lets "." match the carriage return.
//   - grep does not count combining marks as parts of a word, and not every grep knows every pair of large and small
//     letters, such as that of the German sharp s.
//   - The grep of BSD and macOS judges from the beginning of a file whether it is text, so it can give matches of a
//     file whose first zero byte comes late.
//
// # Options
//
//   - Tree.UseRg: rg of the host searches. Default: no.
//   - Tree.UseGrep: grep of the host searches where rg does not. Default: no; the package reads the files itself, as
//     it does where the program asked for is missing.
//   - Tree.UseFind, Tree.UseGit: as in filesearch.Tree. Default: off.
//   - Tree.Hidden, Tree.All: as in filesearch.Tree. Default: left out.
//   - Tree.MaxEntries, Tree.MaxBytes: as in filesearch.Tree.
//   - Tree.MaxFileSize: the largest file that is searched; negative means no limit. Default: 100 MiB.
//   - Tree.MaxMatches: how many matching lines end the search. Default: 10,000.
//   - Tree.MaxLine: the longest line that is searched. Default: 1 MiB.
package textsearch
