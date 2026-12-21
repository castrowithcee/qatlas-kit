package snippets

import (
	"errors"
	"fmt"
	"unicode"
)

// Version is the newest format version this package reads and writes.
const Version = 1

// Snippet is one stored command. Its Command is data here and is never interpreted by this package.
type Snippet struct {
	Name    string   `yaml:"name"`
	Command string   `yaml:"command"`
	Tags    []string `yaml:"tags,omitempty"`
	// Files is a file name pattern the snippet applies to. The caller decides how it is matched.
	Files string `yaml:"files,omitempty"`
	// Confirm asks the user before the snippet runs.
	Confirm bool `yaml:"confirm,omitempty"`
	// Shell is the shell the command is written for: "sh" (the default) or "powershell".
	Shell string `yaml:"shell,omitempty"`
	// Keys maps a tool name to the key that runs the snippet in it.
	Keys map[string]string `yaml:"keys,omitempty"`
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
	return false
}

// check returns the key a problem belongs to and its reason, or an empty reason.
func (s Snippet) check() (key, reason string) {
	switch {
	case s.Name == "":
		return "name", "name must not be empty"
	case hasControl(s.Name):
		return "name", "name must not contain control characters"
	case s.Command == "":
		return "command", "command must not be empty"
	case hasControl(s.Command):
		return "command", "command must not contain control characters"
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
