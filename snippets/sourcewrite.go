package snippets

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/castrowithcee/qatlas-kit/configfile"
)

// newContent is the file in WorkFolder that a change writes before it takes the place of the old one. Only one change
// at a time holds the lock, so what an interrupted one left behind is replaced by the next.
const newContent = "new"

var inSource = schema{
	"name": nil, "kind": nil, "text": nil, "tags": nil, "os": nil, "files": nil, "confirm": nil, "shell": nil, "keys": anyKey,
	"variables": {"*": {"comment": nil, "default": nil, "choices": nil}}, "replaces": nil,
}

// Add writes sn as a new file and returns it with its ID, which is made from the name and free in the source.
func (s *Source) Add(sn Snippet) (Stored, error) {
	node, err := entryNode(sn)
	if err != nil {
		return Stored{}, err
	}
	var out Stored
	err = s.locked(func(root *os.Root) error {
		files := takeStock(root)
		id := newID(sn.Name, files.has)
		doc := &yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{node}}
		data, read, err := encodeSnippet(s.file(snippetPath(id)), doc, sn)
		if err != nil {
			return err
		}
		out, err = s.create(root, files, id, data, read)
		return err
	})
	return out, err
}

// Change puts sn in place of the snippet id. The ID stays, also with a new name, and so do comments, order and unknown
// keys. Nothing is written if the file has another revision than seen, which is an ErrChanged, or if sn is what the
// file holds already.
func (s *Source) Change(id string, seen Revision, sn Snippet) (Stored, error) {
	if _, err := entryNode(sn); err != nil {
		return Stored{}, err
	}
	if err := s.look(id, seen); err != nil {
		return Stored{}, err
	}
	var out Stored
	err := s.locked(func(root *os.Root) error {
		file := s.file(snippetPath(id))
		data, err := s.current(root, id, seen)
		if err != nil {
			return err
		}
		read, doc, err := parseSnippet(file, data)
		if err != nil {
			return err
		}
		if sn.KindOf() == KindCommand && read.KindOf() == KindCommand {
			// A default that is written out in the file stays there.
			if sn.Kind == "" {
				sn.Kind = read.Kind
			}
			if sn.Shell == "" && read.Shell == ShellSh {
				sn.Shell = ShellSh
			}
		}
		if same(read, sn) {
			out = Stored{ID: id, Revision: seen, Snippet: read}
			return nil
		}
		if data, read, err = changed(file, doc, read, sn); err != nil {
			return err
		}
		rev, err := s.replace(root, snippetPath(id), data, seen)
		out = Stored{ID: id, Revision: rev, Snippet: read}
		return err
	})
	if err != nil {
		return Stored{}, err
	}
	return out, nil
}

// EditSnippet returns data, the content of the file of a snippet in a Source, with the snippet as change leaves it.
// Comments, order and unknown keys stay, and a change of nothing keeps every byte. It is for a program that has the
// content from elsewhere, such as a repository. For a file of a Source there is Change.
func EditSnippet(data []byte, change func(*Snippet) error) ([]byte, error) {
	const file = "the snippet"
	read, doc, err := parseSnippet(file, data)
	if err != nil {
		return nil, err
	}
	sn := read
	if err := change(&sn); err != nil {
		return nil, err
	}
	if same(read, sn) {
		return data, nil
	}
	data, _, err = changed(file, doc, read, sn)
	return data, err
}

// changed returns the content of a file whose document holds read, with sn in its place.
func changed(file string, doc *yaml.Node, read, sn Snippet) ([]byte, Snippet, error) {
	old, errOld := entryNode(read)
	next, errNext := entryNode(sn)
	if err := errors.Join(errOld, errNext); err != nil {
		return nil, Snippet{}, err
	}
	merge(doc.Content[0], old, next, inSource)
	return encodeSnippet(file, doc, sn)
}

// Remove deletes the file of the snippet id, unless it has another revision than seen, which is an ErrChanged. It also
// deletes a damaged file, with the ID and the revision of its Problem.
func (s *Source) Remove(id string, seen Revision) error {
	if err := s.look(id, seen); err != nil {
		return err
	}
	return s.locked(func(root *os.Root) error { return s.remove(root, id, seen) })
}

