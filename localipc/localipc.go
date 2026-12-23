package localipc

import (
	"context"
	"errors"
	"fmt"
	"net"
	"time"
)

// Endpoint contains names supplied by the consuming application; the package
// documentation gives where the channel lives. RuntimeDirName and SocketBase
// must each be a single path component on Unix. RuntimeRoot, when set, must be
// an absolute, existing, private directory of the user. FallbackDir must be
// absolute, and may be empty only with RuntimeRoot. FallbackDirName, when set,
// must be a single path component on Unix. On Windows, PipePrefix and
// SocketBase form the pipe name with the user's SID, and RuntimeRoot,
// FallbackDir and FallbackDirName are ignored. Running needs every field
// except SocketBase.
type Endpoint struct {
	RuntimeDirName string
	SocketBase     string
	FallbackDir    string
	// FallbackDirName names the directory under FallbackDir that holds the
	// socket when no runtime directory exists. Empty means RuntimeDirName.
	FallbackDirName string
	RuntimeRoot     string
	// RuntimeAccess selects which runtime root the Unix channel accepts. The
	// zero value is RuntimePrivate. Windows ignores it.
	RuntimeAccess RuntimeAccess
	ErrorName     string
	PipePrefix    string
}

// RuntimeAccess selects how much access an existing runtime root may allow.
// The directory that holds the socket stays private in every case.
type RuntimeAccess int

const (
	// RuntimePrivate accepts only a private runtime root: a directory of this
	// user without access for group and others.
	RuntimePrivate RuntimeAccess = iota
	// RuntimeReadable also accepts a runtime root of this user that group and
	// others may read but not write.
	RuntimeReadable
)

// ErrRunning means a listener already owns this endpoint.
var ErrRunning = errors.New("local channel is already running")

// ErrRefused means the peer or the channel's filesystem permissions failed a
// check. Such an error from this package carries a *RefusalError that names
// the reason; one without it comes from another package.
var ErrRefused = errors.New("local channel refused")

// ErrProgramReplaced means the program file this process started from was
// removed or replaced since. Such a process refuses every peer unless it
// selected CrossVersion.
var ErrProgramReplaced = errors.New("this program was removed or replaced since it started")

// ErrNotServed means that no process of this user serves the endpoint's
// channel in a way Holder accepts.
var ErrNotServed = errors.New("local channel is not served")

// ErrNoChallenge means CheckHardened was chosen without a Challenge.
var ErrNoChallenge = errors.New("a hardened server check needs a challenge")

// ErrUnsupported means the platform has no channel implementation yet.
var ErrUnsupported = fmt.Errorf("local channel is unsupported on this platform: %w", errors.ErrUnsupported)

var errHandoverUnsupported = fmt.Errorf("handing a local channel over is unsupported on this platform: %w",
	errors.ErrUnsupported)

// PathTooLongError reports a socket path that exceeds the portable Unix limit.
type PathTooLongError struct{ Path string }

func (e *PathTooLongError) Error() string {
	return fmt.Sprintf("socket path %q is %d bytes long. The maximum is %d", e.Path, len(e.Path), maxSocketPath)
}

const maxSocketPath = 103

// RefusalReason names why the local channel refused a peer or a channel.
type RefusalReason string

const (
	// RefusedOtherUser means the peer runs as another user than this package admits.
	RefusedOtherUser RefusalReason = "other-user"
	// RefusedOtherProgram means the peer runs another program than this one.
	RefusedOtherProgram RefusalReason = "other-program"
	// RefusedProgramReplaced means this process's own program file was removed
	// or replaced since it started; the error also wraps ErrProgramReplaced.
	RefusedProgramReplaced RefusalReason = "program-replaced"
	// RefusedUnidentified means the peer or the serving process could not be
	// identified or inspected.
	RefusedUnidentified RefusalReason = "unidentified"
	// RefusedOwnUnreadable means this process's own program or user could not be read.
	RefusedOwnUnreadable RefusalReason = "own-unreadable"
	// RefusedNotPrivate means a file, directory, or pipe of the channel is not
	// owned by the expected user or is not private enough.
	RefusedNotPrivate RefusalReason = "not-private"
	// RefusedOwnProcess means this process serves the channel itself.
	RefusedOwnProcess RefusalReason = "own-process"
	// RefusedServerChanged means another process serves the channel than the
	// one found a moment before.
	RefusedServerChanged RefusalReason = "server-changed"
	// RefusedVersionCheck means the check between program versions
	// (CrossVersion) failed or could not run.
	RefusedVersionCheck RefusalReason = "version-check"
	// RefusedChallenge means the application's Challenge failed or could not run.
	RefusedChallenge RefusalReason = "challenge"
	// RefusedSuccessor means a successor could not be proven to be the
	// channel's next listener.
	RefusedSuccessor RefusalReason = "successor"
)

