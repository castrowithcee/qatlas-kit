package releasebuild_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/release"
	"github.com/castrowithcee/qatlas-kit/release/releasebuild"
)

func TestBuildWritesDirectUpdateFile(t *testing.T) {
	m := newModule(t)
	plain := m.options(t)
	if _, err := releasebuild.Build(context.Background(), m.config(), plain); err != nil {
		t.Fatal(err)
	}
	base := readAssets(t, plain.Output)
	if _, ok := base[release.DirectUpdateAsset]; ok {
		t.Fatalf("a build without the setting wrote %s", release.DirectUpdateAsset)
	}
	c := m.config()
	c.OldestDirectVersion = "v1.0.0"
	o := m.options(t)
	if _, err := releasebuild.Build(context.Background(), c, o); err != nil {
		t.Fatal(err)
	}
	assets := readAssets(t, o.Output)
	if got, want := string(assets[release.DirectUpdateAsset]), `{"format":1,"oldestDirect":"v1.0.0"}`+"\n"; got != want {
		t.Fatalf("%s = %q, want %q", release.DirectUpdateAsset, got, want)
	}
	if len(assets) != len(base)+1 {
		t.Fatalf("assets = %d, want %d", len(assets), len(base)+1)
	}
	for name, data := range base {
		if name != "checksums.txt" && !bytes.Equal(assets[name], data) {
			t.Errorf("%s differs", name)
		}
	}
	if _, err := release.ChecksumFor(assets["checksums.txt"], release.DirectUpdateAsset); err != nil {
		t.Errorf("checksums.txt: %v", err)
	}
	if got, err := release.ParseDirectUpdate(assets[release.DirectUpdateAsset]); err != nil || got != "v1.0.0" {
		t.Errorf("parse: %q, %v", got, err)
	}
}

func TestBuildRejectsInvalidDirectUpdate(t *testing.T) {
	tests := map[string]func(c *releasebuild.Config, o *releasebuild.Options){
		"no v prefix":      func(c *releasebuild.Config, o *releasebuild.Options) { c.OldestDirectVersion = "1.0.0" },
		"two numbers":      func(c *releasebuild.Config, o *releasebuild.Options) { c.OldestDirectVersion = "v1.0" },
		"pre-release":      func(c *releasebuild.Config, o *releasebuild.Options) { c.OldestDirectVersion = "v1.0.0-rc.1" },
		"leading zero":     func(c *releasebuild.Config, o *releasebuild.Options) { c.OldestDirectVersion = "v01.0.0" },
		"equal to version": func(c *releasebuild.Config, o *releasebuild.Options) { c.OldestDirectVersion = version },
		"above version":    func(c *releasebuild.Config, o *releasebuild.Options) { c.OldestDirectVersion = "v1.2.4" },
		"core of pre-release": func(c *releasebuild.Config, o *releasebuild.Options) {
			c.OldestDirectVersion, o.Version = "v1.2.3", "v1.2.3-rc.1"
		},
		"signature asset": func(c *releasebuild.Config, o *releasebuild.Options) {
			c.OldestDirectVersion, o.SignatureAsset = "v1.0.0", release.DirectUpdateAsset
		},
		"previous signature asset": func(c *releasebuild.Config, o *releasebuild.Options) {
			c.OldestDirectVersion = "v1.0.0"
			o.PreviousSignature = &releasebuild.PreviousSignature{Namespace: "olddemo-release", SignatureAsset: release.DirectUpdateAsset}
		},
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			m := newModule(t)
			c, o := m.config(), m.options(t)
			mutate(&c, &o)
			if _, err := releasebuild.Build(context.Background(), c, o); err == nil {
				t.Fatal("Build succeeded")
			}
			if _, err := os.Stat(filepath.Join(o.Output)); err == nil {
				t.Error("output directory exists")
			}
		})
	}
}

func TestLoadConfigReadsOldestDirectVersion(t *testing.T) {
	file := filepath.Join(t.TempDir(), "release.json")
	if err := os.WriteFile(file, []byte(`{"oldestDirectVersion":"v1.0.0"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := releasebuild.LoadConfig(file)
	if err != nil || !strings.HasPrefix(c.OldestDirectVersion, "v1") {
		t.Fatalf("config: %+v, %v", c, err)
	}
}
