package snippets

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/castrowithcee/qatlas-kit/configfile"
	"github.com/castrowithcee/qatlas-kit/fileretry"
)

// WorkFolder is the folder of a source that holds what a change needs for a moment: the lock and the new content of a
// file. It belongs to the device, so its .gitignore keeps it out of a repository.
const WorkFolder = ".qatlas-snippets"

const (
	// SourceFile names the format version and the name of a source. The name is part of the format, which several
	// programs share.
	SourceFile = "qatlas-snippets.yaml"
	// SnippetFolder holds the snippets of a source, ScriptFolder its scripts.
	SnippetFolder = "snippets"
	ScriptFolder  = "scripts"

	ignoreFile = ".gitignore"

	// maxFileSize is the largest file of a source in bytes, and maxScriptSize the largest script.
	maxFileSize   = 64 << 10
	maxScriptSize = 1 << 20
	// maxEntries is how many files and folders a source may hold in its folder of snippets, and maxScripts in its folder
	// of scripts, the metadata included.
	maxEntries = 5000
	maxScripts = 2000
)

// Source is a collection as a folder with one file for each snippet. What lies in it is not trusted: another person
// may have written it.
type Source struct {
	dir string
	// disk is the .gitignore in the folder for the work. Its lock guards every change of the source, and it names
	// the revisions of all files the way configfile does.
	disk *configfile.Store[[]byte]
}

