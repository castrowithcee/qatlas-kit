package installer_test

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"

	"github.com/castrowithcee/qatlas-kit/release/installer"
	"golang.org/x/crypto/ssh"
)

// TestScriptsStayByteIdentical pins the scripts of fixed Params, so that no option changes a script that
// does not use it. A deliberate change of a template updates the digests.
func TestScriptsStayByteIdentical(t *testing.T) {
	key, _, _, _, err := ssh.ParseAuthorizedKey([]byte("ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIAS8NV47SYLTFMEQMV0yaqPHv5jbfs4JuR3rmolk7lyi"))
	if err != nil {
		t.Fatal(err)
	}
	params := func(targets ...string) installer.Params {
		return installer.Params{
			Program: testProgram, DisplayName: "Sample Tool", ReleasesURL: "https://example.invalid/owner/sample-tool/releases",
			Namespace: testNamespace, SignatureAsset: testSignature, TrustedKeys: []ssh.PublicKey{key}, Targets: targets, NextStep: testNextStep,
		}
	}
	user := params("linux/amd64", "darwin/arm64", "windows/amd64")
	step := user
	step.PostInstall = []string{"setup", "it's here"}
	system := params("linux/amd64", "linux/arm64")
	system.Service = &installer.Service{Groups: []string{"sample-data"}, AddInstallingUser: true, WritableConfig: true, PostInstall: []string{"setup"}}
	for name, tc := range map[string]struct {
		render func(installer.Params) ([]byte, error)
		params installer.Params
		want   string
	}{
		"install.sh":                   {installer.Shell, user, "bde54985e668035b60388980c325ca66d4d50ef9171fcd37333df02d848fa314"},
		"install.sh with post-install": {installer.Shell, step, "e58e966de429948edd48dfc0e57b65e8da606cc24949437c4d9510f26da6c592"},
		"install.sh of a service":      {installer.Shell, system, "1c02093d30084de5aaca2bfd1065ffd407f4b94f1ad17b14920726f5b47fd55b"},
		"install.ps1":                  {installer.PowerShell, step, "8142f5889a624ba35f3578d438446955b51d4534d1600238f1911f8d24d3123f"},
	} {
		out, err := tc.render(tc.params)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if sum := sha256.Sum256(out); hex.EncodeToString(sum[:]) != tc.want {
			t.Errorf("%s changed: SHA-256 %x", name, sum)
		}
	}
}
