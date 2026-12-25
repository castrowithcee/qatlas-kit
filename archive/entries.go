package archive

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"
	"unicode/utf8"
)

// Entry is something an archive holds.
type Entry struct {
	// Name is the path in the archive, without "..".
	Name string
	Info Info
	// Implied marks a folder that only the names of others tell of.
	Implied bool
	// Odd says that another program may see it under another name or with other content.
	Odd bool
	// Same is the entry before this one that has the same content, as for a hard link, or "".
	Same string
	// Err says why it cannot be read.
	Err error
}

// maxPath is longer than the path any system takes.
const maxPath = 4 << 10

var errLongPath = errors.New("a path in the archive is too long")

// view is an archive for one call about the entry name.
type view struct {
	cat  *catalog
	src  *source
	name string
}

func (a *Archive) view(ctx context.Context, name string) *view {
	return &view{cat: a.cat, src: newSource(ctx, a.file, a.cat.archive.Size), name: name}
}

// Entries returns all the archive holds, a folder before what is in it, and then everything else in the order that
// reads the archive only once.
func (a *Archive) Entries(ctx context.Context) ([]Entry, error) {
	v := a.view(ctx, "")
	var folders, rest []Entry
	index := map[string]int{}
	var walk func(dir string, n *node) error
	walk = func(dir string, n *node) error {
		for _, kid := range slices.Sorted(maps.Keys(n.children)) {
			if err := ctx.Err(); err != nil {
				return err
			}
			n, at := n.children[kid], path.Join(dir, kid)
			if len(at) > maxPath {
				return errLongPath
			}
			e, err := v.entry(at, n)
			if err != nil {
				return err
			}
			if !n.info.Mode.IsDir() {
				rest = append(rest, e)
				index[at] = n.index
				continue
			}
			folders = append(folders, e)
			if err := walk(at, n); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk("", a.cat.root); err != nil {
		return nil, err
	}
	slices.SortStableFunc(rest, func(a, b Entry) int { return cmp.Compare(index[a.Name], index[b.Name]) })
	for i := range rest[min(1, len(rest)):] {
		first, again := rest[i], &rest[i+1]
		if index[first.Name] == index[again.Name] && first.Err == nil && again.Info.Mode.IsRegular() {
			again.Same = cmp.Or(first.Same, first.Name)
		}
	}
	return append(folders, rest...), nil
}

func (v *view) entry(at string, n *node) (Entry, error) {
	info, err := v.info(n)
	if err != nil {
		return Entry{}, err
	}
	e := Entry{Name: at, Info: info, Implied: n.implied, Odd: n.again}
	switch {
	case n.unsafe:
		e.Err = named(at, ErrUnsafe)
	case n.zip != nil && n.zip.Flags&1 != 0:
		e.Err = named(at, ErrEncrypted)
	case info.Mode.Type() == fs.ModeSymlink && info.Link == "":
		e.Err = named(at, ErrDamaged)
	}
	if n.zip != nil && !e.Odd {
		const unix = 3
		plain := !n.zip.NonUTF8 || n.zip.CreatorVersion>>8 == unix && utf8.ValidString(n.zip.Name) || !strings.ContainsFunc(n.zip.Name, func(r rune) bool { return r >= utf8.RuneSelf })
		// "up" begins a field that gives the name once more.
		e.Odd = !plain || bytes.Contains(n.zip.Extra, []byte("up"))
	}
	return e, nil
}

// List describes what a folder of the archive holds, by name. Like Stat and Open it follows links within the archive.
func (a *Archive) List(ctx context.Context, name string) ([]Info, error) {
	v := a.view(ctx, name)
	n, err := v.find(true)
	if err == nil && !n.info.Mode.IsDir() {
		err = named(name, fs.ErrNotExist)
	}
	if err != nil {
		return nil, err
	}
	out := make([]Info, 0, len(n.children))
	for _, kid := range slices.Sorted(maps.Keys(n.children)) {
		if err := ctx.Err(); err != nil {
			return nil, named(name, err)
		}
		info, err := v.info(n.children[kid])
		if err != nil {
			return nil, err
		}
		out = append(out, info)
	}
	return out, nil
}

// Lstat describes an entry itself, also when it is a link.
func (a *Archive) Lstat(ctx context.Context, name string) (Info, error) {
	return a.describe(ctx, name, false)
}

// Stat describes what name leads to. A link that leads nowhere or out of the archive is fs.ErrNotExist.
func (a *Archive) Stat(ctx context.Context, name string) (Info, error) {
	return a.describe(ctx, name, true)
}

func (a *Archive) describe(ctx context.Context, name string, follow bool) (Info, error) {
	v := a.view(ctx, name)
	n, err := v.find(follow)
	if err != nil {
		return Info{}, err
	}
	return v.info(n)
}

// Open opens a file of the archive. An entry with fs.ModeIrregular is ErrUnsafe and anything else that is no file
// errors.ErrUnsupported.
func (a *Archive) Open(ctx context.Context, name string) (File, error) {
	v := a.view(ctx, name)
	n, err := v.find(true)
	switch {
	case err != nil:
		return nil, err
	case n.unsafe:
		return nil, named(name, ErrUnsafe)
	case !n.info.Mode.IsRegular():
		return nil, named(name, errors.ErrUnsupported)
	}
	return v.open(n, a.cache)
}

// Sequence puts entries into the order in which opening one after the other reads the archive only once. It returns nil
// where the order does not matter.
func (a *Archive) Sequence(ctx context.Context, names []string) []string {
	if a.cat.format.unpack == nil {
		return nil
	}
	index := make(map[string]int, len(names))
	for _, name := range names {
		if n, err := a.view(ctx, name).find(false); err == nil {
			index[name] = n.index
		}
	}
	out := slices.Clone(names)
	slices.SortStableFunc(out, func(a, b string) int { return cmp.Compare(index[a], index[b]) })
	return out
}
