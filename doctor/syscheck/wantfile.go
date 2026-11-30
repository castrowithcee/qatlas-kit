package syscheck

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"

	"github.com/castrowithcee/qatlas-kit/doctor"
)

// unitName is a conservative unit name without the ".service" suffix, so a repair never passes odd text
// to systemctl. It cannot start with a hyphen.
var unitName = regexp.MustCompile(`^[a-z][a-z0-9_@-]{0,63}$`)

// notLinux returns the unchecked finding for a check that only applies to systemd hosts, or nil on Linux.
func notLinux(subject string) []doctor.Finding {
	if runtime.GOOS == "linux" {
		return nil
	}
	return []doctor.Finding{{Severity: doctor.SeverityUnchecked, Subject: subject,
		Reason: "systemd and tmpfiles exist on Linux only"}}
}

// fileRead is what is at a path that should hold a regular file.
type fileRead struct {
	data  []byte
	cause string // not empty when the path is missing, a link or no regular file
	plain bool   // a repair may write: the path is missing or a regular file
}

// readFile examines full with Lstat and never follows a link at the last component.
func readFile(full string) (fileRead, error) {
	info, err := os.Lstat(full)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return fileRead{cause: "the file does not exist", plain: true}, nil
	case err != nil:
		return fileRead{}, err
	case info.Mode().Type() == fs.ModeSymlink:
		return fileRead{cause: "the path is a symbolic link, not a regular file"}, nil
	case !info.Mode().IsRegular():
		return fileRead{cause: "the path is not a regular file"}, nil
	}
	data, err := os.ReadFile(full)
	return fileRead{data: data, plain: true}, err
}

// writeRepair builds a repair that writes want to full and then runs cmds.
func writeRepair(summary, full string, want []byte, run Runner, cmds ...command) *doctor.Repair {
	r := rootRepair(summary, run, cmds...)
	r.Display = append([]string{fmt.Sprintf("write %d bytes to %s (mode 0644)", len(want), shell(full))}, r.Display...)
	next := r.Run
	r.Run = func(ctx context.Context) error {
		if err := replaceFile(full, want); err != nil {
			return err
		}
		return next(ctx)
	}
	return r
}

// replaceFile writes want next to full and renames it into place. It refuses a path that is no regular
// file now, so a link that appeared after the plan was shown is never written through or replaced.
func replaceFile(full string, want []byte) error {
	if info, err := os.Lstat(full); err == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("%s is no longer a regular file; run the check again", full)
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(full), ".syscheck-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(want)
	if err == nil {
		err = tmp.Chmod(0o644)
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), full)
}
