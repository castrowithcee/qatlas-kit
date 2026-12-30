package favorites

import (
	"errors"
	"path"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// Location is a place as the file writes it; it converts to and from fsys.Location. A path relative to the home of
// the user keeps its "~".
type Location struct {
	Host string `yaml:"host,omitempty"`
	Path string `yaml:"path"`
}

var _ = fsys.Location(Location{})

// Place is an absolute path on a host, with the home directory there.
type Place struct {
	Host, Home, Path string
}

// Kept is p as the file writes it.
func (p Place) Kept() Location {
	return Location{Host: p.Host, Path: fsys.ShortenHome(p.Home, p.Path)}
}

// Kind says what a favorite names.
type Kind string

// The kinds of a favorite.
const (
	Folder     Kind = "folder"
	SingleFile Kind = "file"
)

// Favorite is a bookmark of a file or a folder.
type Favorite struct {
	Location `yaml:",inline"`
	Kind     Kind     `yaml:"kind"`
	Name     string   `yaml:"name,omitempty"`
	Tags     []string `yaml:"tags,omitempty"`
}

// Title is the name of f to show.
func (f Favorite) Title() string {
	if f.Name != "" {
		return f.Name
	}
	return path.Base(f.Path)
}

// ParseTags reads tags parted by commas or spaces, each once.
func ParseTags(text string) []string {
	var out []string
	for _, tag := range strings.FieldsFunc(text, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' }) {
		if !slices.Contains(out, tag) {
			out = append(out, tag)
		}
	}
	return out
}

// Options is what a program chooses.
type Options struct {
	// SameHost reports whether two host names mean the same host; nil compares them literally.
	SameHost func(a, b string) bool
}

// List is the file with the favorites.
type List struct {
	file file
	same func(a, b string) bool
}

// Open prepares the list in the file at filePath, which may not exist yet. It reads nothing.
func Open(filePath string, opts Options) (*List, error) {
	l := &List{same: opts.SameHost}
	if l.same == nil {
		l.same = func(a, b string) bool { return a == b }
	}
	return l, l.file.open(filePath)
}

// Path is the place of the file.
func (l *List) Path() string { return l.file.disk.Path() }

// Load returns the favorites in their order. A missing file has none.
func (l *List) Load() ([]Favorite, error) { return l.file.load() }

// At returns the favorite for p.
func (l *List) At(p Place) (Favorite, bool, error) {
	all, err := l.file.load()
	if err != nil {
		return Favorite{}, false, err
	}
	if i := l.index(all, p); i >= 0 {
		return all[i], true, nil
	}
	return Favorite{}, false, nil
}

func (l *List) index(all []Favorite, p Place) int {
	if p.Path == "" {
		return -1
	}
	return slices.IndexFunc(all, func(f Favorite) bool {
		return l.same(p.Host, f.Host) && path.Clean(fsys.ExpandHome(p.Home, f.Path)) == path.Clean(p.Path)
	})
}

// Set adds p at the end, or gives the favorite for it another name and other tags; its kind stays.
func (l *List) Set(p Place, kind Kind, name string, tags []string) error {
	if kind != Folder && kind != SingleFile {
		return errors.New("kind must be folder or file")
	}
	// An empty path would otherwise count as the home.
	if p.Path == "" {
		return errors.New("a place needs a path")
	}
	return l.file.update(func(all []Favorite) []Favorite {
		if i := l.index(all, p); i >= 0 {
			return rename(all, all[i].Location, name, tags)
		}
		return append(all, named(Favorite{Location: p.Kept(), Kind: kind}, name, tags))
	})
}

// Change gives the favorite written as loc another name and other tags.
func (l *List) Change(loc Location, name string, tags []string) error {
	return l.file.update(func(all []Favorite) []Favorite { return rename(all, loc, name, tags) })
}

// Remove drops the favorite written as loc.
func (l *List) Remove(loc Location) error {
	return l.file.update(func(all []Favorite) []Favorite {
		return slices.DeleteFunc(all, func(f Favorite) bool { return f.Location == loc })
	})
}

// Move shifts the favorite written as loc by the given number of positions, negative towards the start, and stops
// at either end.
func (l *List) Move(loc Location, by int) error {
	return l.file.update(func(all []Favorite) []Favorite {
		i := slices.IndexFunc(all, func(f Favorite) bool { return f.Location == loc })
		if i < 0 {
			return all
		}
		one := all[i]
		to := i + min(max(by, -i), len(all)-1-i)
		return slices.Insert(slices.Delete(all, i, i+1), to, one)
	})
}

func rename(all []Favorite, loc Location, name string, tags []string) []Favorite {
	for i, f := range all {
		if f.Location == loc {
			all[i] = named(f, name, tags)
		}
	}
	return all
}

func named(f Favorite, name string, tags []string) Favorite {
	f.Name, f.Tags = strings.TrimSpace(name), slices.Clone(tags)
	if f.Name == path.Base(f.Path) {
		f.Name = ""
	}
	return f
}
