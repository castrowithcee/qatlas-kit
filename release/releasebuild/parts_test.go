package releasebuild_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/release"
	"github.com/castrowithcee/qatlas-kit/release/releasebuild"
)

// buildParts builds every target of c on its own and returns the output directories.
func buildParts(t *testing.T, m *module, c releasebuild.Config) []string {
	t.Helper()
	var parts []string
	for _, target := range c.Targets {
		o := m.options(t)
		names, err := releasebuild.BuildTargets(context.Background(), c, o, []string{target})
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range names {
			if name == "checksums.txt" || strings.HasPrefix(name, "install.") || name == release.DirectUpdateAsset {
				t.Fatalf("a partial build wrote %s", name)
			}
		}
		parts = append(parts, o.Output)
	}
	return parts
}

func TestMergeEqualsBuild(t *testing.T) {
	tests := map[string]func(m *module) releasebuild.Config{
		"plain": func(m *module) releasebuild.Config { return m.config() },
		"previous archive and direct update": func(m *module) releasebuild.Config {
			c := previousConfig(m)
			c.OldestDirectVersion = "v1.0.0"
			return c
		},
	}
	for name, config := range tests {
		t.Run(name, func(t *testing.T) {
			m := newModule(t)
			c := config(m)
			if name != "plain" {
				t.Setenv(manpageMode, "program")
			}
			whole := m.options(t)
			if _, err := releasebuild.Build(context.Background(), c, whole); err != nil {
				t.Fatal(err)
			}
			// The order of the parts does not matter.
			parts := buildParts(t, m, c)
			slices.Reverse(parts)
			o := m.options(t)
			names, err := releasebuild.Merge(c, o, parts)
			if err != nil {
				t.Fatal(err)
			}
			want, got := readAssets(t, whole.Output), readAssets(t, o.Output)
			if !slices.Equal(names, slices.Sorted(maps.Keys(want))) {
				t.Errorf("names = %v, want %v", names, slices.Sorted(maps.Keys(want)))
			}
			if !slices.Equal(slices.Sorted(maps.Keys(got)), slices.Sorted(maps.Keys(want))) {
				t.Fatalf("merged %v, want %v", slices.Sorted(maps.Keys(got)), slices.Sorted(maps.Keys(want)))
			}
			for file, data := range want {
				if !bytes.Equal(got[file], data) {
					t.Errorf("%s differs from the single build", file)
				}
			}
		})
	}
}

func TestBuildTargetsSelection(t *testing.T) {
	m := newModule(t)
	c := m.config()
	for name, selection := range map[string][]string{
		"none":      nil,
		"unknown":   {"linux/amd64", "plan9/amd64"},
		"not built": {"darwin/arm64", "darwin/amd64"},
		"twice":     {c.Targets[0], c.Targets[0]},
	} {
		o := m.options(t)
		if _, err := releasebuild.BuildTargets(context.Background(), c, o, selection); err == nil {
			t.Errorf("%s: no error", name)
		}
		if _, err := os.Stat(o.Output); err == nil {
			t.Errorf("%s: output exists", name)
		}
	}
	o := m.options(t)
	names, err := releasebuild.BuildTargets(context.Background(), c, o, c.Targets[:1])
	if err != nil {
		t.Fatal(err)
	}
	goos, goarch, _ := strings.Cut(c.Targets[0], "/")
	if want := []string{releasebuild.ArchiveName(program, version, goos, goarch)}; !slices.Equal(names, want) {
		t.Errorf("names = %v, want %v", names, want)
	}
	if got := readAssets(t, o.Output); len(got) != 1 {
		t.Errorf("output holds %d files", len(got))
	}
}