// NewSource returns the source in the folder dir. It reads and creates nothing.
func NewSource(dir string) (*Source, error) {
	if dir == "" {
		return nil, errors.New("the folder of the snippets is required")
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	same := func(b []byte) ([]byte, error) { return b, nil }
	disk, err := configfile.NewStore(filepath.Join(dir, WorkFolder, ignoreFile),
		configfile.Codec[[]byte]{Encode: same, Decode: same, Validate: func([]byte) error { return nil }}, configfile.WithPrivateReplace())
	if err != nil {
		return nil, err
	}
	return &Source{dir: dir, disk: disk}, nil
}

// Dir is the folder of the source.
func (s *Source) Dir() string { return s.dir }

// Stored is a snippet of a Source.
type Stored struct {
	// ID is the path of the file below the folder of the snippets, with / and without the ending. It names the
	// snippet in its source and stays when Name changes. Two snippets may have the same Name.
	ID string
	// Revision is the content of the file as it was read.
	Revision Revision
	Snippet
}

// Problem is a file or folder of a Source that was left out.
type Problem struct {
	// Path lies below the folder of the source, with /. It may hold any character, so it must be escaped where it is
	// shown.
	Path string
	// ID and Revision are set for the file of a snippet that was read, so that Remove can delete it.
	ID       string
	Revision Revision
	// Err says why. It is a *FormatError where the content of the file is the reason.
	Err error
}

// Contents is what a Source holds.
type Contents struct {
	// Name is the name to show, or empty where the source gives none.
	Name string
	// Snippets are sorted by ID.
	Snippets []Stored
	// Scripts are sorted by Path.
	Scripts  []StoredScript
	Problems []Problem
}

func (c *Contents) problem(at, format string, args ...any) {
	c.Problems = append(c.Problems, Problem{Path: at, Err: fmt.Errorf(format, args...)})
}

// Load reads the source. A missing folder is an empty source. A file or folder that cannot be used becomes a Problem
// and leaves the others usable. With a *NewerError, or where the version of the source cannot be read, nothing is
// read. Links are never followed.
func (s *Source) Load() (Contents, error) {
	root, err := os.OpenRoot(s.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return Contents{}, nil
	}
	if err != nil {
		return Contents{}, err
	}
	defer func() { _ = root.Close() }()
	var out Contents
	if err := s.loadHead(root, &out); err != nil {
		return Contents{}, err
	}
	used := map[string]string{}
	ids, _ := listIDs(root, &out)
	for _, id := range ids {
		at := snippetPath(id)
		data, err := readFile(root, at)
		if errors.Is(err, fs.ErrNotExist) {
			continue // it is gone meanwhile
		}
		if err != nil {
			out.Problems = append(out.Problems, Problem{Path: at, Err: err})
			continue
		}
		rev, err := s.disk.RevisionOf(data)
		if err != nil {
			return Contents{}, err
		}
		snippet, _, err := parseSnippet(s.file(at), data)
		if other, ok := used[foldID(id)]; ok {
			err = fmt.Errorf("the ID is the same as %q on systems that do not tell capital letters from small ones", other)
		}
		if err != nil {
			out.Problems = append(out.Problems, Problem{Path: at, ID: id, Revision: rev, Err: err})
			continue
		}
		used[foldID(id)] = id
		out.Snippets = append(out.Snippets, Stored{ID: id, Revision: rev, Snippet: snippet})
	}
	if err := s.loadScripts(root, &out); err != nil {
		return Contents{}, err
	}
	return out, nil
}

// snippetPath is the path of the file of a snippet below the source.
func snippetPath(id string) string { return path.Join(SnippetFolder, id+fileEnding) }

// file is the path of the file that lies at below the source.
func (s *Source) file(at string) string { return filepath.Join(s.dir, filepath.FromSlash(at)) }

// loadHead reads the file that names the version and the name of the source. A source without it has version 1.
func (s *Source) loadHead(root *os.Root, out *Contents) error {
	data, err := readFile(root, SourceFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("%s: %w", s.file(SourceFile), err)
	}
	doc, err := document(s.file(SourceFile), data, Version)
	if err != nil {
		return err
	}
	var head struct {
		Name string `yaml:"name"`
	}
	err = doc.Content[0].Decode(&head)
	switch {
	case err != nil:
		err = formatError(s.file(SourceFile), err)
	case hasControl(head.Name):
		err = checkError(s.file(SourceFile), doc.Content[0], "name", "name must not contain control characters")
	default:
		out.Name = head.Name
		return nil
	}
	out.Problems = append(out.Problems, Problem{Path: SourceFile, Err: err})
	return nil
}

// listIDs returns the IDs of the files in the folder of the snippets, sorted. Files with another ending belong to other
// programs and are passed over.
func listIDs(root *os.Root, out *Contents) (ids []string, files listing) {
	files = listFolder(root, SnippetFolder, maxEntries, out, func(at string) string {
		ending := strings.ToLower(path.Ext(at))
		switch {
		case ending != fileEnding && ending != ".yml":
			return ""
		case !strings.HasSuffix(at, fileEnding):
			return "the name of a snippet must end with " + fileEnding
		}
		id := strings.TrimSuffix(at, fileEnding)
		why := idProblem(id)
		if why == "" {
			ids = append(ids, id)
		}
		return why
	})
	slices.Sort(ids)
	return ids, files
}

// listing is what lies in a folder of a source.
type listing struct {
	// all are the paths of everything there, below the folder.
	all []string
	// unread is why a part of it is not in all, or nil.
	unread error
}

// listFolder looks at everything below folder, up to most files and folders. Names that begin with a dot belong to
// other programs and are passed over. take gets the path of each file below folder and returns why it cannot be used,
// or an empty text.
func listFolder(root *os.Root, folder string, most int, out *Contents, take func(at string) string) (files listing) {
	left := most
	var walk func(dir string)
	walk = func(dir string) {
		at := path.Join(folder, dir)
		names, err := readNames(root, at, left+1)
		if errors.Is(err, fs.ErrNotExist) {
			return
		}
		if err != nil {
			out.Problems = append(out.Problems, Problem{Path: at, Err: err})
			files.unread = fmt.Errorf("%s: %w", at, err)
			return
		}
		if len(names) > left {
			files.unread = fmt.Errorf("the source holds more than %d files and folders, the rest is not read", most)
			out.Problems = append(out.Problems, Problem{Path: at, Err: files.unread})
			names = names[:left]
		}
		left -= len(names)
		for _, name := range names {
			below := path.Join(dir, name)
			files.all = append(files.all, below)
			if strings.HasPrefix(name, ".") {
				continue
			}
			at := path.Join(folder, below)
			info, err := root.Lstat(filepath.FromSlash(at))
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			why := ""
			switch {
			case err != nil:
				why = err.Error()
				files.unread = fmt.Errorf("%s: %w", at, err)
			case info.Mode().Type() == fs.ModeSymlink:
				why = "it is a link, and links are not followed"
			case info.IsDir():
				if why = idProblem(below); why == "" && strings.Count(below, "/")+1 > maxDepth {
					why = fmt.Sprintf("it lies more than %d folders deep", maxDepth)
				}
				if why == "" {
					walk(below)
				}
			default:
				why = take(below)
			}
			if why != "" {
				out.problem(at, "%s", why)
			}
		}
	}
	walk("")
	return files
}

// readNames returns up to limit names in the folder at, sorted. It refuses a link.
func readNames(root *os.Root, at string, limit int) ([]string, error) {
	at = filepath.FromSlash(at)
	info, err := root.Lstat(at)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, errors.New("it is no folder, and links are not followed")
	}
	dir, err := root.Open(at)
	if err != nil {
		return nil, err
	}
	defer func() { _ = dir.Close() }()
	names, err := dir.Readdirnames(limit)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	slices.Sort(names)
	return names, nil
}