// Move takes the snippet id to another source, byte for byte, and returns it as it is there. It keeps its ID, or gets a
// free one if another file has it there. The copy is written before the original is deleted, so an interruption leaves
// both. If the file has another revision than seen, that is an ErrChanged and both sources stay as they were.
func (s *Source) Move(id string, seen Revision, to *Source) (Stored, error) {
	if err := s.look(id, seen); err != nil {
		return Stored{}, err
	}
	var out Stored
	err := lockBoth(s, to, func(from, target *os.Root) error {
		data, err := s.current(from, id, seen)
		if err != nil {
			return err
		}
		read, _, err := parseSnippet(s.file(snippetPath(id)), data)
		if err != nil {
			return err
		}
		if _, err := to.current(target, id, seen); err == nil {
			// An earlier move was interrupted between the two steps.
			out = Stored{ID: id, Revision: seen, Snippet: read}
			return s.remove(from, id, seen)
		}
		files, there := takeStock(target), id
		if files.has(id) {
			folder, name := path.Split(id)
			there = folder + newID(name, func(name string) bool { return files.has(folder + name) })
		}
		if out, err = to.create(target, files, there, data, read); err != nil {
			return err
		}
		if err := s.remove(from, id, seen); err != nil {
			_ = to.remove(target, there, seen)
			return err
		}
		return nil
	})
	if err != nil {
		return Stored{}, err
	}
	return out, nil
}

// SetName sets the name to show for the source, which creates it where it is missing.
func (s *Source) SetName(name string) error {
	if name == "" || hasControl(name) {
		return errors.New("the name of a source must not be empty or contain control characters")
	}
	return s.locked(func(root *os.Root) error {
		file := s.file(SourceFile)
		data, rev, err := s.revision(root, SourceFile)
		if err != nil {
			return err
		}
		doc, err := document(file, data, Version)
		if err != nil {
			return err
		}
		head := doc.Content[0]
		if i := keyIndex(head, "name"); i < 0 {
			mappingNode{head}.putText("name", name)
		} else if old := head.Content[i+1]; old.Kind == yaml.ScalarNode && old.Value == name && !isNull(old) {
			return nil
		} else {
			head.Content[i+1] = inPlaceOf(old, textNode(name))
		}
		setVersion(head)
		if data, err = encodeSame(file, doc, Version); err != nil {
			return err
		}
		_, err = s.replace(root, SourceFile, data, rev)
		return err
	})
}

// entryNode returns sn as YAML the way a file of a Source holds it, after its check. It is made by hand, as the library
// cannot take in every text that a Node may hold.
func entryNode(sn Snippet) (*yaml.Node, error) {
	if key, reason := sn.checkInSource(); reason != "" {
		return nil, fmt.Errorf("%s: %s", key, reason)
	}
	return fieldsNode(sn).Node, nil
}

// fieldsNode is entryNode without the check.
func fieldsNode(sn Snippet) mappingNode {
	n := mapping()
	n.putText("name", sn.Name)
	n.putText("kind", sn.Kind)
	n.putText("text", sn.Command)
	n.putList("tags", sn.Tags)
	n.putList("os", sn.OS)
	n.putText("files", sn.Files)
	if sn.Confirm {
		n.put("confirm", &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: "true"})
	}
	n.putText("shell", sn.Shell)
	if len(sn.Variables) > 0 {
		variables := mapping()
		for _, name := range slices.Sorted(maps.Keys(sn.Variables)) {
			v := mapping()
			v.putText("comment", sn.Variables[name].Comment)
			v.putText("default", sn.Variables[name].Default)
			v.putList("choices", sn.Variables[name].Choices)
			variables.put(name, v.Node)
		}
		n.put("variables", variables.Node)
	}
	if len(sn.Keys) > 0 {
		keys := mapping()
		for _, tool := range slices.Sorted(maps.Keys(sn.Keys)) {
			keys.putText(tool, sn.Keys[tool])
		}
		n.put("keys", keys.Node)
	}
	n.putText("replaces", sn.Replaces)
	return n
}