// tarGz writes a .tar.gz with the entries in order, which allows paths that the build never writes.
func tarGz(t *testing.T, entries [][2]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	w := tar.NewWriter(gz)
	for _, e := range entries {
		if err := w.WriteHeader(&tar.Header{Name: e[0], Mode: 0o755, Size: int64(len(e[1])), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(e[1])); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestMergeRejectsBadParts(t *testing.T) {
	m := newModule(t)
	c := m.config()
	good := buildParts(t, m, c)
	linux := releasebuild.ArchiveName(program, version, "linux", "arm64")
	bin := "bin/" + program
	// Every case edits fresh copies of the good parts.
	tests := map[string]struct {
		edit func(t *testing.T, parts []string) []string
		want string
	}{
		"missing archive":   {func(t *testing.T, p []string) []string { return p[1:] }, "no part holds"},
		"duplicate archive": {func(t *testing.T, p []string) []string { return append(p, p[0]) }, "more than one part"},
		"unexpected file": {func(t *testing.T, p []string) []string {
			os.WriteFile(filepath.Join(p[0], "notes.txt"), []byte("x"), 0o644)
			return p
		}, "not an archive of the build"},
		"checksums.txt": {func(t *testing.T, p []string) []string {
			os.WriteFile(filepath.Join(p[0], "checksums.txt"), []byte("x"), 0o644)
			return p
		}, "checksums.txt, which the merge writes itself"},
		"installer": {func(t *testing.T, p []string) []string {
			os.WriteFile(filepath.Join(p[0], "install.sh"), []byte("x"), 0o644)
			return p
		}, "install.sh, which the merge writes itself"},
		"unsafe path": {func(t *testing.T, p []string) []string {
			os.WriteFile(filepath.Join(p[0], linux), tarGz(t, [][2]string{{bin, "x"}, {"../evil", "x"}}), 0o644)
			return p
		}, "unsafe archive entry"},
		"duplicate path": {func(t *testing.T, p []string) []string {
			os.WriteFile(filepath.Join(p[0], linux), tarGz(t, [][2]string{{bin, "x"}, {bin, "y"}}), 0o644)
			return p
		}, "duplicate archive entry"},
		"no program": {func(t *testing.T, p []string) []string {
			os.WriteFile(filepath.Join(p[0], linux), tarGz(t, [][2]string{{"share/x", "x"}}), 0o644)
			return p
		}, "does not contain"},
		"symbolic link": {func(t *testing.T, p []string) []string {
			if runtime.GOOS == "windows" {
				t.Skip("symbolic links need privileges on windows")
			}
			real := filepath.Join(t.TempDir(), "real")
			os.WriteFile(real, tarGz(t, [][2]string{{bin, "x"}}), 0o644)
			os.Remove(filepath.Join(p[0], linux))
			if err := os.Symlink(real, filepath.Join(p[0], linux)); err != nil {
				t.Fatal(err)
			}
			return p
		}, "not a regular file"},
		"no part": {func(t *testing.T, p []string) []string { return nil }, "at least one part"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			parts := make([]string, len(good))
			for i, dir := range good {
				parts[i] = t.TempDir()
				for file, data := range readAssets(t, dir) {
					if err := os.WriteFile(filepath.Join(parts[i], file), data, 0o644); err != nil {
						t.Fatal(err)
					}
				}
			}
			// The linux/arm64 archive is in the part of that target, the first of c.Targets.
			if i := slices.Index(c.Targets, "linux/arm64"); i != 0 {
				parts[0], parts[i] = parts[i], parts[0]
			}
			parts = tc.edit(t, parts)
			o := m.options(t)
			_, err := releasebuild.Merge(c, o, parts)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
			if _, err := os.Stat(o.Output); err == nil {
				t.Error("output exists after a refused merge")
			}
		})
	}
}

func TestGroups(t *testing.T) {
	cgo := releasebuild.CGO{Compiler: []string{"cc"}}
	all := []string{"darwin/arm64", "linux/amd64", "windows/amd64"}
	tests := map[string]struct {
		c    releasebuild.Config
		want []releasebuild.Group
	}{
		"without settings one machine": {
			releasebuild.Config{Targets: all},
			[]releasebuild.Group{{Runner: "ubuntu-latest", Targets: all}},
		},
		"darwin with cgo builds on macos": {
			releasebuild.Config{Targets: all, CGO: map[string]releasebuild.CGO{"darwin/arm64": cgo}},
			[]releasebuild.Group{{Runner: "macos-latest", Targets: []string{"darwin/arm64"}}, {Runner: "ubuntu-latest", Targets: []string{"linux/amd64", "windows/amd64"}}},
		},
		"linux with cgo stays on linux": {
			releasebuild.Config{Targets: all, CGO: map[string]releasebuild.CGO{"linux/amd64": cgo}},
			[]releasebuild.Group{{Runner: "ubuntu-latest", Targets: all}},
		},
		"runners override the default": {
			releasebuild.Config{Targets: all, CGO: map[string]releasebuild.CGO{"darwin/arm64": cgo},
				Runners: map[string]string{"darwin/arm64": "macos-15", "windows/amd64": "windows-latest"}},
			[]releasebuild.Group{{Runner: "macos-15", Targets: []string{"darwin/arm64"}}, {Runner: "ubuntu-latest", Targets: []string{"linux/amd64"}}, {Runner: "windows-latest", Targets: []string{"windows/amd64"}}},
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := tc.c.Groups()
			if err != nil || !slices.EqualFunc(got, tc.want, func(a, b releasebuild.Group) bool {
				return a.Runner == b.Runner && slices.Equal(a.Targets, b.Targets)
			}) {
				t.Fatalf("Groups = %v, %v, want %v", got, err, tc.want)
			}
		})
	}
	for name, runners := range map[string]map[string]string{
		"runner for a target outside the targets": {"linux/arm64": "ubuntu-latest"},
		"runner with a space":                     {"linux/amd64": "ubuntu latest"},
		"empty runner":                            {"linux/amd64": ""},
	} {
		if _, err := (releasebuild.Config{Targets: all, Runners: runners}).Groups(); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
