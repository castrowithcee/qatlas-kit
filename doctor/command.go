package doctor

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/term"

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
	// Terminal reports whether a person sees the run and can answer it. Nil means that standard input, output
	// and error must all be terminals. It is not asked with --confirm, --agent or a format other than table.
	Terminal func() bool
	// Ask puts the question about the repair plan and reports the answer; false declines, an error ends the
	// run. Nil asks at the terminal of the process.
	Ask func(question string) (bool, error)
}

// atTerminal and confirm are test seams.
var (
	// atTerminal reports whether a person sees the run and can answer it: stricter than cli.Interactive, since
	// a redirected stream must never lead to a repair nobody confirmed.
	atTerminal = func() bool {
		for _, f := range []*os.File{os.Stdin, os.Stdout, os.Stderr} {
			if !term.IsTerminal(int(f.Fd())) {
				return false
			}
		}
		return true
	}
	confirm = func(g *cobracli.Gate, req cobracli.Request) error { return g.Run(req, func() error { return nil }) }
)

type command struct {
	program *cobracli.Program
	reg     *Registry
	opts    CommandOptions
	exit    *cobracli.Exit
	gate    *cobracli.Gate
}

// Attach turns c into the doctor command of an application. The application chooses c.Use, the help texts
// and where c sits in its tree; Attach sets the flags, the argument check and the run function and refuses
// a c that already has one. The command runs every check and writes the report to stdout in the format of
// the run; finding IDs as arguments restrict the report and the repairs to them. At a terminal it then runs
// the harmless repairs, asks once about the others and writes the new report. With --confirm it repairs
// without a question and writes only the report of the state after the repairs. Otherwise it only reports.
// Notes, plans and warnings go to stderr.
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
	d.gate = p.AddGate(c, cobracli.Gates{Change: true})
	c.Args = cobra.ArbitraryArgs
	c.RunE = d.run
	return nil
}

func (d *command) run(c *cobra.Command, args []string) error {
	ctx := c.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	full, err := d.reg.Run(ctx)
	if err != nil {
		return err
	}
	for _, id := range args {
		if _, ok := full.Find(id); !ok {
			return unknownFinding(full, id)
		}
	}
	report := restrict(full, args)
	confirmed, err := c.Flags().GetBool("confirm")
	if err != nil {
		return err
	}
	ask := !confirmed && !d.program.Agent() && d.program.Format() == output.FormatTable && d.terminal()
	write := func() error { return output.Encode(c.OutOrStdout(), d.program.Format(), report.Result()) }
	if ask {
		if err := write(); err != nil {
			return err
		}
	}
	stale := false
	if confirmed || ask {
		if stale, err = d.repair(ctx, c, report, confirmed); err != nil {
			return err
		}
	}
	if stale {
		if full, err = d.reg.Run(ctx); err != nil {
			return err
		}
		report = restrict(full, args)
	}
	// At a terminal the report already stands there and is written again only when it is out of date.
	if !ask || stale {
		if err := write(); err != nil {
			return err
		}
	}
	if report.HasError() {
		return d.exit
	}
	return nil
}

// restrict keeps the findings named by ids, or all without ids. A named finding that the report no longer
// holds is stood in for by the finding of its check, so a repaired or failed check does not vanish.
func restrict(r Report, ids []string) Report {
	if len(ids) == 0 {
		return r
	}
	want := map[string]bool{}
	for _, id := range ids {
		if _, ok := r.Find(id); !ok {
			id, _, _ = strings.Cut(id, ".")
		}
		want[id] = true
	}
	var out Report
	for _, f := range r.Findings {
		if want[f.ID] {
			out.Findings = append(out.Findings, f)
		}
	}
	return out
}

func unknownFinding(r Report, id string) error {
	names := make([]string, len(r.Findings))
	for i, f := range r.Findings {
		names[i] = f.ID
	}
	return &cli.Failure{
		Code: output.CodeUsage, Usage: true, Message: fmt.Sprintf("%q is not a finding", id),
		NextStep: "Choose from: " + strings.Join(names, ", ") + ".",
	}
}

