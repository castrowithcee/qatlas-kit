package git

import (
	"context"
	"os/exec"

	"golang.org/x/sys/windows"

	"github.com/castrowithcee/qatlas-kit/fsys/local"
)

// findGit passes over the present folder and scripts, whose arguments cmd.exe would read as a line of its own.
func (l *localHost) findGit(context.Context) (string, error) { return local.LookPath("git") }

// family is a git with everything it started.
type family struct{ job *local.Job }

// startFamily gives git a console without a window. Windows would else open one for each program of a process without a
// console.
func startFamily(cmd *exec.Cmd, low bool) (family, error) {
	cmd.SysProcAttr = local.OwnConsole()
	if low {
		cmd.SysProcAttr.CreationFlags |= windows.BELOW_NORMAL_PRIORITY_CLASS
	}
	job, err := local.StartJob(cmd, false)
	return family{job}, err
}

// quit is kill, since Windows has no way to ask a program without a window.
func (f family) quit()    { f.job.Kill() }
func (f family) kill()    { f.job.Kill() }
func (f family) release() { f.job.Close() }
