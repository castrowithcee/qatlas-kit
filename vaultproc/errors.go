package vaultproc

import (
	"errors"
	"fmt"

	"github.com/castrowithcee/qatlas-kit/localipc"
)

var (
	// ErrNotRunning means no vault process answers: nothing listens, or the process is locking itself. It
	// is a state, not a failure: the vault is not unlocked in a process.
	ErrNotRunning = errors.New("no vault process is running")

	// ErrNotEnded means that the vault process was asked to lock, but that its end was not seen. It is followed by
	// the cause, which errors.Is and errors.As still reach.
	ErrNotEnded = errors.New("the vault process was asked to lock but has not ended yet")

	// ErrRunning means another vault process already serves the channel.
	ErrRunning = localipc.ErrRunning

	// ErrNotStarted means Run was called in a process that Start did not start, for example by hand.
	ErrNotStarted = errors.New("the vault process was not started with a handover")

	// ErrVersion means the other side speaks another protocol version, a process of another build.
	ErrVersion = errors.New("the vault process speaks another protocol version")

	// ErrUnproven means the process at the channel could not prove that it holds the vault's key. It wraps
	// localipc.ErrRefused.
	ErrUnproven = fmt.Errorf("%w: the process cannot prove that it holds the vault key", localipc.ErrRefused)

	// ErrProgramRefused means the vault process refused this program, as it refuses every program once its
	// own was replaced. It wraps localipc.ErrRefused.
	ErrProgramRefused = fmt.Errorf("%w: the vault process refused this program", localipc.ErrRefused)

	// ErrReplaced means the vault process hands, or handed, the vault over to a successor; a new connection
	// reaches it in a moment. Client calls ask again for a short while before they return it.
	ErrReplaced = errors.New("the vault process was replaced by its successor")

	// ErrHandover means a handover did not happen; the vault process locked itself. It wraps the reason.
	ErrHandover = errors.New("the vault process did not hand the vault over and locked itself")

	// ErrNoAnswer means the vault process did not answer in time after Start began it. It is followed by
	// the cause, which errors.Is and errors.As still reach.
	ErrNoAnswer = errors.New("the vault process does not answer")

	// ErrHook means a hook of Config failed or panicked; Serve returns it after the process locked and
	// overwrote what it held. It carries nothing of the hook's error. It also means that Config.OnLock could not
	// run because a long operation did not end, as OnLock tells.
	ErrHook = errors.New("a vault process hook failed")

	// ErrUnknownOperation means the vault process does not know the operation.
	ErrUnknownOperation = errors.New("the vault process does not know the operation")

	// ErrBadRequest means the vault process could not read the request.
	ErrBadRequest = errors.New("the vault process could not read the request")

	// ErrFailed means the vault process could not carry out the request; the reason stays in the process.
	ErrFailed = errors.New("the vault process could not carry out the request")

	// ErrNotBegun means a long operation did not run and will not run, so the caller may run it again. It is
	// followed by the cause, which errors.Is and errors.As still reach.
	ErrNotBegun = errors.New("the operation has not begun")

	// ErrOutcomeUnknown means a long operation began, or may have begun, and its outcome is open; the kit never
	// runs it again. It is followed by the cause, which errors.Is and errors.As still reach.
	ErrOutcomeUnknown = errors.New("the outcome of the operation is unknown")

	// ErrBusy means no slot became free for a long operation.
	ErrBusy = errors.New("the vault process has no slot free for the operation")

	// ErrTimeLimit means the time of a long operation ended.
	ErrTimeLimit = errors.New("the time of the operation ended")

	// ErrHandedOver means that a handover ended a long operation, or that the operation reached for the vault after
	// a handover moved it to the successor. A client finds it under ErrOutcomeUnknown.
	ErrHandedOver = errors.New("the vault process handed the vault over while the operation ran")

	// ErrRequestTooLarge means a request exceeds LongOperation.MaxRequest.
	ErrRequestTooLarge = errors.New("the request is too large for the operation")

	// ErrTooLarge means a message exceeds MaxMessage.
	ErrTooLarge = fmt.Errorf("a vault process message exceeds %d bytes", MaxMessage)

	// ErrNoRecipient means a client has no recipient to challenge the process with: the vault is not
	// encrypted, so it has no process.
	ErrNoRecipient = errors.New("the vault has no recipient to check the vault process with")

	// ErrNoProofLabel means a client has no proof label: it cannot check the process and sends nothing.
	ErrNoProofLabel = errors.New("the client has no proof label to check the vault process with")
)

