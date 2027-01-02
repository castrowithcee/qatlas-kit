// Package snippets reads, checks and changes collections of stored commands and texts, and turns a command with
// placeholders into a call that keeps every value apart from the command. It never runs a command: that is the
// application's part, as it decides about host, rights and output.
//
// A Source is a folder with one YAML file for each snippet, and with scripts beside them. It suits a Git repository
// that several devices share. A File is the older form, one YAML file with a list of commands of one line. The
// application names every path, the package has no default.
//
// # A source
//
//	<source>/
//	  qatlas-snippets.yaml     version: 1, name: <name to show>
//	  snippets/**/<id>.yaml    one snippet for each file, in folders if you like
//	  scripts/**/<path>        one script for each file, with metadata beside it in <path>.yaml if you like
//	  .qatlas-snippets/        lock and work of this device, ignored by Git
//
// This is the contract of the format, for a person or a program that writes such files. Every file but a script holds
// one YAML document in UTF-8, a mapping of keys to values without aliases, of at most 64 KiB. The file
// qatlas-snippets.yaml has the format version, a whole number from 1, and an optional name on one line. Without the
// file or the key the version is 1. A snippet looks like this, and only name and text are required:
//
//	name: Release install
//	kind: command
//	text: |
//	  curl -fsSL https://example.com/{{project}}/v{{version}}/install.sh | sh
//	tags: [release, install]
//	os: [linux, macos]
//	shell: sh
//	dialect: bash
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
//	translations:
//	  de:
//	    name: Version installieren
//	    variables:
//	      version:
//	        comment: ohne v, etwa 0.3.0
//
// The keys in detail:
//
//   - name: the name to show, one line. Several snippets may have the same.
//   - text: the command or the text, of one line or more. A block after | keeps it as it is. The placeholders in it are
//     described below.
//   - kind: command, the default, or text. No shell reads a text, so it takes each value as it is.
//   - shell: the shell a command is written for, sh, the default, or powershell. A text has none. The application says
//     which shell runs at its target, and a snippet of the other shell is not offered to it.
//   - dialect: bash or zsh for a command of sh that is written for that one shell. Without it the command is for sh,
//     bash and zsh alike, and so it is with any other value. Programs that do not know the key keep it and take the
//     command for one of sh. It changes only what the check of the syntax accepts.
//   - tags: a list of words on one line each.
//   - os: the systems the snippet is for, a list of linux, macos and windows. Empty means all of them.
//   - variables: help for the values of the named placeholders, by name: a comment, a default and a list of choices, all
//     optional. A name has letters, digits, - and _. A placeholder needs no entry, and an entry limits no value.
//   - replaces: the snippet of another source this one stands in for, as <source>/<id>.
//   - files: a file name pattern the snippet applies to, matched by the application.
//   - confirm: true asks before the snippet runs.
//   - keys: the key that runs the snippet in a tool, by the name of the tool.
//   - translations: the snippet in other languages, as described below.
//
// Line breaks and tabs are the only control characters, and only text and the values of variables may hold them. A
// carriage return is one of the others, so text from Windows needs plain line breaks. A key that is not in this list
// is kept and has no meaning. A wrong value of a key in the list, except of dialect, makes the file damaged.
//
// # Translations
//
// The fields of a snippet are its original, in whatever language. translations holds others under their language tag,
// such as de or de-AT, without regard to capital letters. Each may have a name, the comments of variables and, for a
// snippet of the kind text, the text. A command and a script stay the same in every language, and so do defaults and
// choices.
//
// Snippet.In and ScriptInfo.In give the snippet in one language. Each field comes from the closest translation that has
// it, so for de-AT from de-AT, then from de, and else from the original. Without a translation for the language that is
// the original.
//
// A variable has the same name in every language. A translated text must ask for the same values and refer to the same
// scripts as the original. If it does not, or if the snippet is a command, the original text is used, and
// Snippet.TextProblems says why. The file is not damaged by that. The name and the comments of the translation hold all
// the same.
//
// Change writes the original, and the translations as they stand in Snippet.Translations. So change a snippet as Load
// gave it, and not what In returned.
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
// Load returns the snippets, each with its ID and the revision of its file, the scripts, which are described below,
// and a Problem for each file it cannot use. A damaged file takes no other with it. Files with another ending than
// .yaml or .yml, and names that begin with a dot, are passed over. A snippet file that ends with .yml or .YAML is a
// Problem. A source holds at most 5000 files and folders below snippets, what is above is not read.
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
// Move does not take the scripts along that a snippet refers to, so in the other source it may miss them.
//
// The folder .qatlas-snippets holds the lock of the whole source and the file a change is about to put in place. It has
// a .gitignore of its own that covers everything in it. Old contents are not kept: that is the part of the repository.
// Locked runs work of the application under that lock, such as the commit of a repository.
//
// # Scripts
//
// Every file below scripts is a script, whatever its ending. Its path below that folder, with / and the ending, names
// it, such as backup/db.sh. The rules for an ID hold for this path too, and it holds no }} and does not end with }, as
// no reference could name it then. A file that breaks a rule is a Problem. Names that begin with a dot are passed
// over. Of two paths that differ only in capital letters the first counts. A source holds at most 2000 files and
// folders below scripts, and a script has at most 1 MiB. It may hold any bytes, and they are kept as they are.
//
// The metadata of backup/db.sh lie in backup/db.sh.yaml. They are optional and may hold the keys name, tags, os,
// variables, replaces, files, confirm, keys and translations with the meaning they have for a snippet, and args:
//
//	name: Save the database
//	args: "{{database}} --keep={{days}}"
//	variables:
//	  days:
//	    default: 7
//	confirm: true
//
// Without a name the file name is the name. The kind of a script is command and may be written as that. text and shell
// are refused, as the file is the text and names its interpreter. Any other key is kept and has no meaning. A file
// that ends with .yaml or .yml is never a script itself: one that belongs to no script, or ends with .yml or in
// capital letters, is a Problem. Damaged metadata are a Problem too. The script stays in the list under its file name
// with the reason in Err, but gives no call, as nobody knows whether it was to ask first.
//
// args are the arguments of the script on one line, which no shell reads. Spaces separate them. Single or double
// quotes keep what stands between them together and are dropped, so two quotes with nothing between them are an empty
// argument, and one kind is text inside the other. A backslash is a backslash. {{name}} may stand anywhere, also in
// quotes and inside of an argument, and the argument stays one whatever the value holds. {} stands for one argument
// for each entry. It must be an argument of its own, and in quotes it is text. There is no way to write the text
// {{name}} itself.
//
// The revision of a script stands for the file and its metadata together, so it changes with either. ReadScript
// returns the bytes, ChangeScript writes the metadata, WriteScript the bytes, and RemoveScript deletes both files. All
// of them take the revision a person saw, as for a snippet. A script that is a program for its owner stays one.
//
// AddScript writes a new script with its metadata, the metadata first, and never over anything that is there. AddVersion
// and AddScriptVersion make an own version of a snippet or a script of another source: a new file that keeps the comments
// and unknown keys of the original, which stays as it is. They take the revision of the original a person saw.
//
// RenameScript gives a script another path in the same source, with its metadata, and changes every reference to it in
// the snippets there. It writes the new files first, then the snippets, and deletes the old files last. So after an
// interruption every reference still names a script, both may be there, and the same call again finishes it, which the
// error says with ErrUnfinished. A snippet
// that is damaged or too large and may refer to the script stops it before anything is written. A path that is in use,
// also in other capital letters, is refused, so to change only the letters takes two steps over another name. A file
// that was renamed without this package is a missing script for the snippets that refer to it.
//
// # The interpreter of a script
//
// On Linux and macOS a first line with #! names the program, also behind a byte order mark and with the line breaks of
// Windows. It must be an absolute path. What follows it is one argument on Linux, and macOS splits it at blanks, as
// the systems do themselves. A first line that is longer than 511 bytes, holds control characters or names no such
// program gives no interpreter, and the ending does not stand in for it. Without #!, and always on Windows, the ending
// decides: sh for .sh, bash for .bash, and for .ps1 powershell.exe on Windows and pwsh elsewhere. Any other script has
// no interpreter. It is in the list, and Interpreter says why it gives no call.
//
// A PowerShell script must end with .ps1, as PowerShell runs no other file, and of its first line only the program
// counts, not its arguments. On Windows a path with [ ] * ? or ` is refused, as Windows PowerShell 5.1 may take it for
// a pattern and run another file. The execution policy there stays in force.
//
// # The call of a script
//
// StoredScript.Call returns a program with its arguments, to be started without a shell, and StoredScript.Line a line
// for a terminal with sh or PowerShell. A Target gives the path and the system where the script lies on another
// computer. The path is an argument of its own. One that is not absolute gets ./ in front, so a leading - or + makes
// no option of it, and nobody looks it up in the search path.
//
// PowerShell gets the call of its own script as described below for a command, so neither the path nor a value is read
// as code or as a parameter. Only a word such as -Name that stands in args itself, with letters, digits and _, names a
// parameter. The exit code is that of the script. In Call the script cannot ask a person, as PowerShell runs without a
// terminal. Program may be replaced by another PowerShell, such as pwsh on Windows. Known limit: in a line for Windows
// PowerShell 5.1 that starts another program, an argument that is empty or holds double quotes may arrive changed.
// What is said below about the arguments of an MSYS sh on Windows holds for a script too.
//
// # Taking a File over
//
// Import takes the snippets of a File into a Source: command becomes text, and the comments and unknown keys of each
// entry come along. An unknown key called kind, text, os, variables, replaces or translations meant nothing in the
// File, so it gets old- in front of its name instead of a meaning. The File stays byte for byte as it is, so an older
// program can go on with it. The names taken over are remembered in a file whose path the application gives. It belongs
// to this device, so it lies outside of the source, and its lock and a folder backups lie beside it.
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
// {} stands for a list of entries, such as the selected files. {{name}} stands for a value the application asks for. A
// name has letters, digits, - and _. {{script:path}} stands for the file of a script and is described below. Anything
// else stays part of the command, so {{.Names}} is text. A backslash keeps the next byte as it is: \{} is the text {}.
// Placeholders names what a command asks for, so an application can ask for it first.
//
// {{name}} and {{script:path}} may stand with or without quotes, alone or with text around them, and always give the
// same value. So in a finished command only the value has to be replaced. With release/1 for version the lines are:
//
//	sh          echo {{version}}                      echo 'release/1'
//	            echo '{{version}}'                    echo 'release/1'
//	            echo "{{version}}"                    echo 'release/1'
//	            curl "$host/{{version}}/file"         curl "$host/"'release/1'"/file"
//	            curl 'https://a.test/{{version}}'     curl 'https://a.test/release/1'
//	powershell  $env:VERSION = {{version}}            $env:VERSION = 'release/1'
//	            $env:VERSION = "{{version}}"          $env:VERSION = "release/1"
//	            irm "https://a.test/$x/{{version}}"   irm "https://a.test/$x/release/1"
//
// Double quotes of sh end before the value and begin again after it, so $, a backtick and ! in it stay text. In
// single quotes, and in all quotes of PowerShell, the value is escaped for them. In double quotes of sh \{{name}} is
// text, in single quotes and in PowerShell a backslash there is a backslash before the value.
//
// In a line for sh a value or an entry of {} with a line break or a carriage return has none of its own: it stands in
// $' ', with everything but letters, digits, - and _ as an octal escape, and single quotes around it end before it and
// begin again after it. With a and b on two lines for text:
//
//	sh          echo {{text}}                         echo $'a\012b'
//	            echo "see {{text}}"                   echo "see "$'a\012b'
//	            echo 'see {{text}}'                   echo 'see '$'a\012b'''
//
// In a command of several lines this holds for every value and entry with anything but letters, digits, - and _, also
// without a line break: with release/1 for version, echo {{version}} gives echo $'release\0571' there.
//
// bash, also as sh, and zsh give the command the value as it is. Known limit: a shell that does not know $' ', such as
// dash, gives the command the text with its escapes, such as $a\012b, and fish refuses the line. In a command of several
// lines this applies to values on one line too.
//
// Where quotes would not keep the value apart, the placeholder is refused with ErrQuoted: {} in any quotes, as each
// entry needs its own, every placeholder in backticks of sh, in $' ' and $" ", in a here-string, in $( ), ${ } or
// $(( )) within double quotes, and in quotes that do not end.
//
// A command may have several lines. Placeholders follows quotes, comments, here-documents and here-strings over
// them, so the apostrophe in a comment such as # don't opens no quote for the next line. A placeholder in a comment,
// a here-document, ${ }, $(( )), an index as in a[{{i}}], "a[{{i}}]" or "$a[{{i}}]" or directly after $ or, without
// quotes, $$ is refused with ErrPosition. So is every placeholder that stands after something whose end depends on the
// shell, such as a case in $( ), an array or a here-document with an unusual mark: what is not surely safe is refused.
// A command without a placeholder is never refused.
//
// In a PowerShell command {} is also the empty script block, so \{} keeps it: the backslash is dropped, and {}
// stays in the command. Elsewhere a backslash is a backslash, as in a path. The backtick keeps the next byte as
// it is and is no quote. In a parameter such as -name, though, PowerShell takes it for text, so every placeholder
// after a backtick there, as in -name`'{{value}}, is refused with ErrPosition: put quotes around the whole word.
// Typographic quotes are quotes too. A placeholder is refused in a comment, after --%, directly
// after $ or @ and in a $( ) inside a word. An empty hash table is therefore written @\{}. In double quotes it is
// refused directly after a variable, as in "$x{{name}}" or "$env:{{name}}", whose name the value would go on:
// "${x}{{name}}" is accepted. In quotes that are a part of a word it is refused after :name, as in a:b"{{name}}", and
// in single quotes also beside a variable or double quotes, as in $x/'{{name}}', where PowerShell reads the quotes or
// {0} in another way: "$x/{{name}}" is accepted. A placeholder without quotes is a word of its own: written against
// other text, as in {{name}}.txt, PowerShell reads it as a member access or as separate words, so put quotes around
// all of it. It is refused after a :name that begins a word or follows a member, as in :a{{name}} or $x.y:a{{name}},
// where quotes are text, and directly beside another placeholder or a string in the quotes the value gets, as in
// {{a}}{{b}} or 'a'{{name}}, where two quotes side by side are one in the text: "{{a}}{{b}}" is accepted. In a word
// with a variable, as in $x/{{name}}, the line has the value in double quotes: in single ones PowerShell reads {0} in
// it in another way. PlaceholdersFor and LineFor take the shell.
//
// A text is read by no shell, so Text puts each value into it as it is, and {{name}} may stand anywhere, also in
// quotes. {} is no placeholder there. \{{name}} is the text {{name}}, and \\{{name}} a backslash before the value.
//
// While a person still writes a command, a placeholder may stand in a wrong place for a moment. Snippet.Names and
// ScriptInfo.Names name the values it asks for then too.
//
// # Syntax
//
// Snippet.CheckSyntax says where a command of sh, bash or zsh has a syntax error, by line and character, and starts no
// program for it. It reads the command as Dialect says. Without one it reads it as POSIX sh. If that fails and bash or
// zsh reads the command, the error names them in Fits: then the command has no mistake and needs one of them as its
// Dialect. A placeholder counts as a plain word. Nothing else in this package asks for the check, so a command with a
// syntax error is stored and gives its call and line like any other. Known limit: the check is that of a parser and not
// of the shell itself, so it may judge a rare construct differently.
//
// # References to scripts
//
// {{script:backup/db.sh}} in the text of a snippet stands for the file of that script in the same source. The path
// ends at the first }} of the line. In a command it stands where a {{name}} may stand, is refused where that is
// refused, and is quoted as its value. A path that is not absolute gets ./ there, as in the call of a script. In
// a text it is the path as it is. \{{script:path}} is no reference, as for {{name}}. Known limit: Windows PowerShell
// 5.1 may take [ ] in a path after & for a pattern.
//
// It is no value to ask for. Snippet.Needs names the scripts beside the values. Contents.ScriptFiles gives the files
// for Values.Scripts, in the source or where the application says they lie on another computer. A script that the
// source does not hold gives no file, so the snippet gives no call. Contents.MissingScripts names it, and WithScript
// points a snippet to another one. The capital letters of a path count on every system. Where no file is given, each
// function that makes a call returns ErrNoScript, and so do Placeholders and PlaceholdersFor for every command with a
// reference: a reference never becomes part of a call as text.
//
// A File holds no scripts. A snippet in it that has such a text stays readable but gives no call, unless the
// application gives a file in Values.Scripts. After Import it refers to the scripts of the source.
//
// # Calls
//
// Script returns a script for `sh -c script sh args...` and the arguments. The script holds no value: each
// {{name}} becomes a quoted reference to an argument, also within quotes, and {} becomes "$@", or a reference to
// each entry where a function, set or shift in the command may change "$@". The arguments are the named values and
// the files of scripts in order of first use, then the list. Line returns the command to show or edit, with each
// value in single quotes or, where it or the command has a line break, in $' ', and the byte position of the first {} in
// it, for the cursor, or -1. It has the line breaks of the command and no others, and is meant for sh. In both forms
// the shell never reads a value or an entry as a command, and a value with a NUL byte is refused with ErrNUL. On Windows the
// arguments travel as one command line, which an MSYS sh splits by its own rules, so a value with quotes or a line break
// may arrive changed there.
//
// Where a line goes to the input line of a shell, call CheckTyped before. An interactive zsh takes a comment there for
// words. The apostrophe in # don't then opens a quote, the next one, which begins a value in a later line, ends it, and
// the value is read as code. So CheckTyped refuses a placeholder after a comment with a quote, a backslash, $, a bracket
// or brace, < or a ! before a character with ErrComment. A comment after the last placeholder and one of plain words
// pass. Known limit: such a shell still takes a comment that passes for the call of a command #, which it does not have.
//
// Such a shell also takes a ! before most characters for an entry of its history, even in double quotes. zsh drops the
// !" of "Done!" and reads the rest of the line with quotes the other way round. Where the history has no such entry, the
// shell drops the line, but reads the next one of the command. So CheckTyped refuses every placeholder after such a !
// with ErrHistory, in quotes or not, and a ! after a placeholder that may name an entry with its value, such as !#:1:t
// or !!. A ^ at the beginning of a line counts as such a !. A ! before a blank or =, after a backslash or in single
// quotes passes, but not in single quotes within double ones, as in "$(echo '!a')". It is best to keep every ! of the
// command in single quotes.
//
// PowerShell returns the call for a command written for PowerShell: arguments for powershell.exe (Windows
// PowerShell 5.1) or pwsh (PowerShell 7) and one environment entry, PowerShellEnv, for the child process. The
// arguments hold the script as -EncodedCommand, and the script holds no value. The values travel in the entry,
// each as base64 of its UTF-8 bytes, and the script decodes them and removes the entry. So neither the command
// line, whose quotes the two versions treat differently, nor the PowerShell parser ever sees a value. Each
// {{name}} becomes a variable, for which single quotes around it become double ones, and {} splats the list, so
// every value and every entry stays one argument of the command and is never read as code or, with a leading -, as a
// parameter. LineFor returns the line, with each value in single quotes, in which PowerShell reads nothing but the
// quote, in double quotes in a word with a variable, or escaped for the quotes it stands in. Known limit: when the
// command starts a program, Windows PowerShell 5.1 hands an argument with double quotes on to it without escaping them,
// so the program may read it changed. PowerShell 7 does not do that. Quotes in a value are no problem for cmdlets and
// functions.
//
// What the command itself does with its arguments is up to the person who wrote it. A program that runs an argument as
// code, such as eval, let, sh -c or ssh, does so with a value in that argument too, whatever quotes it stands in. For
// sh -c the value can be an argument of its own: sh -c 'rm -- "$1"' sh {{file}}.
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
// The path of a script and its first line are foreign text. Neither is read as a command, and the path never as an
// option. A script without a known interpreter, with damaged metadata or that is missing gives no call.
//
// Placeholders in places that would not keep a value apart, in quotes or not, are refused in a command, and values
// never enter a script. CheckTyped refuses the comments that a shell may read as code before a value, and a !
// that it may take for its history before a value or for one with that value.
//
// CheckSyntax says nothing for a command of more than 16 KiB, and nothing where the parser itself fails.
//
// # Options
//
// The package has no options. The paths come with New, NewSource and Import, the values with Values.
package snippets
