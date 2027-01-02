package codelimits

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/castrowithcee/qatlas-kit/configfile"
	"github.com/castrowithcee/qatlas-kit/fsys"
)

// ErrNotEmpty means that a project already has a frozen list, which Lower can lower.
var ErrNotEmpty = errors.New("the frozen list is not empty")

var errUnchanged = errors.New("unchanged")

// Store is the file with the limits, on this device or on another host.
type Store struct {
	path string
	// disk is nil for a file reached through files.
	disk  *configfile.Store[[]byte]
	files fsys.FS
}

// Open prepares the file at filePath on this device, which may not exist yet. It reads nothing.
func Open(filePath string) (*Store, error) {
	s := &Store{}
	same := func(b []byte) ([]byte, error) { return b, nil }
	disk, err := configfile.NewStore(filePath, configfile.Codec[[]byte]{
		Encode: same, Decode: same,
		Validate: func(b []byte) error { _, _, err := parse(s.path, b); return err },
	}, configfile.WithPrivateReplace())
	if err != nil {
		return nil, err
	}
	s.disk, s.path = disk, disk.Path()
	return s, nil
}

// Over prepares the file at filePath, an absolute path as fsys writes it, on the host files reaches. It reads
// nothing.
func Over(files fsys.FS, filePath string) (*Store, error) {
	if files == nil {
		return nil, errors.New("codelimits: a store needs the files of its host")
	}
	if err := fsys.CheckPath(fsys.OpOpen, filePath); err != nil {
		return nil, err
	}
	return &Store{path: filePath, files: files}, nil
}

// Path is the place of the file.
func (s *Store) Path() string { return s.path }

// Load reads the file. A missing one is empty.
func (s *Store) Load(ctx context.Context) (Config, error) {
	data, _, err := s.read(ctx)
	if err != nil {
		return Config{}, err
	}
	c, _, err := parse(s.path, data)
	return c, err
}

// read returns the bytes of the file and, over a host, its state; both are zero for a missing file. It refuses,
// before anything is read, what would block the read or fill the memory.
func (s *Store) read(ctx context.Context) ([]byte, *fsys.Info, error) {
	refuse := func(mode fs.FileMode, size int64) error {
		switch {
		case !mode.IsRegular():
			return &FormatError{Path: s.path, Reason: "is not a regular file"}
		case size > MaxFileBytes:
			return &FormatError{Path: s.path, Reason: "is too large"}
		}
		return nil
	}
	if s.disk != nil {
		info, err := os.Stat(s.path)
		if err == nil {
			err = refuse(info.Mode(), info.Size())
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, nil, err
		}
		data, _, err := s.disk.Snapshot()
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil, nil
		}
		return data, nil, err
	}
	info, err := s.files.Stat(ctx, s.path)
	if errors.Is(err, fsys.ErrNotExist) {
		return nil, nil, nil
	}
	if err == nil {
		err = refuse(info.Mode, info.Size)
	}
	if err != nil {
		return nil, nil, err
	}
	f, err := s.files.Open(ctx, s.path)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.NewSectionReader(fsys.ReaderAt(ctx, f), 0, MaxFileBytes+1))
	return data, &info, err
}

// change is one operation on the document with its content as it is now. It reports whether it changed
// something.
type change func(root *yaml.Node, c Config) (bool, error)

// update applies one change to the file as it is now. On this device that happens under the lock of the file.
// Over a host there is none, so the change is refused with fsys.ErrChanged where the file changed since it was
// read.
func (s *Store) update(ctx context.Context, do change) error {
	var err error
	if s.disk != nil {
		// Checked first, as Update reads the whole file whatever it is.
		if _, _, err = s.read(ctx); err == nil {
			_, err = s.disk.Update(func(data []byte) ([]byte, error) { return s.apply(data, do) })
		}
	} else {
		err = s.updateOver(ctx, do)
	}
	if errors.Is(err, errUnchanged) {
		return nil
	}
	return err
}

