package snippetmanage

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetsource"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetsync"
)

// The panel on a real folder: it connects the own collection to a repository on this device and disconnects it.
func TestRealFolder(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	// Git gets a home of the test and none of the settings of the person who runs it.
	for _, entry := range os.Environ() {
		if name, value, _ := strings.Cut(entry, "="); strings.HasPrefix(name, "GIT_") {
			t.Setenv(name, value) // restores it
			_ = os.Unsetenv(name)
		}
	}
	home := t.TempDir()
	for _, name := range []string{"HOME", "USERPROFILE", "XDG_CONFIG_HOME"} {
		t.Setenv(name, home)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, "config"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")

	remote := filepath.Join(t.TempDir(), "remote.git")
	if out, err := exec.Command("git", "init", "--quiet", "--bare", "-b", "main", remote).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	folder, err := snippetsync.New(filepath.Join(t.TempDir(), "sources"))
	if err != nil {
		t.Fatal(err)
	}
	m, err := snippetsource.New(folder, snippetsource.Options{Own: "mine"})
	if err != nil {
		t.Fatal(err)
	}
	p := newTest(t, m, i18n.English, Spec{})
	run(p, p.Start())
	clickOn(t, p, "connect")
	p.Paste(remote)
	keyed(p, "ctrl+s")
	has(t, p, "Connected.", "Up to date.")
	clickOn(t, p, "disconnect:mine")
	keyed(p, "y")
	has(t, p, "Disconnected.", "Only on this device")
}