type mappingNode struct{ *yaml.Node }

func mapping() mappingNode { return mappingNode{&yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}} }

func (m mappingNode) put(key string, value *yaml.Node) {
	m.Content = append(m.Content, textNode(key), value)
}

// putText leaves out an empty value.
func (m mappingNode) putText(key, value string) {
	if value != "" {
		m.put(key, textNode(value))
	}
}

func (m mappingNode) putList(key string, values []string) {
	if len(values) == 0 {
		return
	}
	list := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
	for _, v := range values {
		list.Content = append(list.Content, textNode(v))
	}
	m.put(key, list)
}

func textNode(value string) *yaml.Node {
	n := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value}
	if strings.Contains(value, "\n") {
		n.Style = yaml.LiteralStyle
	}
	return n
}

// encodeSame returns doc as the content of a file, after making sure that reading it gives the same document. known is
// as for document.
func encodeSame(file string, doc *yaml.Node, known int) ([]byte, error) {
	data, err := encode(doc)
	if err != nil {
		return nil, err
	}
	if len(data) > maxFileSize {
		return nil, fmt.Errorf("%s would be larger than %d KiB", file, maxFileSize>>10)
	}
	again, err := document(file, data, known)
	if err == nil && !equal(again.Content[0], doc.Content[0]) {
		err = errors.New("the text would not come back the same")
	}
	if err != nil {
		return nil, fmt.Errorf("%s cannot be written without loss: %w", file, err)
	}
	return data, nil
}

// encodeSnippet is encodeSame for the file of a snippet, which must be read as want. It returns what is read.
func encodeSnippet(file string, doc *yaml.Node, want Snippet) ([]byte, Snippet, error) {
	data, err := encodeSame(file, doc, 0)
	if err != nil {
		return nil, Snippet{}, err
	}
	read, _, err := parseSnippet(file, data)
	if err == nil && !same(read, want) {
		err = errors.New("the snippet would not come back the same")
	}
	if err != nil {
		return nil, Snippet{}, fmt.Errorf("%s cannot be written without loss: %w", file, err)
	}
	return data, read, nil
}

// same reports whether a and b are the same snippet in a file.
func same(a, b Snippet) bool {
	x, errX := entryNode(a)
	y, errY := entryNode(b)
	return errX == nil && errY == nil && equal(x, y)
}

// stock is what lies in the folder of the snippets while the source is locked.
type stock struct {
	ids   []string
	taken map[string]bool // the paths as foldID gives them
	count int
}

func takeStock(root *os.Root) *stock {
	ids, all := listIDs(root, &Contents{})
	files := &stock{ids: ids, taken: map[string]bool{}, count: len(all.all)}
	for _, at := range all.all {
		files.taken[foldID(at)] = true
	}
	return files
}

func (f *stock) has(id string) bool { return f.taken[foldID(id+fileEnding)] }

// create writes a new file and, in a source without one, the file that names the version.
func (s *Source) create(root *os.Root, files *stock, id string, data []byte, read Snippet) (Stored, error) {
	added := 1 + missingFolders(root, SnippetFolder, id)
	if files.count+added > maxEntries {
		return Stored{}, fmt.Errorf("the source %s holds %d files and folders, and %d is the most", s.dir, files.count, maxEntries)
	}
	// Look at the place first, so that a refusal leaves nothing behind.
	if _, _, err := s.revision(root, snippetPath(id)); err != nil {
		return Stored{}, err
	}
	if err := s.writeHead(root); err != nil {
		return Stored{}, err
	}
	rev, err := s.replace(root, snippetPath(id), data, configfile.RevisionAbsent)
	if err != nil {
		return Stored{}, err
	}
	files.count += added
	files.taken[foldID(id+fileEnding)] = true
	return Stored{ID: id, Revision: rev, Snippet: read}, nil
}

