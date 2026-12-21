package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func writeConfig(t *testing.T, body string) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "release.json")
	if err := os.WriteFile(file, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return file
}

func TestGroups(t *testing.T) {
	plain := writeConfig(t, `{"targets": ["linux/amd64", "windows/amd64"]}`)
	var out bytes.Buffer
	if err := run([]string{"-groups", "-config", plain}, &out); err != nil {
		t.Fatal(err)
	}
	if want := `[{"runner":"ubuntu-latest","targets":["linux/amd64","windows/amd64"]}]` + "\n"; out.String() != want {
		t.Errorf("groups = %q, want %q", out.String(), want)
	}
	cgo := writeConfig(t, `{"targets": ["darwin/arm64", "linux/amd64"], "cgo": {"darwin/arm64": {"compiler": ["cc"]}}}`)
	out.Reset()
	if err := run([]string{"-groups", "-config", cgo}, &out); err != nil {
		t.Fatal(err)
	}
	if want := `[{"runner":"macos-latest","targets":["darwin/arm64"]},{"runner":"ubuntu-latest","targets":["linux/amd64"]}]` + "\n"; out.String() != want {
		t.Errorf("groups = %q, want %q", out.String(), want)
	}
}

func TestModeUsage(t *testing.T) {
	config := writeConfig(t, `{"targets": ["linux/amd64"]}`)
	for name, args := range map[string][]string{
		"groups without config": {"-groups"},
		"groups with version":   {"-groups", "-config", config, "-version", "v1.0.0"},
		"targets with part":     {"-targets", "linux/amd64", "-part", "dist"},
	} {
		err := run(args, &bytes.Buffer{})
		var usage usageError
		if !errors.As(err, &usage) {
			t.Errorf("%s: error = %v, want a usage error", name, err)
		}
	}
}
