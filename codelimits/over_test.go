package codelimits_test

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"path"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/codelimits"
	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/memfs"
)

const remote = "/data/.tool/limits.yaml"

// racing changes the file in the moment another program would, after the store has read it.
type racing struct {
	fsys.FS
	other func()
}

func (r *racing) Create(ctx context.Context, name string, perm fs.FileMode, content io.Reader) error {
	if r.other != nil {
		r.other()
		r.other = nil
	}
	return r.FS.Create(ctx, name, perm, content)
}

func content(t *testing.T, files fsys.FS, name string) string {
	t.Helper()
	f, err := files.Open(ctx, name)
	must(t, err)
	defer func() { _ = f.Close() }()
	info, err := f.Stat(ctx)
	must(t, err)
	data := make([]byte, info.Size)
	if _, err := f.ReadAt(ctx, data, 0); err != nil && !errors.Is(err, io.EOF) {
		t.Fatal(err)
	}
	return string(data)
}

func names(t *testing.T, files fsys.FS, dir string) []string {
	t.Helper()
	l, err := files.List(ctx, dir)
	must(t, err)
	var out []string
	for {
		part, err := l.Next(ctx)
		if errors.Is(err, io.EOF) {
			return out
		}
		must(t, err)
		for _, i := range part {
			out = append(out, i.Name)
		}
	}
}

func host(t *testing.T) *memfs.FS {
	t.Helper()
	m := memfs.New()
	must(t, m.Mkdir(ctx, "/data", 0o755))
	return m
}

func TestOverAHost(t *testing.T) {
	m := host(t)
	s, err := codelimits.Over(m, remote)
	must(t, err)
	if c := load(t, s); len(c.Projects) != 0 {
		t.Fatal("missing file is not empty")
	}
	must(t, s.SetLimit(ctx, shop, codelimits.LinesCode, 5))
	must(t, s.SetLimit(ctx, shop, codelimits.LinesTest, 6))
	if l, _ := load(t, s).For(shop).Limit(codelimits.LinesTest); l != 6 {
		t.Fatalf("%s", content(t, m, remote))
	}
	info, err := m.Stat(ctx, remote)
	must(t, err)
	if info.Mode.Perm() != 0o600 {
		t.Errorf("mode %v", info.Mode)
	}
	if got := names(t, m, path.Dir(remote)); len(got) != 1 {
		t.Errorf("left over: %v", got)
	}
}

func TestOverAHostAChangeFromOutsideRefusesTheChange(t *testing.T) {
	for name, before := range map[string]string{"changed": "limits: {lines-code: 1}\n", "appeared": ""} {
		t.Run(name, func(t *testing.T) {
			m := host(t)
			must(t, m.Mkdir(ctx, path.Dir(remote), 0o700))
			if before != "" {
				must(t, m.Create(ctx, remote, 0o600, strings.NewReader(before)))
			}
			const theirs = "limits: {lines-code: 2}\n"
			r := &racing{FS: m, other: func() {
				if before != "" {
					must(t, m.Remove(ctx, remote))
				}
				must(t, m.Create(ctx, remote, 0o600, strings.NewReader(theirs)))
			}}
			s, err := codelimits.Over(r, remote)
			must(t, err)
			if err := s.SetLimit(ctx, "", codelimits.LinesTest, 9); !errors.Is(err, fsys.ErrChanged) {
				t.Fatalf("got %v", err)
			}
			if got := content(t, m, remote); got != theirs {
				t.Errorf("file: %q", got)
			}
			if got := names(t, m, path.Dir(remote)); len(got) != 1 {
				t.Errorf("left over: %v", got)
			}
		})
	}
}

func TestOverAHostADamagedFileStays(t *testing.T) {
	m := host(t)
	must(t, m.Create(ctx, "/data/limits.yaml", 0o600, strings.NewReader("version: 9\n")))
	s, err := codelimits.Over(m, "/data/limits.yaml")
	must(t, err)
	var newer *codelimits.NewerError
	if err := s.SetLimit(ctx, "", codelimits.LinesCode, 1); !errors.As(err, &newer) || content(t, m, "/data/limits.yaml") != "version: 9\n" {
		t.Fatalf("got %v", err)
	}
	if _, err := codelimits.Over(m, "relative"); err == nil {
		t.Error("relative path accepted")
	}
}

func TestOverAHostALinkStays(t *testing.T) {
	m := host(t)
	must(t, m.Create(ctx, "/data/real.yaml", 0o600, strings.NewReader("version: 1\n")))
	must(t, m.Symlink(ctx, "/data/real.yaml", "/data/link.yaml"))
	s, err := codelimits.Over(m, "/data/link.yaml")
	must(t, err)
	must(t, s.SetLimit(ctx, "", codelimits.LinesCode, 3))
	info, err := m.Lstat(ctx, "/data/link.yaml")
	must(t, err)
	if info.Mode&fs.ModeSymlink == 0 || !strings.Contains(content(t, m, "/data/real.yaml"), "lines-code: 3") {
		t.Error("link replaced")
	}
}
