package transition

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// RunError reports a run that failed after its first transition began.
type RunError struct {
	// ID names the transition that failed.
	ID string
	// Err is the cause of the failure.
	Err error
	// RolledBack reports whether every transition of the run was taken back and the log is as before the run.
	RolledBack bool
	// NotRolledBack lists, in register order, the transitions of the run that were not taken back; the last
	// is the one whose rollback failed. It is empty when the run was taken back or only the log was not.
	NotRolledBack []string
	// RollbackErr is the failure that stopped the rollback, nil when the run was taken back.
	RollbackErr error
	// Created lists the host paths of entries below MetadataPaths that the run created and the rollback
	// kept, each without the entries below it.
	Created []string
	// Removed lists the host paths of entries below MetadataPaths that the run removed and the rollback did
	// not bring back, each without the entries below it.
	Removed []string
}

func (e *RunError) Error() string {
	msg := fmt.Sprintf("transition %s failed: %v", e.ID, e.Err)
	if e.RolledBack {
		msg += ". The run was taken back"
	} else {
		msg = fmt.Sprintf("%s. The rollback failed: %v", msg, e.RollbackErr)
		if len(e.NotRolledBack) > 0 {
			msg += ". Not taken back: " + strings.Join(e.NotRolledBack, ", ")
		}
	}
	if len(e.Created) > 0 {
		msg += ". Created and kept: " + strings.Join(e.Created, ", ")
	}
	if len(e.Removed) > 0 {
		msg += ". Removed and not restored: " + strings.Join(e.Removed, ", ")
	}
	return msg
}

func (e *RunError) Unwrap() error { return e.Err }

// ranStep is a transition of this run that Run did not skip.
type ranStep struct {
	t Transition
	// backup is the complete backup of the transition's paths, empty if none was made.
	backup string
	// applied reports whether Apply was called.
	applied bool
	// entry is what the run recorded for the transition, nil if nothing.
	entry *logEntry
}

// Run makes every transition of register that the log does not name, in order, and records it. It returns
// nil when every transition is recorded, a *RunError when one failed, an ErrBackupsKept error when only the
// removal of the backups failed, and any other error before the first transition began.
func Run(ctx context.Context, register []Transition, o Options) error {
	s, err := openSession(register, o)
	if err != nil {
		return err
	}
	// Closing the lock file releases the lock even if the unlock fails.
	defer func() { _ = s.close() }()
	base := s.entries
	backups := newBackupRun(s.host.files(), s.host.root, s.layout.backups)
	var ran []*ranStep
	for _, t := range register {
		if s.recorded(t.ID) {
			s.report(t.ID, "already recorded")
			continue
		}
		r := &ranStep{t: t}
		ran = append(ran, r)
		if err := s.step(ctx, backups, r); err != nil {
			s.report(t.ID, "failed: "+err.Error())
			return s.rollback(ctx, base, ran, &RunError{ID: t.ID, Err: err})
		}
	}
	if err := removeBackups(s.host.files(), s.layout.backups); err != nil {
		return fmt.Errorf("%w: %w", ErrBackupsKept, err)
	}
	return nil
}

func (s *session) step(ctx context.Context, backups *backupRun, r *ranStep) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	done, err := r.t.Done(ctx, s.host)
	if err != nil {
		return fmt.Errorf("check: %w", err)
	}
	status := "already present, recorded"
	if !done {
		dir, err := backups.save(r.t.Paths, r.t.MetadataPaths)
		if err != nil {
			return fmt.Errorf("back up: %w", err)
		}
		r.backup, r.applied = dir, true
		if err := r.t.Apply(ctx, s.host); err != nil {
			return fmt.Errorf("apply: %w", err)
		}
		status = "applied"
	}
	e := logEntry{ID: r.t.ID, At: time.Now().UTC(), Version: s.version}
	if err := s.save(append(slices.Clip(s.entries), e)); err != nil {
		return err
	}
	r.entry = &e
	s.report(r.t.ID, status)
	return nil
}

// rollback takes back ran in reverse order and then the log, and completes re.
func (s *session) rollback(ctx context.Context, base []logEntry, ran []*ranStep, re *RunError) error {
	// Undo must finish even when the failure was a cancelled ctx.
	ctx = context.WithoutCancel(ctx)
	for i := len(ran) - 1; i >= 0; i-- {
		r := ran[i]
		if err := s.takeBack(ctx, r, re); err != nil {
			s.report(r.t.ID, "not taken back: "+err.Error())
			re.RollbackErr = err
			// The earlier transitions are still in effect. The one whose rollback failed is left out of the
			// log, so that the next run asks its Done again.
			var kept []logEntry
			for _, k := range ran[:i] {
				re.NotRolledBack = append(re.NotRolledBack, k.t.ID)
				kept = append(kept, *k.entry)
			}
			re.NotRolledBack = append(re.NotRolledBack, r.t.ID)
			if err := s.resetLog(base, kept); err != nil {
				re.RollbackErr = errors.Join(re.RollbackErr, fmt.Errorf("write log: %w", err))
			}
			return re
		}
		s.report(r.t.ID, "taken back")
	}
	if err := s.resetLog(base, nil); err != nil {
		re.RollbackErr = fmt.Errorf("restore log: %w", err)
		return re
	}
	re.RolledBack = true
	return re
}

// takeBack restores the backup of r and calls its Undo. It adds the entries that the restore left under
// MetadataPaths to re and reports each.
func (s *session) takeBack(ctx context.Context, r *ranStep, re *RunError) error {
	if r.backup != "" {
		changes, err := restore(s.host.files(), r.backup)
		for _, c := range changes {
			p := filepath.Join(c.base, c.rel)
			for _, m := range r.t.MetadataPaths {
				if join(s.host.root, m) == c.base {
					p = filepath.Join(m, c.rel)
				}
			}
			if c.created {
				re.Created = append(re.Created, p)
				s.report(r.t.ID, "created during the run, kept: "+p)
			} else {
				re.Removed = append(re.Removed, p)
				s.report(r.t.ID, "removed during the run, not restored: "+p)
			}
		}
		if err != nil {
			return err
		}
	}
	if r.applied && r.t.Undo != nil {
		if err := r.t.Undo(ctx, s.host); err != nil {
			return fmt.Errorf("undo: %w", err)
		}
	}
	return nil
}

// resetLog writes the log with base and kept, or, without kept, puts it back byte for byte as the run found
// it.
func (s *session) resetLog(base, kept []logEntry) error {
	ops := s.host.files()
	switch {
	case len(kept) > 0:
		return s.save(append(slices.Clip(base), kept...))
	case len(s.entries) == len(base):
		return nil
	case s.before == nil:
		return ops.removeAll(s.layout.log)
	default:
		return ops.writeFile(s.layout.log, s.before, fileMode, true)
	}
}

func (s *session) report(id, status string) {
	_, _ = fmt.Fprintf(s.host.Report(), "transition %s: %s\n", id, status)
}
