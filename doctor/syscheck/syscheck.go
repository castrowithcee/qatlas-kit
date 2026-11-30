package syscheck

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strings"

	"github.com/castrowithcee/qatlas-kit/doctor"
)

// Runner runs one command without a shell. A repair of this package runs its commands through it.
type Runner func(ctx context.Context, name string, args ...string) error

// ExecRunner runs the command with os/exec and puts its output into the error.
func ExecRunner(ctx context.Context, name string, args ...string) error {
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %w: %s", name, err, strings.TrimSpace(string(out)))
	}
	return nil
}

var (
	segmentPattern = regexp.MustCompile(doctor.IDPattern)
	// safeWord is what a displayed command may contain without quotes.
	safeWord = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+$`)
	// accountName is a conservative user or group name, so a repair never passes odd text to a command.
	accountName = regexp.MustCompile(`^[a-z_][a-z0-9_-]*\$?$`)
)

// shell quotes one argument for the display of a command.
func shell(s string) string {
	if safeWord.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// command is one command of a repair.
type command struct {
	name string
	args []string
}

func (c command) display() string {
	parts := []string{c.name}
	for _, a := range c.args {
		parts = append(parts, shell(a))
	}
	return strings.Join(parts, " ")
}

// rootRepair builds a repair that needs root and runs the commands in order through run (ExecRunner when nil).
func rootRepair(summary string, run Runner, cmds ...command) *doctor.Repair {
	if run == nil {
		run = ExecRunner
	}
	display := make([]string, len(cmds))
	for i, c := range cmds {
		display[i] = c.display()
	}
	return &doctor.Repair{
		Summary: summary, Display: display, NeedsRoot: true,
		Run: func(ctx context.Context) error {
			for _, c := range cmds {
				if err := run(ctx, c.name, c.args...); err != nil {
					return err
				}
			}
			return nil
		},
	}
}

// prepare copies the identity of base into a check that runs run. The Run of base is ignored. A finding
// whose ID is a bare suffix gets the check ID in front of it.
func prepare(base doctor.Check, run func(context.Context) ([]doctor.Finding, error)) doctor.Check {
	id := base.ID
	base.Run = func(ctx context.Context) ([]doctor.Finding, error) {
		fs, err := run(ctx)
		for i := range fs {
			if fs[i].ID != "" {
				fs[i].ID = id + "." + fs[i].ID
			}
		}
		return fs, err
	}
	return base
}
