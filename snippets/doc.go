// Package snippets reads, checks and changes collections of stored commands and texts, and turns a command with
// placeholders into a call that keeps every value apart from the command. It never runs a command: that is the
// application's part, as it decides about host, rights and output.
//
// A Source is a folder with one YAML file for each snippet. It suits a Git repository that several devices share. A
// File is the older form, one YAML file with a list of commands of one line. The application names every path, the
// package has no default.
//
// # A source
//
//	<source>/
//	  qatlas-snippets.yaml     version: 1, name: <name to show>
//	  snippets/**/<id>.yaml    one snippet for each file, in folders if you like
//	  .qatlas-snippets/        lock and work of this device, ignored by Git
//
// This is the contract of the format, for a person or a program that writes such files. Every file holds one YAML
// document in UTF-8, a mapping of keys to values without aliases, of at most 64 KiB. The file qatlas-snippets.yaml has
// the format version, a whole number from 1, and an optional name on one line. Without the file or the key the version
// is 1. A snippet looks like this, and only name and text are required:
//
//	name: Release install
//	kind: command
//	text: |
//	  curl -fsSL https://example.com/{{project}}/v{{version}}/install.sh | sh
//	tags: [release, install]
//	os: [linux, macos]
//	shell: sh
//	variables:
//	  version:
//	    comment: without v, such as 0.3.0
//	    default: 0.3.0
//	    choices: [0.3.0, 0.2.0]
//	replaces: other/release-install
//	files: "*.log"
//	confirm: true
//	keys:
//	  viewer: l
//
// The keys in detail:
//
//   - name: the name to show, one line. Several snippets may have the same.
//   - text: the command or the text, of one line or more. A block after | keeps it as it is. The placeholders in it are
//     described below.
//   - kind: command, the default, or text. No shell reads a text, so it takes each value as it is.
//   - shell: the shell a command is written for, sh, the default, or powershell. A text has none. The application says
//     which shell runs at its target, and a snippet of the other shell is not offered to it.
//   - tags: a list of words on one line each.
//   - os: the systems the snippet is for, a list of linux, macos and windows. Empty means all of them.
//   - variables: help for the values of the named placeholders, by name: a comment, a default and a list of choices, all
//     optional. A name has letters, digits, - and _. A placeholder needs no entry, and an entry limits no value.
//   - replaces: the snippet of another source this one stands in for, as <source>/<id>.
//   - files: a file name pattern the snippet applies to, matched by the application.
//   - confirm: true asks before the snippet runs.
//   - keys: the key that runs the snippet in a tool, by the name of the tool.
//
// Line breaks and tabs are the only control characters, and only text and the values of variables may hold them. A
// carriage return is one of the others, so text from Windows needs plain line breaks. A key that is not in this list
// is kept and has no meaning. A wrong value of a key in the list makes the file damaged.
//
// # IDs
//
// The ID of a snippet is the path of its file below snippets, with / between the parts and without .yaml. It is made
// once and stays when the name changes, so replaces and other references hold. Every system must allow it: no part is
// empty, begins with a dot, ends with a dot or a space, is a name Windows keeps for a device, holds one of
// < > : " / \ | ? * or a control character, or is longer than 160 bytes. At most 8 folders lead to it. Two IDs that
// differ only in capital letters are the same, and only the first of the two files that can be read counts.
//
// Add makes the ID from the name: small letters, ä, ö, ü and ß spelled ae, oe, ue and ss, and - for everything that is
// not a to z or a digit, up to 60 characters. A name without any of them gives snippet. If anything in the source has
// the ID, a number follows, such as release-install-2. A program that writes files itself may choose any allowed ID.
//
// # Reading and changing a source
//
// Load returns the snippets, each with its ID and the revision of its file, and a Problem for each file it cannot use.
// A damaged file takes no other with it. Files with another ending than .yaml or .yml, and names that begin with a dot,
// are passed over. A snippet file that ends with .yml or .YAML is a Problem. A source holds at most 5000 files and
// folders below snippets, what is above is not read.
//
// Add, Change, Remove, Move and SetName write one file at a time and all at once, so a reader never sees a part.
// Change, Remove and Move take the revision a person saw and return ErrChanged, with nothing written, if the file has
// another one or is gone. A change of nothing leaves every byte. Another change keeps comments, order, unknown keys and
// the form of the values that stay. Known limit: it writes the file with an indentation of two and without blank lines
// between keys. A text of several lines is written as a block after |, except where it begins with a tab or a line of
// spaces or holds a character YAML has to escape: that one stands in double quotes. What would not be read back the
// same is refused. Remove also deletes a damaged file, which nothing else writes. Move copies the file byte for byte,
// keeps its ID where it is free, and deletes the original last, so an interruption leaves both. A second Move finishes
// it where the copy has the same ID.
//
// The folder .qatlas-snippets holds the lock of the whole source and the file a change is about to put in place. It has
// a .gitignore of its own that covers everything in it. Old contents are not kept: that is the part of the repository.
//
// # Taking a File over
//
// Import takes the snippets of a File into a Source: command becomes text, and the comments and unknown keys of each
// entry come along. An unknown key called kind, text, os, variables or replaces meant nothing in the File, so it gets
// old- in front of its name instead of a meaning. The File stays byte for byte as it is, so an older program can go on
// with it. The names taken over are remembered in a file whose path the application gives. It belongs to this device,
// so it lies outside of the source, and its lock and a folder backups lie beside it.
//
// An application calls Import before each Load. A name that an older program adds to the File comes with the next call.
// A name that was taken over never comes again, also after the snippet was changed, renamed or deleted in the source or
// changed in the File. A snippet the source holds already with the same content, from another device or an interrupted
// call, is not added twice. From a damaged or newer File nothing is taken, and the error says why. An entry a source
// cannot hold, as it is larger than 64 KiB, is named in the error, and the others are taken over.
//
// # A single file
//
//	# my snippets
//	version: 1
//	snippets:
//	  - name: list
//	    command: ls -l {}
//	    tags: [files]
//	    files: "*.log"
//	    confirm: true
//	    shell: powershell
//	    keys:
//	      viewer: l
//	  - name: copy
//	    command: cp {} {{target}}
//
// The keys mean the same as in a source. A name is unique in the file, and no value holds control characters, so a
// command has one line. An older program ignores shell, so it would take a PowerShell command for sh. File.Load reads
// the collection and the revision it read. Apply and ApplyFrom add, change, replace or remove snippets (Add, Change,
// Replace, Remove). Comments, order, unknown keys and the style of what did not change stay as they were. Known limit:
// blank lines between entries are lost when the file is written. A file without a version is read as version 1 and gets
// its version when it is written. A damaged file is a *FormatError with line and reason, and is never written.
//
// # Versions
//
// A source and a File each hold a format version. A new optional key does not raise it. Every newer version reads every
// older one, so an older collection is read as it is. A program writes a newer format only if the content needs
// it, so programs of different versions can share a collection as long as it does not. A collection of a newer format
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
// A command may have several lines. Placeholders follows quotes, comments, here-documents and here-strings over
// them, so the apostrophe in a comment such as # don't opens no quote for the next line. A placeholder in a comment,
// a here-document, ${ }, $(( )), an index as in a[{{i}}] or directly after $ is refused with ErrPosition. So is
// every placeholder that stands after something whose end depends on the shell, such as a case in $( ), an array or
// a here-document with an unusual mark: what is not surely safe is refused. A command without a placeholder is never
// refused.
//
// In a PowerShell command {} is also the empty script block, so \{} keeps it: the backslash is dropped, and {}
// stays in the command. Elsewhere a backslash is a backslash, as in a path. The backtick keeps the next byte as
// it is and is no quote. A placeholder in single or double quotes, typographic quotes included, or in a
// here-string is refused, and so is one in a comment, after --%, directly after $ or @ and in a $( ) inside a
// word. An empty hash table is therefore written @\{}. A placeholder is a word of its own: written against
// other text, as in {{name}}.txt, PowerShell reads it as a member access or as separate words. PlaceholdersFor
// and LineFor take the shell.
//
// A text is read by no shell, so Text puts each value into it as it is, and {{name}} may stand anywhere, also in
// quotes. {} is no placeholder there. \{{name}} is the text {{name}}, and \\{{name}} a backslash before the value.
//
// # Calls
//
// Script returns a script for `sh -c script sh args...` and the arguments. The script holds no value: each
// {{name}} becomes a quoted reference to an argument and {} becomes "$@", or a reference to each entry where a
// function, set or shift in the command may change "$@". The arguments are the named values in the order
// Placeholders gives, then the list. Line returns the command to show or edit, with each value in single
// quotes, and the byte position of the first {} in it, for the cursor, or -1. It has the lines of the command
// and of its values, and is meant for sh: a shell that reads # in a line typed by a person as text, as zsh
// does, may take it otherwise. In both forms the shell never reads a value or an entry as a command, and a
// value with a NUL byte is refused with ErrNUL. On Windows the arguments travel as one command line, which an
// MSYS sh splits by its own rules, so a value with quotes or a line break may arrive changed there.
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
// What the command itself does with its arguments, such as eval or let, is up to the person who wrote it.
//
// # Always enforced
//
// Every file is written for the current user only and under a lock, so two programs do not lose each other's change,
// and a change made since the revision a person saw is an ErrChanged. A collection with a newer format, a version that
// cannot be read or, in a File, a defect is never written, and neither is a damaged file of a Source. Aliases, several
// documents, a blank name or command, values a key does not allow and the control characters named above are refused,
// and so is a name in use twice in a File.
//
// What lies in a Source is not trusted. No link in it is followed, neither to read nor to write nor to delete, also
// not one that stays inside. Only the folder itself may be a link, as the application names it. The size of a file, the
// number of files and folders and their depth are limited, also for what is written. A source moves nothing into itself.
//
// Placeholders in quotes and in other places that would not keep a value apart are refused in a command, and values
// never enter a script.
//
// # Options
//
// The package has no options. The paths come with New, NewSource and Import, the values with Values.
package snippets
