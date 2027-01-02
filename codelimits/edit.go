package codelimits

import (
	"slices"
	"strconv"
	"strings"
	"unicode"

	"go.yaml.in/yaml/v3"
)

// The changes below work on the nodes of the document, so that order, comments and unknown keys stay. Each
// reports whether it changed something.

func keyIndex(m *yaml.Node, key string) int {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return i
		}
	}
	return -1
}

// child is the value of key in the mapping m, nil where there is none.
func child(m *yaml.Node, key string) *yaml.Node {
	if i := keyIndex(m, key); i >= 0 {
		return m.Content[i+1]
	}
	return nil
}

func textNode(s string) *yaml.Node {
	n := &yaml.Node{}
	n.SetString(s)
	if strings.ContainsFunc(s, unicode.IsControl) && n.Tag == "!!str" {
		n.Style = yaml.DoubleQuotedStyle
	}
	return n
}

func intNode(v int) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.Itoa(v)}
}

func boolNode(v bool) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: strconv.FormatBool(v)}
}

func limitNode(l Limit) *yaml.Node {
	if l == Off {
		return textNode("off")
	}
	return intNode(int(l))
}

// setKey puts value under key of m and keeps the comments of what it replaces.
func setKey(m *yaml.Node, key string, value *yaml.Node) bool {
	m.Style = 0
	old := child(m, key)
	if old == nil {
		m.Content = append(m.Content, textNode(key), value)
		return true
	}
	if equal(old, value) {
		return false
	}
	head, line, foot := old.HeadComment, old.LineComment, old.FootComment
	*old = *value
	old.HeadComment, old.LineComment, old.FootComment = head, line, foot
	return true
}

func equal(a, b *yaml.Node) bool {
	return a.Kind == b.Kind && a.Tag == b.Tag && a.Value == b.Value && slices.EqualFunc(a.Content, b.Content, equal)
}

// removeKey drops key from m.
func removeKey(m *yaml.Node, key string) bool {
	i := keyIndex(m, key)
	if i < 0 {
		return false
	}
	m.Content = slices.Delete(m.Content, i, i+2)
	return true
}

// open returns the mapping or list under key, made where it is missing or empty.
func open(m *yaml.Node, key string, kind yaml.Kind) *yaml.Node {
	tag := "!!map"
	if kind == yaml.SequenceNode {
		tag = "!!seq"
	}
	n := child(m, key)
	if n == nil {
		n = &yaml.Node{Kind: kind, Tag: tag}
		m.Style = 0
		m.Content = append(m.Content, textNode(key), n)
	} else if isNull(n) {
		n.Kind, n.Tag, n.Value, n.Style = kind, tag, "", 0
	}
	return n
}

// prune drops key where nothing is left under it and no comment would be lost.
func prune(m *yaml.Node, key string) {
	i := keyIndex(m, key)
	if i < 0 {
		return
	}
	k, v := m.Content[i], m.Content[i+1]
	if len(v.Content) == 0 && k.HeadComment+k.LineComment+k.FootComment+v.HeadComment+v.LineComment+v.FootComment == "" {
		m.Content = slices.Delete(m.Content, i, i+2)
	}
}

// atLevel runs change on the settings of the project, or of all projects for an empty project.
func atLevel(root *yaml.Node, project string, create bool, change func(*yaml.Node) bool) bool {
	if project == "" {
		return change(root)
	}
	if !create {
		all := child(root, "projects")
		if all == nil || child(all, project) == nil {
			return false
		}
	}
	all := open(root, "projects", yaml.MappingNode)
	one := open(all, project, yaml.MappingNode)
	changed := change(one)
	prune(all, project)
	prune(root, "projects")
	return changed
}

// sameTarget reports whether the entry item is about the target and rule; an empty rule means every rule.
func sameTarget(item *yaml.Node, t Target, r Rule) bool {
	value := func(key string) string {
		if v := child(item, key); v != nil {
			s, _ := str(v, key)
			return s
		}
		return ""
	}
	return value("path") == t.Path && value("function") == t.Function && (r == "" || value("rule") == string(r))
}

// putEntry sets the values of the entry for the target and rule, and adds it where it is missing.
func putEntry(project *yaml.Node, list string, t Target, r Rule, set map[string]*yaml.Node, keys []string) bool {
	seq := open(project, list, yaml.SequenceNode)
	seq.Style = 0
	i := slices.IndexFunc(seq.Content, func(item *yaml.Node) bool { return sameTarget(item, t, r) })
	changed := false
	if i < 0 {
		item := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		setKey(item, "path", textNode(t.Path))
		if t.Function != "" {
			setKey(item, "function", textNode(t.Function))
		}
		setKey(item, "rule", textNode(string(r)))
		seq.Content, i, changed = append(seq.Content, item), len(seq.Content), true
	}
	for _, key := range keys {
		changed = setKey(seq.Content[i], key, set[key]) || changed
	}
	return changed
}

// removeEntries drops the entries of list that drop picks.
func removeEntries(project *yaml.Node, list string, drop func(*yaml.Node) bool) bool {
	seq := child(project, list)
	if seq == nil || seq.Kind != yaml.SequenceNode {
		return false
	}
	before := len(seq.Content)
	seq.Content = slices.DeleteFunc(seq.Content, drop)
	if len(seq.Content) == before {
		return false
	}
	prune(project, list)
	return true
}

// setVersion writes the version, in a file without one at its top where no comment stands.
func setVersion(root *yaml.Node) {
	if child(root, "version") != nil {
		return
	}
	at := 0
	if len(root.Content) > 0 && root.Content[0].HeadComment != "" {
		// The comment may be about the first key, so the version does not come between them.
		at = len(root.Content)
	}
	root.Content = slices.Insert(root.Content, at, textNode("version"), intNode(Version))
}

// expand writes out every alias below n, so that a change of one entry never changes another that shares it.
// measure has bounded the result and refused an alias that holds itself.
func expand(n *yaml.Node) {
	if n.Kind == yaml.AliasNode {
		head, line, foot := n.HeadComment, n.LineComment, n.FootComment
		*n = *clone(n.Alias)
		n.HeadComment, n.LineComment, n.FootComment = head, line, foot
	}
	for _, c := range n.Content {
		expand(c)
	}
}

func clone(n *yaml.Node) *yaml.Node {
	out := *n
	out.Content = make([]*yaml.Node, len(n.Content))
	for i, c := range n.Content {
		out.Content[i] = clone(c)
	}
	return &out
}

func dropAnchors(n *yaml.Node) {
	n.Anchor = ""
	for _, c := range n.Content {
		dropAnchors(c)
	}
}

func hasAlias(n *yaml.Node) bool {
	return n.Kind == yaml.AliasNode || slices.ContainsFunc(n.Content, hasAlias)
}
