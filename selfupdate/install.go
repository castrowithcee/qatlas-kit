package selfupdate

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/fileretry"
)

// ReleaseFiles names copies of the verified release files in a private directory that exists until
// InstallPrepared returns. All paths are absolute.
type ReleaseFiles struct {
	Checksums, Signature, Archive string
	// ArchiveName is the archive's file name in the release, by which Checksums lists it.
	ArchiveName string
	// Rollback reports that the release is older than the running version.
	Rollback bool
}

type companionPlan struct {
	path, staged, backup string
	existed              bool
}

// InstallPrepared installs a verified release at the caller supplied paths, companions first and the
// program last, and then runs the transition step of the installed program. If the program cannot be
// replaced, the companions are restored. A step that does not succeed is a *TransitionError; when it exited
// with ExitTransitionReverted, the previous program and companions are put back.
func (c *Client) InstallPrepared(ctx context.Context, p *Prepared) (Result, error) {
	if p == nil || p.version == "" || len(p.executable) == 0 || len(p.companions) != len(p.trust.companions) {
		return Result{}, errors.New("invalid prepared release")
	}
	policy, err := c.validate()
	if err != nil {
		return Result{}, err
	}
	version, err := parseSemver(p.version)
	if err != nil || version.compare(policy.minimum) < 0 {
		return Result{}, errors.New("prepared release is below minimum version")
	}
	trust, err := c.binding(p.version)
	if err != nil {
		return Result{}, err
	}
	if !p.trust.matches(trust) {
		return Result{}, errors.New("prepared release belongs to a different trust policy")
	}
	if c.Executable == "" || !filepath.IsAbs(c.Executable) {
		return Result{}, errors.New("absolute executable path is required")
	}
	// A release of the previous set may replace a program installed under either name; which path that
	// is stays the application's choice.
	programName, companions, previous := c.payload(version)
	names := []string{c.ProgramName}
	if previous {
		names = append(names, programName)
	}
	if !slices.ContainsFunc(names, func(name string) bool { return filepath.Base(c.Executable) == platformProgram(name) }) {
		return Result{}, &UnsupportedInstallationError{c.Executable, "the path does not name the configured program"}
	}
	info, err := os.Lstat(c.Executable)
	if err != nil {
		return Result{}, err
	}
	if !info.Mode().IsRegular() {
		return Result{}, &UnsupportedInstallationError{c.Executable, "the program is not a regular file"}
	}
	plans := make([]companionPlan, len(companions))
	current := make([][]byte, len(companions))
	for i, companion := range companions {
		if !filepath.IsAbs(companion.Path) || filepath.Clean(companion.Path) == filepath.Clean(c.Executable) {
			return Result{}, fmt.Errorf("companion %s needs a separate absolute path", companion.Entry)
		}
		for _, other := range companions[:i] {
			if filepath.Clean(other.Path) == filepath.Clean(companion.Path) {
				return Result{}, fmt.Errorf("companion path %s is not unique", companion.Path)
			}
		}
		if filepath.Base(companion.Path) != path.Base(companion.Entry) {
			return Result{}, &UnsupportedInstallationError{companion.Path, "the path does not name the companion " + companion.Entry}
		}
		plans[i].path = companion.Path
		info, err := os.Lstat(companion.Path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return Result{}, err
		}
		if !info.Mode().IsRegular() {
			return Result{}, &UnsupportedInstallationError{companion.Path, "the companion is not a regular file"}
		}
		if current[i], err = os.ReadFile(companion.Path); err != nil {
			return Result{}, err
		}
		plans[i].existed = true
	}
	if version.compare(policy.current) < 0 {
		if c.ValidateRollback == nil {
			return Result{}, errors.New("rollback validation is required")
		}
		if err := c.ValidateRollback(ctx, p); err != nil {
			return Result{}, fmt.Errorf("rollback validation: %w", err)
		}
	}
	defer func() {
		for _, plan := range plans {
			if plan.staged != "" {
				os.Remove(plan.staged)
			}
			if plan.backup != "" {
				os.Remove(plan.backup)
			}
		}
	}()
	for i := range plans {
		if plans[i].existed && bytes.Equal(current[i], p.companions[i]) {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(plans[i].path), 0o755); err != nil {
			return Result{}, err
		}
		if plans[i].staged, err = stage(plans[i].path, bytes.NewReader(p.companions[i]), 0o644); err != nil {
			return Result{}, err
		}
		if plans[i].existed {
			if plans[i].backup, err = stage(plans[i].path, bytes.NewReader(current[i]), 0o644); err != nil {
				return Result{}, err
			}
		}
	}
	stagedBin, err := stage(c.Executable, bytes.NewReader(p.executable), info.Mode().Perm()|0o500)
	if err != nil {
		return Result{}, err
	}
	defer os.Remove(stagedBin)
	backupBin, err := stageCopy(c.Executable, info.Mode().Perm())
	if err != nil {
		return Result{}, err
	}
	defer os.Remove(backupBin)
	var files ReleaseFiles
	if c.BeforeReplace != nil || c.AfterReplace != nil {
		dir, err := os.MkdirTemp("", "release-*")
		if err != nil {
			return Result{}, err
		}
		defer os.RemoveAll(dir)
		if files, err = writeReleaseFiles(dir, p); err != nil {
			return Result{}, err
		}
		files.Rollback = version.compare(policy.current) < 0
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if c.BeforeReplace != nil {
		if err := c.BeforeReplace(ctx, files); err != nil {
			return Result{}, err
		}
	}
	result := Result{Current: c.CurrentVersion, Latest: p.version, UpdateAvailable: version.compare(policy.current) > 0,
		Prerelease: len(version.pre) > 0}
	var replaced []int
	for i, plan := range plans {
		if plan.staged == "" {
			continue
		}
		if err := os.Rename(plan.staged, plan.path); err != nil {
			return Result{}, restoreCompanions(plans, replaced, fmt.Errorf("install companion %s: %w", plan.path, err))
		}
		plans[i].staged = ""
		replaced = append(replaced, i)
		syncDir(filepath.Dir(plan.path))
	}
	ops := osFileOps
	if c.ops != nil {
		ops = *c.ops
	}
	windows := runtime.GOOS == "windows"
	if err := replaceProgram(ops, windows, stagedBin, c.Executable); err != nil {
		return Result{}, restoreCompanions(plans, replaced, fmt.Errorf("replace executable: %w", err))
	}
	syncDir(filepath.Dir(c.Executable))
	result.Updated = true
	for _, i := range replaced {
		result.Companions = append(result.Companions, plans[i].path)
	}
	reverted, err := c.runTransition(ctx)
	if err == nil {
		if c.AfterReplace != nil {
			c.AfterReplace(ctx, files)
		}
		return result, nil
	}
	failure := &TransitionError{Err: err}
	if !reverted {
		return result, failure
	}
	// The program goes back first: if it cannot, the new program keeps the companions it came with.
	if err := replaceProgram(ops, windows, backupBin, c.Executable); err != nil {
		failure.RevertErr = fmt.Errorf("restore executable: %w", err)
		return result, failure
	}
	syncDir(filepath.Dir(c.Executable))
	result.Updated, result.Companions = false, nil
	failure.RevertErr = restoreCompanions(plans, replaced, nil)
	failure.Reverted = failure.RevertErr == nil
	return result, failure
}

// runTransition runs the transition step of the program just installed at Executable, with the version it
// replaced as the last argument, in the caller's environment. reverted reports that the step exited with
// ExitTransitionReverted.
func (c *Client) runTransition(ctx context.Context) (reverted bool, err error) {
	cmd := exec.CommandContext(ctx, c.Executable, append(slices.Clone(c.TransitionArgs), c.CurrentVersion)...)
	cmd.Stdout, cmd.Stderr = c.TransitionStdout, c.TransitionStderr
	// A child that inherits an output pipe cannot keep Wait waiting.
	cmd.WaitDelay = time.Second
	run := (*exec.Cmd).Run
	if c.runStep != nil {
		run = c.runStep
	}
	err = run(cmd)
	var exit *exec.ExitError
	switch {
	case err == nil:
		return false, nil
	case errors.As(err, &exit) && exit.ExitCode() == ExitTransitionReverted:
		return true, err
	case ctx.Err() != nil:
		return false, fmt.Errorf("%w: %v", ctx.Err(), err)
	}
	return false, err
}

// platformProgram is the file name of the program on this platform.
func platformProgram(name string) string {
	if runtime.GOOS == "windows" && !strings.HasSuffix(name, ".exe") {
		return name + ".exe"
	}
	return name
}

// restoreCompanions puts back the companions replaced so far, newest first, and reports what it could not
// after cause, which may be nil.
func restoreCompanions(plans []companionPlan, replaced []int, cause error) error {
	for j := len(replaced) - 1; j >= 0; j-- {
		plan := &plans[replaced[j]]
		var err error
		if plan.backup != "" {
			if err = os.Rename(plan.backup, plan.path); err == nil {
				plan.backup = ""
			}
		} else {
			err = os.Remove(plan.path)
		}
		switch {
		case err != nil && cause == nil:
			cause = fmt.Errorf("restore %s: %w", plan.path, err)
		case err != nil:
			cause = fmt.Errorf("%w. Restoring %s failed: %v", cause, plan.path, err)
		}
	}
	return cause
}

func writeReleaseFiles(dir string, p *Prepared) (ReleaseFiles, error) {
	files := ReleaseFiles{
		Checksums:   filepath.Join(dir, checksumsAsset),
		Signature:   filepath.Join(dir, p.trust.signature),
		Archive:     filepath.Join(dir, p.archiveName),
		ArchiveName: p.archiveName,
	}
	for name, body := range map[string][]byte{files.Checksums: p.checksums, files.Signature: p.signature, files.Archive: p.archive} {
		if err := os.WriteFile(name, body, 0o600); err != nil {
			return ReleaseFiles{}, err
		}
	}
	return files, nil
}

// stageCopy copies the file at target next to it, so it can be put back.
func stageCopy(target string, mode os.FileMode) (string, error) {
	file, err := os.Open(target)
	if err != nil {
		return "", err
	}
	defer file.Close()
	return stage(target, file, mode)
}

func stage(target string, body io.Reader, mode os.FileMode) (string, error) {
	file, err := os.CreateTemp(filepath.Dir(target), ".selfupdate-*")
	if err != nil {
		return "", err
	}
	name := file.Name()
	if err = file.Chmod(mode); err == nil {
		_, err = io.Copy(file, body)
	}
	if err == nil {
		err = file.Sync()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(name)
		return "", err
	}
	return name, nil
}

// syncDir makes a rename durable; a failure leaves a correct installation, so it is not reported.
func syncDir(dir string) {
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		d.Close()
	}
}

