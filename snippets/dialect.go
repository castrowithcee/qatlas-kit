package snippets

import (
	"maps"
	"slices"

	"go.yaml.in/yaml/v3"
)

// The values of Snippet.Dialect.
const (
	DialectBash = "bash"
	DialectZsh  = "zsh"
)

const dialectKey = "dialect"

// DialectOf returns the one shell a command of ShellSh is written for, DialectBash or DialectZsh. It is empty where the
// command is for every such shell, where Dialect holds a value this package does not know, and for everything that is
// no command of ShellSh.
func (s Snippet) DialectOf() string {
	if s.KindOf() == KindCommand && s.ShellOf() == ShellSh && (s.Dialect == DialectBash || s.Dialect == DialectZsh) {
		return s.Dialect
	}
	return ""
}

// oddDialect returns where m holds a dialect that is no single value, as a later version may write it, or -1.
func oddDialect(m *yaml.Node) int {
	if i := keyIndex(m, dialectKey); i >= 0 && m.Content[i+1].Kind != yaml.ScalarNode {
		return i
	}
	return -1
}

// decodeSnippet reads the mapping m into out, without a dialect that is no single value.
func decodeSnippet(m *yaml.Node, out any) error {
	if i := oddDialect(m); i >= 0 {
		rest := *m
		rest.Content = slices.Delete(slices.Clone(m.Content), i, i+2)
		m = &rest
	}
	return m.Decode(out)
}

// keeping returns k for a merge into m, which leaves a dialect there alone that decodeSnippet does not read.
func (k schema) keeping(m *yaml.Node) schema {
	if oddDialect(m) < 0 {
		return k
	}
	k = maps.Clone(k)
	delete(k, dialectKey)
	return k
}
