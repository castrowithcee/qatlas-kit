package filesearch

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"
	"sync"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/internal/lowpriority"
)

// Tree says what to read.
type Tree struct {
	Files fsys.FS
	// Root is an absolute folder.
	Root string
	// UseFind lets the find of the host read the tree, which is much faster than a question per folder where the host is
	// another device. Without that program, and on a host with fsys.WindowsNames, the folders are listed.
	UseFind bool
	// UseGit asks the Git of the host for the paths it ignores, to leave them out.
	UseGit bool
	// Hidden takes entries whose name begins with a dot as well, and All those named by Excluded and what Git ignores.
	Hidden, All bool
	// Regular leaves out everything but folders and regular files.
	Regular bool
	// MaxEntries and MaxBytes bound the index by entries and by the length of all paths. 0 means 1,000,000 and 200 MiB.
	MaxEntries, MaxBytes int
	// LowPriority lets the reading give way to other programs.
	LowPriority bool
	// NetworkDrives, if set, returns where network drives are below root on the host of Files, relative to root. They are
	// left out without a look at them, and Index.NetworkDrives names them. local.NetworkDrives knows those of this device,
	// also for a way to it that an application has of its own.
	NetworkDrives func(ctx context.Context, root string) []string
}

var (
	excluded = []string{".git", ".hg", ".svn", "node_modules", "__pycache__"}
	system   = []string{"/proc", "/sys", "/dev"}
)

// Excluded returns the names of folders that hold nothing a person wrote, which a search without Tree.All leaves out.
func Excluded() []string { return slices.Clone(excluded) }

// System returns the folders of Linux without files, which a search from above leaves out.
func System() []string { return slices.Clone(system) }

// readers is how many folders are read at once, and gits how many repositories Git looks through at once.
const (
	readers = 8
	gits    = 2
)

// Read starts to read t until ctx ends and returns the index, which fills meanwhile. Links are entries and never
// followed.
func Read(ctx context.Context, t Tree) *Index {
	x := &Index{done: make(chan struct{}), entryLimit: t.MaxEntries, byteLimit: t.MaxBytes}
	ctx, stop := context.WithCancel(fsys.OwnRights(ctx))
	r := &reader{Tree: t, index: x, ctx: ctx, stop: stop, gits: make(chan struct{}, gits)}
	go func() {
		if t.LowPriority {
			lowpriority.Thread()
		}
		defer close(x.done)
		defer stop()
		err := r.read()
		r.repos.Wait()
		if x.Status().Cut {
			err = nil
		}
		x.update(func(s *Status) { s.Done, s.Err = true, err })
	}()
	return x
}

type reader struct {
	Tree
	index *Index
	ctx   context.Context
	stop  context.CancelFunc
	repos sync.WaitGroup
	gits  chan struct{}
	// network holds what Tree.NetworkDrives returned.
	network map[string]bool
}

func (r *reader) read() error {
	if r.NetworkDrives != nil {
		r.findNetwork()
	}
	if !r.All {
		// The root may lie in a repository. What Git ignores there is best never read.
		r.index.ignore(r.gitIgnores(""))
	}
	// The find of Windows is another program.
	if r.UseFind && r.Files.Can(fsys.CanRun) && !r.Files.Can(fsys.WindowsNames) {
		err := r.find()
		if !errors.Is(err, fsys.ErrNotExist) && !errors.Is(err, fsys.ErrUnsupported) && !errors.Is(err, fsys.ErrPermission) {
			return err
		}
	}
	return r.list()
}

func (r *reader) findNetwork() {
	r.network = map[string]bool{}
	var full []string
	for _, name := range r.NetworkDrives(r.ctx, r.Root) {
		// The root itself is always read.
		if name = path.Clean(name); fs.ValidPath(name) && name != "." {
			r.network[name] = true
			full = append(full, path.Join(r.Root, name))
		}
	}
	// A drive that no longer answers would hold up the listing of the folder it is in.
	r.ctx = fsys.NameOnly(r.ctx, full...)
}