// missingFolders counts the folders on the way from folder to at that are not there yet.
func missingFolders(root *os.Root, folder, at string) (missing int) {
	for dir := path.Dir(at); dir != "."; dir = path.Dir(dir) {
		if _, err := root.Lstat(filepath.FromSlash(path.Join(folder, dir))); errors.Is(err, fs.ErrNotExist) {
			missing++
		}
	}
	return missing
}

// writeHead writes the file that names the version into a source without one.
func (s *Source) writeHead(root *os.Root) error {
	_, rev, err := s.revision(root, SourceFile)
	if err != nil || rev != configfile.RevisionAbsent {
		return err
	}
	_, err = s.replace(root, SourceFile, fmt.Appendf(nil, "version: %d\n", Version), rev)
	return err
}

// remove deletes the file of the snippet id if it has the revision seen.
func (s *Source) remove(root *os.Root, id string, seen Revision) error {
	if why := idProblem(id); why != "" {
		return fmt.Errorf("%w: %q: %s", ErrNotFound, id, why)
	}
	return s.removeFile(root, snippetPath(id), seen)
}

// removeFile deletes the file at if it has the revision seen.
func (s *Source) removeFile(root *os.Root, at string, seen Revision) error {
	return patiently(func() error {
		_, rev, err := s.revision(root, at)
		if err != nil {
			return err
		}
		if rev != seen || rev == configfile.RevisionAbsent {
			return &configfile.ConflictError{Path: s.file(at)}
		}
		return root.Remove(filepath.FromSlash(at))
	})
}

// look is current before the source is locked, so that a change of nothing leaves nothing behind.
func (s *Source) look(id string, seen Revision) error {
	root, err := os.OpenRoot(s.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return &configfile.ConflictError{Path: s.file(snippetPath(id))}
	}
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	_, err = s.current(root, id, seen)
	return err
}

// current returns the content of the file of the snippet id, or an ErrChanged unless it has the revision seen.
func (s *Source) current(root *os.Root, id string, seen Revision) ([]byte, error) {
	if why := idProblem(id); why != "" {
		return nil, fmt.Errorf("%w: %q: %s", ErrNotFound, id, why)
	}
	data, rev, err := s.revision(root, snippetPath(id))
	if err != nil {
		return nil, err
	}
	if rev != seen || rev == configfile.RevisionAbsent {
		return nil, &configfile.ConflictError{Path: s.file(snippetPath(id))}
	}
	return data, nil
}

// revision reads the file at. It refuses a link, also in the way to it. A missing file is a RevisionAbsent.
func (s *Source) revision(root *os.Root, at string) ([]byte, Revision, error) {
	for i, c := range at {
		if c != '/' {
			continue
		}
		info, err := root.Lstat(filepath.FromSlash(at[:i]))
		if errors.Is(err, fs.ErrNotExist) {
			return nil, configfile.RevisionAbsent, nil
		}
		if err != nil {
			return nil, configfile.RevisionAbsent, err
		}
		if !info.IsDir() {
			return nil, configfile.RevisionAbsent, fmt.Errorf("%s: it is no folder, and links are not followed", s.file(at[:i]))
		}
	}
	data, err := readFile(root, at)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, configfile.RevisionAbsent, nil
	}
	if err != nil {
		return nil, configfile.RevisionAbsent, fmt.Errorf("%s: %w", s.file(at), err)
	}
	rev, err := s.disk.RevisionOf(data)
	return data, rev, err
}

// replace gives the file at the content data at once, if it still has the revision seen, and returns the new revision.
func (s *Source) replace(root *os.Root, at string, data []byte, seen Revision) (Revision, error) {
	return s.replaceLike(root, at, "", data, seen)
}

