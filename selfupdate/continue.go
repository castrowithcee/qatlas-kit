package selfupdate

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	continueReportFormat = 1
	maxReportBytes       = 64 << 10
	maxReportErrorBytes  = 4 << 10
	// defaultContinueGrace is how long a cancelled continuation may take to end by itself. It must not be
	// killed while it replaces files.
	defaultContinueGrace = 30 * time.Second

	continueComplete = "complete"
	continuePending  = "pending"
	continueFailed   = "failed"
)

// ContinuationError reports that an intermediate version is installed but the update did not get from there
// to the chosen release, for example because that version cannot continue an update.
type ContinuationError struct {
	// Target is the release the update was meant to reach.
	Target string
	// Installed is the version known to be installed last. A continuation that ended without reporting a
	// result may have got further.
	Installed string
	// Err is why the update did not reach Target.
	Err error
}

func (e *ContinuationError) Error() string {
	return "update to " + e.Target + " not completed, version " + e.Installed + " is installed: " + e.Err.Error()
}

func (e *ContinuationError) Unwrap() error { return e.Err }

// continueReport is what a continuing program tells the older one that started it. Its format is a permanent
// contract between releases.
type continueReport struct {
	Format     int      `json:"format"`
	Target     string   `json:"target"`
	Installed  string   `json:"installed"`
	State      string   `json:"state"`
	Companions []string `json:"companions,omitempty"`
	Error      string   `json:"error,omitempty"`
}

// continueUpdate has the program just installed continue the update to target. result describes that
// installation.
func (c *Client) continueUpdate(ctx context.Context, result Result, target string) (Result, error) {
	report, err := c.runContinuation(ctx, result.Latest, target)
	if report != nil {
		version, _ := parseSemver(report.Installed)
		result.Latest, result.Prerelease = report.Installed, len(version.pre) > 0
		for _, path := range report.Companions {
			if !slices.Contains(result.Companions, path) {
				result.Companions = append(result.Companions, path)
			}
		}
		if report.State == continuePending {
			return result, &TransitionPendingError{report.Installed, target}
		}
	}
	if err != nil {
		return result, &ContinuationError{target, result.Latest, err}
	}
	return result, nil
}

// runContinuation returns no error only if the program exited with 0 and reported that target is installed.
// The report is nil if there is no valid one.
func (c *Client) runContinuation(ctx context.Context, installed, target string) (*continueReport, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "update-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, "report.json")
	runErr := c.runProgram(ctx, append(slices.Clone(c.ContinueArgs), installed, target, file))
	report, err := readReport(file, installed, target)
	if err == nil && report.State == continueFailed {
		err = errors.New(report.Error)
	}
	switch {
	case runErr != nil && err != nil:
		err = fmt.Errorf("%w: %w", runErr, err)
	case runErr != nil:
		err = runErr
	}
	return report, err
}

// runProgram runs the installed program with an open standard input, whose end asks it to stop.
func (c *Client) runProgram(ctx context.Context, args []string) error {
	cmd := exec.Command(c.Executable, args...)
	cmd.Stdout, cmd.Stderr = c.TransitionStdout, c.TransitionStderr
	cmd.WaitDelay = time.Second
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	grace := c.continueGrace
	if grace == 0 {
		grace = defaultContinueGrace
	}
	done := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		_ = stdin.Close()
		select {
		case <-done:
		case <-time.After(grace):
			_ = cmd.Process.Kill()
		}
	})
	err = cmd.Wait()
	close(done)
	stop()
	switch {
	case errors.Is(err, exec.ErrWaitDelay):
		// The program exited with 0 and only left its output open to another process.
		return nil
	case err != nil && ctx.Err() != nil:
		return fmt.Errorf("%w: %w", ctx.Err(), err)
	}
	return err
}

func readReport(name, installed, target string) (*continueReport, error) {
	file, err := os.Open(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil, errors.New("the installed version did not continue the update")
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxReportBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, errors.New("the continued update ended without a result")
	}
	invalid := errors.New("the continued update reported an invalid result")
	var r continueReport
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if len(data) > maxReportBytes || decoder.Decode(&r) != nil {
		return nil, invalid
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, invalid
	}
	from, fromErr := parseSemver(installed)
	at, atErr := parseSemver(r.Installed)
	to, toErr := parseSemver(target)
	if r.Format != continueReportFormat || r.Target != target || errors.Join(fromErr, atErr, toErr) != nil ||
		at.compare(from) < 0 || at.compare(to) > 0 {
		return nil, invalid
	}
	switch {
	case r.State == continueComplete && r.Installed == target:
	case r.State == continuePending && at.compare(to) < 0:
	case r.State == continueFailed && r.Error != "":
	default:
		return nil, invalid
	}
	return &r, nil
}

// Continue continues an update in the program that was just installed as an intermediate version. The
// application calls it when it is started with Client.ContinueArgs, passes on the arguments that follow them
// unchanged, and exits with 0 only if it returns no error. It installs the remaining versions as Route and
// InstallRoute do and never an older one.
//
// Continue takes over the standard input of the process: once it ends, the update is cancelled.
func (c *Client) Continue(ctx context.Context, args []string) (Result, error) {
	return c.continueFrom(ctx, args, os.Stdin)
}

func (c *Client) continueFrom(ctx context.Context, args []string, stdin io.Reader) (Result, error) {
	if len(args) != 3 || !filepath.IsAbs(args[2]) {
		return Result{}, errors.New("a continued update needs the installed version, the target version and the absolute path of its report")
	}
	installed, target := args[0], args[1]
	// The report is created before anything changes, so an update that cannot report does not start.
	file, err := os.OpenFile(args[2], os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return Result{}, err
	}
	defer file.Close()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		_, _ = io.Copy(io.Discard, stdin)
		cancel()
	}()
	result, err := c.installFrom(ctx, installed, target)
	report := continueReport{Format: continueReportFormat, Target: target, Installed: installed, State: continueComplete}
	if result.Updated {
		report.Installed, report.Companions = result.Latest, result.Companions
	}
	var pending *TransitionPendingError
	switch {
	case errors.As(err, &pending):
		report.State = continuePending
	case err != nil:
		report.State, report.Error = continueFailed, err.Error()
		if len(report.Error) > maxReportErrorBytes {
			report.Error = strings.ToValidUTF8(report.Error[:maxReportErrorBytes], "")
		}
	}
	data, writeErr := json.Marshal(report)
	if writeErr == nil {
		_, writeErr = file.Write(data)
	}
	if writeErr == nil {
		writeErr = file.Close()
	}
	if writeErr != nil {
		err = errors.Join(err, fmt.Errorf("report the continued update: %w", writeErr))
	}
	return result, err
}

func (c *Client) installFrom(ctx context.Context, installed, target string) (Result, error) {
	p, err := c.validate()
	if err != nil {
		return Result{}, err
	}
	if len(c.ContinueArgs) == 0 {
		return Result{}, errors.New("continuation arguments are required")
	}
	// Without this check a release built with an earlier version number would install itself again and again.
	if v, err := parseSemver(installed); err != nil || v.compare(p.current) != 0 {
		return Result{}, fmt.Errorf("the installed program is version %s, not %s", c.CurrentVersion, installed)
	}
	if v, err := parseSemver(target); err != nil || v.compare(p.current) <= 0 {
		return Result{}, fmt.Errorf("an update from %s cannot be continued to %s", c.CurrentVersion, target)
	}
	next, err := c.Target(ctx, target)
	if err != nil {
		return Result{}, err
	}
	route, err := c.Route(ctx, next)
	if err != nil {
		return Result{}, err
	}
	return c.InstallRoute(ctx, route)
}
