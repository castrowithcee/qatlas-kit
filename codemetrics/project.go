package codemetrics

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/git"
	"github.com/castrowithcee/qatlas-kit/internal/lowpriority"
)

// RulesVersion names the rules of counting. It grows whenever a file may get other numbers than before, and
// MeasureProject takes nothing over from a Result of another version.
const RulesVersion = 1

const (
	// readers is how many files are read at once.
	readers = 8
	// maxFiles bounds the files of one project.
	maxFiles = 200_000
)

// ErrTooLarge means that the project has more files than MeasureProject takes.
var ErrTooLarge = errors.New("the project has too many files")

// Project says what MeasureProject measures.
type Project struct {
	// Host is the device of the project: its Files read it, and its git says which files belong to it.
	Host git.Host
	// Root is the folder of the project, an absolute path as fsys writes it.
	Root string
	// Skip names folders to leave out. A name without a slash means every folder of that name, a path with
	// slashes the one folder at that path below Root.
	Skip []string
	// ChangedDays counts for every file the commits of the last so many days that change it; 0 counts nothing.
	ChangedDays int
	// Previous is an earlier result for the same Root, or nil. A file with the same size and time of the last
	// change is taken over from it without being read.
	Previous *Result
	// LowPriority lets the measuring and its git give way to other programs.
	LowPriority bool
}

// Result is what MeasureProject found. It can be kept as JSON and given back as Project.Previous.
type Result struct {
	// Version is the RulesVersion the numbers were counted with.
	Version int
	// Root is Project.Root.
	Root string
	// Git is true where git chose the files: Root lies in a working tree. Otherwise every file below Root was
	// taken.
	Git bool
	// ChangedDays is the period FileResult.Changes covers, 0 where nothing was counted, as without Git.
	ChangedDays int
	// ChangesCut is true where the history was too long to be read in full, so the Changes are lower bounds.
	ChangesCut bool
	// Files are the measured files, by path.
	Files []FileResult
	// Skipped are the files, by path, that belong to the project and have no numbers, and the folders that could
	// not be listed.
	Skipped []Skipped
	// BadNames counts the files that were left out because their path is no valid UTF-8.
	BadNames int
}

// FileResult is the measurement of one file of a project. Path, also that of Blocks and Funcs, is relative to
// Root with "/", valid UTF-8, and may hold line breaks and other control characters.
type FileResult struct {
	File
	// Size and ModTime are those of the file when it was measured; a zero ModTime is never taken over.
	Size    int64
	ModTime time.Time
	// Changes is the number of commits of the last Result.ChangedDays days that changed the file, following
	// renames. Merge commits and uncommitted changes do not count.
	Changes int
}

// Reason says why a file or folder has no numbers.
type Reason string

const (
	// Binary is a file with ErrBinary.
	Binary Reason = "binary"
	// Generated is a file with ErrGenerated.
	Generated Reason = "generated"
	// Unreadable is a file or folder that could not be read; it is tried again by the next run.
	Unreadable Reason = "unreadable"
)

// Skipped is a file or folder of the project without numbers.
type Skipped struct {
	// Path is relative to Root like that of FileResult. For a folder that is not valid UTF-8 it is approximate.
	Path string
	// Folder is true for a folder, whose files are all missing.
	Folder bool
	Reason Reason
	// Size and ModTime are those of a file.
	Size    int64
	ModTime time.Time
	// Error is what went wrong with an unreadable one. It is not trustworthy.
	Error string
}

// MeasureProject measures the files of a project. In a git working tree these are the tracked files and the new
// ones git does not ignore, with what they hold now; elsewhere every file below Root but those in ".git".
// Symbolic links are never followed below Root. A file that cannot be read is listed in Result.Skipped; the
// error is the end of ctx, a Root that cannot be read, a refusal of git, a lost connection or ErrTooLarge.
func MeasureProject(ctx context.Context, p Project) (Result, error) {
	var r Result
	var err error
	done := make(chan struct{})
	// A goroutine of its own, as a lowered thread cannot be raised again.
	go func() {
		defer close(done)
		if p.LowPriority {
			lowpriority.Thread()
		}
		r, err = measureProject(ctx, p)
	}()
	<-done
	if ctx.Err() != nil {
		return Result{}, context.Cause(ctx)
	}
	return r, err
}

