package favorites

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"regexp"
	"strconv"

	"go.yaml.in/yaml/v3"

	"github.com/castrowithcee/qatlas-kit/configfile"
)

// Version is the newest format number this package knows and the one it writes.
const Version = 1

// The limits of the file.
const (
	MaxFileBytes = 1 << 20
	MaxEntries   = 5000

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

type document struct {
	Favorites []Favorite `yaml:"favorites"`
}

var errUnchanged = errors.New("unchanged")

type file struct{ disk *configfile.Store[[]byte] }

func (f *file) open(filePath string) (err error) {
	same := func(b []byte) ([]byte, error) { return b, nil }
	f.disk, err = configfile.NewStore(filePath, configfile.Codec[[]byte]{
		Encode: same, Decode: same,
		Validate: func(b []byte) error { _, _, err := f.parse(b); return err },
	}, configfile.WithPrivateReplace())
	return err
}

// guard refuses, before anything is read, what would block the read or fill the memory.
func (f *file) guard() error {
	info, err := os.Stat(f.disk.Path())
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return err
	case !info.Mode().IsRegular():
		return &FormatError{Path: f.disk.Path(), Reason: "is not a regular file"}
	case info.Size() > MaxFileBytes:
		return &FormatError{Path: f.disk.Path(), Reason: "is too large"}
	}
	return nil
}

func (f *file) load() ([]Favorite, error) {
	if err := f.guard(); err != nil {
		return nil, err
	}
	data, _, err := f.disk.Snapshot()
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	value, _, err := f.parse(data)
	if err != nil {
		return nil, err
	}
	return value.Favorites, nil
}

// update changes the file as it is now, under its lock, so changes made meanwhile stay.
func (f *file) update(change func([]Favorite) []Favorite) error {
	if err := f.guard(); err != nil {
		return err
	}
	_, err := f.disk.Update(func(data []byte) ([]byte, error) { return f.apply(data, change) })
	if errors.Is(err, errUnchanged) {
		return nil
	}
	return err
}

