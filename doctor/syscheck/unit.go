package syscheck

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"

	"github.com/castrowithcee/qatlas-kit/doctor"
	"github.com/castrowithcee/qatlas-kit/sysservice"
)

// UnitSpec is the wanted state of the installed unit of a service.
type UnitSpec struct {
	// Service is the unit name without ".service".
	Service string
	// Path is the absolute path of the installed unit file.
	Path string
	// Want is the unit the application embeds.
	Want []byte
	// Validate checks the installed unit, for instance with a closure around sysservice.ValidateUnit, or an
	// own rule for a service that runs as root. Nil skips the check.
	Validate func(unit []byte) error
	// Root is prepended to Path and to the directory of the shadowing unit. Empty means the real root.
	Root string
	// Runner runs the commands of a repair. Nil uses ExecRunner.
	Runner Runner
}

// NewUnit returns the check of the installed unit. It reports, as separate findings with the ID suffixes
// "installed", "content", "valid" and "shadowed", a unit file that is missing or no regular file, a unit that
// differs from Want, a unit that Validate refuses, and a complete unit of the same name under
// /etc/systemd/system that shadows it (sysservice.Shadowed; a warning with no repair, since the file is the
// administrator's). The unit is read with Lstat, so a link is a finding. A repair of the first three writes
// Want and reloads systemd; it is offered only when Want passes Validate, and never replaces a link. The
// check applies to Linux only. base supplies ID, Title, Area, Requires and Timeout; its Run is replaced.
func NewUnit(base doctor.Check, s UnitSpec) doctor.Check {
	return prepare(base, s.run)
}

func (s UnitSpec) run(context.Context) ([]doctor.Finding, error) {
	if f := notLinux(s.Path); f != nil {
		return f, nil
	}
	if !unitName.MatchString(s.Service) || !filepath.IsAbs(s.Path) || len(s.Want) == 0 {
		return nil, errors.New("invalid unit specification: need a plain service name, an absolute path and the embedded unit")
	}
	full := filepath.Join(s.Root, s.Path)
	got, err := readFile(full)
	if err != nil {
		return nil, err
	}
	bad := func(id, cause, next string) doctor.Finding {
		return doctor.Finding{ID: id, Severity: doctor.SeverityError, Subject: s.Path, Cause: cause, NextStep: next}
	}
	var out []doctor.Finding
	var fix *doctor.Repair
	if got.plain && !bytes.Equal(got.data, s.Want) && (s.Validate == nil || s.Validate(s.Want) == nil) {
		fix = writeRepair("Install the embedded unit "+s.Service+".service", full, s.Want, s.Runner,
			command{"systemctl", []string{"daemon-reload"}})
	}
	switch {
	case got.cause != "":
		f := bad("installed", got.cause, "Install the unit of the application.")
		f.Repair = fix
		out = append(out, f)
	default:
		if !bytes.Equal(got.data, s.Want) {
			f := bad("content", "the installed unit differs from the unit embedded in the application", "Install the embedded unit again.")
			f.Repair = fix
			out = append(out, f)
		}
		if s.Validate != nil {
			if verr := s.Validate(got.data); verr != nil {
				f := bad("valid", "the installed unit is not valid: "+verr.Error(), "Install the embedded unit again.")
				f.Repair = fix
				out = append(out, f)
			}
		}
	}
	shadowed, err := sysservice.Shadowed(s.Service, sysservice.WithRoot(s.Root))
	if err != nil {
		return nil, err
	}
	if shadowed {
		out = append(out, doctor.Finding{ID: "shadowed", Severity: doctor.SeverityWarning,
			Subject:  "/etc/systemd/system/" + s.Service + ".service",
			Cause:    "a complete unit of the same name hides the installed unit",
			NextStep: "Remove the unit under /etc/systemd/system, or move its changes into a drop-in."})
	}
	return out, nil
}
