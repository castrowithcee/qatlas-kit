//go:build linux

package tcppeer

import (
	"errors"
	"net"
	"net/netip"
	"strings"
	"testing"
)

const tableHeader = "  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode\n"

func TestParseAddr(t *testing.T) {
	// The kernel prints the words in host byte order; these are little-endian.
	if parsed, err := parseAddr("0100007F:1F90"); err != nil || parsed != testLocal {
		t.Skipf("this host is not little-endian: %v, %v", parsed, err)
	}
	for text, want := range map[string]string{
		"00000000000000000000000001000000:0050": "[::1]:80",
		"0000000000000000FFFF00000100007F:0050": "127.0.0.1:80",
		"B80D0120000000000000000001000000:0050": "[2001:db8::1]:80",
	} {
		if got, err := parseAddr(text); err != nil || got != netip.MustParseAddrPort(want) {
			t.Errorf("parseAddr(%s) = %v, %v, want %s", text, got, err, want)
		}
	}
	for _, text := range []string{"", "0100007F", "0100007F:", "0100007F:1F901", "01007F:1F90", "0100007G:1F90",
		"0100007F0100007F:1F90"} {
		if got, err := parseAddr(text); err == nil {
			t.Errorf("parseAddr(%q) = %v, want an error", text, got)
		}
	}
}

func TestParseTable(t *testing.T) {
	const own = "   0: 0100007F:1F90 0100007F:9C40 01 00000000:00000000 00:00000000 00000000  1000        0 11 1 x 20\n"
	const peer = "   1: 0100007F:9C40 0100007F:1F90 01 00000000:00000000 00:00000000 00000000  1001        0 12 1 x 20\n"
	const other = "   2: 0100007F:9C41 0100007F:1F90 01 00000000:00000000 00:00000000 00000000  1002        0 13 1 x 20\n"
	if a, _ := parseAddr("0100007F:1F90"); a != testLocal {
		t.Skip("this host is not little-endian")
	}
	sockets, err := parseTable(strings.NewReader(tableHeader+own+other+peer), testLocal, testPeer)
	if err != nil || len(sockets) != 2 {
		t.Fatalf("parseTable() = %v, %v", sockets, err)
	}
	if uid, err := ownerOf(sockets, testLocal, testPeer, 11); err != nil || uid != 1001 {
		t.Fatalf("ownerOf() = %d, %v", uid, err)
	}
	for name, table := range map[string]string{
		"empty":     "",
		"short row": tableHeader + own + "   1: 0100007F:9C40 0100007F:1F90 01\n",
		"no number": tableHeader + strings.Replace(peer, "1001", "root", 1),
	} {
		if sockets, err := parseTable(strings.NewReader(table), testLocal, testPeer); err == nil {
			t.Errorf("%s: parseTable() = %v, want an error", name, sockets)
		}
	}
}

func TestOwnerOfRefuses(t *testing.T) {
	const ownInode = 11
	own := socket{local: testLocal, remote: testPeer, state: 1, uid: 1000, inode: ownInode}
	peer := socket{local: testPeer, remote: testLocal, state: 1, uid: 1001, inode: 12}
	with := func(change func(*socket)) socket {
		s := peer
		change(&s)
		return s
	}
	if uid, err := ownerOf([]socket{peer, own, peer}, testLocal, testPeer, ownInode); err != nil || uid != 1001 {
		t.Fatalf("ownerOf() = %d, %v", uid, err)
	}
	for name, sockets := range map[string][]socket{
		"no peer":             {own},
		"no own socket":       {peer},
		"foreign own socket":  {peer, {local: testLocal, remote: testPeer, state: 1, inode: 99}},
		"other port":          {own, with(func(s *socket) { s.local = testOther })},
		"orphan shown as 0":   {own, with(func(s *socket) { s.uid, s.inode, s.state = 0, 0, 5 })},
		"connected, no inode": {own, with(func(s *socket) { s.uid, s.inode = 0, 0 })},
		"TIME_WAIT":           {own, with(func(s *socket) { s.uid, s.inode, s.state = 0, 0, stateTimeWait })},
		"SYN_SENT":            {own, with(func(s *socket) { s.state = stateSynSent })},
		"two users":           {own, peer, with(func(s *socket) { s.uid, s.inode = 1002, 13 })},
	} {
		if uid, err := ownerOf(sockets, testLocal, testPeer, ownInode); uid != 0 || !errors.Is(err, ErrUnidentified) {
			t.Errorf("%s: ownerOf() = %d, %v", name, uid, err)
		}
	}
}

func TestMapsAllUsers(t *testing.T) {
	for text, want := range map[string]bool{
		"         0          0 4294967295\n": true,
		"0 1000 1\n":                         false,
		"0 1000 1\n1 100000 65536\n":         false,
		"":                                   false,
	} {
		if got := mapsAllUsers(text); got != want {
			t.Errorf("mapsAllUsers(%q) = %v", text, got)
		}
	}
}

func TestSelfConnection(t *testing.T) {
	l := listen(t, "tcp4", "127.0.0.1:0")
	addr := l.Addr()
	_ = l.Close()
	conn, err := (&net.Dialer{LocalAddr: addr}).Dial("tcp4", addr.String())
	if err != nil {
		t.Skipf("the host does not connect a socket to itself: %v", err)
	}
	defer conn.Close()
	requireError(t, conn.(*net.TCPConn), ErrUnidentified)
}
