package snippets

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Version is the newest format version this package reads and writes.
const Version = 1

// The values of Snippet.Kind. An empty Kind means KindCommand.
const (
	KindCommand = "command"
	KindText    = "text"
)

// The values of Snippet.OS.
const (
	OSLinux   = "linux"
	OSMacOS   = "macos"
	OSWindows = "windows"
)

// Snippet is one stored command or text. Its Command is data here and is never interpreted by this package. A File
// holds commands of one line; Kind, OS, Variables, Replaces, Translations and further lines need a Source.
type Snippet struct {
	Name string `yaml:"name"`
	// Kind says what Command is: "command" (the default) or "text", which no shell reads.
	Kind string `yaml:"-"`
	// Command is the command or the text. A file of a Source holds it under the key text.
	Command string   `yaml:"command"`
	Tags    []string `yaml:"tags,omitempty"`
	// OS lists the systems the snippet is for. Empty means all of them.
	OS []string `yaml:"-"`
	// Files is a file name pattern the snippet applies to. The caller decides how it is matched.
	Files string `yaml:"files,omitempty"`
	// Confirm asks the user before the snippet runs.
	Confirm bool `yaml:"confirm,omitempty"`
	// Shell is the shell the command is written for: "sh" (the default) or "powershell". A text has none.
	Shell string `yaml:"shell,omitempty"`
	// Dialect is "bash" or "zsh" where a command of ShellSh is written for that one. Empty means for all of them, and so
	// does any other value, which is kept. It decides what CheckSyntax accepts, and nothing else.
	Dialect string `yaml:"dialect,omitempty"`
	// Variables describe the values of the named placeholders, by name. A placeholder needs no entry.
	Variables map[string]Variable `yaml:"-"`
	// Keys maps a tool name to the key that runs the snippet in it.
	Keys map[string]string `yaml:"keys,omitempty"`
	// Replaces names the snippet of another source this one stands in for, as <source>/<id>.
	Replaces string `yaml:"-"`
	// Translations are the snippet in other languages, by a language tag such as de or de-AT. In chooses from them.
	Translations map[string]Translation `yaml:"-"`
}

// Variable helps a person to give the value of a placeholder. None of it limits the value.
type Variable struct {
	Comment string   `yaml:"comment,omitempty"`
	Default string   `yaml:"default,omitempty"`
	Choices []string `yaml:"choices,omitempty"`
}

// KindOf returns what s is: KindCommand where Kind is empty.
func (s Snippet) KindOf() string {
	if s.Kind == "" {
		return KindCommand
	}
	return s.Kind
}

var (
	// ErrNotFound means that no snippet has the given name.
	ErrNotFound = errors.New("snippet not found")
	// ErrExists means that another snippet already has the name.
	ErrExists = errors.New("snippet name already exists")
)

func hasControl(s string) bool {
	for _, r := range s {
		if unicode.IsControl(r) || unicode.In(r, unicode.Zl, unicode.Zp) {
			return true
		}
	}
	return !utf8.ValidString(s)
}

var withoutBreaks = strings.NewReplacer("\n", "", "\t", "")

// hasOtherControl is hasControl for a text of several lines, which may hold line breaks and tabs.
func hasOtherControl(s string) bool { return hasControl(withoutBreaks.Replace(s)) }

// check returns the key a problem of a snippet in a File belongs to and its reason, or an empty reason.
func (s Snippet) check() (key, reason string) {
	switch {
	case hasControl(s.Command):
		return "command", "command must not contain control characters"
	case s.KindOf() != KindCommand || len(s.OS) > 0 || len(s.Variables) > 0 || s.Replaces != "" || len(s.Translations) > 0:
		return "name", "kind text, os, variables, replaces and translations need a source with one file for each snippet"
	}
	return s.checkFields("command")
}

// checkInSource is check for a snippet in a Source.
func (s Snippet) checkInSource() (key, reason string) {
	switch {
	case s.Kind != "" && s.Kind != KindCommand && s.Kind != KindText:
		return "kind", `kind must be "command" or "text"`
	case hasOtherControl(s.Command):
		return "text", "text must not contain control characters other than line breaks and tabs"
	case s.Kind == KindText && s.Shell != "":
		return "shell", "a text has no shell"
	case hasControl(s.Replaces):
		return "replaces", "replaces must not contain control characters"
	}
	for _, system := range s.OS {
		if system != OSLinux && system != OSMacOS && system != OSWindows {
			return "os", `os must list "linux", "macos" or "windows"`
		}
	}
	for _, name := range slices.Sorted(maps.Keys(s.Variables)) {
		if !isVariable(name) {
			return "variables", fmt.Sprintf("variable %q must have only letters, digits, - and _", name)
		}
		v := s.Variables[name]
		if slices.ContainsFunc(append([]string{v.Comment, v.Default}, v.Choices...), hasOtherControl) {
			return "variables", fmt.Sprintf("variable %q must not contain control characters other than line breaks and tabs", name)
		}
	}
	if reason := s.checkTranslations(); reason != "" {
		return "translations", reason
	}
	return s.checkFields("text")
}

// isVariable reports whether a placeholder can have the name.
func isVariable(name string) bool {
	_, n := named("{{" + name + "}}")
	return n == len(name)+4
}

// checkFields checks what a File and a Source have in common. body is the key that holds Command.
func (s Snippet) checkFields(body string) (key, reason string) {
	switch {
	case s.Name == "":
		return "name", "name must not be empty"
	case hasControl(s.Name):
		return "name", "name must not contain control characters"
	case s.Command == "":
		return body, body + " must not be empty"
	case s.Shell != "" && s.Shell != ShellSh && s.Shell != ShellPowerShell:
		return "shell", `shell must be "sh" or "powershell"`
	case hasControl(s.Files):
		return "files", "files must not contain control characters"
	}
	for _, tag := range s.Tags {
		if tag == "" || hasControl(tag) {
			return "tags", "a tag must not be empty or contain control characters"
		}
	}
	for tool, key := range s.Keys {
		if tool == "" || key == "" || hasControl(tool) || hasControl(key) {
			return "keys", "a tool name and its key must not be empty or contain control characters"
		}
	}
	return "", ""
}

func (s Snippet) validate() error {
	if key, reason := s.check(); reason != "" {
		return fmt.Errorf("%s: %s", key, reason)
	}
	return nil
}
