// Package codelimits holds the limits of long files and functions in one YAML file, which several programs may
// share and a person may edit, and says what of a measurement of package codemetrics is over them.
//
// The application names the file: Open takes a path on this device, Over one on another host. Store.Load reads
// it, Config.For gives what is in force for a project, and Limits.Check or Limits.Evaluate compare measured
// files with it. Limits.Skip is what to hand to codemetrics.Project.Skip, Text lists the result for copying. The
// changes of Store are single operations, each applied to the file as it is at that moment.
//
// # Rules
//
// Each rule has one limit; a value is over it where it is larger. A rule is off, set to a number, or not set at
// a level, which leaves the choice to the level above.
//
//	rule             default   applies to
//	lines-code       500       source files without tests
//	chars-code       off
//	lines-test       1000      test files
//	chars-test       off
//	lines-markdown   300       Markdown
//	chars-markdown   20000
//	lines-other      off       every other file
//	chars-other      off
//	comment-ratio    off       comment lines in percent of the lines that are not blank
//	comment-block    off       lines of the longest comment block
//	func-lines       60        functions
//	func-complexity  15
//
// A test is a test whatever its language; else Markdown is Markdown, a language for which
// codemetrics.Programming is true is source, and everything else is other. The limit in force for a file or
// function is the first of: exception, frozen entry, value of the project, value for all projects, default.
//
// A function is named by its file and name. Names need not be unique in a file: all functions of one name count
// as one, with the largest length and the largest complexity. A function without a name, as broken source can
// give, is not checked.
//
// # Projects
//
// A project is the folder ProjectRoot returns: the main working tree of its repository, which all working trees
// share, or the folder itself without git. The key in the file is the absolute path on the host where file and
// project lie, written as package fsys writes paths.
//
// # Format
//
// The file is one YAML document. A missing or empty file sets nothing.
//
//	version: 1
//	limits:                      # for all projects
//	  lines-code: 600
//	  func-complexity: off       # off is not the same as left out
//	skip: [third_party/, vendor/, node_modules/]   # replaces the default list
//	display: true
//	notify-agents: false
//	projects:
//	  /home/me/shop:
//	    limits:
//	      chars-markdown: 40000
//	    skip: [web/generated/]   # beyond the list for all projects
//	    notify-agents: true
//	    exceptions:
//	      - path: docs/architecture.md
//	        rule: chars-markdown
//	        limit: 38910         # a number or off
//	        reason: one document on purpose
//	      - path: server/run.go
//	        function: Server.Run
//	        rule: func-lines
//	        limit: off
//	        reason: a plain table of routes
//	    frozen:
//	      - path: server/store.go
//	        rule: lines-code
//	        value: 900
//
// version is the format number, 1 where it is left out. display is on and notify-agents off where nothing sets
// them; what they mean is up to the application. A change keeps order, comments and keys this package does not
// know. The file is written with an indentation of two, so blank lines and another indentation of a hand edit
// are not kept, and aliases are written out. A change that changes nothing does not write.
//
// # Always enforced
//
//   - The content is not trusted. A file that is damaged, not a regular file, larger than MaxFileBytes, holds
//     more than one document, a key twice in one mapping, a merge key, too many values once its aliases are
//     written out, two entries for one target and rule, or a value of the wrong type or range is a *FormatError,
//     with the line where known. A format number above Version is a *NewerError. Neither is ever written over.
//     Unknown keys are kept and have no effect; an entry with an unknown rule is an error.
//   - On this device every write goes through configfile: under a lock across processes, on the file as it is
//     now, with a backup of the replaced bytes, atomically and private to the current user. Programs that write
//     at the same time lose nothing. A link is followed, and its target is written.
//   - Over a host there is no lock. The new content is put in place by a rename, private to the user, and the
//     change is refused with fsys.ErrChanged where the file changed since it was read. Another program that
//     writes in the instant between that check and the rename is not noticed.
//   - ProjectRoot asks git with git.Worktrees, which runs nothing of the repository. A folder git refuses, such as
//     one of another user, is an error and no project of its own.
//
// Paths and function names may hold control characters. Text writes them out; whatever else shows them has to
// escape them.
//
// # Options
//
// The package has no options.
package codelimits
