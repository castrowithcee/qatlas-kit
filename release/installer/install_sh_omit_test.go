package installer_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/release/installer"
	"github.com/castrowithcee/qatlas-kit/release/releasetest"
)

// The installer for one user of a service release downloads the archive of the service, which holds more
// than a user needs.
func TestShellIgnoresServiceEntries(t *testing.T) {
	admin := "share/doc/" + testProgram + "/admin.md"
	e := newShEnv(t, func(p *installer.Params) {
		p.ScriptName, p.OmitFiles = "install-user.sh", []string{admin}
	})
	unit := "lib/systemd/system/" + testProgram + ".service"
	publish(t, e.server, e.signer, "v1.0.0", archiveName("v1.0.0"), "program", nil,
		releasetest.File{Name: unit, Body: []byte("[Unit]\n")},
		releasetest.File{Name: admin, Body: []byte("admin\n")},
		releasetest.File{Name: "etc/defaults.conf", Body: []byte("x\n")})
	e.mustRun(nil)

	if got := readFile(t, e.binary()); got != "program" {
		t.Errorf("binary = %q", got)
	}
	if got := readFile(t, filepath.Join(e.prefix, "share/doc", testProgram, "LICENSE")); got != "license v1.0.0\n" {
		t.Errorf("license = %q", got)
	}
	for _, name := range []string{unit, admin, "etc/defaults.conf"} {
		if _, err := os.Lstat(filepath.Join(e.prefix, name)); !os.IsNotExist(err) {
			t.Errorf("%s was installed: %v", name, err)
		}
	}
	if left := stageLeftovers(e.prefix); len(left) != 0 {
		t.Errorf("staging left behind: %v", left)
	}
	if script := readFile(t, e.script); !strings.Contains(script, "/latest/download/install-user.sh | sh") || strings.Contains(script, "/install.sh") {
		t.Error("the usage comment does not name the script")
	}
}

func TestRenderRejectsInvalidScriptNameAndOmitFiles(t *testing.T) {
	signer := releasetest.NewSigner(t)
	for name, mutate := range map[string]func(*installer.Params){
		"name with slash":     func(p *installer.Params) { p.ScriptName = "a/b.sh" },
		"name with quote":     func(p *installer.Params) { p.ScriptName = "a'b.sh" },
		"name of checksums":   func(p *installer.Params) { p.ScriptName = "checksums.txt" },
		"name of signature":   func(p *installer.Params) { p.ScriptName = testSignature },
		"omitted absolute":    func(p *installer.Params) { p.OmitFiles = []string{"/etc/x"} },
		"omitted parent":      func(p *installer.Params) { p.OmitFiles = []string{"../x"} },
		"omitted inner ..":    func(p *installer.Params) { p.OmitFiles = []string{"a/../x"} },
		"omitted with space":  func(p *installer.Params) { p.OmitFiles = []string{"a b"} },
		"name with a service": func(p *installer.Params) { p.ScriptName, p.Service = "a.sh", &installer.Service{} },
		"omit with a service": func(p *installer.Params) { p.OmitFiles, p.Service = []string{"a"}, &installer.Service{} },
	} {
		p := testParams(t, signer, "linux/amd64")
		mutate(&p)
		if _, err := installer.Shell(p); err == nil {
			t.Errorf("%s: Shell accepted invalid params", name)
		}
	}
	p := testParams(t, signer, "windows/amd64")
	p.ScriptName = "a.sh"
	if _, err := installer.PowerShell(p); err == nil {
		t.Error("PowerShell accepted a script name")
	}
}