func measureProject(ctx context.Context, p Project) (Result, error) {
	if p.Host == nil || p.ChangedDays < 0 {
		return Result{}, errors.New("codemetrics: a project needs a host and no negative number of days")
	}
	if err := fsys.CheckPath(fsys.OpList, p.Root); err != nil {
		return Result{}, err
	}
	s := &selection{Project: p, files: p.Host.Files(), ctx: fsys.OwnRights(ctx), listed: map[string]map[string]fsys.Info{}}
	var err error
	if s.skipNames, s.skipPaths, err = skipRules(p.Skip); err != nil {
		return Result{}, err
	}
	info, err := s.files.Stat(s.ctx, p.Root)
	if err == nil && !info.Mode.IsDir() {
		err = &fsys.Error{Op: fsys.OpList, Path: p.Root, Kind: fsys.ErrInvalid}
	}
	if err != nil {
		return Result{}, err
	}
	s.result = Result{Version: RulesVersion, Root: p.Root}
	names, isGit, err := s.gitFiles()
	if err == nil && isGit {
		s.result.Git = true
		err = s.resolve(names)
	} else if err == nil {
		err = s.walk("")
	}
	if err != nil {
		return Result{}, err
	}
	if err := s.measure(); err != nil {
		return Result{}, err
	}
	if s.result.Git && p.ChangedDays > 0 {
		if err := s.countChanges(time.Now().AddDate(0, 0, -p.ChangedDays)); err != nil {
			return Result{}, err
		}
	}
	slices.SortFunc(s.result.Skipped, func(a, b Skipped) int { return strings.Compare(a.Path, b.Path) })
	return s.result, nil
}

// skipRules splits Project.Skip into names and paths.
func skipRules(skip []string) (names, paths map[string]bool, err error) {
	names, paths = map[string]bool{}, map[string]bool{}
	for _, entry := range skip {
		clean := path.Clean(entry)
		switch {
		case entry == "" || clean == "." || path.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, "../"):
			return nil, nil, fmt.Errorf("codemetrics: %q names no folder below the root", entry)
		case strings.Contains(entry, "/"):
			paths[clean] = true
		default:
			names[clean] = true
		}
	}
	return names, paths, nil
}

// candidate is a regular file of the project as its folder lists it.
type candidate struct {
	rel  string
	info fsys.Info
}

// add takes the file at rel.
func (s *selection) add(rel string, info fsys.Info) error {
	switch {
	case !validName(rel):
		s.result.BadNames++
	case info.NameOnly:
		s.result.Skipped = append(s.result.Skipped, Skipped{Path: rel, Reason: Unreadable, Error: "nothing but the name can be seen"})
	case len(s.found) >= maxFiles:
		return ErrTooLarge
	default:
		s.found = append(s.found, candidate{rel, info})
	}
	return nil
}

// outcome is that of one candidate: a file, a skipped one, or neither for one that is gone.
type outcome struct {
	file    *FileResult
	skipped *Skipped
}

func (s *selection) measure() error {
	slices.SortFunc(s.found, func(a, b candidate) int { return strings.Compare(a.rel, b.rel) })
	files, skipped := s.previous()
	out := make([]outcome, len(s.found))
	ctx, stop := context.WithCancelCause(s.ctx)
	defer stop(nil)
	next := make(chan int)
	var all sync.WaitGroup
	for range readers {
		all.Go(func() {
			if s.LowPriority {
				lowpriority.Thread()
			}
			for i := range next {
				m, err := s.read(ctx, s.found[i])
				if err != nil {
					stop(err)
					continue
				}
				out[i] = m
			}
		})
	}
	for i, c := range s.found {
		if old, ok := files[c.rel]; ok && unchanged(c.info, old.Size, old.ModTime) {
			out[i].file = reuse(old, c)
			continue
		}
		if old, ok := skipped[c.rel]; ok && unchanged(c.info, old.Size, old.ModTime) {
			out[i].skipped = &Skipped{Path: c.rel, Reason: old.Reason, Size: c.info.Size, ModTime: keptTime(c.info.ModTime)}
			continue
		}
		select {
		case next <- i:
		case <-ctx.Done():
		}
	}
	close(next)
	all.Wait()
	if err := context.Cause(ctx); err != nil {
		return err
	}
	for _, m := range out {
		if m.file != nil {
			s.result.Files = append(s.result.Files, *m.file)
		}
		if m.skipped != nil {
			s.result.Skipped = append(s.result.Skipped, *m.skipped)
		}
	}
	return nil
}

