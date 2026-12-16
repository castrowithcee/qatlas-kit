//go:build linux || darwin || windows

package tcppeer

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"os/user"
	"runtime"
	"testing"
	"time"
)

var (
	helperDial = flag.String("tcppeer.dial", "", "connect to this address and wait for its end instead of testing")
	helperEnd  = flag.Bool("tcppeer.end", false, "end the sending side and the process right after connecting")
	helperUser = flag.Int("tcppeer.uid", 0, "user ID to connect as on Unix")
)

func TestMain(m *testing.M) {
	flag.Parse()
	if *helperDial != "" {
		if err := runHelper(*helperDial, *helperUser); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func runHelper(addr string, uid int) error {
	if err := becomeUser(uid); err != nil {
		return err
	}
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		return err
	}
	if *helperEnd {
		return conn.(*net.TCPConn).CloseWrite()
	}
	_, _ = io.Copy(io.Discard, conn)
	return conn.Close()
}

func ownUser(t *testing.T) string {
	t.Helper()
	u, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	return u.Uid
}

func listen(t *testing.T, network, addr string) *net.TCPListener {
	t.Helper()
	l, err := net.Listen(network, addr)
	if err != nil {
		t.Skipf("no listener on %s: %v", addr, err)
	}
	t.Cleanup(func() { _ = l.Close() })
	return l.(*net.TCPListener)
}

func accept(t *testing.T, l *net.TCPListener) *net.TCPConn {
	t.Helper()
	_ = l.SetDeadline(time.Now().Add(time.Minute))
	conn, err := l.AcceptTCP()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

// connect returns both ends of a connection to addr on the port of l. from is
// the client's address, or nil for any.
func connect(t *testing.T, l *net.TCPListener, addr string, from net.Addr) (client, server *net.TCPConn) {
	t.Helper()
	client, server, err := tryConnect(t, l, addr, from)
	if err != nil {
		t.Fatal(err)
	}
	return client, server
}

// tryConnect is connect for a test that handles a failure to dial itself.
func tryConnect(t *testing.T, l *net.TCPListener, addr string, from net.Addr) (client, server *net.TCPConn, err error) {
	t.Helper()
	_, port, _ := net.SplitHostPort(l.Addr().String())
	c, err := (&net.Dialer{LocalAddr: from}).Dial("tcp", net.JoinHostPort(addr, port))
	if err != nil {
		return nil, nil, err
	}
	t.Cleanup(func() { _ = c.Close() })
	return c.(*net.TCPConn), accept(t, l), nil
}

func requireError(t *testing.T, conn *net.TCPConn, want error) {
	t.Helper()
	if id, err := UserID(conn); id != "" || !errors.Is(err, want) {
		t.Fatalf("UserID() = %q, %v, want %v", id, err, want)
	}
}

func requireUser(t *testing.T, conn *net.TCPConn, want string) {
	t.Helper()
	if id, err := UserID(conn); err != nil || id != want {
		t.Fatalf("UserID() = %q, %v, want %q", id, err, want)
	}
}

func TestOwnUser(t *testing.T) {
	for _, c := range []struct{ name, network, listen, dial string }{
		{"IPv4", "tcp4", "127.0.0.1:0", "127.0.0.1"},
		{"IPv6", "tcp6", "[::1]:0", "::1"},
		{"IPv4 at an IPv6 listener", "tcp", "[::]:0", "127.0.0.1"},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, server := connect(t, listen(t, c.network, c.listen), c.dial, nil)
			requireUser(t, server, ownUser(t))
		})
	}
}

func TestClosedPeer(t *testing.T) {
	for _, addr := range []string{"127.0.0.1", "::1"} {
		t.Run(addr, func(t *testing.T) {
			client, server := connect(t, listen(t, "tcp", net.JoinHostPort(addr, "0")), addr, nil)
			_ = client.Close()
			if _, err := server.Read(make([]byte, 1)); err != io.EOF {
				t.Fatalf("Read() = %v", err)
			}
			if runtime.GOOS == "windows" { // It lists the peer like a half-closed one while its process runs.
				requireUser(t, server, ownUser(t))
				return
			}
			requireError(t, server, ErrUnidentified)
		})
	}
}

