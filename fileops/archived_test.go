package fileops

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/memfs"
	"github.com/castrowithcee/qatlas-kit/jobs"
)

// packed is a host on which dir stands for an archive: what lies there belongs to root and has the setuid bit, which
// prove nothing, nothing can be written there, and it is to be read in the reverse order of the names. read notes the
// files whose content was read, in the order of the first read.
type packed struct {
	fsys.FS
	dir   string
	mu    sync.Mutex
	asked []string
	read  []string
}

var errReadOnly = errors.New("archives cannot be written")

func (p *packed) ArchiveOf(_ context.Context, name string) string {
	if name != p.dir && inside(name, p.dir) {
		return p.dir
	}
	return ""
}

func (p *packed) Sequence(_ context.Context, _ string, names []string) []string {
	out := slices.Sorted(slices.Values(names))
	slices.Reverse(out)
	p.asked = out
	return out
}

func (p *packed) claim(name string, info fsys.Info) fsys.Info {
	if p.ArchiveOf(context.Background(), name) != "" {
		info.UID, info.GID, info.User, info.Group = 0, 0, "root", "root"
		if info.Mode.IsRegular() {
			info.Mode |= fs.ModeSetuid
		}
	}
	return info
}

func (p *packed) Lstat(ctx context.Context, name string) (fsys.Info, error) {
	info, err := p.FS.Lstat(ctx, name)
	return p.claim(name, info), err
}

func (p *packed) List(ctx context.Context, name string) (fsys.Listing, error) {
	l, err := p.FS.List(ctx, name)
	if err != nil {
		return nil, err
	}
	return packedListing{l, p, name}, nil
}

type packedListing struct {
	fsys.Listing
	p    *packed
	name string
}

func (l packedListing) Next(ctx context.Context) ([]fsys.Info, error) {
	infos, err := l.Listing.Next(ctx)
	for i := range infos {
		infos[i] = l.p.claim(path.Join(l.name, infos[i].Name), infos[i])
	}
	return infos, err
}

func (p *packed) Open(ctx context.Context, name string) (fsys.File, error) {
	f, err := p.FS.Open(ctx, name)
	if err != nil || p.ArchiveOf(ctx, name) == "" {
		return f, err
	}
	return packedFile{f, p, name}, nil
}

type packedFile struct {
	fsys.File
	p    *packed
	name string
}

func (f packedFile) Stat(ctx context.Context) (fsys.Info, error) {
	info, err := f.File.Stat(ctx)
	return f.p.claim(f.name, info), err
}

func (f packedFile) ReadAt(ctx context.Context, b []byte, off int64) (int, error) {
	f.p.mu.Lock()
	if !slices.Contains(f.p.read, f.name) {
		f.p.read = append(f.p.read, f.name)
	}
	f.p.mu.Unlock()
	return f.File.ReadAt(ctx, b, off)
}

func (p *packed) Create(ctx context.Context, name string, perm fs.FileMode, content io.Reader) error {
	if p.ArchiveOf(ctx, name) != "" {
		return &fsys.Error{Op: fsys.OpCreate, Path: name, Err: errReadOnly}
	}
	return p.FS.Create(ctx, name, perm, content)
}

// TestOutOfAnArchive copies out of an archive in its own order, with owners and rights that prove nothing.
func TestOutOfAnArchive(t *testing.T) {
	for _, to := range []string{"a", "b"} {
		w := newWorld(t)
		if to == "a" {
			w.local()
		}
		at := memfs.HomeDir + "/x"
		want := map[string]string{"link": "->d0/0"}
		for i := range 60 {
			name := fmt.Sprintf("d%d/%d", i%3, (i*37)%60)
			want[name] = strings.Repeat(fmt.Sprintf("%d ", i), 20)
			if i == 30 {
				want[name] = strings.Repeat(want[name], 30_000) // larger than a block
			}
		}
		tree(t, w.a, at, want)
		layer := &packed{FS: w.a, dir: at}
		w.spec.Connect = func(_ context.Context, host string) (fsys.FS, error) {
			if host == "b" {
				return w.b, nil
			}
			return layer, nil
		}
		w.done(w.start(at+"/d0", at+"/d1", at+"/d2", at+"/link"))
		dst := w.b
		if to == "a" {
			dst = w.a
		}
		same(t, dst, "/dst", want)
		info, err := dst.Lstat(t.Context(), "/dst/d0/0")
		check(t, err)
		if info.UID != memfs.UID || info.Mode&fs.ModeSetuid != 0 || info.Mode.Perm() != 0o644 || !info.ModTime.Equal(old) {
			t.Errorf("the copy is %+v", info)
		}
		if len(layer.asked) != 61 {
			t.Fatalf("asked for the order of %d entries", len(layer.asked))
		}
		order := slices.DeleteFunc(slices.Clone(layer.asked), func(name string) bool { return path.Base(name) == "link" })
		if !slices.Equal(layer.read, order) {
			t.Errorf("read in the order %q, want %q", layer.read, order)
		}
	}
}

func TestIntoAnArchive(t *testing.T) {
	w := newWorld(t)
	tree(t, w.a, "/src", map[string]string{"a": "1"})
	tree(t, w.b, "/dst/x", nil)
	w.spec.Dir = "/dst/x"
	w.spec.Connect = func(_ context.Context, host string) (fsys.FS, error) {
		if host == "b" {
			return &packed{FS: w.b, dir: "/dst/x"}, nil
		}
		return w.a, nil
	}
	s := w.run(w.start("/src/a"))
	if s.State != jobs.Failed || len(s.Failures) != 1 || !errors.Is(s.Failures[0].Err, errReadOnly) {
		t.Errorf("got %+v", s)
	}
	same(t, w.b, "/dst/x", map[string]string{})
}
