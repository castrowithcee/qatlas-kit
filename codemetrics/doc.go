// Package codemetrics measures the content of one source file: lines, Unicode characters, an estimate of the
// tokens, code, comment and blank lines, the longest comment blocks, the language and whether the file holds
// tests, and the functions with their length and complexity. Measure takes the path and the bytes of a file; where
// they come from is up to the application. The package opens no file, keeps no state, starts no goroutine and
// runs nothing of the content.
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
// A binary file is not measured (ErrBinary), nor is a generated one (ErrGenerated). The content and the path
// are untrusted: no input makes the package panic. The preview of a comment block, the names of functions and
// File.FuncErr are file content, which a user interface has to escape.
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
// # Options
//
// The package has no options.
package codemetrics
