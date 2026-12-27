// Package loopback holds what the servers of this module that are reached only from the own machine share:
// the binding of both loopback addresses and the check of the Host header.
package loopback

import (
	"errors"
	"net"
	"strconv"
	"strings"
)

var hosts = map[string]bool{"localhost": true, "127.0.0.1": true, "::1": true}

// Host reports whether a Host header names the loopback, with any port or none. Fixed names mean that a
// page reached through DNS rebinding never gets an answer.
func Host(host string) bool {
	host = strings.ToLower(host)
	if h, _, err := net.SplitHostPort(host); err == nil {
		return hosts[h]
	}
	return host == "localhost" || host == "127.0.0.1" || host == "[::1]"
}

// Listen binds 127.0.0.1 and ::1 to the same port, 0 for a free one, so localhost reaches the server
// whichever family the browser resolves it to.
func Listen(port int) ([]net.Listener, error) {
	v4addr := func(p int) string { return net.JoinHostPort("127.0.0.1", strconv.Itoa(p)) }
	probe, err := net.Listen("tcp6", "[::1]:0")
	if err != nil {
		// Without IPv6 loopback no other process can take [::1] either.
		l, err := net.Listen("tcp4", v4addr(port))
		if err != nil {
			return nil, err
		}
		return []net.Listener{l}, nil
	}
	probe.Close()
	for range 8 {
		v4, err := net.Listen("tcp4", v4addr(port))
		if err != nil {
			return nil, err
		}
		p := v4.Addr().(*net.TCPAddr).Port
		v6, err := net.Listen("tcp6", net.JoinHostPort("::1", strconv.Itoa(p)))
		if err == nil {
			return []net.Listener{v4, v6}, nil
		}
		v4.Close()
		if port != 0 {
			return nil, err
		}
	}
	return nil, errors.New("no port free on both loopback addresses")
}
