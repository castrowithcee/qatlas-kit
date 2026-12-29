//go:build unix

package git

import (
	"context"
	"os/exec"
	"runtime"
	"syscall"
)

// lowNice is the nice value of a git with a low priority.
const lowNice = 10

// findGit returns the git in the PATH.
func (l *localHost) findGit(ctx context.Context) (string, error) {
	program, err := exec.LookPath("git")
	if err != nil || runtime.GOOS != "darwin" || program != "/usr/bin/git" || l.tools.Load() {
		return program, err
	}
	// Without the developer tools this program only opens a window that offers to install them.
	if err := exec.CommandContext(ctx, "/usr/bin/xcode-select", "-p").Run(); err != nil {
		if ctx.Err() != nil {
			return "", context.Cause(ctx)
		}
		return "", ErrMissing
	}
	l.tools.Store(true)
	return program, nil
}

// family is the process group of a git with everything it started.
type family int

// startFamily starts git in a session of its own: without a controlling terminal neither it nor ssh, gpg or a hook can open
// /dev/tty to ask a question.
func startFamily(cmd *exec.Cmd, low bool) (family, error) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	if low {
		_ = syscall.Setpriority(syscall.PRIO_PGRP, cmd.Process.Pid, lowNice) // without it git is merely faster
	}
	return family(cmd.Process.Pid), nil
}

func (f family) quit() { _ = syscall.Kill(-int(f), syscall.SIGTERM) }
func (f family) kill() { _ = syscall.Kill(-int(f), syscall.SIGKILL) }

// release leaves what still runs alone.
func (f family) release() {}
