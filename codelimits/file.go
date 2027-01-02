package codelimits

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Version is the newest format number this package knows and the one it writes.
const Version = 1

// The limits of the file.
const (
	MaxFileBytes = 4 << 20

	// maxNodes bounds the values of the document with its aliases written out.
	maxNodes = 200_000
)

// FormatError is a file that cannot be read. It is never written.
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

// NewerError is a file with a newer format number. It is never written.
type NewerError struct {
	Path  string
	Found int
}

func (e *NewerError) Error() string {
	return fmt.Sprintf("%s: format version %d is newer than %d, the newest known here", e.Path, e.Found, Version)
}

// parse reads data, the content of the file at name, into its values and its document. Empty data is an empty
// file.
func parse(name string, data []byte) (Config, *yaml.Node, error) {
	var none Config
	fail := func(err error) (Config, *yaml.Node, error) {
		var newer *NewerError
		if errors.As(err, &newer) {
			return none, nil, err
		}
		return none, nil, formatError(name, err)
	}
	if len(data) > MaxFileBytes {
		return fail(errors.New("is too large"))
	}
	doc := &yaml.Node{}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(doc); err != nil && !errors.Is(err, io.EOF) {
		return fail(err)
	}
	if err := dec.Decode(&yaml.Node{}); !errors.Is(err, io.EOF) {
		return fail(errors.New("holds more than one YAML document or is damaged"))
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
		return none, doc, nil
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return fail(at(root, "must hold keys with values"))
	}
	if _, err := measure(root, map[*yaml.Node]int{}); err != nil {
		return fail(err)
	}
	if v := child(root, "version"); v != nil {
		n, err := strconv.Atoi(resolve(v).Value)
		if err != nil || n < 1 {
			return fail(at(v, "version must be a whole number from 1"))
		}
		if n > Version {
			return fail(&NewerError{Path: name, Found: n})
		}
	}
	c, err := readConfig(root)
	if err != nil {
		return fail(err)
	}
	return c, doc, nil
}

func readConfig(root *yaml.Node) (c Config, err error) {
	if c.Settings, err = readSettings(root); err != nil {
		return c, err
	}
	projects, err := mapping(child(root, "projects"), "projects")
	if err != nil {
		return c, err
	}
	c.Projects = map[string]Project{}
	for i := 0; i+1 < len(projects); i += 2 {
		key := projects[i].Value
		if !path.IsAbs(key) || path.Clean(key) != key {
			return c, at(projects[i], "a project is the absolute path of its folder with /, not %q", key)
		}
		node := resolve(projects[i+1])
		if _, err := mapping(node, "a project"); err != nil {
			return c, err
		}
		var p Project
		if p.Settings, err = readSettings(node); err != nil {
			return c, err
		}
		if p.Exceptions, err = readExceptions(child(node, "exceptions")); err != nil {
			return c, err
		}
		if p.Frozen, err = readFrozen(child(node, "frozen")); err != nil {
			return c, err
		}
		c.Projects[key] = p
	}
	return c, nil
}

func readSettings(node *yaml.Node) (Settings, error) {
	s := Settings{Limits: map[Rule]Limit{}, Switches: map[Switch]bool{}}
	limits, err := mapping(child(node, "limits"), "limits")
	if err != nil {
		return s, err
	}
	for i := 0; i+1 < len(limits); i += 2 {
		spec, ok := Rule(limits[i].Value).spec()
		if !ok {
			continue
		}
		if s.Limits[spec.rule], err = readLimit(limits[i+1], spec); err != nil {
			return s, err
		}
	}
	for _, name := range Switches() {
		v := child(node, string(name))
		if v == nil {
			continue
		}
		var on bool
		if resolve(v).Tag != "!!bool" || resolve(v).Decode(&on) != nil {
			return s, at(v, "%s must be true or false", name)
		}
		s.Switches[name] = on
	}
	if skip := child(node, "skip"); skip != nil && !isNull(resolve(skip)) {
		items, err := sequence(skip, "skip")
		if err != nil {
			return s, err
		}
		s.Skip = []string{}
		for _, item := range items {
			text, err := str(item, "a folder")
			if err == nil {
				err = checkFolder(text)
			}
			if err != nil {
				return s, at(item, "%w", err)
			}
			s.Skip = append(s.Skip, text)
		}
	}
	return s, nil
}

// checkFolder refuses what names no folder below the root of a project.
func checkFolder(entry string) error {
	clean := path.Clean(entry)
	if entry == "" || clean == "." || path.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, "../") {
		return fmt.Errorf("%q names no folder below the project", entry)
	}
	return nil
}

func readLimit(node *yaml.Node, spec ruleSpec) (Limit, error) {
	node = resolve(node)
	if node.Tag == "!!str" && node.Value == "off" {
		return Off, nil
	}
	var n int
	if node.Tag != "!!int" || node.Decode(&n) != nil || n < 0 || n > int(spec.most) {
		return 0, at(node, "%s must be a whole number from 0 to %d, or off", spec.rule, int(spec.most))
	}
	return Limit(n), nil
}

func readExceptions(node *yaml.Node) ([]Exception, error) {
	var out []Exception
	return out, readEntries(node, "exceptions", func(item *yaml.Node, t Target, spec ruleSpec) error {
		v := child(item, "limit")
		if v == nil {
			return at(item, "an exception needs a limit")
		}
		limit, err := readLimit(v, spec)
		if err != nil {
			return err
		}
		reason, err := str(child(item, "reason"), "reason")
		if err != nil || strings.TrimSpace(reason) == "" {
			return at(item, "an exception needs a reason")
		}
		out = append(out, Exception{t, spec.rule, limit, reason})
		return nil
	})
}

