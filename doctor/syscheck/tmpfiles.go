package syscheck

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"

	"github.com/castrowithcee/qatlas-kit/doctor"
)

// TmpfilesSpec is the wanted tmpfiles.d rule of a service.
type TmpfilesSpec struct {
	// Path is the absolute path of the rule file.
	Path string
	// Want is the rule the application wants.
	Want []byte
	// Root is prepended to Path. Empty means the real root.
	Root string
	// Runner runs the command of a repair. Nil uses ExecRunner.
	Runner Runner
}

// NewTmpfiles returns the check that the file at Path equals Want byte for byte. A missing file, a link, a
// file of another type and a difference are findings. The repair, offered unless the path is a link or no
// regular file, writes Want and runs systemd-tmpfiles --create on the file. The check applies to Linux
// only. base supplies ID, Title, Area, Requires and Timeout; its Run is replaced.
func NewTmpfiles(base doctor.Check, s TmpfilesSpec) doctor.Check {
	return prepare(base, s.run)
}

func (s TmpfilesSpec) run(context.Context) ([]doctor.Finding, error) {
	if f := notLinux(s.Path); f != nil {
		return f, nil
	}
	if !filepath.IsAbs(s.Path) || len(s.Want) == 0 {
		return nil, errors.New("invalid tmpfiles specification: need an absolute path and the wanted rule")
	}
	full := filepath.Join(s.Root, s.Path)
	got, err := readFile(full)
	if err != nil {
		return nil, err
	}
	if got.cause == "" && bytes.Equal(got.data, s.Want) {
		return nil, nil
	}
	cause := got.cause
	if cause == "" {
		cause = "the file differs from the rule of the application"
	}
	f := doctor.Finding{Severity: doctor.SeverityError, Subject: s.Path, Cause: cause,
		NextStep: "Write the rule of the application and let systemd-tmpfiles apply it."}
	if got.plain {
		f.Repair = writeRepair("Write the tmpfiles rule "+s.Path, full, s.Want, s.Runner,
			command{"systemd-tmpfiles", []string{"--create", full}})
	}
	return []doctor.Finding{f}, nil
}
