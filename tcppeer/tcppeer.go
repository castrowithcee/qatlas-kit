package tcppeer

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
)

// ErrNotLoopback means that an address of the connection is not a loopback address.
var ErrNotLoopback = errors.New("the TCP connection is not over loopback")

// ErrUnidentified means that the system does not prove the user of the peer,
// for example because the peer has already closed the connection.
var ErrUnidentified = errors.New("the user of the TCP peer cannot be identified")

// errNoSocket means that a table does not list the peer's socket.
var errNoSocket = unidentified("its socket is not listed")

// lookupAttempts allows for a table that changes while it is read and then
// misses a socket that exists.
const lookupAttempts = 3

func unidentified(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrUnidentified}, args...)...)
}

// UserID returns the user at the other end of conn, a connection a listener of
// this process accepted: the decimal user ID on Linux and macOS and the SID on
// Windows, as in os/user.User.Uid. On any error the result is empty.
func UserID(conn *net.TCPConn) (string, error) {
	if conn == nil {
		return "", unidentified("there is no connection")
	}
	local, err := loopbackAddr(conn.LocalAddr())
	if err != nil {
		return "", err
	}
	peer, err := loopbackAddr(conn.RemoteAddr())
	if err != nil {
		return "", err
	}
	if local == peer {
		return "", unidentified("the connection leads to itself")
	}
	var id string
	for range lookupAttempts {
		if id, err = userID(conn, local, peer); !errors.Is(err, errNoSocket) {
			break
		}
	}
	if err != nil {
		return "", err
	}
	return id, nil
}

func loopbackAddr(addr net.Addr) (netip.AddrPort, error) {
	tcp, ok := addr.(*net.TCPAddr)
	if !ok || tcp == nil {
		return netip.AddrPort{}, unidentified("the connection has no TCP address")
	}
	a := unmap(tcp.AddrPort())
	if !a.Addr().IsLoopback() {
		return netip.AddrPort{}, ErrNotLoopback
	}
	return a, nil
}

func unmap(a netip.AddrPort) netip.AddrPort { return netip.AddrPortFrom(a.Addr().Unmap(), a.Port()) }
