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
// display, whether it needs root and the function that performs it. This package never calls that function.
//
// Report.Result maps a report to an output.Collection with fixed columns (id, area, severity, subject,
// cause, next_step, reason, repair, repair_steps, repair_root), so output.Encode renders it as table,
// compact or JSON. JSON keeps the field order and is byte-identical for the same
// report. Report.HasError tells whether any finding has severity error.
//
// Attach turns a Cobra command of the application into its doctor command. The application chooses the
// name, the texts and the place in its tree. Without flags the command runs every check and writes the
// report to stdout in the format of the run (Program.Format). With --fix it repairs every finding that has
// a Repair, with --fix and finding IDs as arguments only those. The flow is: run the checks, show the plan
// on stderr (for each finding its ID, the sentence, the exact steps and whether root is needed), ask the
// confirmation gate of cobracli (--confirm for the change, --yes for the question), run each repair, run
// its check again with Registry.Run, report the result of each repair on stderr, hand each executed
// repair to CommandOptions.Applied and write the report of a full run after the repairs to stdout. An ID
// that is unknown or has no repair is a usage problem that names the available ones, before any effect.
// Arguments without --fix are a syntax error. Stdout carries only the report; the plan, notes and warnings
// go to stderr.
//
// Exit code: a run whose state at the end (after repairs) has a finding of severity error exits with
// CommandOptions.ErrorExit, DefaultErrorExit (3) when zero, silently, since the report is the output. A run
// without such a finding exits with 0. A runtime failure of the command exits with 1 and a usage problem
// with 2, so the codes tell the three cases apart; the severity column of the report says which finding.
// A warning, an unchecked finding and a repair that failed but left no error finding do not change the
// code.
//
// # Always enforced
//
// No repair runs without --confirm and an answer to the question: --yes, or yes at a terminal. The gate is
// cobracli.Gate and cannot be switched off. Without --confirm only the plan appears. Without a terminal and
// with --agent a missing --yes ends before any effect. The package exports no function that runs a repair
// other than through that gate, and a hook receives an Applied without any function.
//
// A repair that needs root is not run without root (Options.IsRoot) and is reported as not run. An error and
// a panic of a repair are reported as its result, never a crash, and the check runs again anyway. A failure
// or panic of CommandOptions.Applied is a warning on stderr and does not undo the repair.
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
package doctor