// replaceLike is replace, and the new file is a program for its owner if the file like is one.
func (s *Source) replaceLike(root *os.Root, at, like string, data []byte, seen Revision) (Revision, error) {
	unchanged := func() error {
		_, rev, err := s.revision(root, at)
		if err == nil && rev != seen {
			err = &configfile.ConflictError{Path: s.file(at)}
		}
		return err
	}
	if err := unchanged(); err != nil {
		return "", err
	}
	if err := configfile.MkdirPrivate(filepath.Dir(s.file(at))); err != nil {
		return "", err
	}
	next := path.Join(WorkFolder, newContent)
	if err := root.Remove(filepath.FromSlash(next)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	if err := configfile.WriteNewPrivateFile(s.file(next), data); err != nil {
		return "", err
	}
	// Windows has no such permission and reports none.
	if info, err := root.Lstat(filepath.FromSlash(like)); err == nil && info.Mode().IsRegular() && info.Mode()&0o100 != 0 {
		if err := root.Chmod(filepath.FromSlash(next), 0o700); err != nil {
			return "", err
		}
	}
	if err := patiently(func() error {
		// Another program may write without the lock, so look again at the last moment.
		if err := unchanged(); err != nil {
			return err
		}
		return root.Rename(filepath.FromSlash(next), filepath.FromSlash(at))
	}); err != nil {
		_ = root.Remove(filepath.FromSlash(next))
		return "", err
	}
	return s.disk.RevisionOf(data)
}

// writable opens the source for a change. It refuses one whose version is newer or cannot be read, and a folder for the
// work that would lead elsewhere.
func (s *Source) writable() (*os.Root, error) {
	root, err := os.OpenRoot(s.dir)
	if err != nil {
		return nil, err
	}
	err = s.loadHead(root, &Contents{})
	if err == nil {
		_, _, err = s.revision(root, path.Join(WorkFolder, ignoreFile))
	}
	if err != nil {
		_ = root.Close()
		return nil, err
	}
	return root, nil
}

// Locked runs work while no other program changes the source, for a change that several files make up, such as the
// commit of a repository. It creates the folder of the source where it is missing, and refuses a source this package
// does not write, as it is of a newer version. root is that folder. Load does not wait for the lock, and every other
// method of Source does: work must be short and must not call one that changes the source.
func (s *Source) Locked(work func(root *os.Root) error) error { return s.locked(work) }

// locked runs work while no other program changes the source, and creates the source where it is missing. The lock is
// one file for the whole source, and it is not reentrant.
func (s *Source) locked(work func(root *os.Root) error) error {
	for {
		// Look before anything is written, the lock included.
		root, err := s.writable()
		if err == nil {
			_ = root.Close()
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		_, seen, err := s.disk.Snapshot()
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		locked := false
		err = s.disk.Transact(seen, func(save func([]byte) (Revision, error)) error {
			if seen == configfile.RevisionAbsent {
				if _, err := save([]byte("*\n")); err != nil {
					return err
				}
			}
			locked = true
			root, err := s.writable()
			if err != nil {
				return err
			}
			defer func() { _ = root.Close() }()
			return work(root)
		})
		// Another program may have made the folder for the work in between.
		if locked || !errors.Is(err, ErrChanged) {
			return err
		}
	}
}

// lockBoth runs work while no other program changes a or b. Every program takes the locks in the same order, so two of
// them never wait for each other.
func lockBoth(a, b *Source, work func(rootA, rootB *os.Root) error) error {
	for _, s := range []*Source{a, b} {
		if root, err := s.writable(); err == nil {
			_ = root.Close()
		} else if s == a || !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	if err := configfile.MkdirPrivate(b.dir); err != nil {
		return err
	}
	infoA, errA := os.Stat(a.dir)
	infoB, errB := os.Stat(b.dir)
	if err := errors.Join(errA, errB); err != nil {
		return err
	}
	if os.SameFile(infoA, infoB) {
		return errors.New("both sources are the same folder")
	}
	pathA, errA := filepath.EvalSymlinks(a.dir)
	pathB, errB := filepath.EvalSymlinks(b.dir)
	if err := errors.Join(errA, errB); err != nil {
		return err
	}
	both := func(first, second *Source, work func(first, second *os.Root) error) error {
		return first.locked(func(one *os.Root) error {
			return second.locked(func(two *os.Root) error { return work(one, two) })
		})
	}
	if foldID(pathB) < foldID(pathA) {
		return both(b, a, func(rootB, rootA *os.Root) error { return work(rootA, rootB) })
	}
	return both(a, b, work)
}
