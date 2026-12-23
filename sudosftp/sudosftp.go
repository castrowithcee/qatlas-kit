package sudosftp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"
)

// The reasons why there is no stream; test for them with errors.Is.
var (
	// ErrDeclined means that the person does not want sudo.
	ErrDeclined = errors.New("sudo declined")
	// ErrWrong means that sudo took none of the passwords.
	ErrWrong = errors.New("wrong password for sudo")
	// ErrNotAllowed means that the user may not use sudo on the host, or not for this.
	ErrNotAllowed = errors.New("sudo is not allowed")
	// ErrNoSudo means that the host has no sudo.
	ErrNoSudo = errors.New("sudo is not installed")
	// ErrNoServer means that the host has no SFTP service of OpenSSH.
	ErrNoServer = errors.New("sftp-server is not installed")
	// ErrRoot means that the user is root already, so that sudo adds nothing.
	ErrRoot = errors.New("already root")
	// ErrFailed is every other failure of sudo.
	ErrFailed = errors.New("sudo failed")
	// ErrUnsupported means that Device cannot start on this platform.
	ErrUnsupported = fmt.Errorf("sudo is unsupported on this platform: %w", errors.ErrUnsupported)
)

// Error says why sudo gave no rights.
type Error struct {
	// Kind is one of the errors above.
	Kind error
	// Detail is what sudo said last, empty where Kind says it all. It is untrusted text.
	Detail string
}

func (e *Error) Error() string {
	if e.Detail == "" {
		return e.Kind.Error()
	}
	return fmt.Sprintf("%v: %q", e.Kind, e.Detail)
}

// Unwrap returns Kind.
func (e *Error) Unwrap() error { return e.Kind }

// Question asks whether to go on with sudo.
type Question struct {
	// Password says that sudo wants one. Otherwise consent is enough.
	Password bool
	// Again says that a password was already sent and sudo asks once more.
	Again bool
}

// Asker puts q to the person and returns the password where q wants one. An error is a no. ctx ends when nobody
// needs the answer any more. The bytes returned are overwritten after use.
type Asker func(ctx context.Context, q Question) ([]byte, error)

// Starter runs a script in the POSIX shell of a host with the rights of the user and returns its input and
// output. Its error output goes to said, all of it before a Read fails. Close closes the input of the script and
// makes a pending Read return.
type Starter interface {
	Start(ctx context.Context, script string, said io.Writer) (io.ReadWriteCloser, error)
}

// Device is the Starter for this host. The script gets a session of its own, without a terminal. Where Go
// reports a platform other than Unix, such as Windows, it starts nothing and returns ErrUnsupported.
type Device struct{}

// Options configure Open; the package documentation gives the defaults.
type Options struct {
	Ask      Asker
	Starter  Starter
	Patience time.Duration
}

// Open starts the SFTP service with the rights of root and returns it once it is ready for the first packet.
// ctx bounds the start only; the caller closes the stream.
func Open(ctx context.Context, o Options) (io.ReadWriteCloser, error) {
	if o.Patience < 0 {
		return nil, fmt.Errorf("sudosftp: negative patience %v", o.Patience)
	}
	if o.Patience == 0 {
		o.Patience = time.Minute
	}
	if o.Starter == nil {
		o.Starter = Device{}
	}
	if o.Ask == nil {
		o.Ask = func(context.Context, Question) ([]byte, error) { return nil, ErrDeclined }
	}
	if ctx.Err() != nil {
		return nil, context.Cause(ctx)
	}
	l := launch{Options: o}
	return l.run(ctx)
}
