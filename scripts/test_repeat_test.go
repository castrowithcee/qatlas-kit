package scripts

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestTestRepeatRunsEveryPackage checks with a fake go command that a failing package fails the script without
// keeping the remaining packages from running.
func TestTestRepeatRunsEveryPackage(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake go command is a shell script, which PATH does not resolve on Windows")
	}
	dir := t.TempDir()
	fake := `#!/bin/sh
if [ "$1" = run ]; then
	printf './a\tTestA\n./b\tTestB|TestC\n'
	exit 0
fi
echo "go $*"
case $* in *./a) exit 1 ;; esac
`
	if err := os.WriteFile(filepath.Join(dir, "go"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("sh", "test-repeat", "base", "5")
	cmd.Env = append(os.Environ(), "PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Errorf("a failing package did not fail the script:\n%s", out)
	}
	if want := "go test -count=5 -timeout 20m -run ^(TestB|TestC)$ ./b"; !strings.Contains(string(out), want) {
		t.Errorf("output lacks %q:\n%s", want, out)
	}
}
