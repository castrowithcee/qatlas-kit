package fileops

import (
	"os/exec"
	"testing"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// TestSecurityChangeOnWindows runs every change on real entries. Whatever it leaves behind, the folder gets back the
// rights that let it go.
func TestSecurityChangeOnWindows(t *testing.T) {
	dir := t.TempDir()
	t.Cleanup(func() {
		if out, err := exec.Command("icacls", dir, "/reset", "/T", "/C", "/Q").CombinedOutput(); err != nil {
			t.Logf("icacls: %v\n%s", err, out)
		}
	})
	checkSecured(newSecured(t, newLocal(t), fsys.ParsePath(dir)))
}