func (d *command) terminal() bool {
	if d.opts.Terminal != nil {
		return d.opts.Terminal()
	}
	return atTerminal()
}

// ask puts question to the person and reports whether the answer was yes.
func (d *command) ask(question string) (bool, error) {
	if d.opts.Ask != nil {
		return d.opts.Ask(question)
	}
	err := confirm(d.gate, cobracli.Request{Question: question, Changes: true})
	var failure *cli.Failure
	if errors.As(err, &failure) && failure.Code == output.CodeConfirmationDeclined {
		return false, nil
	}
	return err == nil, err
}

// repair shows the plan, asks once about the repairs that are not harmless unless confirmed is set, and runs
// what may run, in report order. Unless confirmed is set it checks each finding again right before its repair
// and leaves out what no longer matches the plan. It reports whether report is out of date afterwards.
func (d *command) repair(ctx context.Context, c *cobra.Command, report Report, confirmed bool) (bool, error) {
	stderr := c.ErrOrStderr()
	root := d.reg.opts.IsRoot != nil && d.reg.opts.IsRoot()
	var harmless, asked, blocked []Finding
	for _, f := range report.Findings {
		switch {
		case f.Repair == nil:
		case f.Repair.NeedsRoot && !root:
			blocked = append(blocked, f)
		case f.Repair.Harmless && !confirmed:
			harmless = append(harmless, f)
		default:
			asked = append(asked, f)
		}
	}
	writePlan(stderr, "Harmless repairs, run without a question", harmless)
	writePlan(stderr, "Repair plan", asked)
	if len(blocked) > 0 {
		again := "sudo " + c.CommandPath()
		if confirmed {
			again += " --confirm"
		}
		for _, f := range blocked {
			again += " " + f.ID
		}
		writePlan(stderr, "Not run without root, repair with: "+visible(again), blocked)
	}

	approved := confirmed
	if !confirmed && len(asked) > 0 {
		var err error
		approved, err = d.ask(fmt.Sprintf("Run the %d repair(s) of the repair plan above? They change this host as the plan lists.", len(asked)))
		if err != nil {
			return false, err
		}
		if !approved {
			fmt.Fprintln(stderr, "declined, the repair plan was not run")
		}
	}

	stale := false
	for _, f := range report.Findings {
		if f.Repair == nil || f.Repair.NeedsRoot && !root || !approved && !f.Repair.Harmless {
			continue
		}
		stale = true
		if !confirmed {
			now, state, err := d.reg.recheck(ctx, f)
			if err != nil {
				return false, err
			}
			switch state {
			case planGone:
				fmt.Fprintf(stderr, "%s: repair not run, the check no longer reports the finding\n", visible(f.ID))
				continue
			case planChanged:
				fmt.Fprintf(stderr, "%s: repair not run, the check no longer gives the plan shown above. See the current state with: %s\n",
					visible(f.ID), visible(c.CommandPath()+" "+now.ID))
				continue
			}
			f = now
		}
		a, err := d.reg.apply(ctx, f)
		if err != nil {
			return false, err
		}
		fmt.Fprintf(stderr, "%s: %s\n", visible(a.ID), visible(a.outcome()))
		d.record(ctx, stderr, a)
	}
	return stale, nil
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

// writePlan lists the repairs of targets under title; without targets it writes nothing.
func writePlan(w io.Writer, title string, targets []Finding) {
	if len(targets) == 0 {
		return
	}
	fmt.Fprintf(w, "%s (%d):\n", title, len(targets))
	for _, f := range targets {
		fmt.Fprintf(w, "  %s: %s\n", visible(f.ID), visible(f.Repair.Summary))
		if f.Repair.NeedsRoot {
			fmt.Fprintln(w, "    needs root: yes")
		}
		for _, s := range f.Repair.Display {
			fmt.Fprintf(w, "    %s\n", visible(s))
		}
	}
}
