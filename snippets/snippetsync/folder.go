package snippetsync

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/castrowithcee/qatlas-kit/configfile"
	"github.com/castrowithcee/qatlas-kit/internal/winname"
	"github.com/castrowithcee/qatlas-kit/snippets"
)

// Version is the newest format version of the list this package reads and writes.
const Version = 1

const listFile = "sources.yaml"

var (
	// ErrUnknown means that the list has no source of the given name.
	ErrUnknown = errors.New("no such source")
	// ErrExists means that the list has a source of the name already. Capital letters make no difference.
	ErrExists = errors.New("a source of this name exists already")
)

// Entry is a source in the list.
type Entry struct {
	// Name is the name of the folder of the source.
	Name string `yaml:"name"`
	// Address is where the remote of the source lies, or empty for one that lives on this device alone.
	Address string `yaml:"address"`
	// Own says that the source belongs to the person: everything in it comes to the folder and is recorded. Any other
	// source is limited to the file and the two folders of package snippets.
	Own bool `yaml:"own"`
	// Disabled says that programs leave the source out.
	Disabled bool `yaml:"disabled"`
}

// Folder is a folder with several sources and the list of them. All programs of a person on a device share it.
type Folder struct {
	dir    string
	list   *configfile.Store[[]byte]
	tokens TokenStore
}

// Option changes how a Folder works.
type Option func(*Folder)

// WithTokenStore keeps the tokens in store and not in files of this package.
func WithTokenStore(store TokenStore) Option { return func(f *Folder) { f.tokens = store } }

// New returns the folder dir. It reads and creates nothing.
func New(dir string, opts ...Option) (*Folder, error) {
	if dir == "" {
		return nil, errors.New("the folder of the sources is required")
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	f := &Folder{dir: dir}
	f.tokens = tokenFiles{f}
	for _, opt := range opts {
		opt(f)
	}
	if f.tokens == nil {
		return nil, errors.New("the store for the tokens is missing")
	}
	same := func(b []byte) ([]byte, error) { return b, nil }
	f.list, err = configfile.NewStore(filepath.Join(dir, listFile), configfile.Codec[[]byte]{
		Encode: same, Decode: same,
		Validate: func(b []byte) error { _, _, err := f.parse(b); return err },
	}, configfile.WithPrivateReplace())
	return f, err
}

// Load returns the sources in the order of the list. A missing list is an empty one. A list that is damaged is a
// *snippets.FormatError, and one of a newer version a *snippets.NewerError.
func (f *Folder) Load() ([]Entry, error) {
	data, _, err := f.list.Snapshot()
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	entries, _, err := f.parse(data)
	return entries, err
}

// Source returns the source called name for reading and changing. It reads and creates nothing, so it does not say
// whether the list has the source.
func (f *Folder) Source(name string) (*snippets.Source, error) {
	if err := CheckName(name); err != nil {
		return nil, err
	}
	return snippets.NewSource(filepath.Join(f.dir, name))
}

// Add puts a source at the end of the list. A name in use is an ErrExists. It does not make the folder of the source.
func (f *Folder) Add(e Entry) error {
	if err := e.check(); err != nil {
		return err
	}
	return f.change(func(entries []Entry, top *yaml.Node) error {
		if find(entries, e.Name) >= 0 {
			return fmt.Errorf("%w: %q", ErrExists, e.Name)
		}
		item := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		put(item, "name", "!!str", e.Name)
		if e.Address != "" {
			put(item, "address", "!!str", e.Address)
		}
		if e.Own {
			put(item, "own", "!!bool", "true")
		}
		if e.Disabled {
			put(item, "disabled", "!!bool", "true")
		}
		list := child(top, "sources")
		if list == nil {
			list = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
			top.Content = append(top.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "sources"}, list)
		} else if list.Kind != yaml.SequenceNode {
			*list = yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq", HeadComment: list.HeadComment, FootComment: list.FootComment}
		}
		if len(list.Content) == 0 {
			list.Style = 0
		}
		list.Content = append(list.Content, item)
		return nil
	})
}

// SetDisabled turns a source off or on for every program. A missing name is an ErrUnknown.
func (f *Folder) SetDisabled(name string, disabled bool) error {
	return f.change(func(entries []Entry, top *yaml.Node) error {
		i := find(entries, name)
		if i < 0 {
			return fmt.Errorf("%w: %q", ErrUnknown, name)
		}
		if entries[i].Disabled == disabled {
			return errSame
		}
		item := child(top, "sources").Content[i]
		if value := child(item, "disabled"); value != nil {
			value.Kind, value.Tag, value.Style, value.Value = yaml.ScalarNode, "!!bool", 0, strconv.FormatBool(disabled)
		} else {
			put(item, "disabled", "!!bool", "true")
		}
		return nil
	})
}

// setAddress gives the source name an address, or takes it away.
func (f *Folder) setAddress(name, address string) error {
	return f.change(func(entries []Entry, top *yaml.Node) error {
		i := find(entries, name)
		if i < 0 {
			return fmt.Errorf("%w: %q", ErrUnknown, name)
		}
		if entries[i].Address == address {
			return errSame
		}
		item := child(top, "sources").Content[i]
		for at := 0; at+1 < len(item.Content); at += 2 {
			if item.Content[at].Value == "address" {
				item.Content = slices.Delete(item.Content, at, at+2)
				break
			}
		}
		if address != "" {
			put(item, "address", "!!str", address)
		}
		return nil
	})
}

