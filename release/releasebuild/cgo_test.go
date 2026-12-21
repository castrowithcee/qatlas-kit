package releasebuild_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/release/releasebuild"
)

// runPrepare writes the header that the C file of the cgo test module includes.
func runPrepare(mode, dir string) int {
	if mode == "fail" {
		fmt.Fprintln(os.Stderr, "prepare failed on purpose")
		return 4
	}
	if err := os.WriteFile(filepath.Join(dir, "answer.h"), []byte("#define ANSWER 42\n"), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

// cgoModule is a module whose program needs a C compiler and the header of the preparing step. The tests
// need the compiler of the machine and fail, never skip, without it.
func cgoModule(t *testing.T) (*module, releasebuild.Config) {
	t.Helper()
	m := newModule(t)
	if _, err := exec.LookPath("gcc"); err != nil {
		t.Fatalf("a C compiler is required: %v", err)
	}
	m.write(t, "main.go", "package main\n\n/*\n#include \"answer.h\"\nstatic int answer(void) { return ANSWER; }\n*/\nimport \"C\"\n\nimport \"fmt\"\n\nvar version = \"dev\"\n\nfunc main() { fmt.Println(\"sample\", C.answer(), version) }\n")
	t.Setenv(prepareMode, "ok")
	host := runtime.GOOS + "/" + runtime.GOARCH
	c := m.config()
	c.Targets = []string{host}
	c.CGO = map[string]releasebuild.CGO{host: {
		Compiler: []string{"gcc"},
		CFlags:   []string{"-O2", "-I{prepare}"},
		Prepare:  []string{os.Args[0], "prepare", "{dir}"},
	}}
	return m, c
}

func TestBuildWithCGORunsAndIsReproducible(t *testing.T) {
	m, c := cgoModule(t)
	var assets [2]map[string][]byte
	for i := range assets {
		o := m.options(t)
		if _, err := releasebuild.Build(context.Background(), c, o); err != nil {
			t.Fatal(err)
		}
		assets[i] = readAssets(t, o.Output)
	}
	for name, data := range assets[0] {
		if string(assets[1][name]) != string(data) {
			t.Errorf("%s differs between two builds", name)
		}
	}
	name := releasebuild.ArchiveName(program, version, runtime.GOOS, runtime.GOARCH)
	body := listArchive(t, name, assets[0][name])["bin/"+exeName(runtime.GOOS)].body
	exe := filepath.Join(t.TempDir(), exeName(runtime.GOOS))
	if err := os.WriteFile(exe, body, 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(exe).CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != "sample 42 "+version {
		t.Fatalf("program printed %q, %v", out, err)
	}
}

func TestBuildStopsWhenPrepareFails(t *testing.T) {
	m, c := cgoModule(t)
	t.Setenv(prepareMode, "fail")
	o := m.options(t)
	_, err := releasebuild.Build(context.Background(), c, o)
	if err == nil || !strings.Contains(err.Error(), "prepare "+runtime.GOOS+"/"+runtime.GOARCH) {
		t.Fatalf("Build = %v, want a prepare error", err)
	}
	if entries, _ := os.ReadDir(o.Output); len(entries) != 0 {
		t.Errorf("failed build wrote %d files", len(entries))
	}
}

func TestLoadConfigRejectsInvalidCGO(t *testing.T) {
	for name, entry := range map[string]string{
		"empty compiler":      `{"compiler": []}`,
		"empty compiler name": `{"compiler": [""]}`,
		"empty argument":      `{"compiler": ["cc"], "cflags": [""]}`,
		"both quotes":         `{"compiler": ["cc", "a'b\"c"]}`,
		"empty prepare":       `{"compiler": ["cc"], "prepare": []}`,
		"owned variable":      `{"compiler": ["cc"], "env": {"CGO_ENABLED": "0"}}`,
		"variable name":       `{"compiler": ["cc"], "env": {"A=B": "x"}}`,
		"prepare placeholder": `{"compiler": ["cc"], "ldflags": ["-L{prepare}"]}`,
	} {
		t.Run(name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "release.json")
			body := `{"targets": ["linux/amd64"], "cgo": {"linux/amd64": ` + entry + `}}`
			if err := os.WriteFile(file, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := releasebuild.LoadConfig(file); err == nil || !strings.Contains(err.Error(), "cgo linux/amd64") {
				t.Fatalf("LoadConfig = %v, want a cgo error", err)
			}
		})
	}
	file := filepath.Join(t.TempDir(), "release.json")
	if err := os.WriteFile(file, []byte(`{"targets": ["linux/amd64"], "cgo": {"linux/arm64": {"compiler": ["cc"]}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := releasebuild.LoadConfig(file); err == nil || !strings.Contains(err.Error(), "not one of the targets") {
		t.Fatalf("LoadConfig = %v, want an unknown target error", err)
	}
}
