package configfile

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWriteRemovesOnlyItsOwnStaleTemporaryFiles(t *testing.T) {
	old := time.Now().Add(-2 * staleTempAge)
	for name, tc := range map[string]struct {
		opts  []Option
		stale string
		other []string
	}{
		"default prefix": {
			stale: ".settings.yml-1234567890.tmp",
			other: []string{
				".settings.yml-draft.tmp", ".settings.yml-.tmp", ".settings.yml-0123.tmp",
				".settings.yml-99999999999.tmp", ".settings.yml-123.tmp.bak", ".settings.yml-local-123.tmp",
				".other.yml-1234567890.tmp", "settings.yml-1234567890.tmp",
			},
		},
		"own prefix": {
			opts:  []Option{WithTempPrefix("tmp-")},
			stale: "tmp-1234567890.tmp",
			other: []string{".settings.yml-1234567890.tmp", "tmp-draft.tmp"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			store := namedStore(t, dir, numberCodec, tc.opts...)
			prefix := tc.stale[:len(tc.stale)-len("1234567890.tmp")]
			young := prefix + "42.tmp"
			for _, file := range append([]string{tc.stale, young}, tc.other...) {
				if err := os.WriteFile(filepath.Join(dir, file), []byte("x"), 0o600); err != nil {
					t.Fatal(err)
				}
				if file == young {
					continue
				}
				if err := os.Chtimes(filepath.Join(dir, file), old, old); err != nil {
					t.Fatal(err)
				}
			}
			folder := prefix + "43.tmp"
			if err := os.Mkdir(filepath.Join(dir, folder), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Chtimes(filepath.Join(dir, folder), old, old); err != nil {
				t.Fatal(err)
			}

			mustSaveNumber(t, store, 1)

			if _, err := os.Lstat(filepath.Join(dir, tc.stale)); !os.IsNotExist(err) {
				t.Errorf("%s is still there (%v)", tc.stale, err)
			}
			for _, file := range append([]string{young, folder}, tc.other...) {
				if _, err := os.Lstat(filepath.Join(dir, file)); err != nil {
					t.Errorf("%s is gone: %v", file, err)
				}
			}
		})
	}
}

func TestStaleCleanupKeepsTheTarget(t *testing.T) {
	target := filepath.Join(t.TempDir(), "settings7.tmp")
	if err := os.WriteFile(target, []byte("1"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-2 * staleTempAge)
	if err := os.Chtimes(target, old, old); err != nil {
		t.Fatal(err)
	}
	removeStaleTemps(target, "settings")
	if _, err := os.Stat(target); err != nil {
		t.Fatalf("the target is gone: %v", err)
	}
}
