package archive

import (
	"archive/zip"
	"fmt"
	"io/fs"
	"path"
	"strings"
)

const (
	// maxNames limits the memory the names of an archive take.
	maxNames = 64 << 20
	// maxLinks is how many links a path may lead through.
	maxLinks = 40
)

// node is an entry of an archive or a folder that only the names of others tell of.
type node struct {
	info     Info
	children map[string]*node
	// unsafe marks an entry that is not where it wanted to be.
	unsafe bool
	// implied marks a folder without an entry of its own, and again what the archive has more than once.
	implied, again bool
	// zip is the entry in a zip archive. noLink marks a link whose target cannot be read.
	zip    *zip.File
	noLink bool
	// index counts the entries of the archive, those of tar by their headers. data is where the content starts in it, or
	// -1 when it has to be read through the headers before.
	index int
	data  int64
}

// split returns the elements of the name of an entry, none for the top folder. It is not ok when the name could lead
// out of the archive or is no name of a file.
func split(name string) (elems []string, ok bool) {
	if name == "" || name[0] == '/' || strings.ContainsRune(name, 0) {
		return nil, false
	}
	for elem := range strings.SplitSeq(name, "/") {
		switch elem {
		case "", ".":
		case "..":
			return nil, false
		default:
			elems = append(elems, elem)
		}
	}
	return elems, true
}

// builder puts the entries of an archive into a tree.
type builder struct {
	root    *node
	archive Info
	// entries counts what maxEntries limits, also folders without an entry of their own.
	entries, maxEntries int
	names               int
	misfits             []misfit
	replaced            []string
}

type misfit struct {
	name string
	node *node
}

func newBuilder(archive Info, maxEntries int) *builder {
	b := &builder{archive: archive, maxEntries: maxEntries}
	b.root = b.folder(path.Base(archive.Name))
	return b
}

// folder is one the archive does not describe.
func (b *builder) folder(name string) *node {
	info := b.archive
	info.Name, info.Size, info.Mode, info.Link = name, 0, fs.ModeDir|0o755, ""
	return &node{info: info, children: map[string]*node{}, implied: true}
}

// take counts a name and fails when there are too many.
func (b *builder) take(name string) error {
	b.entries++
	b.names += len(name)
	if b.entries > b.maxEntries || b.names > maxNames {
		return ErrTooLarge
	}
	return nil
}

// add puts n under the name that the archive gives it. Of two entries with one name the later one counts, as for tar.
func (b *builder) add(name string, n *node) error {
	b.names += len(n.info.Link) + len(n.info.User) + len(n.info.Group)
	if err := b.take(name); err != nil {
		return err
	}
	if n.info.Mode.IsDir() {
		n.children = map[string]*node{}
	}
	elems, ok := split(name)
	if !ok || len(elems) == 0 && !n.info.Mode.IsDir() {
		b.misfits = append(b.misfits, misfit{name, n})
		return nil
	}
	if len(elems) == 0 {
		b.root.describe(n)
		return nil
	}
	last := len(elems) - 1
	dir, err := b.folders(elems[:last])
	if err != nil {
		return err
	}
	n.info.Name = elems[last]
	old := dir.children[elems[last]]
	n.again = old != nil && (!old.implied || old.again)
	switch {
	case old == nil || len(old.children) == 0:
		if old != nil && !old.implied && !(old.info.Mode.IsDir() && n.info.Mode.IsDir()) {
			b.replaced = append(b.replaced, strings.Join(elems, "/"))
		}
		dir.children[elems[last]] = n
	case n.info.Mode.IsDir():
		old.describe(n)
	default:
		b.misfits = append(b.misfits, misfit{name, n})
	}
	return nil
}

// folders returns the folder at elems and makes those that are missing.
func (b *builder) folders(elems []string) (*node, error) {
	dir := b.root
	for i, elem := range elems {
		next := dir.children[elem]
		if next == nil || !next.info.Mode.IsDir() {
			if err := b.take(""); err != nil {
				return nil, err
			}
			if next != nil {
				b.misfits = append(b.misfits, misfit{strings.Join(elems[:i+1], "/"), next})
			}
			next = b.folder(elem)
			dir.children[elem] = next
		}
		dir = next
	}
	return dir, nil
}

// describe gives the folder n what the entry for it says.
func (n *node) describe(entry *node) {
	name := n.info.Name
	n.info = entry.info
	n.info.Name = name
	n.implied, n.again = false, entry.again
}

// lookup returns the entry already added under name without following links, or nil.
func (b *builder) lookup(name string) *node {
	elems, ok := split(name)
	if !ok {
		return nil
	}
	n := b.root
	for _, elem := range elems {
		if n = n.children[elem]; n == nil {
			return nil
		}
	}
	return n
}

// finish gives the misfits a place. They come last, so that they never take the name of another entry.
func (b *builder) finish() *node {
	for i, m := range b.misfits {
		name := strings.NewReplacer("/", `\`, "\x00", `\0`).Replace(m.name)
		if name == "" || name[0] == '.' { // which would hide it
			name = "(" + name + ")"
		}
		for b.root.children[name] != nil {
			name += fmt.Sprintf(" (%d)", i+1)
		}
		m.node.unsafe, m.node.children = true, nil
		m.node.info.Name = name
		m.node.info.Mode = fs.ModeIrregular | m.node.info.Mode.Perm()
		m.node.info.Link = ""
		b.root.children[name] = m.node
	}
	return b.root
}

// find returns the entry at the path of the view, following a link at its end only if follow is set. A link that leads
// out of the archive leads nowhere.
func (v *view) find(follow bool) (*node, error) {
	trail := []*node{v.cat.root}
	todo := strings.Split(v.name, "/")
	none := named(v.name, fs.ErrNotExist)
	for links := 0; len(todo) > 0; {
		elem := todo[0]
		todo = todo[1:]
		here := trail[len(trail)-1]
		if !here.info.Mode.IsDir() {
			return nil, none
		}
		if elem == "" || elem == "." {
			continue
		}
		if elem == ".." {
			if len(trail) == 1 {
				return nil, none
			}
			trail = trail[:len(trail)-1]
			continue
		}
		next := here.children[elem]
		if next == nil {
			return nil, none
		}
		if next.info.Mode.Type() != fs.ModeSymlink || len(todo) == 0 && !follow {
			trail = append(trail, next)
			continue
		}
		info, err := v.info(next)
		if err != nil {
			return nil, err
		}
		if links++; links > maxLinks || info.Link == "" || info.Link[0] == '/' {
			return nil, none
		}
		todo = append(strings.Split(info.Link, "/"), todo...)
	}
	return trail[len(trail)-1], nil
}