// RefusalError is a refusal with its reason. Its text and chain are those of
// the refusal itself; it wraps ErrRefused.
type RefusalError struct {
	Reason RefusalReason
	err    error
}

func (e *RefusalError) Error() string { return e.err.Error() }

func (e *RefusalError) Unwrap() error { return e.err }

// refusal builds an ErrRefused error of the given reason. The text is
// "<ErrRefused>: <format>"; a %w operand stays in the chain.
func refusal(reason RefusalReason, format string, args ...any) error {
	return &RefusalError{Reason: reason, err: fmt.Errorf("%w: "+format, append([]any{ErrRefused}, args...)...)}
}

// PeerError is a refused peer. PID is its process id as the kernel reported
// it, or 0 if it could not be told. Err wraps ErrRefused and is a
// *RefusalError.
type PeerError struct {
	PID int
	Err error
}

func (e *PeerError) Error() string {
	if e.PID > 0 {
		return fmt.Sprintf("%v (process %d)", e.Err, e.PID)
	}
	return e.Err.Error()
}

func (e *PeerError) Unwrap() error { return e.Err }

// ServerCheck selects how a client checks the process that listens.
type ServerCheck int

const (
	// CheckProgram requires the same user and the same program file.
	CheckProgram ServerCheck = iota
	// CheckHardened is for a server that called Harden. Where Harden hides its
	// program file (Linux), the program check is replaced by the user check
	// plus the mandatory Challenge; elsewhere the program is checked as well.
	CheckHardened
)

// Challenge lets the listening process prove that it is the application's
// own server. It runs after the kernel checks and before the dial returns,
// bounded by the dial's context. It returns nil only for a peer that proved
// itself; the client must send nothing of its own before it succeeds.
type Challenge func(ctx context.Context, conn net.Conn) error

// DialOptions tune DialWith. The zero value is the strict default.
type DialOptions struct {
	Server ServerCheck
	// Challenge is required with CheckHardened and optional otherwise. It
	// runs after the CrossVersion challenge.
	Challenge Challenge
	// CrossVersion, if set, accepts a listener started from another program
	// file; see CrossVersion.
	CrossVersion *CrossVersion
}

// ListenOptions tune ListenWith. The zero value is the strict default.
type ListenOptions struct {
	// Successor listens beside the endpoint's channel, where clients do not
	// reach it until the running listener calls HandOver and AwaitHandover
	// returns. Windows does not support it.
	Successor bool
	// Earlier, valid only with Successor, is an endpoint the application used
	// before, such as one with another RuntimeDirName or SocketBase. Where a
	// listener serves Earlier and none serves the endpoint itself, the
	// successor listens at the endpoint's channel at once and places beside
	// the earlier socket what that listener moves in its handover; Accept fails
	// until AwaitHandover returns. Otherwise it listens as Successor alone
	// does. Windows does not support it.
	Earlier *Endpoint
	// Refused, if set, receives each connection Accept refuses before Accept
	// closes it, with the *PeerError. The peer is unverified: the function may
	// send one short refusal and must treat anything read as untrusted. It
	// runs under a short deadline and blocks Accept while it runs. It may close
	// the listener.
	Refused func(conn net.Conn, err error)
	// CrossVersion, if set, accepts clients started from another program
	// file; see CrossVersion. Accept runs its exchange under a short deadline
	// and blocks while it runs.
	CrossVersion *CrossVersion
}

// refusalWait bounds the Refused callback's writes and reads.
const refusalWait = time.Second

// handoverPoll is how often AwaitHandover looks for the moved socket.
const handoverPoll = 10 * time.Millisecond

// Path returns the platform's channel path without creating it.
func (e Endpoint) Path() (string, error) { return endpointPath(e) }

// Running returns the SocketBase of every channel of the application that
// currently has a private socket (Unix) or an open pipe (Windows), sorted and
// without duplicates. It validates the fields as Path does, except that
// SocketBase is not needed, and fails with ErrRefused for a runtime directory
// that is not private. It neither connects nor locks: a listed channel is not
// proven alive, and a crashed Unix process leaves its name until a Listen of
// the same name takes it over. Dial checks.
func (e Endpoint) Running() ([]string, error) { return running(e) }

// Holder returns the process id of the process of this user that serves the
// endpoint's channel, such as an earlier endpoint's; see the package
// documentation. It validates the fields as Path does and connects without
// sending or reading anything, so the process may see a connection it
// refuses. It fails with ErrNotServed when nothing serves the channel and with
// ErrRefused when the channel or its process fails a check or is this process.
func (e Endpoint) Holder(ctx context.Context) (int, error) { return holder(ctx, e) }

// EndHolder checks as Holder does, checks again just before the signal, and
// asks the verified process to end: SIGTERM on Unix, TerminateProcess with
// exit code 1 on Windows. It returns the process id it signalled and does not
// wait for the end.
func (e Endpoint) EndHolder(ctx context.Context) (int, error) { return endHolder(ctx, e) }