// drop takes the source name out of the list.
func (f *Folder) drop(name string) error {
	return f.change(func(entries []Entry, top *yaml.Node) error {
		i := find(entries, name)
		if i < 0 {
			return errSame
		}
		list := child(top, "sources")
		list.Content = slices.Delete(list.Content, i, i+1)
		return nil
	})
}

// errSame ends a change that would change nothing, so the file keeps every byte.
var errSame = errors.New("nothing to change")

// change edits the list under its lock. The store checks the result before it writes it.
func (f *Folder) change(edit func(entries []Entry, top *yaml.Node) error) error {
	_, err := f.list.Update(func(data []byte) ([]byte, error) {
		entries, doc, err := f.parse(data)
		if err != nil {
			return nil, err
		}
		top := doc.Content[0]
		if child(top, "version") == nil {
			put(top, "version", "!!int", strconv.Itoa(Version))
		}
		if err := edit(entries, top); err != nil {
			return nil, err
		}
		var out bytes.Buffer
		enc := yaml.NewEncoder(&out)
		enc.SetIndent(2)
		err = errors.Join(enc.Encode(doc), enc.Close())
		return out.Bytes(), err
	})
	if errors.Is(err, errSame) {
		return nil
	}
	return err
}

func find(entries []Entry, name string) int {
	return slices.IndexFunc(entries, func(e Entry) bool { return strings.EqualFold(e.Name, name) })
}

func child(m *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

func put(m *yaml.Node, key, tag, value string) {
	m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key},
		&yaml.Node{Kind: yaml.ScalarNode, Tag: tag, Value: value})
}

// parse reads the list. The top node of the document is always a mapping, and unknown keys stay in it.
func (f *Folder) parse(data []byte) ([]Entry, *yaml.Node, error) {
	bad := func(line int, format string, args ...any) error {
		return &snippets.FormatError{Path: f.list.Path(), Line: line, Reason: clean(fmt.Sprintf(format, args...))}
	}
	unreadable := func(line int, err error) error {
		return bad(line, "%s", strings.TrimPrefix(err.Error(), "yaml: "))
	}
	doc := &yaml.Node{}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(doc); err != nil && !errors.Is(err, io.EOF) {
		return nil, nil, unreadable(0, err)
	}
	if doc.Kind == 0 || doc.Content[0].Tag == "!!null" {
		top := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		if comments := string(bytes.TrimSpace(data)); strings.HasPrefix(comments, "#") {
			top.HeadComment = comments
		}
		return nil, &yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{top}}, nil
	}
	if err := dec.Decode(&yaml.Node{}); !errors.Is(err, io.EOF) {
		return nil, nil, bad(0, "holds more than one YAML document")
	}
	top := doc.Content[0]
	if top.Kind != yaml.MappingNode {
		return nil, nil, bad(top.Line, "must hold keys with values")
	}
	if node := child(top, "version"); node != nil {
		n, err := strconv.Atoi(node.Value)
		if err != nil || n < 1 {
			return nil, nil, bad(node.Line, "version must be a whole number from 1")
		}
		if n > Version {
			return nil, nil, &snippets.NewerError{Path: f.list.Path(), Found: n, Known: Version}
		}
	}
	// This also finds a key that stands there twice.
	if err := top.Decode(&map[string]any{}); err != nil {
		return nil, nil, unreadable(0, err)
	}
	list := child(top, "sources")
	if list == nil || list.Tag == "!!null" {
		return nil, doc, nil
	}
	if list.Kind != yaml.SequenceNode {
		return nil, nil, bad(list.Line, "sources must be a list")
	}
	var entries []Entry
	for _, item := range list.Content {
		if item.Kind != yaml.MappingNode {
			return nil, nil, bad(item.Line, "a source must hold keys with values")
		}
		var e Entry
		if err := item.Decode(&e); err != nil {
			return nil, nil, unreadable(item.Line, err)
		}
		if err := e.check(); err != nil {
			return nil, nil, bad(item.Line, "%s", err)
		}
		if find(entries, e.Name) >= 0 {
			return nil, nil, bad(item.Line, "the name %q is used twice", e.Name)
		}
		entries = append(entries, e)
	}
	return entries, doc, nil
}

func (e Entry) check() error {
	if err := CheckName(e.Name); err != nil || e.Address == "" {
		return err
	}
	return CheckAddress(e.Address)
}

// maxName leaves room for the paths below the folder, as Windows limits a whole path.
const maxName = 64

var plainName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)

// CheckName returns why name cannot name a source, or nil. The name is a folder on every system, so it has the letters
// a to z, digits, - and _ only.
func CheckName(name string) error {
	switch {
	case !plainName.MatchString(name):
		return errors.New("the name of a source has only the letters a to z, digits, - and _, and begins with a letter or a digit")
	case len(name) > maxName:
		return fmt.Errorf("the name of a source has at most %d characters", maxName)
	case strings.EqualFold(name, localFolder), strings.EqualFold(name, "backups"):
		return fmt.Errorf("the name %q is reserved", name)
	}
	if why := winname.Problem(name); why != "" {
		return fmt.Errorf("the name %q is not allowed: %s", name, why)
	}
	return nil
}