// apply returns data with the change, or errUnchanged.
func (s *Store) apply(data []byte, do change) ([]byte, error) {
	c, doc, err := parse(s.path, data)
	if err != nil {
		return nil, err
	}
	root := doc.Content[0]
	if hasAlias(root) {
		expand(root)
		dropAnchors(root)
	}
	changed, err := do(root, c)
	if err != nil {
		return nil, err
	}
	if !changed {
		return nil, errUnchanged
	}
	setVersion(root)
	var out bytes.Buffer
	enc := yaml.NewEncoder(&out)
	enc.SetIndent(2)
	if err := errors.Join(enc.Encode(doc), enc.Close()); err != nil {
		return nil, err
	}
	if _, _, err := parse(s.path, out.Bytes()); err != nil {
		return nil, fmt.Errorf("the change would damage the file: %w", err)
	}
	return out.Bytes(), nil
}

func (s *Store) updateOver(ctx context.Context, do change) error {
	data, info, err := s.read(ctx)
	if err != nil {
		return err
	}
	out, err := s.apply(data, do)
	if err != nil {
		return err
	}
	changed := fmt.Errorf("%s: %w", s.path, fsys.ErrChanged)
	if info == nil {
		if err := s.mkdir(ctx, path.Dir(s.path)); err != nil {
			return err
		}
		// Create never replaces, and refuses a link that leads nowhere.
		err := s.files.Create(ctx, s.path, 0o600, bytes.NewReader(out))
		if errors.Is(err, fsys.ErrExist) {
			return changed
		}
		return err
	}
	// A link stays, and its target is replaced.
	target, err := fsys.RealPath(ctx, s.files, s.path)
	if err != nil {
		return err
	}
	name, err := fsys.TempPrefix(".limits-").Name(s.files.Can(fsys.WindowsNames))
	if err != nil {
		return err
	}
	temp := path.Join(path.Dir(target), name)
	if err := s.files.Create(ctx, temp, 0o600, bytes.NewReader(out)); err != nil {
		return err
	}
	now, there, err := s.read(ctx)
	if err == nil && (there == nil || !bytes.Equal(now, data)) {
		err = changed
	}
	if err == nil {
		err = s.files.RenameOver(ctx, temp, target)
	}
	if err != nil {
		_ = s.files.Remove(context.WithoutCancel(ctx), temp)
	}
	return err
}

// mkdir makes dir and its missing parents, for the user alone.
func (s *Store) mkdir(ctx context.Context, dir string) error {
	if _, err := s.files.Stat(ctx, dir); !errors.Is(err, fsys.ErrNotExist) || path.Dir(dir) == dir {
		return err
	}
	if err := s.mkdir(ctx, path.Dir(dir)); err != nil {
		return err
	}
	if err := s.files.Mkdir(ctx, dir, 0o700); !errors.Is(err, fsys.ErrExist) {
		return err
	}
	return nil
}

var drive = regexp.MustCompile(`^[A-Za-z]:`)

func checkProject(project string, needed bool) error {
	if project == "" && !needed {
		return nil
	}
	if !path.IsAbs(project) || path.Clean(project) != project {
		return fmt.Errorf("codelimits: %q is no absolute folder of a project", project)
	}
	return nil
}

func checkRule(r Rule) (ruleSpec, error) {
	spec, ok := r.spec()
	if !ok {
		return spec, fmt.Errorf("codelimits: no rule %q", r)
	}
	return spec, nil
}

// settings applies change to the project, or to all projects for an empty one.
func (s *Store) settings(ctx context.Context, project string, create bool, do func(*yaml.Node) bool) error {
	if err := checkProject(project, false); err != nil {
		return err
	}
	return s.update(ctx, func(root *yaml.Node, _ Config) (bool, error) {
		return atLevel(root, project, create, do), nil
	})
}

// SetLimit sets the limit of a rule for a project, or for all projects where project is empty. Off is a value
// of its own: it switches the rule off, where ResetLimit leaves the choice to the level above.
func (s *Store) SetLimit(ctx context.Context, project string, r Rule, l Limit) error {
	spec, err := checkRule(r)
	if err != nil {
		return err
	}
	if l != Off && (l < 0 || l > spec.most) {
		return fmt.Errorf("codelimits: %s must be a number from 0 to %d, or Off", r, int(spec.most))
	}
	return s.settings(ctx, project, true, func(n *yaml.Node) bool {
		return setKey(open(n, "limits", yaml.MappingNode), string(r), limitNode(l))
	})
}

// Disable switches the rule off for a project or for all projects.
func (s *Store) Disable(ctx context.Context, project string, r Rule) error {
	return s.SetLimit(ctx, project, r, Off)
}

