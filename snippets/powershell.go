package snippets

import (
	"encoding/base64"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
)

// The values of Snippet.Shell. An empty Shell means ShellSh.
const (
	ShellSh         = "sh"
	ShellPowerShell = "powershell"
)

// PowerShellEnv is the environment variable that carries the values of a PowerShell call.
const PowerShellEnv = "SNIPPETS_ARGS"

// ErrShell means that a shell is neither sh nor powershell.
var ErrShell = errors.New("unknown shell")

// ShellOf returns the shell s is written for: ShellSh where Shell is empty.
func (s Snippet) ShellOf() string {
	if s.Shell == "" {
		return ShellSh
	}
	return s.Shell
}

var psDouble = strings.NewReplacer("'", "''", "\u2018", "\u2018\u2018", "\u2019", "\u2019\u2019", "\u201a", "\u201a\u201a", "\u201b", "\u201b\u201b")

// psQuote quotes s for PowerShell: single quotes, in which only quotes are special. The typographic single
// quotes count as quotes there, so they are doubled too.
func psQuote(s string) string { return "'" + psDouble.Replace(s) + "'" }

func isPS(shell string) (bool, error) {
	switch shell {
	case "", ShellSh:
		return false, nil
	case ShellPowerShell:
		return true, nil
	}
	return false, fmt.Errorf("%w: %q", ErrShell, shell)
}

// PlaceholdersFor is Placeholders for a command of the given shell: quotes and escapes differ there.
func PlaceholdersFor(shell, command string) (names []string, list bool, err error) {
	ps, err := isPS(shell)
	if err != nil {
		return nil, false, err
	}
	return placeholders(command, ps)
}

// LineFor is Line for a command of the given shell. For powershell each value stands in single quotes, in
// which PowerShell reads nothing but the quote itself.
func LineFor(shell, command string, v Values) (line string, listAt int, err error) {
	ps, err := isPS(shell)
	if err != nil {
		return "", -1, err
	}
	return lineIn(command, v, ps)
}

// PowerShell turns a command into a call for `powershell.exe args...` or `pwsh args...`: the arguments to
// start it with and the environment entry to add to its environment. The script holds no value: it reads
// each value from the entry, as base64 of its UTF-8 bytes, so neither the command line nor the PowerShell
// parser ever sees one. Each {{name}} becomes a variable and {} splats the list as separate arguments, so
// nothing a value holds is ever read as a command. The values are the named ones in the order Placeholders
// gives, then the list. A value with a NUL byte is refused with ErrNUL.
func PowerShell(command string, v Values) (args, env []string, err error) {
	parts, err := parse(command, true)
	if err != nil {
		return nil, nil, err
	}
	names, _, _ := placeholders(command, true)
	if err := v.check(names); err != nil {
		return nil, nil, err
	}
	var b strings.Builder
	b.WriteString("$ProgressPreference='SilentlyContinue'; " +
		"$snippet_a=@(([Environment]::GetEnvironmentVariable('" + PowerShellEnv + "') -split ',') | Where-Object { $_ } | " +
		"ForEach-Object { [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String($_.Substring(1))) }); " +
		"[Environment]::SetEnvironmentVariable('" + PowerShellEnv + "', $null); ")
	var items []string
	add := func(s string) { items = append(items, "."+base64.StdEncoding.EncodeToString([]byte(s))) }
	for i, n := range names {
		fmt.Fprintf(&b, "$snippet_v%d=$snippet_a[%d]; ", i, i)
		add(v.Named[n])
	}
	fmt.Fprintf(&b, "$snippet_list=@($snippet_a | Select-Object -Skip %d); ", len(names))
	for _, e := range v.List {
		add(e)
	}
	for _, p := range parts {
		switch p.kind {
		case 't':
			b.WriteString(p.text)
		case 'l':
			b.WriteString("@snippet_list")
		case 'n':
			b.WriteString("${snippet_v" + strconv.Itoa(slices.Index(names, p.text)) + "}")
		}
	}
	u := utf16.Encode([]rune(b.String()))
	raw := make([]byte, 0, 2*len(u))
	for _, c := range u {
		raw = append(raw, byte(c), byte(c>>8))
	}
	args = []string{"-NoLogo", "-NoProfile", "-NonInteractive", "-EncodedCommand", base64.StdEncoding.EncodeToString(raw)}
	return args, []string{PowerShellEnv + "=" + strings.Join(items, ",")}, nil
}
