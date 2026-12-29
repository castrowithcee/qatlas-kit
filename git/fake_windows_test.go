package git_test

import (
	"os/exec"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/castrowithcee/qatlas-kit/git"
)

func priority() string {
	if class, err := windows.GetPriorityClass(windows.CurrentProcess()); err == nil && class == windows.BELOW_NORMAL_PRIORITY_CLASS {
		return "low"
	}
	return "normal"
}

func hasWindow() bool {
	at, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetConsoleWindow").Call()
	return at != 0
}

func TestGitOpensNoWindow(t *testing.T) {
	eachHost(t, func(t *testing.T, h git.Host) {
		dir := fakeGit(t, "")
		var out strings.Builder
		if _, err := h.Run(t.Context(), git.Call{Dir: path(dir), Args: []string{"window"}, Stdout: &out}); err != nil || out.String() != "false" {
			t.Errorf("a window: %q, %v", out.String(), err)
		}
		// The same git with a console of its own shows that a window is noticed.
		plain := exec.Command("git", "window")
		plain.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NEW_CONSOLE}
		if out, err := plain.Output(); err != nil || string(out) != "true" {
			t.Errorf("control: a window: %q, %v", out, err)
		}
	})
}