func readFrozen(node *yaml.Node) ([]Frozen, error) {
	var out []Frozen
	return out, readEntries(node, "frozen", func(item *yaml.Node, t Target, spec ruleSpec) error {
		v := child(item, "value")
		var n int
		if v == nil || resolve(v).Tag != "!!int" || resolve(v).Decode(&n) != nil || n < 0 || n > maxLimit {
			return at(item, "a frozen entry needs a value from 0 to %d", maxLimit)
		}
		out = append(out, Frozen{t, spec.rule, n})
		return nil
	})
}

// readEntries reads the target and rule of each entry of a list and hands the rest to one.
func readEntries(node *yaml.Node, what string, one func(*yaml.Node, Target, ruleSpec) error) error {
	if node == nil || isNull(resolve(node)) {
		return nil
	}
	items, err := sequence(node, what)
	if err != nil {
		return err
	}
	seen := map[targetRule]bool{}
	for _, item := range items {
		item = resolve(item)
		if item.Kind != yaml.MappingNode {
			return at(item, "an entry of %s holds keys with values", what)
		}
		name, err := str(child(item, "rule"), "rule")
		spec, ok := Rule(name).spec()
		if err != nil || !ok {
			return at(item, "an entry needs a known rule")
		}
		var t Target
		if t.Path, err = str(child(item, "path"), "path"); err == nil {
			err = checkRelative(t.Path)
		}
		if err != nil {
			return at(item, "%w", err)
		}
		if f := child(item, "function"); f != nil {
			if t.Function, err = str(f, "function"); err != nil {
				return at(item, "%w", err)
			}
		}
		if spec.rule.PerFunction() != (t.Function != "") {
			return at(item, "a function belongs to the rules %s and %s, and only to them", FuncLines, FuncComplexity)
		}
		if seen[targetRule{t, spec.rule}] {
			return at(item, "%s has two entries for one file and rule", what)
		}
		seen[targetRule{t, spec.rule}] = true
		if err := one(item, t, spec); err != nil {
			return err
		}
	}
	return nil
}

func checkRelative(p string) error {
	if p == "" || p == "." || path.IsAbs(p) || slices.Contains(strings.Split(p, "/"), "..") || path.Clean(p) != p {
		return fmt.Errorf("%q is no path relative to the project, write it with / and without .. or a leading /", p)
	}
	return nil
}

func isNull(n *yaml.Node) bool { return n.Kind == yaml.ScalarNode && n.Tag == "!!null" }

// mapping returns the keys and values of node; an absent or empty one has none.
func mapping(node *yaml.Node, what string) ([]*yaml.Node, error) {
	if node == nil || isNull(resolve(node)) {
		return nil, nil
	}
	if resolve(node).Kind != yaml.MappingNode {
		return nil, at(node, "%s must hold keys with values", what)
	}
	return resolve(node).Content, nil
}

func sequence(node *yaml.Node, what string) ([]*yaml.Node, error) {
	if resolve(node).Kind != yaml.SequenceNode {
		return nil, at(node, "%s must be a list", what)
	}
	return resolve(node).Content, nil
}

func str(node *yaml.Node, what string) (string, error) {
	var s string
	if node == nil {
		return "", fmt.Errorf("%s is missing", what)
	}
	n := resolve(node)
	if n.Kind != yaml.ScalarNode || n.Tag != "!!str" && n.Tag != "!!binary" || n.Decode(&s) != nil {
		return "", at(node, "%s must be text", what)
	}
	return s, nil
}

func resolve(n *yaml.Node) *yaml.Node {
	if n.Kind == yaml.AliasNode {
		return n.Alias
	}
	return n
}

// measure counts the values below n with aliases written out and refuses what must not be expanded or is ambiguous.
func measure(n *yaml.Node, seen map[*yaml.Node]int) (int, error) {
	n = resolve(n)
	if size, ok := seen[n]; ok {
		if size == 0 {
			return 0, at(n, "an alias holds itself")
		}
		return size, nil
	}
	seen[n] = 0
	if n.Kind == yaml.MappingNode {
		keys := map[string]bool{}
		for i := 0; i+1 < len(n.Content); i += 2 {
			key := n.Content[i]
			if key.Kind != yaml.ScalarNode || key.Tag == "!!merge" {
				return 0, at(key, "a key must be plain text, merge keys are not supported")
			}
			if keys[key.Value] {
				return 0, at(key, "key %q is there twice", key.Value)
			}
			keys[key.Value] = true
		}
	}
	size := 1
	for _, c := range n.Content {
		s, err := measure(c, seen)
		if err != nil {
			return 0, err
		}
		if size += s; size > maxNodes {
			return 0, at(n, "holds too many values")
		}
	}
	seen[n] = size
	return size, nil
}

var lineOf = regexp.MustCompile(`line (\d+): `)

// formatError takes the line out of the text of err.
func formatError(name string, err error) error {
	out := &FormatError{Path: name, Reason: err.Error()}
	if at := lineOf.FindStringSubmatchIndex(out.Reason); at != nil {
		out.Line, _ = strconv.Atoi(out.Reason[at[2]:at[3]])
		out.Reason = out.Reason[at[1]:]
	}
	return out
}

// at is an error about the value of node.
func at(node *yaml.Node, format string, args ...any) error {
	err := fmt.Errorf(format, args...)
	if lineOf.MatchString(err.Error()) {
		return err
	}
	return fmt.Errorf("line %d: %w", node.Line, err)
}