// previous is what can be taken over from Project.Previous, by path. It only ever answers for a file that was
// found now, so nothing in it leads anywhere.
func (s *selection) previous() (files map[string]FileResult, skipped map[string]Skipped) {
	files, skipped = map[string]FileResult{}, map[string]Skipped{}
	old := s.Previous
	if old == nil || old.Version != RulesVersion || old.Root != s.Root {
		return files, skipped
	}
	for _, f := range old.Files {
		files[f.Path] = f
	}
	for _, f := range old.Skipped {
		if !f.Folder && (f.Reason == Binary || f.Reason == Generated) {
			skipped[f.Path] = f
		}
	}
	return files, skipped
}

func unchanged(now fsys.Info, size int64, modTime time.Time) bool {
	return !modTime.IsZero() && now.Version().Same(fsys.Version{Size: size, ModTime: modTime})
}

// keptTime is t where JSON can hold it, and otherwise zero.
func keptTime(t time.Time) time.Time {
	if y := t.Year(); y < 1 || y > 9999 {
		return time.Time{}
	}
	return t
}

func reuse(old FileResult, c candidate) *FileResult {
	f := old
	f.Path, f.Size, f.ModTime, f.Changes = c.rel, c.info.Size, keptTime(c.info.ModTime), 0
	f.Blocks, f.Funcs = slices.Clone(f.Blocks), slices.Clone(f.Funcs)
	for i := range f.Blocks {
		f.Blocks[i].Path = c.rel
	}
	for i := range f.Funcs {
		f.Funcs[i].Path = c.rel
	}
	return &f
}

// read measures one file. The error ends the whole run.
func (s *selection) read(ctx context.Context, c candidate) (outcome, error) {
	f, err := s.open(ctx, c)
	if err == nil {
		return outcome{file: &FileResult{File: f, Size: c.info.Size, ModTime: keptTime(c.info.ModTime)}}, nil
	}
	skip := &Skipped{Path: c.rel, Size: c.info.Size, ModTime: keptTime(c.info.ModTime)}
	switch {
	case errors.Is(err, ErrBinary):
		skip.Reason = Binary
	case errors.Is(err, ErrGenerated):
		skip.Reason = Generated
	case ctx.Err() != nil || errors.Is(err, fsys.ErrDisconnected):
		return outcome{}, err
	case errors.Is(err, fsys.ErrNotExist):
		return outcome{}, nil
	default:
		skip.Reason, skip.Error = Unreadable, strings.ToValidUTF8(err.Error(), "\uFFFD")
	}
	return outcome{skipped: skip}, nil
}

func (s *selection) open(ctx context.Context, c candidate) (File, error) {
	// The name alone tells, so the file is not opened.
	if generatedName(c.rel) {
		return File{}, ErrGenerated
	}
	h, err := s.files.Open(ctx, path.Join(s.Root, c.rel))
	if err != nil {
		return File{}, err
	}
	defer func() { _ = h.Close() }()
	now, err := h.Stat(ctx)
	if err != nil {
		return File{}, err
	}
	// A link put in place of the file or of a folder above it leads to another file.
	was := c.info.Disk
	if !now.Mode.IsRegular() || was.Known && now.Disk.Known && (was.Device != now.Disk.Device || was.Inode != now.Disk.Inode) {
		return File{}, errors.New("the file changed while it was measured")
	}
	return measure(c.rel, io.NewSectionReader(fsys.ReaderAt(ctx, h), 0, math.MaxInt64))
}

// isDir is false for a link and for anything else that only leads to a folder.
func isDir(info fsys.Info) bool { return info.Mode.Type() == fs.ModeDir }
