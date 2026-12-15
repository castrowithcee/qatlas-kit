//go:build !linux && !darwin && !windows

package tcppeer

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
)

func userID(*net.TCPConn, netip.AddrPort, netip.AddrPort) (string, error) {
	return "", fmt.Errorf("the user of a TCP peer is unavailable on this platform: %w", errors.ErrUnsupported)
}
