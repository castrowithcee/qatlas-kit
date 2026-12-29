package fsystest

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/internal/testwait"
)

// Target is a way to check, with what the contract needs from outside of it. A nil function leaves out the
// checks that need it.
type Target struct {
	FS fsys.FS
	// Dir is an empty directory of the user, made for the test.
	Dir string
	// Root marks a user whom permissions do not stop.
	Root bool
	// UTF8Only marks a file system that refuses names that are no valid UTF-8.
	UTF8Only bool
	// Link makes a hard link.
	Link func(from, to string) error
	// Inode tells files apart whatever their names are.
	Inode func(path string) (uint64, error)
	// Fill puts n empty files into a directory.
	Fill func(dir string, n int) error
	// SetFree leaves room for n more bytes of content.
	SetFree func(n int64)
}

// Security checks only the calls that need fsys.CanSecurity, for a way that is like Windows in nothing else.
func Security(t *testing.T, target Target) {
	ctx, cancel := context.WithTimeout(t.Context(), testwait.Scaled(patience))
	defer cancel()
	checkSecurity(&kit{T: t, Target: target, ctx: ctx})
}

// Run checks the way that open returns; every check gets its own target.
func Run(t *testing.T, open func(t *testing.T) Target) {
	checks := []struct {
		name  string
		check func(k *kit)
	}{
		{"paths", checkPaths},
		{"list", checkList},
		{"list many", checkListMany},
		{"names", checkNames},
		{"symlinks", checkSymlinks},
		{"info", checkInfo},
		{"disk", checkDisk},
		{"read", checkRead},
		{"create", checkCreate},
		{"create failing", checkCreateFailing},
		{"directories", checkDirectories},
		{"rename", checkRename},
		{"rename over", checkRenameOver},
		{"attributes", checkAttributes},
		{"permissions", checkPermissions},
		{"space", checkSpace},
		{"security", checkSecurity},
		{"replace", checkReplace},
		{"replace keeps the file", checkReplaceKeeps},
		{"replace after a change", checkReplaceChanged},
		{"replace interrupted", checkReplaceInterrupted},
		{"full disk", checkFullDisk},
		{"cancelled", checkCancelled},
		{"run", checkRun},
		{"run failing", checkRunFailing},
		{"run cancelled", checkRunCancelled},
	}
	for _, c := range checks {
		t.Run(c.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), testwait.Scaled(patience))
			defer cancel()
			c.check(&kit{T: t, Target: open(t), ctx: ctx})
		})
	}
}

// patience ends a check that hangs; no check waits for it to pass.
const patience = 2 * time.Minute

type kit struct {
	*testing.T
	Target
	ctx context.Context
}

func (k *kit) path(name string) string { return k.Dir + "/" + name }

func (k *kit) ok(err error) {
	k.Helper()
	if err != nil {
		k.Fatal(err)
	}
}

// is checks the kind of an error and that it is an *fsys.Error.
func (k *kit) is(err, want error) {
	k.Helper()
	var e *fsys.Error
	if !errors.Is(err, want) || !errors.As(err, &e) {
		k.Errorf("error %v (%T), want an *fsys.Error that is %q", err, err, want)
	}
}

func (k *kit) write(name, content string) string {
	k.Helper()
	k.ok(k.FS.Create(k.ctx, k.path(name), 0o644, strings.NewReader(content)))
	return k.path(name)
}

func (k *kit) read(path string) string {
	k.Helper()
	f, err := k.FS.Open(k.ctx, path)
	k.ok(err)
	defer f.Close()
	info, err := f.Stat(k.ctx)
	k.ok(err)
	data, err := io.ReadAll(io.NewSectionReader(fsys.ReaderAt(k.ctx, f), 0, info.Size))
	k.ok(err)
	return string(data)
}

func (k *kit) holds(path, want string) {
	k.Helper()
	if got := k.read(path); got != want {
		k.Errorf("%q holds %s, want %s", path, short(got), short(want))
	}
}

func short(s string) string {
	if len(s) > 40 {
		return s[:40] + "..."
	}
	return s
}

func (k *kit) stat(path string) fsys.Info {
	k.Helper()
	info, err := k.FS.Stat(k.ctx, path)
	k.ok(err)
	return info
}

func (k *kit) list(path string) []fsys.Info {
	k.Helper()
	l, err := k.FS.List(k.ctx, path)
	k.ok(err)
	defer l.Close()
	var all []fsys.Info
	for {
		part, err := l.Next(k.ctx)
		if err == io.EOF {
			return all
		}
		k.ok(err)
		if len(part) == 0 {
			k.Fatal("Next returned neither an entry nor an error")
		}
		all = append(all, part...)
	}
}

func (k *kit) names(path string) []string {
	k.Helper()
	var names []string
	for _, info := range k.list(path) {
		names = append(names, info.Name)
	}
	slices.Sort(names)
	return names
}

func (k *kit) only(dir string, want ...string) {
	k.Helper()
	slices.Sort(want)
	if got := k.names(dir); !slices.Equal(got, want) {
		k.Errorf("%q holds %q, want %q", dir, got, want)
	}
}

func (k *kit) mode(path string, want fs.FileMode) {
	k.Helper()
	got := k.stat(path).Mode
	if !k.FS.Can(fsys.CanRights) {
		// Only the kind and whether the owner may write mean something.
		const some = fs.ModeType | 0o200
		got, want = got&some, want&some
	}
	if got != want {
		k.Errorf("mode of %q is %v, want %v", path, got, want)
	}
}