// Listen owns one endpoint until the returned listener is closed. Accept checks
// the user and program of every peer and closes rejected connections.
func (e Endpoint) Listen() (net.Listener, error) { return listen(e, ListenOptions{}) }

// ListenWith is Listen with options.
func (e Endpoint) ListenWith(opts ListenOptions) (net.Listener, error) { return listen(e, opts) }

// Dial connects to an endpoint and checks the user and program before returning.
func (e Endpoint) Dial(ctx context.Context) (net.Conn, error) { return e.DialWith(ctx, DialOptions{}) }

// DialWith connects to an endpoint and checks the listening process as opts
// select. A refusal is a *PeerError; the connection is closed then.
func (e Endpoint) DialWith(ctx context.Context, opts DialOptions) (net.Conn, error) {
	program, err := opts.programCheck()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", e.label(), err)
	}
	secret, err := opts.CrossVersion.secret()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", e.label(), err)
	}
	defer clear(secret)
	check := func(c net.Conn) (int, error) { return checkPeer(c, program) }
	if secret != nil {
		check = func(c net.Conn) (int, error) {
			pid, err := checkPeer(c, false)
			if err == nil {
				err = proveAsDialer(ctx, c, secret)
			}
			return pid, err
		}
	}
	conn, err := dial(ctx, e)
	if err != nil {
		return nil, err
	}
	return establish(ctx, conn, e.label(), check, opts.Challenge)
}

// HandOver moves the channel of l, a listener from Listen, to the successor
// that listens beside it: first its lock, then its socket, each atomically.
// The successor must hold its lock and own a private socket. Afterwards new
// connections reach the successor, and closing l leaves its channel alone.
func HandOver(l net.Listener) error { return handOver(l) }

// AwaitHandover waits until the running listener moved l, a listener from
// ListenWith with Successor, onto the endpoint's channel. With Earlier, it
// waits until the earlier listener moved what l placed beside its socket onto
// that socket, then removes it, and l owns the endpoint's channel. ctx bounds
// the wait; without a handover l keeps its place.
func AwaitHandover(ctx context.Context, l net.Listener) error { return awaitHandover(ctx, l) }

// ProgramReplaced returns the path this process's program had at its start and
// whether that file was removed or replaced since. An error means it cannot be
// told; callers treat that as replaced.
func ProgramReplaced() (path string, replaced bool, err error) { return programReplaced() }

func (o DialOptions) programCheck() (bool, error) {
	switch o.Server {
	case CheckProgram:
		return true, nil
	case CheckHardened:
		if o.Challenge == nil {
			return false, ErrNoChallenge
		}
		return hardenedProgramCheck, nil
	}
	return false, fmt.Errorf("unknown server check %d", o.Server)
}

// establish checks a fresh client connection and runs the challenge. It closes
// conn on any failure.
func establish(ctx context.Context, conn net.Conn, label string, check func(net.Conn) (int, error),
	challenge Challenge) (net.Conn, error) {
	pid, err := check(conn)
	if err == nil && challenge != nil {
		err = runChallenge(ctx, conn, challenge)
	}
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("%s: %w", label, &PeerError{PID: pid, Err: err})
	}
	return conn, nil
}

func runChallenge(ctx context.Context, conn net.Conn, challenge Challenge) error {
	return bounded(ctx, conn, RefusedChallenge, "the challenge failed", func() error { return challenge(ctx, conn) })
}

// bounded ties the connection's deadline to ctx so a silent peer cannot hold
// an exchange longer than the caller allows. reason classifies a refusal and
// failed names the exchange in it.
func bounded(ctx context.Context, conn net.Conn, reason RefusalReason, failed string, exchange func() error) error {
	if deadline, ok := ctx.Deadline(); ok {
		if err := conn.SetDeadline(deadline); err != nil {
			return refusal(reason, "cannot bound the challenge: %v", err)
		}
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Unix(1, 0)) })
	err := exchange()
	if !stop() && err == nil {
		err = ctx.Err()
	}
	if err != nil {
		return refusal(reason, "%s: %w", failed, err)
	}
	if err := conn.SetDeadline(time.Time{}); err != nil {
		return refusal(reason, "cannot reset the deadline: %v", err)
	}
	return nil
}

// refuse hands a refused connection to the Refused callback and closes it.
func refuse(conn net.Conn, pid int, reason error, refused func(net.Conn, error)) error {
	err := &PeerError{PID: pid, Err: reason}
	if refused != nil {
		_ = conn.SetDeadline(time.Now().Add(refusalWait))
		refused(conn, err)
	}
	_ = conn.Close()
	return err
}

func (e Endpoint) label() string {
	if e.ErrorName != "" {
		return e.ErrorName
	}
	return "local channel"
}