type fileOps struct {
	rename    func(string, string) error
	remove    func(string) error
	transient func(error) bool
	sleep     func(time.Duration)
}

var osFileOps = fileOps{os.Rename, os.Remove, fileretry.Transient, nil}

func (o fileOps) move(from, to string) error {
	return fileretry.Do(func() error { return o.rename(from, to) },
		fileretry.Options{Transient: o.transient, Sleep: o.sleep})
}

// replaceProgram renames staged over target. On Windows the program at target may be running, so it is
// moved aside instead of overwritten.
func replaceProgram(ops fileOps, windows bool, staged, target string) error {
	if windows {
		return replaceWindows(ops, staged, target)
	}
	return ops.rename(staged, target)
}

func replaceWindows(ops fileOps, staged, target string) error {
	old := target + ".old"
	if err := ops.remove(old); err != nil && !errors.Is(err, os.ErrNotExist) {
		old = target + ".old-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	if err := ops.move(target, old); err != nil {
		return err
	}
	if err := ops.move(staged, target); err != nil {
		if restore := ops.move(old, target); restore != nil {
			return fmt.Errorf("%w. Restoring the old executable failed: %v", err, restore)
		}
		return err
	}
	_ = ops.remove(old)
	return nil
}

// CleanupLeftovers removes a prior Windows replacement at the explicit executable path.
func CleanupLeftovers(executable string) error {
	if runtime.GOOS != "windows" {
		return nil
	}
	if executable == "" || !filepath.IsAbs(executable) {
		return errors.New("absolute executable path is required")
	}
	err := os.Remove(executable + ".old")
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	matches, err := filepath.Glob(strings.NewReplacer("[", "[[]").Replace(executable) + ".old-*")
	if err != nil {
		return err
	}
	for _, match := range matches {
		if err := os.Remove(match); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}
