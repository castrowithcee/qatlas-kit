package snippets

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"

	"go.yaml.in/yaml/v3"

	"github.com/castrowithcee/qatlas-kit/configfile"
)

// imported is the file that remembers which snippets of a File were taken over.
type imported struct {
	Version int      `yaml:"version"`
	Names   []string `yaml:"imported"`
}

// importStore returns the file at path. It takes nothing else for its own file, so a wrong path destroys nothing.
func importStore(path string) (*configfile.Store[imported], error) {
	return configfile.NewStore(path, configfile.Codec[imported]{
		Encode: func(v imported) ([]byte, error) { return yaml.Marshal(v) },
		Decode: func(data []byte) (imported, error) {
			var out imported
			if _, err := document(path, data, Version); err != nil {
				return out, err
			}
			dec := yaml.NewDecoder(bytes.NewReader(data))
			dec.KnownFields(true)
			return out, dec.Decode(&out)
		},
		Validate: func(v imported) error {
			if v.Version != Version {
				return errors.New("it does not say which snippets were imported")
			}
			return nil
		},
	}, configfile.WithPrivateReplace())
}

// Import takes the snippets of old over and returns the new ones. old is only read and stays as it is. The file at done
// remembers the names taken over: it belongs to old and this source on this device, so it must not lie in the source.
// A snippet whose name it holds never comes again, whatever happened to it in the source. So a program that calls Import
// before each Load takes over what an older program adds to old later on, and nothing else. A snippet that the source
// holds already with the same content is only remembered.
//
// If old is damaged or of a newer version, nothing is taken over. A snippet that a source cannot hold is named in the
// error, and the others are taken over all the same.
func (s *Source) Import(old *File, done string) ([]Stored, error) {
	store, err := importStore(done)
	if err != nil {
		return nil, err
	}
	// Most calls find nothing new and need no lock.
	if entries, _, _, err := pending(old, store); err != nil || len(entries) == 0 {
		return nil, err
	}
	var out []Stored
	err = s.locked(func(root *os.Root) error {
		entries, taken, rev, err := pending(old, store)
		if err != nil {
			return err
		}
		var here []held
		files := takeStock(root)
		for _, id := range files.ids {
			// What cannot be read is no snippet that is here already.
			if data, err := readFile(root, snippetPath(id)); err == nil {
				if sn, doc, err := parseSnippet(id, data); err == nil {
					here = append(here, held{sn, doc.Content[0]})
				}
			}
		}
		var failed []error
		before := len(taken.Names)
		for _, e := range entries {
			if !slices.ContainsFunc(here, e.in) {
				id := newID(e.Name, files.has)
				doc := &yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{e.node}}
				data, read, err := encodeSnippet(s.file(snippetPath(id)), doc, e.Snippet)
				var made Stored
				if err == nil {
					made, err = s.create(root, files, id, data, read)
				}
				if err != nil {
					failed = append(failed, fmt.Errorf("import %q: %w", e.Name, err))
					continue
				}
				out = append(out, made)
			}
			taken.Names = append(taken.Names, e.Name)
		}
		if len(taken.Names) > before {
			if _, err := store.SaveIfUnchanged(taken, rev); err != nil {
				failed = append(failed, err)
			}
		}
		return errors.Join(failed...)
	})
	return out, err
}

// held is a snippet with the mapping it is written as in a Source.
type held struct {
	Snippet
	node *yaml.Node
}

// in reports whether other holds the same snippet, with every unknown key of h.
func (h held) in(other held) bool {
	if h.Name != other.Name || !same(h.Snippet, other.Snippet) {
		return false
	}
	for i := 0; i+1 < len(h.node.Content); i += 2 {
		key := h.node.Content[i].Value
		if _, ours := inSource[key]; ours {
			continue
		}
		if value := child(other.node, key); value == nil || !equal(value, h.node.Content[i+1]) {
			return false
		}
	}
	return true
}

// pending returns the snippets of old whose names store does not hold, as a Source writes them, and what store holds.
func pending(old *File, store *configfile.Store[imported]) (entries []held, taken imported, rev Revision, err error) {
	data, _, err := old.disk.Snapshot()
	if errors.Is(err, fs.ErrNotExist) {
		return nil, imported{}, "", nil
	}
	if err != nil {
		return nil, imported{}, "", err
	}
	items, doc, err := old.parse(data)
	if err != nil {
		return nil, imported{}, "", err
	}
	taken, rev, err = store.LoadVersioned()
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, imported{}, "", err
	}
	taken.Version = Version
	names := map[string]bool{}
	for _, name := range taken.Names {
		names[name] = true
	}
	for i, item := range items {
		if !names[item.Name] {
			entries = append(entries, held{item, forSource(child(doc.Content[0], "snippets").Content[i])})
		}
	}
	return entries, taken, rev, nil
}

// forSource turns an entry of a File into the mapping of a Source. A key that has a meaning only in a Source meant
// nothing in the File, so it stays unknown under another name.
func forSource(n *yaml.Node) *yaml.Node {
	n.Style = 0
	// A mapping over several lines has no line to hold this comment.
	n.HeadComment, n.LineComment = joinComments(n.HeadComment, n.LineComment), ""
	for i := 0; i < len(n.Content); i += 2 {
		key := n.Content[i].Value
		if _, meant := inFile[key]; meant {
			continue
		}
		if _, means := inSource[key]; !means {
			continue
		}
		for keyIndex(n, key) >= 0 {
			key = "old-" + key
		}
		n.Content[i].Value = key
	}
	if i := keyIndex(n, "command"); i >= 0 {
		n.Content[i].Value = "text"
	}
	return n
}
