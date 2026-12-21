package snippets

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strconv"

	"go.yaml.in/yaml/v3"
)

// known are the keys of a Snippet. Every other key of an entry is left as it is.
var known = []string{"name", "command", "tags", "files", "confirm", "shell", "keys"}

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
		mergeEntry(c.seq.Content[i], &n)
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

// mergeEntry brings the known keys of next into dst. A value that did not change keeps its style, a changed
// one keeps its comments, and keys of dst that are not known stay.
func mergeEntry(dst, next *yaml.Node) {
	for i := 0; i+1 < len(next.Content); i += 2 {
		key, value := next.Content[i], next.Content[i+1]
		j := keyIndex(dst, key.Value)
		switch {
		case j < 0:
			dst.Content = append(dst.Content, key, value)
		case !equal(dst.Content[j+1], value):
			old := dst.Content[j+1]
			value.HeadComment, value.LineComment, value.FootComment = old.HeadComment, old.LineComment, old.FootComment
			dst.Content[j+1] = value
		}
	}
	for i := 0; i+1 < len(dst.Content); {
		if k := dst.Content[i].Value; slices.Contains(known, k) && keyIndex(next, k) < 0 {
			dst.Content = slices.Delete(dst.Content, i, i+2)
		} else {
			i += 2
		}
	}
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
	var out bytes.Buffer
	enc := yaml.NewEncoder(&out)
	enc.SetIndent(2)
	if err := errors.Join(enc.Encode(doc), enc.Close()); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
