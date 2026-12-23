package releasebuild_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/release/releasebuild"
	"github.com/castrowithcee/qatlas-kit/release/releasetest"
	"github.com/castrowithcee/qatlas-kit/sysservice"
)

const adminDoc = "share/doc/" + program + "/admin.md"

var userInstallTargets = []string{"linux/amd64", "linux/arm64", "darwin/amd64", "darwin/arm64"}

// userInstallConfig returns a service Config that also installs for one user and on macOS.
func userInstallConfig(t *testing.T, m *module) releasebuild.Config {
	t.Helper()
	c := serviceConfig(t, m)
	c.Targets = slices.Clone(userInstallTargets)
	m.write(t, "admin.md", "admin\n")
	c.Files = append(c.Files, releasebuild.File{Source: "admin.md", Path: adminDoc, ServiceOnly: true})
	c.Installer.NextStep = "Next: the service runs."
	c.UserInstall = &releasebuild.UserInstall{NextStep: "Next: run it yourself.", PostInstall: []string{"setup"}}
	return c
}

func TestBuildWritesServiceAndUserInstall(t *testing.T) {
	m := newModule(t)
	c, o := userInstallConfig(t, m), m.options(t)
	names, err := releasebuild.Build(context.Background(), c, o)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"checksums.txt", "install-user.sh", "install.sh"}
	for _, target := range userInstallTargets {
		goos, goarch, _ := strings.Cut(target, "/")
		want = append(want, releasebuild.ArchiveName(program, version, goos, goarch))
	}
	slices.Sort(want)
	if !slices.Equal(names, want) {
		t.Fatalf("assets = %v, want %v", names, want)
	}
	assets := readAssets(t, o.Output)
	for _, name := range names {
		if name != "checksums.txt" && !strings.Contains(string(assets["checksums.txt"]), "  "+name+"\n") {
			t.Errorf("checksums.txt does not list %s", name)
		}
	}
	for _, target := range userInstallTargets {
		goos, goarch, _ := strings.Cut(target, "/")
		entries := listArchive(t, releasebuild.ArchiveName(program, version, goos, goarch), assets[releasebuild.ArchiveName(program, version, goos, goarch)])
		for _, name := range []string{sysservice.UnitEntry(program), adminDoc, "lib/"} {
			if _, ok := entries[name]; ok != (goos == "linux") {
				t.Errorf("%s: entry %s present = %v", target, name, ok)
			}
		}
		for _, name := range []string{"bin/" + program, "share/doc/" + program + "/LICENSE", "share/man/man1/" + program + ".1"} {
			if _, ok := entries[name]; !ok {
				t.Errorf("%s lacks %s", target, name)
			}
		}
	}
	system, user := string(assets["install.sh"]), string(assets["install-user.sh"])
	for _, want := range []string{"targets='linux/amd64 linux/arm64'", "Next: the service runs.", "unit_entry="} {
		if !strings.Contains(system, want) {
			t.Errorf("install.sh lacks %q", want)
		}
	}
	for _, want := range []string{"targets='linux/amd64 linux/arm64 darwin/amd64 darwin/arm64'", "Next: run it yourself.", `"$bindir/$program" 'setup'`, "rm -f \"$stage/$file\""} {
		if !strings.Contains(user, want) {
			t.Errorf("install-user.sh lacks %q", want)
		}
	}
	if strings.Contains(user, "unit_entry") || strings.Contains(system, "'setup'") {
		t.Error("the installers share settings that belong to one of them")
	}

	// Parts built on several machines merge into the same assets.
	var parts []string
	for _, selection := range [][]string{userInstallTargets[:2], userInstallTargets[2:]} {
		part := m.options(t)
		if _, err := releasebuild.BuildTargets(context.Background(), c, part, selection); err != nil {
			t.Fatal(err)
		}
		parts = append(parts, part.Output)
	}
	merged := m.options(t)
	got, err := releasebuild.Merge(c, merged, parts)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, names) {
		t.Fatalf("merged assets = %v, want %v", got, names)
	}
	for name, data := range readAssets(t, merged.Output) {
		if !bytes.Equal(data, assets[name]) {
			t.Errorf("%s differs after the merge", name)
		}
	}
}

