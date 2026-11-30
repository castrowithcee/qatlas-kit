package syscheck

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-kit/doctor"
)

// ReplacedSpec describes the program of a running service.
type ReplacedSpec struct {
	// Program is the absolute path of the program file the service starts from.
	Program string
	// PID returns the process id of the running service, or zero when it does not run.
	PID func(ctx context.Context) (int, error)
	// ProcRoot is the process information tree. Empty means /proc, which only Linux has.
	ProcRoot string
	// Service is the name of the unit the repair restarts. Empty offers no repair.
	Service string
	// Runner runs the command of the repair. Nil uses ExecRunner.
	Runner Runner
}

const deletedSuffix = " (deleted)"

// NewReplacedProgram returns the check that the running process of a service started from the program file
// that is on disk now. The process's executable is compared with Program by device and inode, so a file that
// was replaced or removed after the start is a finding. A service that does not run is ok. Another user's
// process cannot be inspected without root and is reported as unchecked. base supplies ID, Title, Area,
// Requires and Timeout; its Run is replaced.
func NewReplacedProgram(base doctor.Check, s ReplacedSpec) doctor.Check {
	return prepare(base, s.run)
}

func (s ReplacedSpec) run(ctx context.Context) ([]doctor.Finding, error) {
	if s.PID == nil || !filepath.IsAbs(s.Program) {
		return nil, errors.New("the specification needs an absolute program path and a PID function")
	}
	root := s.ProcRoot
	if root == "" {
		if runtime.GOOS != "linux" {
			return []doctor.Finding{{Severity: doctor.SeverityUnchecked, Subject: s.Program,
				Reason: "the running program can be compared on Linux only"}}, nil
		}
		root = "/proc"
	}
	pid, err := s.PID(ctx)
	if err != nil {
		return nil, fmt.Errorf("process of the service: %w", err)
	}
	if pid <= 0 {
		return nil, nil
	}
	exe := filepath.Join(root, strconv.Itoa(pid), "exe")
	target, err := os.Readlink(exe)
	if errors.Is(err, fs.ErrPermission) {
		return []doctor.Finding{{Severity: doctor.SeverityUnchecked, Subject: s.Program,
			Reason: "the process of the service can be inspected only with root"}}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("executable of process %d: %w", pid, err)
	}
	cause := ""
	if strings.HasSuffix(target, deletedSuffix) {
		cause = "the process started from a program file that was removed or replaced"
	} else if run, err := os.Stat(exe); err != nil {
		return nil, fmt.Errorf("executable of process %d: %w", pid, err)
	} else if disk, err := os.Stat(s.Program); err != nil {
		cause = "the process runs, but its program file is gone: " + err.Error()
	} else if !os.SameFile(run, disk) {
		cause = "the process started from a program file that was replaced"
	}
	if cause == "" {
		return nil, nil
	}
	f := doctor.Finding{Severity: doctor.SeverityWarning, Subject: s.Program, Cause: cause,
		NextStep: "Restart the service so it runs the program on disk."}
	if safeWord.MatchString(s.Service) && !strings.HasPrefix(s.Service, "-") {
		f.Repair = rootRepair("Restart "+s.Service, s.Runner, command{"systemctl", []string{"restart", s.Service}})
	}
	return []doctor.Finding{f}, nil
}
