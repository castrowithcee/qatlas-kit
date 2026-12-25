// Package cli maps errors to the exit codes and stderr diagnostics of a command-line program and checks
// the confirmation of commands that ask or change data.
//
// A Failure carries a validated code, a message and a next step for a person, optionally another one for
// an agent. WriteError prints "<program>: <code>: <message>" and the next step of the route, adds an
// optional detail as one JSON line, shows an external service's answer as a block of its own, and appends
// usage text only for syntax errors. ExitCode maps any error to success, a runtime failure or a usage
// problem.
//
// # Always enforced
//
// Every text passes the redaction hook of ErrorOptions before it is cut or escaped, and control characters
// are made visible. Nothing is written for an invalid diagnostic. An unrepresentable value and an unknown
// or repeated field are usage problems. An external service's answer is always marked untrusted and is
// redacted before it is bounded: at most 8 entries, 800 bytes per message and 200 per other field, and the
// block says "truncated" when something was cut.
//
// ConfirmRequest never reads standard input and never waits for an answer nobody can give. A question is
// asked at the terminal itself, and yes to it also confirms a data-changing request. In agent mode or
// without a terminal, an unconfirmed request becomes a failure that names the flag to repeat it with. A
// data-changing request without a question always needs Confirm. Any answer but yes, and an aborted one,
// refuses the request.
//
// # Options
//
//   - ErrorOptions.Usage: usage text written after a syntax error. Default: none is written.
//   - ErrorOptions.Route: the route of the diagnostic, human or agent. Default: RouteHuman.
//   - ErrorOptions.Redact: replaces known secrets in a text. Default: texts are used as they are.
//   - ErrorOptions.ExternalJSON: writes an external answer as one JSON line. Default: a text block.
//   - Failure.AgentNextStep: another next step for the agent route. Default: NextStep.
//   - Failure.Detail: one JSON line after the next step. Default: none.
//   - Failure.External: an external service's answer. Default: none.
//   - Confirmation.RequiresConfirm: the request changes data. In agent mode or without a terminal it needs
//     Confirm, besides Yes when it has a question that ConfirmAnswers leaves open. Default: only an ordinary
//     question is asked.
//   - Confirmation.ConfirmAnswers: Confirm answers the question too, for a command without --yes.
//     Default: only Yes answers it.
package cli