// take adds the entry at name, relative to the root, and says whether to go on below it.
func (r *reader) take(name string, dir bool) bool {
	base := path.Base(name)
	if !r.All && base == ".git" {
		if parent := path.Dir(name); parent != "." {
			r.repo(parent)
		}
	}
	if !r.Hidden && base[0] == '.' || !r.All && slices.Contains(excluded, base) || dir && r.isSystem(name) {
		return false
	}
	if r.network[name] {
		r.index.leaveOut(name)
		return false
	}
	if !r.index.add(name, dir) {
		r.stop()
		return false
	}
	return true
}

func (r *reader) isSystem(name string) bool { return slices.Contains(system, path.Join(r.Root, name)) }

// repo takes out what Git ignores in a repository below the root, once Git has said so.
func (r *reader) repo(dir string) {
	r.repos.Go(func() {
		select {
		case r.gits <- struct{}{}:
		case <-r.ctx.Done():
			return
		}
		defer func() { <-r.gits }()
		if r.LowPriority {
			lowpriority.Thread()
		}
		r.index.ignore(r.gitIgnores(dir))
	})
}

// maxIgnored bounds what Git says about one repository.
const maxIgnored = 16 << 20

// gitIgnores asks Git for the paths it ignores below dir. It is empty outside of a repository and without UseGit.
func (r *reader) gitIgnores(dir string) []string {
	if !r.UseGit || !r.Files.Can(fsys.CanRun) {
		return nil
	}
	for name := range r.network {
		// Git would enter it.
		if dir == "" || strings.HasPrefix(name, dir+"/") {
			return nil
		}
	}
	var out limited
	out.left = maxIgnored
	// A repository may come from somebody else, and core.fsmonitor names a program Git would start.
	code, err := r.Files.Run(r.ctx, fsys.Command{Dir: path.Join(r.Root, dir), Stdout: &out, LowPriority: r.LowPriority, Args: []string{"git", "-c", "core.fsmonitor=false",
		"ls-files", "-z", "--others", "--ignored", "--exclude-standard", "--directory"}})
	if err != nil || code != 0 {
		return nil
	}
	var names []string
	for name := range bytes.SplitSeq(out.Bytes(), []byte{0}) {
		if len(name) > 0 {
			names = append(names, path.Join(dir, string(name)))
		}
	}
	return names
}

// limited is a buffer that fails when it gets too large.
type limited struct {
	bytes.Buffer
	left int
}

func (l *limited) Write(p []byte) (int, error) {
	if l.left -= len(p); l.left < 0 {
		return 0, io.ErrShortBuffer
	}
	return l.Buffer.Write(p)
}

// list reads folder by folder.
func (r *reader) list() error {
	var folders sync.WaitGroup
	var first error
	var once sync.Once
	next := make(chan string)
	queue := func(name string) {
		folders.Add(1)
		go func() {
			select {
			case next <- name:
			case <-r.ctx.Done():
				folders.Done()
			}
		}()
	}
	visit := func(name string) {
		defer folders.Done()
		below, err := r.folder(name)
		switch {
		case err == nil:
		case name == "" || errors.Is(err, fsys.ErrDisconnected):
			once.Do(func() { first = err })
			r.stop()
		default:
			r.index.update(func(s *Status) { s.Unreadable++ })
		}
		for _, dir := range below {
			queue(dir)
		}
	}
	for range readers {
		go func() {
			if r.LowPriority {
				lowpriority.Thread()
			}
			for name := range next {
				visit(name)
			}
		}()
	}
	queue("")
	folders.Wait()
	close(next)
	if first != nil {
		return first
	}
	return context.Cause(r.ctx)
}

func (r *reader) folder(name string) (below []string, err error) {
	listing, err := r.Files.List(r.ctx, path.Join(r.Root, name))
	if err != nil {
		return nil, err
	}
	defer func() { _ = listing.Close() }()
	for {
		part, err := listing.Next(r.ctx)
		for _, info := range part {
			if r.skips(info) {
				continue
			}
			at := path.Join(name, info.Name)
			if r.take(at, info.Mode.IsDir()) && info.Mode.IsDir() && !r.index.hides(at) {
				below = append(below, at)
			}
		}
		if errors.Is(err, io.EOF) {
			return below, nil
		}
		if err != nil {
			return below, err
		}
	}
}

