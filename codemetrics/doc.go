// Package codemetrics measures the content of one source file: lines, Unicode characters, an estimate of the
// tokens, code, comment and blank lines, the longest comment blocks, the language and whether the file holds
// tests, and the functions with their length and complexity. Measure takes the path and the bytes of a file, where
// they come from is up to the application; it opens no file and starts no goroutine. MeasureProject measures all
// files of a project on the host of a git.Host, which it reads through that host's fsys.FS and asks its git about.
// The package only reads, keeps no state and runs nothing of the content.
//
// In a git working tree the files of a project are the tracked ones and the new ones git does not ignore, with
// what they hold now, uncommitted changes included; also where the root is a folder inside a working tree, only
// files below it count. Elsewhere, and on a host without git or without a way to run it, every file below the
// root is taken, and Result.Git is false. Submodules and, in a working tree, nested repositories are not entered.
// The application keeps a Result, as JSON for instance, and hands it back as Project.Previous, so that only
// changed files are read again.
//
// The language follows from the file name; Languages lists the known ones, every other file is Other.
// Comment and code lines are approximated from the comment and string syntax of the language, without a
// parser. A line with code and a trailing comment counts as code. For text, JSON and Other only lines,
// characters and blank lines are counted. Programming tells which languages count as code: sums of code lines
// over a project normally leave out the rest, Markdown included.
//
// Functions are found for Go, with the parser of the standard library, and approximately, by words and braces
// (Python by indentation, Ruby by "end"), for JavaScript, TypeScript, PHP, Java, Kotlin, C, C++, C#, Rust,
// Swift, Python, Ruby and shell. The approximation does not understand macros, preprocessor tricks or unusual
// syntax. Every other language has no functions, Vue, Svelte, Zig, Lua and PowerShell included. A closure or
// nested function counts to the function around it. The complexity is 1 plus the branches. A file whose
// functions cannot be read says so in File.FuncErr and keeps its other numbers.
//
// A binary file is not measured (ErrBinary), nor is a generated one (ErrGenerated). Contents, paths, output of git
// and an earlier Result are untrusted: no input makes the package panic. The preview of a comment block, the
// names of functions, File.FuncErr and Skipped.Error hold file content or names, and paths may hold line breaks
// and other control characters, so a user interface has to escape them.
//
// Another process can change the project while it is measured. A file is refused where it is another one than
// its folder listed, as far as the way to the host tells files apart; where it does not, as over SFTP and on
// Windows, a link put in place of a file or folder in that moment is followed.
//
// # Always enforced
//
//   - A NUL byte in the first 8000 bytes makes a file binary.
//   - A file is generated if its name is go.sum, yarn.lock or pnpm-lock.yaml or ends in .min.js or .min.css,
//     or if one of its first 5 lines is "// Code generated … DO NOT EDIT."; the mark is not looked for in
//     Markdown, text and JSON. A Go file is also generated if the parser finds that mark in front of the package
//     clause, however far down; that is not looked for in a file too large for the functions.
//   - Of one line only the first 64 KiB are looked at; characters are counted in full.
//   - A file keeps its 10 longest comment blocks, each with a preview of at most 100 characters.
//   - A file above 8 MiB has no functions. Braces nested deeper than 100000 levels give none either, nor does
//     Go code nested deeper than its parser allows. Of a function name at most the last 256 bytes are kept.
//   - LF and CRLF count alike, also in the characters. A byte that is no valid UTF-8 counts as one character.
//   - The token estimate is one token per 4 characters, rounded up. It is no count of any tokenizer.
//
// MeasureProject:
//
//   - Symbolic links below the root are never followed, neither as a file nor as a folder in a path, and no path
//     leads outside the root. Folders named ".git" are not taken as content.
//   - git is started only with git.ReadCall: no hook, no file system monitor, no text filter, no external diff and
//     no transport of the repository.
//   - A project has at most 200,000 files (ErrTooLarge). Of one answer of git 64 MiB are read: a longer list of
//     files is ErrTooLarge, a longer history sets Result.ChangesCut.
//   - Files and folders that cannot be read are listed in Result.Skipped; a folder git cannot read is missing
//     where nothing in it is tracked. A file whose path is no valid UTF-8 is counted in Result.BadNames only.
//   - Nothing is taken over from a Result of another RulesVersion or another root, and nothing of it is read as
//     a path.
//
// # Options
//
//   - Project.Skip: folders to leave out, by name or by path below the root. Default: none.
//   - Project.ChangedDays: counts the commits of that many days that change each file. Default: 0, no counting.
//   - Project.Previous: an earlier Result, whose unchanged files are not read again. Default: all files are read.
//   - Project.LowPriority: the measuring gives way to other programs, for processor and disk, as the goroutines
//     of package filesearch do. git is started with git.Call.LowPriority, which a way to another host may ignore.
//     Default: usual priority.
package codemetrics
