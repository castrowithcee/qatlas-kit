package selfupdate

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// stepProgram is a new release's program: its transition step records its arguments and ends as the
// outcome given in them asks.
const stepProgram = `package main

import (
	"os"
	"strings"
	"time"
)

func main() {
	if len(os.Args) != 5 || os.Args[1] != "transition" {
		os.Exit(9)
	}
	if err := os.WriteFile(os.Args[3], []byte(strings.Join(os.Args[1:], " ")), 0o600); err != nil {
		os.Exit(8)
	}
	switch os.Args[2] {
	case "reverted":
		os.Exit(%d)
	case "failed":
		os.Exit(1)
	case "hang":
		time.Sleep(time.Minute)
	}
	os.Stdout.WriteString("transition done\n")
}
`

func buildStepProgram(t *testing.T) []byte {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "main.go"), fmt.Appendf(nil, stepProgram, ExitTransitionReverted), 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, programFile("sample"))
	cmd := exec.Command("go", "build", "-o", out, "main.go")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOFLAGS=", "GOWORK=off")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build the new program: %v\n%s", err, output)
	}
	program, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return program
}

// stepRun is one installation of the built program over "old program" with an existing manpage and a new
// unit.
type stepRun struct {
	prefix, executable, manpage, unit, record string
	stdout                                    bytes.Buffer
	after                                     bool
	result                                    Result
	err                                       error
}

// installWithStep installs program as the given version with the transition step asked for outcome.
func installWithStep(t *testing.T, ctx context.Context, program []byte, version, outcome string, edit func(*Client)) *stepRun {
	t.Helper()
	r := &stepRun{record: filepath.Join(t.TempDir(), "record")}
	r.prefix, r.executable = installation(t)
	r.manpage, r.unit = filepath.Join(r.prefix, "sample.1"), filepath.Join(r.prefix, "sample.service")
	writeFile(t, r.manpage, "old man")
	c := offlineClient(t, r.executable, Companion{"share/man/man1/sample.1", r.manpage}, Companion{"lib/systemd/system/sample.service", r.unit})
	c.CurrentVersion, c.runStep = "v1.0.0", nil
	c.TransitionArgs = []string{"transition", outcome, r.record}
	c.TransitionStdout = &r.stdout
	c.AfterReplace = func(context.Context, ReleaseFiles) {
		r.after = true
		if _, err := os.Stat(r.record); err != nil {
			t.Errorf("AfterReplace ran before the step: %v", err)
		}
	}
	if edit != nil {
		edit(c)
	}
	r.result, r.err = c.InstallPrepared(ctx, prepared(t, c, version, string(program), "new man", "new unit"))
	if runtime.GOOS == "windows" {
		// The program moved aside may still be held for a moment after its step ended.
		_ = CleanupLeftovers(r.executable)
	}
	return r
}

func (r *stepRun) assertNew(t *testing.T, program []byte) {
	t.Helper()
	assertFile(t, r.executable, string(program))
	assertFile(t, r.manpage, "new man")
	assertFile(t, r.unit, "new unit")
	assertTree(t, r.prefix, "bin/"+programFile("sample"), "sample.1", "sample.service")
}

func (r *stepRun) transitionError(t *testing.T) *TransitionError {
	t.Helper()
	var te *TransitionError
	if !errors.As(r.err, &te) {
		t.Fatalf("error = %v, want a *TransitionError", r.err)
	}
	if r.after {
		t.Fatal("AfterReplace ran after a failed step")
	}
	return te
}

