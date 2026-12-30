//go:build unix

package archive

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// TestPackPipe does not wait for a pipe.
func TestPackPipe(t *testing.T) {
	l := newLocal(t)
	put(t, l, map[string]string{"in/a": "1"})
	must(t, syscall.Mkfifo(filepath.Join(l.root.Name(), "in/pipe"), 0o600))
	made, err := Pack(t.Context(), l, []string{"in"}, l, "x.tgz", PackOptions{})
	must(t, err)
	if len(made.Left) != 1 || made.Left[0].Name != "in/pipe" {
		t.Errorf("made %+v", made)
	}
	is(t, made.Left[0].Err, ErrSpecial)
	wantTree(t, openPacked(t, l, "x.tgz"), map[string]string{"in": "folder", "in/a": "1"})
}

// TestPackUmask takes the umask off the archive as off any new file.
func TestPackUmask(t *testing.T) {
	l := newLocal(t)
	put(t, l, map[string]string{"a": "1"})
	_, err := Pack(t.Context(), l, []string{"a"}, l, "x.zip", PackOptions{})
	must(t, err)
	f, err := os.Create(filepath.Join(l.root.Name(), "usual"))
	must(t, err)
	must(t, f.Close())
	want, err := os.Stat(f.Name())
	must(t, err)
	if got, err := os.Stat(filepath.Join(l.root.Name(), "x.zip")); err != nil || got.Mode() != want.Mode() {
		t.Errorf("the archive has %v, want %v, %v", got.Mode(), want.Mode(), err)
	}
}

// TestLinkNew is the way for a file system without an exclusive rename.
func TestLinkNew(t *testing.T) {
	l := newLocal(t)
	put(t, l, map[string]string{"taken": "theirs", "folder/": "", "broken": "-> nowhere"})
	s, err := l.Stage(t.Context())
	must(t, err)
	must(t, s.Create(t.Context(), "f", 0o600, strings.NewReader("ours")))
	dir := filepath.Join(s.(*localStage).outer, stageFolder)
	for _, name := range []string{"taken", "folder", "broken"} {
		is(t, l.linkNew(dir, "f", name), fs.ErrExist)
	}
	must(t, l.linkNew(dir, "f", "free"))
	must(t, s.Discard(t.Context()))
	wantHolds(t, l.root.Name(), map[string]string{"taken": "theirs", "folder": "folder", "broken": "-> nowhere", "free": "ours"})
}
