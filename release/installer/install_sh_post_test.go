//go:build unix

package installer_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/castrowithcee/qatlas-kit/release/installer"
)

// noTerminal starts the child in a new session, so it has no controlling terminal and /dev/tty cannot open.
func noTerminal() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setsid: true} }

// userStepProgram logs its arguments and the first line of its standard input to $STEP_LOG, then exits with
// status.
func userStepProgram(status string) string {
	return "#!/bin/sh\nfor a; do echo \"arg=<$a>\" >>\"$STEP_LOG\"; done\nIFS= read -r line\necho \"stdin=<$line>\" >>\"$STEP_LOG\"\necho step-output\nexit " + status + "\n"
}

var userStepArgs = []string{"setup", "--name", "it's here", `a"b $HOME`}

func newStepEnv(t *testing.T) (*shEnv, string) {
	e := newShEnv(t, func(p *installer.Params) { p.PostInstall = userStepArgs })
	return e, filepath.Join(t.TempDir(), "step.log")
}

func TestShellPostInstallArguments(t *testing.T) {
	e, log := newStepEnv(t)
	e.publish("v1.0.0", userStepProgram("0"), nil)
	out, err := e.run(false, []string{"STEP_LOG=" + log})
	if err != nil {
		t.Fatalf("install.sh failed: %v\n%s", err, out)
	}
	want := "arg=<setup>\narg=<--name>\narg=<it's here>\narg=<a\"b $HOME>\nstdin=<>\n"
	if got := readFile(t, log); got != want {
		t.Errorf("step log = %q, want %q", got, want)
	}
	// The step runs after the PATH change and before the next step.
	iPath, iStep, iNext := strings.Index(out, "was added to your login profile"), strings.Index(out, "step-output"), strings.Index(out, "Next: run")
	if iPath < 0 || iStep < iPath || iNext < iStep {
		t.Errorf("unexpected output order:\n%s", out)
	}
}

// With the script on standard input and no terminal, the step gets empty input and never the script.
func TestShellPostInstallWithoutTerminalFromPipe(t *testing.T) {
	e, log := newStepEnv(t)
	e.publish("v1.0.0", userStepProgram("0"), nil)
	script, err := os.Open(e.script)
	if err != nil {
		t.Fatal(err)
	}
	defer script.Close()
	cmd := exec.Command("sh", "-s", "--")
	cmd.Stdin = script
	cmd.Env = []string{"PATH=" + e.path, "HOME=" + e.home, "SHELL=" + e.shell, "TMPDIR=" + t.TempDir(), "STEP_LOG=" + log,
		testEnv + "_INSTALL_BASE_URL=" + e.server.URL, testEnv + "_INSTALL_PREFIX=" + e.prefix}
	cmd.SysProcAttr = noTerminal()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("install.sh failed: %v\n%s", err, out)
	}
	if got := readFile(t, log); !strings.HasSuffix(got, "stdin=<>\n") {
		t.Errorf("step log = %q, want empty stdin", got)
	}
}

func TestShellPostInstallFailureKeepsInstallation(t *testing.T) {
	e, log := newStepEnv(t)
	e.publish("v1.0.0", userStepProgram("3"), nil)
	out, err := e.run(false, []string{"STEP_LOG=" + log})
	if err == nil {
		t.Fatalf("install.sh succeeded although the step failed:\n%s", out)
	}
	for _, want := range []string{"step-output", "is installed, but the post-install step failed", e.binary() + ` 'setup' '--name' 'it'\''s here' 'a"b $HOME'`} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Next: run") {
		t.Errorf("output shows the next step after a failure:\n%s", out)
	}
	if got := readFile(t, e.binary()); got != userStepProgram("3") {
		t.Errorf("installed program = %q", got)
	}
}

func TestShellWithoutPostInstallRunsNothing(t *testing.T) {
	e := newShEnv(t)
	e.publish("v1.0.0", userStepProgram("0"), nil)
	log := filepath.Join(t.TempDir(), "step.log")
	if out := e.mustRun([]string{"STEP_LOG=" + log}); strings.Contains(out, "step-output") {
		t.Errorf("program was run:\n%s", out)
	}
	if _, err := os.Stat(log); !os.IsNotExist(err) {
		t.Errorf("program was run: %v", err)
	}
}