func TestTransitionStep(t *testing.T) {
	program := buildStepProgram(t)
	ctx := context.Background()

	t.Run("success", func(t *testing.T) {
		r := installWithStep(t, ctx, program, "v1.1.0", "success", nil)
		if r.err != nil || !r.result.Updated || !r.after {
			t.Fatalf("result %+v, %v, after hook %v", r.result, r.err, r.after)
		}
		assertFile(t, r.record, "transition success "+r.record+" v1.0.0")
		if r.stdout.String() != "transition done\n" {
			t.Fatalf("output %q", r.stdout.String())
		}
		r.assertNew(t, program)
	})

	t.Run("rollback", func(t *testing.T) {
		r := installWithStep(t, ctx, program, "v1.5.0", "success", func(c *Client) {
			c.CurrentVersion = "v2.0.0"
			c.ValidateRollback = func(context.Context, *Prepared) error { return nil }
		})
		if r.err != nil || !r.result.Updated || !r.after {
			t.Fatalf("result %+v, %v, after hook %v", r.result, r.err, r.after)
		}
		assertFile(t, r.record, "transition success "+r.record+" v2.0.0")
	})

	t.Run("reverted", func(t *testing.T) {
		r := installWithStep(t, ctx, program, "v1.1.0", "reverted", nil)
		te := r.transitionError(t)
		var exit *exec.ExitError
		if !te.Reverted || te.RevertErr != nil || !errors.As(te.Err, &exit) || exit.ExitCode() != ExitTransitionReverted {
			t.Fatalf("transition error %+v", te)
		}
		if r.result.Updated || r.result.Companions != nil {
			t.Fatalf("result %+v", r.result)
		}
		assertFile(t, r.executable, "old program")
		assertFile(t, r.manpage, "old man")
		assertTree(t, r.prefix, "bin/"+programFile("sample"), "sample.1")
	})

	t.Run("failed", func(t *testing.T) {
		r := installWithStep(t, ctx, program, "v1.1.0", "failed", nil)
		if te := r.transitionError(t); te.Reverted || te.RevertErr != nil || !r.result.Updated {
			t.Fatalf("transition error %+v, result %+v", te, r.result)
		}
		r.assertNew(t, program)
	})

	t.Run("context ends", func(t *testing.T) {
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		r := installWithStep(t, ctx, program, "v1.1.0", "hang", func(c *Client) {
			record := c.TransitionArgs[2]
			go func() {
				// The record shows that the step runs; a deadline could pass during the installation before it.
				for ctx.Err() == nil {
					if _, err := os.Stat(record); err == nil {
						cancel()
					}
					time.Sleep(10 * time.Millisecond)
				}
			}()
		})
		if te := r.transitionError(t); te.Reverted || te.RevertErr != nil || !r.result.Updated || !errors.Is(r.err, context.Canceled) {
			t.Fatalf("transition error %v, result %+v", r.err, r.result)
		}
		r.assertNew(t, program)
	})

	t.Run("revert fails", func(t *testing.T) {
		r := installWithStep(t, ctx, program, "v1.1.0", "reverted", func(c *Client) {
			renames := 0
			c.ops = &fileOps{rename: func(from, to string) error {
				if to == c.Executable {
					if renames++; renames == 2 {
						return errors.New("injected rename failure")
					}
				}
				return os.Rename(from, to)
			}, remove: os.Remove}
		})
		te := r.transitionError(t)
		if te.Reverted || te.RevertErr == nil || !r.result.Updated {
			t.Fatalf("transition error %+v, result %+v", te, r.result)
		}
		if msg := te.Error(); !strings.Contains(msg, fmt.Sprint("exit status ", ExitTransitionReverted)) || !strings.Contains(msg, "injected rename failure") {
			t.Fatalf("error %q does not name both failures", msg)
		}
		r.assertNew(t, program)
	})

	t.Run("program cannot start", func(t *testing.T) {
		r := installWithStep(t, ctx, []byte("not a program"), "v1.1.0", "success", nil)
		if te := r.transitionError(t); te.Reverted || !r.result.Updated {
			t.Fatalf("transition error %+v, result %+v", te, r.result)
		}
		r.assertNew(t, []byte("not a program"))
	})
}

func TestReplaceProgramOnWindowsKeepsRunningProgram(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "sample.exe")
	backup := filepath.Join(dir, ".selfupdate-backup")
	for file, body := range map[string]string{target: "new", backup: "old", target + ".old": "running old"} {
		writeFile(t, file, body)
	}
	running := func(name string) bool { return name == target+".old" }
	ops := fileOps{
		rename: func(from, to string) error {
			if _, err := os.Lstat(to); err == nil || running(from) {
				return fmt.Errorf("rename %s over %s refused", from, to)
			}
			return os.Rename(from, to)
		},
		remove: func(name string) error {
			if running(name) {
				return errors.New("in use")
			}
			return os.Remove(name)
		},
	}
	if err := replaceProgram(ops, true, backup, target); err != nil {
		t.Fatal(err)
	}
	assertFile(t, target, "old")
	assertFile(t, target+".old", "running old")
	assertTree(t, dir, "sample.exe", "sample.exe.old")
}

func TestTransitionArgsAreRequired(t *testing.T) {
	_, executable := installation(t)
	c := offlineClient(t, executable)
	c.CurrentVersion, c.TransitionArgs = "v1.0.0", nil
	if _, err := c.validate(); err == nil {
		t.Fatal("client without transition arguments accepted")
	}
	if _, err := c.InstallPrepared(context.Background(), prepared(t, c, "v1.1.0", "new")); err == nil || !strings.Contains(err.Error(), "transition step arguments") {
		t.Fatalf("install without transition arguments: %v", err)
	}
	assertFile(t, executable, "old program")
}