// ResetLimit removes the limit of a rule that a project, or the level for all projects, sets.
func (s *Store) ResetLimit(ctx context.Context, project string, r Rule) error {
	if _, err := checkRule(r); err != nil {
		return err
	}
	return s.settings(ctx, project, false, func(n *yaml.Node) bool {
		limits := child(n, "limits")
		if limits == nil || !removeKey(limits, string(r)) {
			return false
		}
		prune(n, "limits")
		return true
	})
}

// SetSkip sets the folders to leave out: for all projects the whole list, in place of DefaultSkip, for a project
// those beyond that list. A name means every folder of that name, a path with slashes the one folder at that
// path below the project; a slash at the end means nothing.
func (s *Store) SetSkip(ctx context.Context, project string, folders []string) error {
	seq := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
	for _, f := range folders {
		if err := checkFolder(f); err != nil {
			return fmt.Errorf("codelimits: %w", err)
		}
		seq.Content = append(seq.Content, textNode(f))
	}
	return s.settings(ctx, project, true, func(n *yaml.Node) bool { return setKey(n, "skip", seq) })
}

// ResetSkip removes the list of folders of a project or of all projects.
func (s *Store) ResetSkip(ctx context.Context, project string) error {
	return s.settings(ctx, project, false, func(n *yaml.Node) bool { return removeKey(n, "skip") })
}

// SetSwitch sets a switch for a project or for all projects.
func (s *Store) SetSwitch(ctx context.Context, project string, name Switch, on bool) error {
	if _, ok := switchDefaults[name]; !ok {
		return fmt.Errorf("codelimits: no switch %q", name)
	}
	return s.settings(ctx, project, true, func(n *yaml.Node) bool { return setKey(n, string(name), boolNode(on)) })
}

// ResetSwitch removes a switch that a project or the level for all projects sets.
func (s *Store) ResetSwitch(ctx context.Context, project string, name Switch) error {
	if _, ok := switchDefaults[name]; !ok {
		return fmt.Errorf("codelimits: no switch %q", name)
	}
	return s.settings(ctx, project, false, func(n *yaml.Node) bool { return removeKey(n, string(name)) })
}

// SetException adds an exception to a project, or replaces the one for the same target and rule. It needs a
// reason.
func (s *Store) SetException(ctx context.Context, project string, e Exception) error {
	spec, err := checkRule(e.Rule)
	if err != nil {
		return err
	}
	if err := checkProject(project, true); err != nil {
		return err
	}
	if err := checkRelative(e.Path); err != nil {
		return fmt.Errorf("codelimits: %w", err)
	}
	// A name typed with backslashes or a drive would never match.
	if strings.Contains(e.Path, `\`) || drive.MatchString(e.Path) {
		return fmt.Errorf("codelimits: %q is no path relative to the project, write it with /", e.Path)
	}
	reason := strings.TrimSpace(e.Reason)
	switch {
	case e.Rule.PerFunction() != (e.Function != ""):
		return fmt.Errorf("codelimits: a function belongs to the rules %s and %s, and only to them", FuncLines, FuncComplexity)
	case e.Limit != Off && (e.Limit < 0 || e.Limit > spec.most):
		return fmt.Errorf("codelimits: %s must be a number from 0 to %d, or Off", e.Rule, int(spec.most))
	case reason == "":
		return errors.New("codelimits: an exception needs a reason")
	}
	return s.update(ctx, func(root *yaml.Node, _ Config) (bool, error) {
		return atLevel(root, project, true, func(n *yaml.Node) bool {
			return putEntry(n, "exceptions", e.Target, e.Rule,
				map[string]*yaml.Node{"limit": limitNode(e.Limit), "reason": textNode(reason)}, []string{"limit", "reason"})
		}), nil
	})
}

// RemoveException removes the exception of a target for one rule, or for all rules where r is empty. It is
// fs.ErrNotExist where there is none.
func (s *Store) RemoveException(ctx context.Context, project string, t Target, r Rule) error {
	if err := checkProject(project, true); err != nil {
		return err
	}
	return s.update(ctx, func(root *yaml.Node, _ Config) (bool, error) {
		if !atLevel(root, project, false, func(n *yaml.Node) bool {
			return removeEntries(n, "exceptions", func(item *yaml.Node) bool { return sameTarget(item, t, r) })
		}) {
			return false, fmt.Errorf("codelimits: no exception for %q: %w", t.Path, fs.ErrNotExist)
		}
		return true, nil
	})
}
