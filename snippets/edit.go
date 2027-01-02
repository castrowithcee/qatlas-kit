package snippets

import (
	"fmt"
	"slices"
	"strconv"

	"go.yaml.in/yaml/v3"
)

// schema holds the keys of a mapping that belong to this package, each with those of the mapping below it. "*" stands
// for any key. Every other key is left as it is.
type schema map[string]schema

func (k schema) below(key string) (sub schema, known bool) {
	if sub, known = k[key]; !known {
		sub, known = k["*"]
	}
	return sub, known
}

var (
	anyKey = schema{"*": nil}
	inFile = schema{"name": nil, "command": nil, "tags": nil, "files": nil, "confirm": nil, "shell": nil, dialectKey: nil, "keys": anyKey}
)

// Op is one change of a collection, made by Add, Change, Replace or Remove.
type Op func(*collection) error

type collection struct {
	root  *yaml.Node
	seq   *yaml.Node // nil until the file has a list
	items []Snippet  // the snippets of seq, in its order
}

func (c *collection) index(name string) int {
	return slices.IndexFunc(c.items, func(s Snippet) bool { return s.Name == name })
}

func (c *collection) sequence() *yaml.Node {
	if c.seq == nil {
		c.seq = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		c.root.Content = append(c.root.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "snippets"}, c.seq)
	}
	return c.seq
}

// Add appends a snippet. A name in use is an ErrExists.
func Add(s Snippet) Op {
	return func(c *collection) error {
		if err := s.validate(); err != nil {
			return err
		}
		if c.index(s.Name) >= 0 {
			return fmt.Errorf("%w: %q", ErrExists, s.Name)
		}
		var n yaml.Node
		if err := n.Encode(s); err != nil {
			return err
		}
		seq := c.sequence()
		seq.Style = 0 // an empty list written as [] cannot hold entries on lines of their own
		seq.Content = append(seq.Content, &n)
		c.items = append(c.items, s)
		return nil
	}
}

// Change lets change edit the snippet called name. A missing name is an ErrNotFound, a new name in use an
// ErrExists.
func Change(name string, change func(*Snippet) error) Op {
	return func(c *collection) error {
		i := c.index(name)
		if i < 0 {
			return fmt.Errorf("%w: %q", ErrNotFound, name)
		}
		var old yaml.Node
		if err := old.Encode(c.items[i]); err != nil {
			return err
		}
		s := c.items[i]
		if err := change(&s); err != nil {
			return err
		}
		if err := s.validate(); err != nil {
			return err
		}
		if j := c.index(s.Name); j >= 0 && j != i {
			return fmt.Errorf("%w: %q", ErrExists, s.Name)
		}
		var n yaml.Node
		if err := n.Encode(s); err != nil {
			return err
		}
		merge(c.seq.Content[i], &old, &n, inFile.keeping(c.seq.Content[i]))
		c.items[i] = s
		return nil
	}
}

// Replace puts s in place of the snippet called name. Its position, comments and unknown keys stay.
func Replace(name string, s Snippet) Op {
	return Change(name, func(p *Snippet) error { *p = s; return nil })
}

// Remove deletes the snippet called name together with its comments.
func Remove(name string) Op {
	return func(c *collection) error {
		i := c.index(name)
		if i < 0 {
			return fmt.Errorf("%w: %q", ErrNotFound, name)
		}
		c.seq.Content = slices.Delete(c.seq.Content, i, i+1)
		c.items = slices.Delete(c.items, i, i+1)
		return nil
	}
}

func equal(a, b *yaml.Node) bool {
	return a.Kind == b.Kind && a.Tag == b.Tag && a.Value == b.Value && slices.EqualFunc(a.Content, b.Content, equal)
}

// merge brings what differs between the mappings old and next into dst, the mapping a person wrote for old. A value
// that did not change keeps its style, a changed one its comments, and keys of dst that are not known stay.
func merge(dst, old, next *yaml.Node, known schema) {
	for i := 0; i+1 < len(next.Content); i += 2 {
		key, value := next.Content[i], next.Content[i+1]
		before, j := child(old, key.Value), keyIndex(dst, key.Value)
		sub, _ := known.below(key.Value)
		switch {
		case before != nil && equal(before, value):
		case j < 0:
			if len(dst.Content) == 0 {
				dst.Style = 0 // an empty mapping written as {} cannot hold entries on lines of their own
			}
			dst.Content = append(dst.Content, key, value)
		case sub != nil && before != nil && dst.Content[j+1].Kind == yaml.MappingNode:
			merge(dst.Content[j+1], before, value, sub)
		default:
			dst.Content[j+1] = inPlaceOf(dst.Content[j+1], value)
		}
	}
	for i := 0; i+1 < len(dst.Content); {
		if _, ours := known.below(dst.Content[i].Value); ours && keyIndex(next, dst.Content[i].Value) < 0 {
			if i == 0 && len(dst.Content) > 2 {
				// A comment at the top may be about the whole.
				dst.Content[2].HeadComment = joinComments(dst.Content[0].HeadComment, dst.Content[2].HeadComment)
			}
			dst.Content = slices.Delete(dst.Content, i, i+2)
		} else {
			i += 2
		}
	}
}

// inPlaceOf returns value with the comments of old. A list also keeps its form and the entries it still has.
func inPlaceOf(old, value *yaml.Node) *yaml.Node {
	value.HeadComment, value.LineComment, value.FootComment = old.HeadComment, old.LineComment, old.FootComment
	if value.Kind != yaml.SequenceNode || old.Kind != yaml.SequenceNode || len(old.Content) == 0 {
		return value
	}
	value.Style = old.Style
	for i, item := range value.Content {
		if j := slices.IndexFunc(old.Content, func(o *yaml.Node) bool {
			return o.Kind == item.Kind && o.Value == item.Value && !isNull(o)
		}); j >= 0 {
			value.Content[i] = old.Content[j]
		}
	}
	return value
}

func joinComments(a, b string) string {
	if a == "" || b == "" {
		return a + b
	}
	return a + "\n" + b
}

// setVersion writes the version into a file without one, at its top where no comment stands.
func setVersion(root *yaml.Node) {
	if keyIndex(root, "version") >= 0 {
		return
	}
	at := 0
	if len(root.Content) > 0 && root.Content[0].HeadComment != "" {
		// The comment may be about the first key, so the version does not come between them.
		at = len(root.Content)
	}
	root.Content = slices.Insert(root.Content, at,
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "version"},
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.Itoa(Version)})
}

// apply returns data with the ops made. A damaged or newer file is refused.
func (f *File) apply(data []byte, ops []Op) ([]byte, error) {
	items, doc, err := f.parse(data)
	if err != nil {
		return nil, err
	}
	root := doc.Content[0]
	c := &collection{root: root, items: items}
	if list := child(root, "snippets"); list != nil {
		if isNull(list) {
			*list = yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq", HeadComment: list.HeadComment,
				LineComment: list.LineComment, FootComment: list.FootComment}
		}
		c.seq = list
	}
	for _, op := range ops {
		if err := op(c); err != nil {
			return nil, err
		}
	}
	setVersion(root)
	return encode(doc)
}