func (r *reader) skips(info fsys.Info) bool {
	// A name from a host must not lead out of the tree.
	return info.Name == "" || info.Name == "." || info.Name == ".." || strings.Contains(info.Name, "/") ||
		r.Regular && !info.Mode.IsDir() && !info.Mode.IsRegular() ||
		info.Hidden && !r.Hidden && info.Name != ".git" // which take needs to see
}

// find lets the host read the tree in one command. A folder comes twice, one right after the other, because not every
// find can say what an entry is.
func (r *reader) find() error {
	args := []string{"find", ".", "-path", "."}
	prune := func(test ...string) { args = append(append(args, "-o"), append(test, "-prune")...) }
	if !r.All {
		for _, name := range excluded {
			// The name itself still comes, since it tells of a repository.
			prune("-name", name, "-print0")
		}
		for _, name := range r.index.ignoredNames(maxPruned) {
			prune("-path", "./"+globs.Replace(name))
		}
	}
	for _, name := range system {
		if below, ok := strings.CutPrefix(name, strings.TrimSuffix(path.Clean(r.Root), "/")+"/"); ok {
			prune("-path", "./"+globs.Replace(below))
		}
	}
	for name := range r.network {
		// The name itself still comes, to be named as left out.
		prune("-path", "./"+globs.Replace(name), "-print0")
	}
	if !r.Hidden {
		prune("-name", ".?*")
	}
	args = append(args, "-o", "-type", "d", "-print0", "-print0", "-o")
	if r.Regular {
		args = append(args, "-type", "f")
	}
	args = append(args, "-print0")
	out := &stream{take: r.take}
	var complaints lines
	_, err := r.Files.Run(r.ctx, fsys.Command{Dir: r.Root, Args: args, Stdout: out, Stderr: &complaints, LowPriority: r.LowPriority})
	if err == nil {
		out.end()
		// The exit code only repeats that something was not readable.
		r.index.update(func(s *Status) { s.Unreadable = complaints.count })
	}
	return err
}

// maxPruned is how many paths a command names. The rest goes when its entries come.
const maxPruned = 200

// globs lets a path stand for itself in a pattern of find.
var globs = strings.NewReplacer(`\`, `\\`, "*", `\*`, "?", `\?`, "[", `\[`)

// ignoredNames are up to limit of the ignored paths.
func (x *Index) ignoredNames(limit int) []string {
	x.mu.RLock()
	defer x.mu.RUnlock()
	var out []string
	for name := range x.ignored {
		if len(out) == limit {
			break
		}
		out = append(out, name)
	}
	slices.Sort(out)
	return out
}

func (x *Index) hides(name string) bool {
	x.mu.RLock()
	defer x.mu.RUnlock()
	return len(x.ignored) > 0 && x.isIgnored(name)
}

// maxPath bounds a name from a host that never ends it.
const maxPath = 64 << 10

// stream takes what find prints.
type stream struct {
	take func(name string, dir bool) bool
	rest []byte
	// last is an entry whose kind shows with the next one.
	last string
}

func (s *stream) Write(p []byte) (int, error) {
	n := len(p)
	for {
		cut := bytes.IndexByte(p, 0)
		if cut < 0 {
			if s.rest = append(s.rest, p...); len(s.rest) > maxPath {
				return 0, io.ErrShortBuffer
			}
			return n, nil
		}
		name := string(append(s.rest, p[:cut]...))
		s.rest, p = s.rest[:0], p[cut+1:]
		if name == s.last {
			s.last = ""
			s.give(name, true)
			continue
		}
		s.end()
		s.last = name
	}
}

// end hands over an entry that came once.
func (s *stream) end() {
	if s.last != "" {
		s.give(s.last, false)
		s.last = ""
	}
}

func (s *stream) give(name string, dir bool) {
	name, ok := strings.CutPrefix(name, "./")
	if ok && path.Clean(name) == name && name != ".." && !strings.HasPrefix(name, "../") && !strings.HasPrefix(name, "/") {
		s.take(name, dir)
	}
}

// lines counts them.
type lines struct{ count int }

func (l *lines) Write(p []byte) (int, error) {
	l.count += bytes.Count(p, []byte{'\n'})
	return len(p), nil
}