func TestHalfClosedPeer(t *testing.T) {
	client, server := connect(t, listen(t, "tcp4", "127.0.0.1:0"), "127.0.0.1", nil)
	if err := client.CloseWrite(); err != nil {
		t.Fatal(err)
	}
	if _, err := server.Read(make([]byte, 1)); err != io.EOF {
		t.Fatalf("Read() = %v", err)
	}
	requireUser(t, server, ownUser(t))
}

// A later connection under the same addresses and ports must not lend its user
// to the one that ended.
func TestReusedAddresses(t *testing.T) {
	l := listen(t, "tcp4", "127.0.0.1:0")
	const attempts = 5
	for attempt := 1; ; attempt++ {
		err := reuseAddresses(t, l)
		if err == nil {
			return
		}
		// Another process may take the port while it is free.
		if !errors.Is(err, errAddrInUse) || attempt == attempts {
			t.Fatal(err)
		}
	}
}

// reuseAddresses returns the error of dialing the second connection.
func reuseAddresses(t *testing.T, l *net.TCPListener) error {
	t.Helper()
	client, first := connect(t, l, "127.0.0.1", nil)
	from := client.LocalAddr()
	_ = client.SetLinger(0) // Close resets the connection, so the port is free at once.
	_ = client.Close()
	if _, err := first.Read(make([]byte, 1)); err == nil || err == io.EOF {
		t.Fatalf("Read() = %v, want a reset", err)
	}
	requireError(t, first, ErrUnidentified)
	_, second, err := tryConnect(t, l, "127.0.0.1", from)
	if err != nil {
		return err
	}
	if first.RemoteAddr().String() != second.RemoteAddr().String() {
		t.Fatal("the second connection has another port")
	}
	requireUser(t, second, ownUser(t))
	requireError(t, first, ErrUnidentified)
	return nil
}

func TestNotLoopback(t *testing.T) {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range addrs {
		ip, ok := a.(*net.IPNet)
		if !ok || !ip.IP.IsGlobalUnicast() || ip.IP.To4() == nil {
			continue
		}
		_, server := connect(t, listen(t, "tcp4", net.JoinHostPort(ip.IP.String(), "0")), ip.IP.String(), nil)
		requireError(t, server, ErrNotLoopback)
		return
	}
	t.Skip("this host has no address besides loopback")
}

func TestLoopbackAddr(t *testing.T) {
	for addr, want := range map[string]error{
		"127.0.0.1:1": nil, "127.9.9.9:1": nil, "[::1]:1": nil, "[::ffff:127.0.0.1]:1": nil,
		"192.0.2.1:1": ErrNotLoopback, "0.0.0.0:1": ErrNotLoopback, "[::]:1": ErrNotLoopback,
		"[2001:db8::1]:1": ErrNotLoopback, "[::ffff:192.0.2.1]:1": ErrNotLoopback,
	} {
		if _, err := loopbackAddr(net.TCPAddrFromAddrPort(netip.MustParseAddrPort(addr))); !errors.Is(err, want) {
			t.Errorf("loopbackAddr(%s) = %v, want %v", addr, err, want)
		}
	}
	if _, err := loopbackAddr(nil); !errors.Is(err, ErrUnidentified) {
		t.Errorf("loopbackAddr(nil) = %v", err)
	}
}

func TestClosedConnection(t *testing.T) {
	requireError(t, nil, ErrUnidentified)
	_, server := connect(t, listen(t, "tcp4", "127.0.0.1:0"), "127.0.0.1", nil)
	_ = server.Close()
	requireError(t, server, ErrUnidentified)
}

// requireIntegration guards tests that need administrator rights to act as
// another user.
func requireIntegration(t *testing.T) {
	t.Helper()
	if os.Getenv("TCPPEER_INTEGRATION") != "1" {
		t.Skip("set TCPPEER_INTEGRATION=1 to connect as another user")
	}
}

var (
	testLocal = netip.MustParseAddrPort("127.0.0.1:8080")
	testPeer  = netip.MustParseAddrPort("127.0.0.1:40000")
	testOther = netip.MustParseAddrPort("127.0.0.1:40001")
)
