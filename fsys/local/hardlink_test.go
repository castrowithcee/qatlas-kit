package local

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

func TestLink(t *testing.T) {
	dir, files := t.TempDir(), newFS(t)
	at := func(name string) string { return fsys.ParsePath(filepath.Join(dir, name)) }
	for _, name := range []string{"a", "other"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := files.Link(t.Context(), at("a"), at("b")); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{"b": true, "other": false} {
		if same, err := files.SameFile(t.Context(), at("a"), at(name)); err != nil || same != want {
			t.Errorf("%s is the file of a: %v, %v, want %v", name, same, err, want)
		}
	}
	if err := files.Link(t.Context(), at("a"), at("other")); !errors.Is(err, fsys.ErrExist) {
		t.Errorf("a link in place of a file: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(dir, "other")); err != nil || string(got) != "other" {
		t.Errorf("the file is %q, %v", got, err)
	}
	if _, err := files.SameFile(t.Context(), at("a"), at("gone")); !errors.Is(err, fsys.ErrNotExist) {
		t.Errorf("a missing file: %v", err)
	}
}