// patiently repeats op while another program holds the file for a moment. A missing file is an answer.
func patiently(op func() error) error {
	return fileretry.Do(op, fileretry.Options{Transient: func(err error) bool {
		return !errors.Is(err, fs.ErrNotExist) && fileretry.Transient(err)
	}})
}

// readFile reads the regular file at below root. It refuses a link and a file above the limit.
func readFile(root *os.Root, at string) ([]byte, error) {
	name := filepath.FromSlash(at)
	most := maxFileSize
	if strings.HasPrefix(at, ScriptFolder+"/") && !isMeta(at) {
		most = maxScriptSize
	}
	var data []byte
	err := patiently(func() error {
		// Opening a pipe or a device may block or have an effect, so look first. root keeps a link that comes
		// between the two calls inside the folder.
		info, err := root.Lstat(name)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return errors.New("it is no regular file, and links are not followed")
		}
		f, err := root.Open(name)
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		data, err = io.ReadAll(io.LimitReader(f, int64(most)+1))
		return err
	})
	if err != nil {
		return nil, err
	}
	if len(data) > most {
		return nil, fmt.Errorf("it is larger than %d KiB", most>>10)
	}
	return data, nil
}

// entry is a Snippet as a file of a Source holds it. The fields are the same, so one converts to the other.
type entry struct {
	Name      string              `yaml:"name"`
	Kind      string              `yaml:"kind,omitempty"`
	Command   string              `yaml:"text"`
	Tags      []string            `yaml:"tags,omitempty"`
	OS        []string            `yaml:"os,omitempty"`
	Files     string              `yaml:"files,omitempty"`
	Confirm   bool                `yaml:"confirm,omitempty"`
	Shell     string              `yaml:"shell,omitempty"`
	Dialect   string              `yaml:"dialect,omitempty"`
	Variables map[string]Variable `yaml:"variables,omitempty"`
	Keys      map[string]string   `yaml:"keys,omitempty"`
	Replaces  string              `yaml:"replaces,omitempty"`

	Translations map[string]Translation `yaml:"translations,omitempty"`
}

// parseSnippet reads the file of one snippet. It returns the snippet and the document, whose top node is always a
// mapping.
func parseSnippet(file string, data []byte) (Snippet, *yaml.Node, error) {
	doc, err := document(file, data, 0)
	if err != nil {
		return Snippet{}, nil, err
	}
	var e entry
	if err := decodeSnippet(doc.Content[0], &e); err != nil {
		return Snippet{}, nil, formatError(file, err)
	}
	s := Snippet(e)
	if key, reason := s.checkInSource(); reason != "" {
		return Snippet{}, nil, checkError(file, doc.Content[0], key, reason)
	}
	return s, doc, nil
}
