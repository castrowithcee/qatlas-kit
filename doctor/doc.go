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
// report. Report.HasError tells whether any finding has severity error; choosing an exit code is left to
// the caller.
//
// # Always enforced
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
package doctor