// Error is an application's error code in an answer. A handler returns it to answer with Code; a client
// receives it. Code must match [a-z][a-z0-9-]* and must not be a code of the kit, or the answer carries the
// code of ErrFailed instead. Code is a fixed word: it never carries anything the request sent.
type Error struct{ Code string }

func (e *Error) Error() string { return "the vault process answered " + e.Code }

// causeError is kind followed by its cause. Unwrap returns the cause, as before the kinds existed, and
// errors.Is also matches kind.
type causeError struct{ kind, cause error }

func (e *causeError) Error() string        { return e.kind.Error() + ": " + e.cause.Error() }
func (e *causeError) Unwrap() error        { return e.cause }
func (e *causeError) Is(target error) bool { return target == e.kind }

// HandoverError is the error of a handover that did not happen. It wraps ErrHandover, so
// errors.Is(err, ErrHandover) holds, and Reason tells why without the text. Reason is a fixed word; the
// error carries nothing else. Every reason a client reads arrives as its own Reason.
type HandoverError struct{ Reason HandoverReason }

func (e *HandoverError) Error() string {
	detail, ok := handoverDetail(e.Reason)
	if !ok {
		return ErrHandover.Error()
	}
	return ErrHandover.Error() + ": " + detail
}

// Unwrap returns ErrHandover.
func (e *HandoverError) Unwrap() error { return ErrHandover }

// Is also matches ErrBadRequest for HandoverBadRequest and ErrNotRunning for HandoverLocked.
func (e *HandoverError) Is(target error) bool {
	switch e.Reason {
	case HandoverBadRequest:
		return target == ErrBadRequest
	case HandoverLocked:
		return target == ErrNotRunning
	}
	return false
}

// handoverDetail is the text that follows ErrHandover for the reasons a client reports.
func handoverDetail(reason HandoverReason) (string, bool) {
	switch reason {
	case HandoverBadRequest:
		return "the handover request cannot be read", true
	case HandoverLocked:
		return "it was already locking", true
	case HandoverTooLarge:
		return "a release file or the installed program is over the size limit", true
	case HandoverBusy:
		return "another handover is under way", true
	case HandoverNotVerified:
		return "it could not verify the release", true
	case HandoverRollback:
		return "a rollback always locks", true
	case HandoverOlder:
		return "the release is older than this program", true
	case HandoverProgramUnchanged:
		return "its program was not replaced", true
	case HandoverProgramMismatch:
		return "the installed program is not the one the release holds", true
	case HandoverNoSuccessor:
		return "no successor took the vault over", true
	case HandoverUnsupported:
		return "this platform or process does not hand over", true
	case HandoverAnswerUnreadable:
		return "the answer cannot be read", true
	case HandoverNotReplaced:
		return "the update did not replace the program", true
	}
	return "", false
}

// answerError turns an answer's code into the error a client returns.
func answerError(code string) error {
	switch code {
	case codeRefused:
		return ErrProgramRefused
	case codeBadRequest:
		return ErrBadRequest
	case codeTooLarge:
		return ErrTooLarge
	case codeVersion:
		return ErrVersion
	case codeLocked:
		return ErrNotRunning
	case codeChallenge:
		return ErrUnproven
	case codeReplaced:
		return ErrReplaced
	case codeUnknownOp:
		return ErrUnknownOperation
	case codeFailed:
		return ErrFailed
	case codeLongBusy:
		return ErrBusy
	case codeLongTimeLimit:
		return ErrTimeLimit
	case codeLongHandedOver:
		return ErrHandedOver
	case codeLongTooLarge:
		return ErrRequestTooLarge
	case codeHandoverBadRequest, codeHandoverLocked, codeHandoverTooLarge, codeHandoverBusy, codeOlder:
		return &HandoverError{Reason: handoverReason(code)}
	case codeUnverified:
		return &HandoverError{Reason: HandoverNotVerified}
	case codeRollback:
		return &HandoverError{Reason: HandoverRollback}
	case codeUnchanged:
		return &HandoverError{Reason: HandoverProgramUnchanged}
	case codeMismatch:
		return &HandoverError{Reason: HandoverProgramMismatch}
	case codeHandoverFailed:
		return &HandoverError{Reason: HandoverNoSuccessor}
	case codeNoHandover:
		return &HandoverError{Reason: HandoverUnsupported}
	}
	if wordPattern.MatchString(code) {
		return &Error{Code: code}
	}
	return ErrFailed
}
