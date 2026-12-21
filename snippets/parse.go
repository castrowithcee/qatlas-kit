package snippets

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// FormatError is a file that cannot be read. Such a file is never written.
type FormatError struct {
	Path string
	// Line is 0 where the reason names none.
	Line   int
	Reason string
}

func (e *FormatError) Error() string {
	if e.Line == 0 {
		return e.Path + ": " + e.Reason
	}
	return fmt.Sprintf("%s:%d: %s", e.Path, e.Line, e.Reason)
}

// NewerError is a file of a newer format than this package knows. Nothing is read from it and it is never
// written: the program needs an update.
type NewerError struct {
	Path         string
	Found, Known int
}

func (e *NewerError) Error() string {
	return fmt.Sprintf("%s: format version %d is newer than %d, the newest this program knows; update the program",
		e.Path, e.Found, e.Known)
}

var lineOf = regexp.MustCompile(`line (\d+): `)

func (f *File) formatError(err error) error {
	var typed *yaml.TypeError
	text := strings.TrimPrefix(err.Error(), "yaml: ")
	if errors.As(err, &typed) {
		text = typed.Errors[0]
	}
	out := &FormatError{Path: f.Path(), Reason: text}
	if at := lineOf.FindStringSubmatchIndex(text); at != nil {
		out.Line, _ = strconv.Atoi(text[at[2]:at[3]])
		out.Reason = text[at[1]:]
	}
	return out
}

func (f *File) errorAt(node *yaml.Node, format string, args ...any) error {
	return &FormatError{Path: f.Path(), Line: node.Line, Reason: fmt.Sprintf(format, args...)}
}

func keyIndex(m *yaml.Node, key string) int {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return i
		}
	}
	return -1
}

func child(m *yaml.Node, key string) *yaml.Node {
	if i := keyIndex(m, key); i >= 0 {
		return m.Content[i+1]
	}
	return nil
}

func isNull(n *yaml.Node) bool { return n.Kind == yaml.ScalarNode && n.Tag == "!!null" }

func findAlias(n *yaml.Node) *yaml.Node {
	if n.Kind == yaml.AliasNode {
		return n
	}
	for _, c := range n.Content {
		if a := findAlias(c); a != nil {
			return a
		}
	}
	return nil
}

// parse reads data. It returns the snippets and the document, whose top node is always a mapping. Empty data
// is an empty collection.
func (f *File) parse(data []byte) ([]Snippet, *yaml.Node, error) {
	doc := &yaml.Node{}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(doc); err != nil && !errors.Is(err, io.EOF) {
		return nil, nil, f.formatError(err)
	}
	if len(doc.Content) == 0 || isNull(doc.Content[0]) {
		// Comments alone stay: they hang on the document or on its empty value.
		root := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		if len(doc.Content) > 0 {
			root.HeadComment, root.FootComment = doc.Content[0].HeadComment, doc.Content[0].FootComment
		} else if len(bytes.TrimSpace(data)) > 0 {
			root.HeadComment = string(bytes.TrimSpace(data))
		}
		doc.Kind, doc.Content = yaml.DocumentNode, []*yaml.Node{root}
		return nil, doc, nil
	}
	switch err := dec.Decode(&yaml.Node{}); {
	case err == nil:
		return nil, nil, &FormatError{Path: f.Path(), Reason: "holds more than one YAML document"}
	case !errors.Is(err, io.EOF):
		return nil, nil, f.formatError(err)
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return nil, nil, f.errorAt(root, "must hold keys with values")
	}
	if node := child(root, "version"); node != nil {
		n, err := strconv.Atoi(node.Value)
		if err != nil || n < 1 {
			return nil, nil, f.errorAt(node, "version must be a whole number from 1")
		}
		if n > Version {
			return nil, nil, &NewerError{Path: f.Path(), Found: n, Known: Version}
		}
	}
	if a := findAlias(root); a != nil {
		return nil, nil, f.errorAt(a, "aliases are not supported")
	}
	var out []Snippet
	list := child(root, "snippets")
	if list == nil || isNull(list) {
		return out, doc, nil
	}
	if list.Kind != yaml.SequenceNode {
		return nil, nil, f.errorAt(list, "snippets must be a list")
	}
	seen := map[string]bool{}
	for _, entry := range list.Content {
		if entry.Kind != yaml.MappingNode {
			return nil, nil, f.errorAt(entry, "a snippet must hold keys with values")
		}
		var s Snippet
		if err := entry.Decode(&s); err != nil {
			return nil, nil, f.formatError(err)
		}
		if key, reason := s.check(); reason != "" {
			at := entry
			if n := child(entry, key); n != nil {
				at = n
			} else if n := child(entry, "name"); n != nil && key != "name" {
				at = n
			}
			return nil, nil, f.errorAt(at, "%s", reason)
		}
		if seen[s.Name] {
			return nil, nil, f.errorAt(child(entry, "name"), "name %q is used twice", s.Name)
		}
		seen[s.Name] = true
		out = append(out, s)
	}
	return out, doc, nil
}
