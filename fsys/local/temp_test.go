package local

import (
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// peek calls look before the first read, while the intermediate file exists.
type peek struct {
	io.Reader
	look func()
}

func (p *peek) Read(b []byte) (int, error) {
	if p.look != nil {
		p.look()
		p.look = nil
	}
	return p.Reader.Read(b)
}

func TestTempPrefix(t *testing.T) {
	for prefix, begin := range map[fsys.TempPrefix]string{"": ".tmp-", ".part-": ".part-"} {
		f, err := New(Options{TempPrefix: prefix})
		if err != nil {
			t.Fatal(err)
		}
		dir := t.TempDir()
		var during []os.DirEntry
		content := &peek{strings.NewReader("x"), func() { during, _ = os.ReadDir(dir) }}
		if err := f.Create(t.Context(), fsys.ParsePath(dir)+"/file", 0o644, content); err != nil {
			t.Fatal(err)
		}
		if len(during) != 1 || !strings.HasPrefix(during[0].Name(), begin) || !strings.HasSuffix(during[0].Name(), ".tmp") {
			t.Errorf("%q: during Create %v", prefix, during)
		}
		if after, err := os.ReadDir(dir); err != nil || len(after) != 1 || after[0].Name() != "file" {
			t.Errorf("%q: after Create %v, %v", prefix, after, err)
		}
	}
}

func TestTempPrefixRefused(t *testing.T) {
	for _, prefix := range []fsys.TempPrefix{"part-", ".a/b", `.a\b`, ".a\n"} {
		if f, err := New(Options{TempPrefix: prefix}); f != nil || !errors.Is(err, fsys.ErrInvalid) {
			t.Errorf("%q: %v, %v", prefix, f, err)
		}
	}
}

// newFS is the way with the default options.
func newFS(t testing.TB) *FS {
	t.Helper()
	f, err := New(Options{})
	if err != nil {
		t.Fatal(err)
	}
	return f
}
