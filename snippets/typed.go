package snippets

import "errors"

// ErrComment means that a placeholder of a command stands after a comment that a shell may read as code where a person
// types or pastes the line.
var ErrComment = errors.New("placeholder stands after a comment that a shell may read as code")

// CheckTyped reports whether the line LineFor returns for a command keeps every value apart where a person has it in the
// input line of a shell too. An interactive zsh takes a comment for words, so the apostrophe in # don't opens a quote
// there, and the next one, which should begin a value, ends it. A placeholder after a comment with a quote, a
// backslash, $, a bracket or brace, < or a ! before a character is therefore an ErrComment, wherever the comment stands.
// PowerShell reads comments, so for its commands only the errors of PlaceholdersFor remain.
func CheckTyped(shell, command string) error {
	ps, err := isPS(shell)
	if err != nil {
		return err
	}
	r := readCommand(command, ps)
	return errors.Join(r.err, r.typed)
}
