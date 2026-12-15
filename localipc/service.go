package localipc

import (
	"context"
	"errors"
	"fmt"
	"net"
)

// ServiceEndpoint is the channel of a system service that runs as its own
// user and serves root or administrators and the members of one local group.
// ServiceUser and Group are names from the system's account databases; on
// Windows ServiceUser is the service's account, such as its virtual account
// NT SERVICE\<service>, and Group a local group. On Linux and macOS the socket
// is Dir/SocketBase.sock, with Dir the absolute directory the service manager
// creates for it. On Windows the channel is the named pipe \\.\pipe\<SocketBase>
// and Dir is ignored, so one description serves all three systems. Other
// platforms return an error wrapping errors.ErrUnsupported.
type ServiceEndpoint struct {
	Dir         string
	SocketBase  string
	ServiceUser string
	Group       string
	ErrorName   string
}

// Peer is the identity of the process at the other end of a connection as the
// kernel reports it. On Linux and macOS UID and GID are its effective user and
// group and Groups its groups, which may include GID; macOS reports at most 16.
// On Windows SID is the user of the client's token and GroupSIDs the enabled
// groups of that token, in string form; deny-only groups are left out. PID is
// the process id, for messages only: unlike the other fields, it may name
// another process once the peer has ended.
type Peer struct {
	PID       int
	UID       uint32
	GID       uint32
	Groups    []uint32
	SID       string
	GroupSIDs []string
}

// PeerOf returns the identity of the process at the other end of conn, a
// connection Accept of this package returned; on Linux and macOS also one Dial
// returned. A service decides with it what the peer may do. The identity is
// read from the kernel, never from data the peer sends. An identity that cannot
// be read completely is a *PeerError; where no channel exists, the error wraps
// errors.ErrUnsupported.
func PeerOf(conn net.Conn) (Peer, error) {
	p, err := peerOf(conn)
	if refused := (*RefusalError)(nil); errors.As(err, &refused) {
		return Peer{}, &PeerError{PID: p.PID, Err: err}
	}
	if err != nil {
		return Peer{}, err
	}
	return p, nil
}

var errCrossVersionService = fmt.Errorf("a service channel does not support a cross-version check: %w",
	errors.ErrUnsupported)

// Path returns the socket path or pipe name without creating it.
func (e ServiceEndpoint) Path() (string, error) { return servicePath(e) }

// Listen owns the channel until the returned listener is closed. On Linux and
// macOS Dir must belong to this process's user and to Group and give others no
// access; the socket is open to the group. On Windows the pipe belongs to
// ServiceUser, which this process must run as, and only SYSTEM,
// administrators, ServiceUser and Group may open it. Accept admits root, or on
// Windows an administrator, and processes whose primary or supplementary
// group, or on Windows an enabled group, is Group; it refuses every other peer.
func (e ServiceEndpoint) Listen() (net.Listener, error) { return listenService(e, ListenOptions{}) }

// ListenWith is Listen with options. A service channel has no successor and
// no CrossVersion check; a service is restarted by its service manager instead.
func (e ServiceEndpoint) ListenWith(opts ListenOptions) (net.Listener, error) {
	return listenService(e, opts)
}

// CheckDir applies, without opening the channel, the rule Listen applies to Dir: it must belong to ServiceUser
// and to Group and give others no access. A violation is a *RefusalError with RefusedNotPrivate, the same as
// the refusal of Listen, which runs as ServiceUser. Dir missing, or an unknown user or group, is an error.
// On Windows, where the channel has no directory, and where the service channel does not exist, the error
// wraps errors.ErrUnsupported.
func (e ServiceEndpoint) CheckDir() error { return checkServiceEndpointDir(e) }

// Dial connects to the service and requires that the listening process runs
// as ServiceUser or as this process's user, and on Linux and macOS that Dir
// and the socket belong to one of them and give others no access; on Windows
// the pipe must belong to one of them. A refusal is a *PeerError.
func (e ServiceEndpoint) Dial(ctx context.Context) (net.Conn, error) { return dialService(ctx, e) }

func (e ServiceEndpoint) label() string {
	if e.ErrorName != "" {
		return e.ErrorName
	}
	return "service channel"
}
