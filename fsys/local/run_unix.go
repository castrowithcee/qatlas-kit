//go:build unix

package local

import (
	"cmp"
	"os"
	"os/exec"
	"syscall"

	"github.com/castrowithcee/qatlas-kit/internal/lowpriority"
)

// program is the command for args in dir.
func program(args []string, dir string) (*exec.Cmd, error) {
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = dir
	// Its own session keeps the command away from the terminal of the interface.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return cmd, nil
}

// family is a command with everything it started, which is its process group here.
type family int

func startFamily(cmd *exec.Cmd, low bool) (family, error) {
	start := cmd.Start
	if low {
		start = func() error { return lowpriority.Start(cmd) }
	}
	if err := start(); err != nil {
		return 0, err
	}
	return family(cmd.Process.Pid), nil
}

func (f family) quit() { _ = syscall.Kill(-int(f), syscall.SIGTERM) }
func (f family) kill() { _ = syscall.Kill(-int(f), syscall.SIGKILL) }

// release leaves what still runs alone.
func (f family) release() {}

// Line runs line with sh in the present folder.
func Line(line string) (*Terminal, error) { return NewTerminal([]string{"sh", "-c", line}, ""), nil }

// Shell is the shell of the user in dir.
func Shell(dir string) (*Terminal, error) {
	return NewTerminal([]string{cmp.Or(os.Getenv("SHELL"), "/bin/sh")}, dir), nil
}
