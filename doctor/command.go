package doctor

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
)

// DefaultErrorExit is the exit code of a run whose state at the end has a finding of severity error, when
// CommandOptions.ErrorExit is zero. It is not 1 (runtime failure) and not 2 (usage problem).
const DefaultErrorExit = 3

// CommandOptions configure the command that Attach builds. The zero value is safe.
type CommandOptions struct {
	// ErrorExit is the exit code when the state at the end has an error finding. Zero means
	// DefaultErrorExit. Attach refuses a code outside 3 through 125.
	ErrorExit int
	// Applied receives every repair that was executed, after its check ran again. It is not called for a
	// repair that was not executed. Its error, and a panic, become a warning on stderr.
	Applied func(ctx context.Context, a Applied) error
}

type command struct {
	program *cobracli.Program
	reg     *Registry
	opts    CommandOptions
	exit    *cobracli.Exit
	gate    *cobracli.Gate
	fix     bool
}

// Attach turns c into the doctor command of an application. The application chooses c.Use, the help texts
// and where c sits in its tree; Attach sets the flags, the argument check and the run function and refuses
// a c that already has one. Without flags the command runs every check and writes the report to stdout in
// the format of the run. With --fix it plans the repairs of all repairable findings, or of those whose IDs
// are the arguments, and runs them only with --confirm and an answer to the question (--yes). Notes,
// plans and warnings go to stderr.
func Attach(c *cobra.Command, p *cobracli.Program, reg *Registry, opts CommandOptions) error {
	if c == nil || p == nil || reg == nil {
		return errors.New("doctor: Attach needs a command, a program and a registry")
	}
	if c.Run != nil || c.RunE != nil {
		return errors.New("doctor: the command already has a run function")
	}
	if opts.ErrorExit == 0 {
		opts.ErrorExit = DefaultErrorExit
	}
	exit, err := cobracli.NewExit(opts.ErrorExit, nil)
	if err != nil {
		return fmt.Errorf("doctor: ErrorExit: %w", err)
	}
	d := &command{program: p, reg: reg, opts: opts, exit: exit}
	c.Flags().BoolVar(&d.fix, "fix", false, "repair findings: all that offer a repair, or the findings named as arguments")
	d.gate = p.AddGate(c, cobracli.Gates{Question: true, Change: true})
	c.Args = func(_ *cobra.Command, args []string) error {
		if len(args) > 0 && !d.fix {
			return cobracli.Syntax(errors.New("finding IDs are only accepted with --fix"))
		}
		return nil
	}
	c.RunE = d.run
	return nil
}

func (d *command) run(c *cobra.Command, args []string) error {
	ctx := c.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	report, err := d.reg.Run(ctx)
	if err != nil {
		return err
	}
	if d.fix {
		targets, err := repairable(report, args)
		if err != nil {
			return err
		}
		if len(targets) == 0 {
			fmt.Fprintln(c.ErrOrStderr(), "nothing to repair")
		} else if report, err = d.repair(ctx, c.ErrOrStderr(), report, targets); err != nil {
			return err
		}
	}
	if err := output.Encode(c.OutOrStdout(), d.program.Format(), report.Result()); err != nil {
		return err
	}
	if report.HasError() {
		return d.exit
	}
	return nil
}

// repairable picks the findings to repair, in report order: those named by ids, or all that have a repair.
// An ID that is unknown or has no repair is a usage problem that names the available ones.
func repairable(report Report, ids []string) ([]Finding, error) {
	var all []Finding
	var names []string
	for _, f := range report.Findings {
		if f.Repair != nil {
			all = append(all, f)
			names = append(names, f.ID)
		}
	}
	if len(ids) == 0 {
		return all, nil
	}
	for _, id := range ids {
		if !slices.Contains(names, id) {
			next := "No finding offers a repair."
			if len(names) > 0 {
				next = "Choose from: " + strings.Join(names, ", ") + "."
			}
			return nil, &cli.Failure{
				Code: output.CodeUsage, Usage: true, Message: fmt.Sprintf("%q is not a finding with a repair", id), NextStep: next,
			}
		}
	}
	var picked []Finding
	for _, f := range all {
		if slices.Contains(ids, f.ID) {
			picked = append(picked, f)
		}
	}
	return picked, nil
}

// repair shows the plan, asks the gate and only then runs the repairs. It returns the report of a full run
// after the repairs.
func (d *command) repair(ctx context.Context, stderr io.Writer, report Report, targets []Finding) (Report, error) {
	root := d.reg.opts.IsRoot != nil && d.reg.opts.IsRoot()
	writePlan(stderr, targets, root)
	req := cobracli.Request{
		Question: fmt.Sprintf("Run the %d repair(s) of the plan above? They change this host as the plan lists.", len(targets)),
		Changes:  true,
	}
	err := d.gate.Run(req, func() error {
		for _, f := range targets {
			a, ran, err := d.reg.apply(ctx, f, root)
			if err != nil {
				return err
			}
			if !ran {
				fmt.Fprintf(stderr, "%s: not run, the repair needs root\n", visible(f.ID))
				continue
			}
			fmt.Fprintf(stderr, "%s: %s\n", visible(a.ID), visible(a.outcome()))
			d.record(ctx, stderr, a)
		}
		var err error
		report, err = d.reg.Run(ctx)
		return err
	})
	return report, err
}

// record hands a to the application's hook; a failure of the hook is only a warning.
func (d *command) record(ctx context.Context, stderr io.Writer, a Applied) {
	if d.opts.Applied == nil {
		return
	}
	err := func() (err error) {
		defer func() {
			if p := recover(); p != nil {
				err = fmt.Errorf("hook panicked: %v", p)
			}
		}()
		return d.opts.Applied(ctx, a)
	}()
	if err != nil {
		fmt.Fprintf(stderr, "warning: the repair of %s ran, but recording it failed: %s\n",
			visible(a.ID), visible(sanitize(d.reg.opts.Redactor, err.Error())))
	}
}

func writePlan(w io.Writer, targets []Finding, root bool) {
	fmt.Fprintf(w, "Repair plan, %d repair(s):\n", len(targets))
	for _, f := range targets {
		fmt.Fprintf(w, "  %s: %s\n", visible(f.ID), visible(f.Repair.Summary))
		if f.Repair.NeedsRoot {
			if root {
				fmt.Fprintln(w, "    needs root: yes")
			} else {
				fmt.Fprintln(w, "    needs root: yes, not available, so it will not run")
			}
		}
		for _, s := range f.Repair.Display {
			fmt.Fprintf(w, "    %s\n", visible(s))
		}
	}
}
