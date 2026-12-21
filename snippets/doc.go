// Package snippets reads, checks and changes a versioned YAML collection of stored commands, and turns a
// command with placeholders into a call that keeps every value apart from the command. It never runs a
// command: that is the application's part, as it decides about host, rights and output.
//
// # Format
//
//	# my snippets
//	version: 1
//	snippets:
//	  - name: list
//	    command: ls -l {}
//	    tags: [files]
//	    files: "*.log"       # file name pattern, matched by the application
//	    confirm: true        # ask before it runs
//	    shell: powershell    # sh (default) or powershell
//	    keys:                # tool name to key
//	      viewer: l
//	  - name: copy
//	    command: cp {} {{target}}
//
// shell names the shell the command is written for, ShellSh (the default) or ShellPowerShell. The key is
// optional and does not raise the version. A file without it reads as before, every snippet for sh. Any other
// value is a *FormatError. An older program ignores the key, so it would take a PowerShell command for sh.
// The application says which shell runs at its target, and a snippet of the other shell is not offered to it.
//
// A snippet has a name, unique in the file, and a command, both required. Name, command, tags, pattern and
// keys hold no control characters. The path of the file comes from the application, the package has no
// default. Load reads the collection and the revision it read. Apply and ApplyFrom add, change, replace or
// remove snippets (Add, Change, Replace, Remove). Comments, order, unknown keys and the style of what did not
// change stay as they were. Known limit: blank lines between entries are lost when the file is written.
// A file without a version is read as version 1 and gets its version when it is written. A damaged file is a
// *FormatError with line and reason, and is never written.
//
// # Versions
//
// Every file holds a format version. A new optional key does not raise it. Every newer version reads every
// older one, so an older file is read as it is. A program writes a newer format only if the content needs
// it, so programs of different versions can share a file as long as it does not. A file of a newer format
// than the program knows is read as nothing, never written, and reported as a *NewerError: an update of the
// program is needed.
//
// # Placeholders
//
// {} stands for a list of entries, such as the selected files. {{name}} stands for a value the application
// asks for. A name has letters, digits, - and _. Anything else stays part of the command, so {{.Names}} is
// text. A backslash keeps the next byte as it is: \{} is the text {}. A placeholder in single or double
// quotes or in backticks is refused with ErrQuoted, as the shell would not keep its values apart there.
// Placeholders names what a command asks for, so an application can ask for it first.
//
// In a PowerShell command {} is also the empty script block, so \{} keeps it: the backslash is dropped, and
// {} stays in the command. Elsewhere a backslash is a backslash, as in a path. The backtick keeps the next
// byte as it is and is no quote. A placeholder in single or double quotes, typographic quotes included,
// is refused. A placeholder is a word of its own: written against other text, as in {{name}}.txt, PowerShell
// reads it as a member access or as separate words. PlaceholdersFor and LineFor take the shell.
//
// # Calls
//
// Script returns a script for `sh -c script sh args...` and the arguments. The script holds no value: each
// {{name}} becomes a quoted reference to an argument and {} becomes "$@". The arguments are the named
// values in the order Placeholders gives, then the list. Line returns one line to show or edit, with each
// value in single quotes, and the byte position of the first {} in it, for the cursor, or -1. In both forms the
// shell never reads a value or an entry as a command, and a value with a NUL byte is refused with ErrNUL.
// On Windows the arguments travel as one command line, which an MSYS sh splits by its own rules, so a value
// with quotes or a line break may arrive changed there.
//
// PowerShell returns the call for a command written for PowerShell: arguments for powershell.exe (Windows
// PowerShell 5.1) or pwsh (PowerShell 7) and one environment entry, PowerShellEnv, for the child process. The
// arguments hold the script as -EncodedCommand, and the script holds no value. The values travel in the entry,
// each as base64 of its UTF-8 bytes, and the script decodes them and removes the entry. So neither the command
// line, whose quotes the two versions treat differently, nor the PowerShell parser ever sees a value. Each
// {{name}} becomes a variable and {} splats the list, so every value and every entry stays one argument of
// the command and is never read as code or, with a leading -, as a parameter. LineFor returns the line, with
// each value in single quotes, in which PowerShell reads nothing but the quote. Known limit: when the command
// starts a program, Windows PowerShell 5.1 hands an argument with double quotes on to it without escaping
// them, so the program may read it changed. PowerShell 7 does not do that. Quotes in a value are no problem
// for cmdlets and functions.
//
// What the command itself does with its arguments, such as eval or arithmetic, is up to the person who wrote
// it.
//
// # Always enforced
//
// A file is written for the current user only and under a lock, so two programs do not lose each other's
// change, and a change made since the revision a person saw is an ErrChanged with ApplyFrom. A file with a
// newer format or a defect is never written. Aliases, several documents, a blank name, a name in use twice
// and control characters are refused. Placeholders in quotes are refused, and values never enter a script.
//
// # Options
//
// The package has no options. The path comes with New, the values with Values.
package snippets
