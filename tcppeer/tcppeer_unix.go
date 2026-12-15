//go:build linux || darwin

package tcppeer

import (
	"net"

	"golang.org/x/sys/unix"
)

// control runs f on the descriptor of conn.
func control(conn *net.TCPConn, f func(fd int) error) error {
	raw, err := conn.SyscallConn()
	if err != nil {
		return unidentified("%w", err)
	}
	var failed error
	if err := raw.Control(func(fd uintptr) { failed = f(int(fd)) }); err != nil {
		return unidentified("%w", err)
	}
	if failed != nil {
		return unidentified("%w", failed)
	}
	return nil
}

// checkConnected fails once the connection has ended, from when on its
// addresses and ports may belong to another one.
func checkConnected(conn *net.TCPConn) error {
	return control(conn, func(fd int) error {
		_, err := unix.Getpeername(fd)
		return err
	})
}