// apply returns data with the change, or errUnchanged.
func (f *file) apply(data []byte, change func([]Favorite) []Favorite) ([]byte, error) {
	value, doc, err := f.parse(data)
	if err != nil {
		return nil, err
	}
	var before, after yaml.Node
	if err := before.Encode(value); err != nil {
		return nil, err
	}
	value.Favorites = change(value.Favorites)
	if len(value.Favorites) > MaxEntries {
		return nil, errors.New("too many favorites")
	}
	for _, one := range value.Favorites {
		if err := one.check(); err != nil {
			return nil, err
		}
	}
	if err := after.Encode(value); err != nil {
		return nil, err
	}
	if equal(&before, &after) {
		return nil, errUnchanged
	}
	root := doc.Content[0]
	if hasAlias(root) {
		expand(root)
		dropAnchors(root)
	}
	setVersion(root, Version)
	merge(root, &before, &after, []string{"host", "path"})
	var out bytes.Buffer
	enc := yaml.NewEncoder(&out)
	enc.SetIndent(2)
	if err := errors.Join(enc.Encode(doc), enc.Close()); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// parse reads data. Empty data gives no favorites.
func (f *file) parse(data []byte) (document, *yaml.Node, error) {
	var value document
	fail := func(line int, reason string) (document, *yaml.Node, error) {
		return document{}, nil, &FormatError{Path: f.disk.Path(), Line: line, Reason: reason}
	}
	if len(data) > MaxFileBytes {
		return fail(0, "is too large")
	}
	doc := &yaml.Node{}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(doc); err != nil && !errors.Is(err, io.EOF) {
		return document{}, nil, f.formatError(err)
	}
	if err := dec.Decode(&yaml.Node{}); !errors.Is(err, io.EOF) {
		return fail(0, "holds more than one YAML document or is damaged")
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind == yaml.ScalarNode && doc.Content[0].Tag == "!!null" {
		// Comments alone stay: they hang on the document or on its empty value.
		root := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		if len(doc.Content) > 0 {
			root.HeadComment, root.FootComment = doc.Content[0].HeadComment, doc.Content[0].FootComment
		} else if len(bytes.TrimSpace(data)) > 0 {
			root.HeadComment = string(bytes.TrimSpace(data))
		}
		doc.Kind, doc.Content = yaml.DocumentNode, []*yaml.Node{root}
		return value, doc, nil
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return fail(root.Line, "must hold keys with values")
	}
	if _, err := measure(root, map[*yaml.Node]int{}); err != nil {
		return document{}, nil, f.formatError(err)
	}
	if i := keyIndex(root, "version"); i >= 0 {
		node := root.Content[i+1]
		n, err := strconv.Atoi(node.Value)
		if err != nil || n < 1 {
			return fail(node.Line, "version must be a whole number from 1")
		}
		if n > Version {
			return document{}, nil, &NewerError{Path: f.disk.Path(), Found: n}
		}
	}
	// The decoder skips an empty entry, so the entries would no longer match those of the document.
	if list := child(root, "favorites"); list != nil {
		for _, item := range resolve(list).Content {
			if resolve(item).Kind != yaml.MappingNode {
				return fail(item.Line, "an entry needs a path")
			}
		}
	}
	if err := root.Decode(&value); err != nil {
		return document{}, nil, f.formatError(err)
	}
	if len(value.Favorites) > MaxEntries {
		return fail(0, "holds too many favorites")
	}
	return value, doc, nil
}

func resolve(n *yaml.Node) *yaml.Node {
	if n.Kind == yaml.AliasNode {
		return n.Alias
	}
	return n
}

// measure counts the values below n with aliases written out and refuses what must not be expanded or is ambiguous.
func measure(n *yaml.Node, seen map[*yaml.Node]int) (int, error) {
	if n.Kind == yaml.AliasNode {
		n = n.Alias
	}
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

// UnmarshalYAML reads a favorite; a kind left out is a folder.
func (f *Favorite) UnmarshalYAML(node *yaml.Node) error {
	type plain Favorite
	if tags := child(node, "tags"); tags != nil {
		for _, tag := range resolve(tags).Content {
			if resolve(tag).Tag == "!!null" {
				return at(tag, "a tag is empty")
			}
		}
	}
	// A lone ~ is null in YAML, but whoever writes it as a path means the home.
	if p := child(node, "path"); p != nil && p.Tag == "!!null" && p.Value == "~" {
		p.Tag, p.Style = "!!str", yaml.DoubleQuotedStyle
	}
	if err := node.Decode((*plain)(f)); err != nil {
		return err
	}
	if f.Kind == "" {
		f.Kind = Folder
	}
	if err := f.check(); err != nil {
		return at(node, "%w", err)
	}
	return nil
}

func (f Favorite) check() error {
	if f.Path == "" {
		return errors.New("an entry needs a path")
	}
	if f.Kind != Folder && f.Kind != SingleFile {
		return errors.New("kind must be folder or file")
	}
	return nil
}

var lineOf = regexp.MustCompile(`line (\d+): `)

// formatError takes the line out of the text of err, which the YAML package puts there.
func (f *file) formatError(err error) error {
	var typed *yaml.TypeError
	text := err.Error()
	if errors.As(err, &typed) {
		text = typed.Errors[0]
	}
	out := &FormatError{Path: f.disk.Path(), Reason: text}
	if at := lineOf.FindStringSubmatchIndex(text); at != nil {
		out.Line, _ = strconv.Atoi(text[at[2]:at[3]])
		out.Reason = text[at[1]:]
	}
	return out
}

// at is an error about the value of node.
func at(node *yaml.Node, format string, args ...any) error {
	return fmt.Errorf("line %d: "+format, append([]any{node.Line}, args...)...)
}
