package snippets

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"mvdan.cc/sh/v3/syntax"
)

// maxSyntax is the size in bytes up to which CheckSyntax reads a command. It bounds the time and the depth of the parser.
const maxSyntax = 16 << 10

// SyntaxError says where a command stops being right for its shell.
type SyntaxError struct {
	// Dialect is what Snippet.DialectOf gives for the command.
	Dialect string
	// Line and Column count from 1, and Column counts characters.
	Line, Column int
	// Fits are the dialects that read the whole command, where Dialect is empty and only the common ground is left.
	// Such a command is no mistake: it needs one of them as its Dialect.
	Fits []string
}

func (e *SyntaxError) Error() string {
	if len(e.Fits) > 0 {
		return fmt.Sprintf("line %d, column %d: only %s can read the command", e.Line, e.Column, strings.Join(e.Fits, " and "))
	}
	shell := e.Dialect
	if shell == "" {
		shell = ShellSh
	}
	return fmt.Sprintf("line %d, column %d: syntax error for %s", e.Line, e.Column, shell)
}

// CheckSyntax reads the command of s as its shell would and returns a *SyntaxError where it finds a mistake, or nil. It
// starts no program. Every placeholder counts as a plain word. A command without a dialect is read as POSIX sh, and as
// bash and zsh where that fails. A text, a command of PowerShell, one of more than 16 KiB and one the parser fails on
// are not checked, which is nil too. The error holds nothing of the command.
func (s Snippet) CheckSyntax() error {
	if s.KindOf() != KindCommand || s.ShellOf() != ShellSh || len(s.Command) > maxSyntax || !utf8.ValidString(s.Command) {
		return nil
	}
	text := []byte(s.Command)
	for _, p := range readCommand(s.Command, false).parts {
		if p.kind != 't' {
			// As long as the mark, so that every position stays.
			copy(text[p.at:], strings.Repeat("x", len(markAt(s.Command[p.at:]))))
		}
	}
	out := &SyntaxError{Dialect: s.DialectOf()}
	first := readAs(string(text), out.Dialect)
	if first.result == readNot || first.result == readWhole {
		return nil
	}
	at := first.at
	if out.Dialect == "" {
		if first.result == readForeign {
			at = -1
		}
		for _, dialect := range []string{DialectBash, DialectZsh} {
			switch r := readAs(string(text), dialect); r.result {
			case readNot:
				return nil
			case readWhole:
				out.Fits = append(out.Fits, dialect)
			case readMistake:
				// The one that came farthest knows what the others do not, so it is closest to the mistake.
				at = max(at, r.at)
			}
		}
		if at < 0 || len(out.Fits) > 0 {
			at = first.at
		}
	}
	before := s.Command[:min(at, len(s.Command))]
	line := before[strings.LastIndexByte(before, '\n')+1:]
	out.Line, out.Column = strings.Count(before, "\n")+1, utf8.RuneCountInString(line)+1
	return out
}

// result is what the parser makes of a command.
type result int

const (
	readNot result = iota // the parser itself failed
	readWhole
	readMistake
	readForeign // it is right in another shell
)

type reading struct {
	result result
	at     int // the byte where it stops
}

// parseShell is a seam for a parser that fails.
var parseShell = func(text string, lang syntax.LangVariant) error {
	_, err := syntax.NewParser(syntax.Variant(lang)).Parse(strings.NewReader(text), "")
	return err
}

// readAs reads text as the dialect, or as POSIX sh where it is empty.
func readAs(text, dialect string) (out reading) {
	defer func() {
		if recover() != nil {
			out = reading{}
		}
	}()
	lang := syntax.LangPOSIX
	switch dialect {
	case DialectBash:
		lang = syntax.LangBash
	case DialectZsh:
		lang = syntax.LangZsh
	}
	err := parseShell(text, lang)
	var wrong syntax.ParseError
	var other syntax.LangError
	switch {
	case err == nil:
		return reading{result: readWhole}
	case errors.As(err, &wrong):
		return reading{readMistake, int(wrong.Pos.Offset())}
	case errors.As(err, &other):
		return reading{readForeign, int(other.Pos.Offset())}
	}
	return reading{}
}
