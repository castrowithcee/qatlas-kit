// Package doctor registers checks of a host, runs them in a fixed order and reports findings that name the
// cause and the next step. It carries the mechanism only: the application supplies every ID, title, text,
// check and repair.
//
// An application creates a Registry with New and adds checks with Register. A Check has a stable ID (see
// IDPattern), a title, an area, prerequisites, a need for root, a time limit and a function that returns
// Findings. The order of registration is the order of the checks everywhere: in a run, in a Report and in
// its output. Run returns a Report; Run with check IDs runs only those checks and reports only them, after
// evaluating their prerequisites, which lets a caller verify one check again after a repair.
//
// A Finding carries the check and finding ID, the area, a Severity (ok, info, warning, error or unchecked
// with a Reason), the subject, the cause, the next step and optionally a Repair. A check that returns no
// findings is reported as one ok finding. A check that reports several findings suffixes the check ID with
// "." and a segment. A Repair is data: a sentence in plain words, the exact commands or file changes to
// display, whether it needs root, whether it is harmless enough to run without a question and the function that
// performs it. Only the command of Attach calls that function.
//
// Report.Result maps a report to an output.Collection with fixed columns (id, area, severity, subject,
// cause, next_step, reason, repair, repair_steps, repair_root), so output.Encode renders it as table,
// compact or JSON. JSON keeps the field order and is byte-identical for the same
// report. Report.HasError tells whether any finding has severity error.
//
// Attach turns a Cobra command of the application into its doctor command. The application chooses the
// name, the texts and the place in its tree. The command runs every check and writes the report to stdout in
// the format of the run (Program.Format). Finding IDs as arguments restrict the report and the repairs to
// those findings; an ID that no finding has is a usage problem that names the available ones, before any
// effect.
//
// At a terminal the command then shows the plan of the repairs on stderr (for each finding its ID, the sentence,
// the exact steps and whether root is needed), the harmless ones apart, asks one question about the others and
// runs the repairs in report order. Right before each repair it runs the check again: a finding that is gone
// needs no repair, and a repair whose sentence, steps, need for root or harmlessness differ from the plan is not
// run; a line on stderr says so and, for a changed plan, names the command that shows the current state. After each
// repair the check runs once more with Registry.Run, the result goes to stderr and the executed repair to
// CommandOptions.Applied. If a repair ran or was left out this way, the report of the state at the end goes to
// stdout. A no leaves everything it was asked about as it was. Without anything to repair it asks nothing. With
// --confirm it repairs without a question, harmless or not and without that check before each, and writes one
// report to stdout, the state after the repairs. A terminal means that standard input, output and error are
// terminals (or CommandOptions.Terminal says so), the format is table and --agent is not set; otherwise, without
// --confirm, the command only reports and changes nothing. Stdout carries only reports; the plan, notes and
// warnings go to stderr.
//
// A repair that needs root is never run without root. It is listed with the way to run it through sudo, and
// only the others are asked about.
//
// Exit code: a run whose state at the end (after repairs) has a finding of severity error exits with
// CommandOptions.ErrorExit, DefaultErrorExit (3) when zero, silently, since the report is the output. A run
// without such a finding exits with 0. A runtime failure of the command exits with 1 and a usage problem
// with 2, so the codes tell the three cases apart; the severity column of the report says which finding.
// A warning, an unchecked finding, a declined question and a repair that failed but left no error finding do
// not change the code.
//
// # Always enforced
//
// A repair that is not marked Repair.Harmless runs only after yes to the question at a terminal, or with
// --confirm. A harmless one runs without a question only at a terminal as defined above, so a script or agent
// that merely checks never changes anything. The question is asked through cobracli.Gate unless
// CommandOptions.Ask replaces it. Without --confirm only a repair that its check still reports as
// the plan showed it runs. The package exports no function that runs a repair, and a hook receives an Applied
// without any function.
//
// A repair that needs root is not run without root (Options.IsRoot). An error and a panic of a repair are
// reported as its result, never a crash, and the check runs again anyway. A failure or panic of
// CommandOptions.Applied is a warning on stderr and does not undo the repair.
//
// A check whose prerequisite has any finding that is not ok is not called and is reported as unchecked with
// the reason. A check that needs root is not called without root and is reported as unchecked.
//
// An error, a panic and an expired time limit of a check become a finding of severity error, never a crash.
// The same holds for an invalid finding (unknown severity, foreign ID, unchecked without reason, repair
// without function) and for a cancelled run, so such a run does not look clean. A zero Timeout means
// DefaultTimeout, a negative one is refused. The limit does not depend on the check function honouring its
// context: the run returns when the limit expires, and a function that ignores its context keeps running in
// the background until it returns on its own.
//
// Every text of a finding and of its repair passes through the application's redactor, then invalid UTF-8
// is replaced, before it leaves Run. The encoders make control characters visible in table and compact
// output and escape them in JSON.
//
// An invalid or duplicate check ID, an unknown prerequisite, a prerequisite registered later, a check
// without function and a negative limit are refused by Register.
//
// # Options
//
// Options.Redactor masks every finding text with the application's secret values. The default, nil, leaves
// texts unchanged.
//
// Options.IsRoot reports whether the process has root. The default, nil, means no root, so checks that need
// root are unchecked.
//
// Options.NoRootReason is the reason shown for a check that is unchecked for lack of root. The default is
// a generic sentence.
//
// CommandOptions.ErrorExit is the exit code for an error finding in the state at the end, 3 through 125.
// The default, zero, means DefaultErrorExit (3). Attach refuses any other value.
//
// CommandOptions.Applied is called with each executed repair after its check ran again. The default, nil,
// records nothing.
//
// CommandOptions.Terminal reports whether a person sees the run and can answer, for an application with its own
// terminal handling and for its tests. True lets harmless repairs run without a question. The default, nil,
// requires standard input, output and error to be terminals.
//
// CommandOptions.Ask puts the question about the repair plan and returns the answer. The default, nil, asks at
// the terminal of the process through cobracli.Gate.
package doctor
