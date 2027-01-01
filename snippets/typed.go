package snippets

import (
	"cmp"
	"errors"
)

// ErrHistory means that a command with a placeholder has a ! or ^ that an interactive shell may take for an entry of its
// history. Before the placeholder it changes where quotes begin and end or drops a line, after it it repeats the value.
var ErrHistory = errors.New("placeholder stands with a ! or ^ that a shell may take for its history")

// ErrComment means that a placeholder of a command stands after a comment that a shell may read as code where a person
// types or pastes the line.
var ErrComment = errors.New("placeholder stands after a comment that a shell may read as code")

// CheckTyped reports whether the line LineFor returns for a command keeps every value apart where a person has it in the
// input line of a shell too. An interactive zsh takes a comment for words, so the apostrophe in # don't opens a quote
// there, and the next one, which should begin a value, ends it. A placeholder after a comment with a quote, a
// backslash, $, a bracket or brace, < or a ! before a character is therefore an ErrComment, wherever the comment stands.
// A placeholder after a ! is an ErrHistory, unless the ! stands in single quotes, after a backslash or before a blank or
// =: zsh drops a ! with the double quote after it, and a line whose entry of the history is not found is dropped, while
// the next line of the command is read. A ! after a placeholder, such as !# or !!, is one too, since it may put the value
// into the line once more, but not one before a double quote, ; & | ( ) < or >, or in a pattern such as [!a-z]. A ^ at
// the beginning of a line counts as such a !. PowerShell does none of this, so for its commands only the errors of
// PlaceholdersFor remain.
func CheckTyped(shell, command string) error {
	ps, err := isPS(shell)
	if err != nil {
		return err
	}
	r := readCommand(command, ps)
	return errors.Join(r.err, cmp.Or(r.typed, r.repeated))
}