// TestUserInstallerInstallsFromBuiltRelease runs the second installer of a build against a signed local
// release on the host platform.
func TestUserInstallerInstallsFromBuiltRelease(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("install-user.sh supports Linux and macOS only")
	}
	if runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64" {
		t.Skip("no release archive for " + runtime.GOARCH)
	}
	for _, tool := range []string{"sh", "curl", "tar", "ssh-keygen"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not installed", tool)
		}
	}
	m := newModule(t)
	c, o := userInstallConfig(t, m), m.options(t)
	c.UserInstall.PostInstall = nil
	if _, err := releasebuild.Build(context.Background(), c, o); err != nil {
		t.Fatal(err)
	}
	assets := readAssets(t, o.Output)
	assets[signatureAsset] = releasetest.Sign(t, m.signer, namespace, "sha512", assets["checksums.txt"])
	server := releasetest.NewServer(t)
	server.Publish(version, assets)

	home := t.TempDir()
	cmd := exec.Command("sh", filepath.Join(o.Output, "install-user.sh"))
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "SHELL=/bin/sh", "TMPDIR=" + t.TempDir(), "SAMPLE_TOOL_INSTALL_BASE_URL=" + server.URL}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("install-user.sh: %v\n%s", err, out)
	}
	prefix := filepath.Join(home, ".local")
	got, err := exec.Command(filepath.Join(prefix, "bin", program)).Output()
	if err != nil || string(got) != "sample "+version+"\n" {
		t.Errorf("installed program: %q, %v", got, err)
	}
	for _, name := range []string{"share/man/man1/" + program + ".1", "share/doc/" + program + "/LICENSE"} {
		if _, err := os.Stat(filepath.Join(prefix, name)); err != nil {
			t.Error(err)
		}
	}
	for _, name := range []string{sysservice.UnitEntry(program), adminDoc} {
		if _, err := os.Lstat(filepath.Join(prefix, name)); !os.IsNotExist(err) {
			t.Errorf("%s was installed: %v", name, err)
		}
	}
}

func TestBuildRejectsInvalidUserInstall(t *testing.T) {
	type mutate = func(*releasebuild.Config, *releasebuild.Options)
	script := func(name string) mutate {
		return func(c *releasebuild.Config, _ *releasebuild.Options) { c.UserInstall.Script = name }
	}
	for name, tc := range map[string]struct {
		mutate  mutate
		message string
	}{
		"without service":      {func(c *releasebuild.Config, _ *releasebuild.Options) { c.Service = nil }, "userInstall"},
		"macOS without it":     {func(c *releasebuild.Config, _ *releasebuild.Options) { c.UserInstall, c.Files = nil, nil }, "without userInstall"},
		"serviceOnly alone":    {func(c *releasebuild.Config, _ *releasebuild.Options) { c.UserInstall = nil }, "serviceOnly needs userInstall"},
		"windows target":       {func(c *releasebuild.Config, _ *releasebuild.Options) { c.Targets = append(c.Targets, "windows/amd64") }, "only linux and darwin"},
		"no linux target":      {func(c *releasebuild.Config, _ *releasebuild.Options) { c.Targets = []string{"darwin/arm64"} }, "needs a linux target"},
		"name of install.sh":   {script("install.sh"), "collides"},
		"name of install.ps1":  {script("Install.PS1"), "collides"},
		"name of checksums":    {script("checksums.txt"), "collides"},
		"name of direct file":  {script("direct-update.json"), "collides"},
		"name of an archive":   {script(releasebuild.ArchiveName(program, version, "darwin", "arm64")), "collides"},
		"name of signature":    {script(signatureAsset), "collides"},
		"signature of default": {func(_ *releasebuild.Config, o *releasebuild.Options) { o.SignatureAsset = "install-user.sh" }, "collides"},
		"former signature": {func(_ *releasebuild.Config, o *releasebuild.Options) {
			o.PreviousSignature = &releasebuild.PreviousSignature{Namespace: "old-release", SignatureAsset: "install-user.sh"}
		}, "collides"},
		"name with path":      {script("dir/install.sh"), "script name"},
		"name with space":     {script("install user.sh"), "script name"},
		"name with dot first": {script(".install.sh"), "script name"},
		"next step newline":   {func(c *releasebuild.Config, _ *releasebuild.Options) { c.UserInstall.NextStep = "a\nb" }, "next step"},
		"empty post-install":  {func(c *releasebuild.Config, _ *releasebuild.Options) { c.UserInstall.PostInstall = []string{} }, "userInstall postInstall"},
	} {
		t.Run(name, func(t *testing.T) {
			m := newModule(t)
			c, o := userInstallConfig(t, m), m.options(t)
			tc.mutate(&c, &o)
			_, err := releasebuild.Build(context.Background(), c, o)
			if err == nil || !strings.Contains(err.Error(), tc.message) {
				t.Errorf("error = %v, want one with %q", err, tc.message)
			}
			if _, err := os.Stat(o.Output); !os.IsNotExist(err) {
				t.Errorf("output was created: %v", err)
			}
		})
	}
}

// TestServiceSampleBuilds keeps the configuration of the service dry run buildable.
func TestServiceSampleBuilds(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the manpage command of the sample needs sh")
	}
	const dir = "testdata/example"
	c, err := releasebuild.LoadConfig(dir + "/service/release.json")
	if err != nil {
		t.Fatal(err)
	}
	names, err := releasebuild.Build(context.Background(), c, releasebuild.Options{
		Dir: "../..", Program: "example-tool", Namespace: "example-release", SignatureAsset: "example.sig",
		AllowedSigners: "release/releasebuild/" + dir + "/allowed-signers", ReleasesURL: "https://example.invalid/owner/example/releases",
		Version: "v0.0.1-example.1", Output: filepath.Join(t.TempDir(), "dist"), SourceDate: sourceDate,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 7 || !slices.Contains(names, "install-user.sh") {
		t.Errorf("assets = %v", names)
	}
}
