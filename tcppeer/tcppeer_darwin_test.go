//go:build darwin

package tcppeer

import (
	"encoding/binary"
	"errors"
	"net/netip"
	"slices"
	"testing"
)

func testRecord(size int, kind uint32) []byte {
	r := make([]byte, (size+7)&^7)
	binary.NativeEndian.PutUint32(r, uint32(size))
	binary.NativeEndian.PutUint32(r[4:], kind)
	return r
}

func testGen() []byte {
	gen := make([]byte, genSize)
	binary.NativeEndian.PutUint32(gen, genSize)
	return gen
}

func testPCB(s socket) []byte {
	r := testRecord(104, kindPCB)
	put := func(a netip.AddrPort, addr, port int) {
		binary.BigEndian.PutUint16(r[port:], a.Port())
		if a.Addr().Is4() {
			r[pcbVersion] = versionIPv4
			copy(r[addr+12:], a.Addr().AsSlice())
			return
		}
		r[pcbVersion] = versionIPv6
		copy(r[addr:], a.Addr().AsSlice())
	}
	put(s.local, pcbLocalAddr, pcbLocalPort)
	put(s.remote, pcbRemoteAddr, pcbRemotePort)
	return r
}

func testGroup(s socket) []byte {
	so := testRecord(76, kindSocket)
	binary.NativeEndian.PutUint16(so[socketState:], s.flags)
	binary.NativeEndian.PutUint32(so[socketUID:], s.uid)
	tcp := testRecord(204, kindTCP)
	binary.NativeEndian.PutUint32(tcp[tcpState:], s.state)
	return slices.Concat(testPCB(s), so, testRecord(32, 0x002), testRecord(32, 0x004), tcp)
}

func TestParseTable(t *testing.T) {
	want := []socket{
		{local: testLocal, remote: testPeer, state: 4, flags: 2, uid: 501},
		{local: netip.MustParseAddrPort("[::1]:80"), remote: netip.MustParseAddrPort("[::1]:81"), state: 5, uid: 502},
	}
	table := slices.Concat(testGen(), testGroup(want[0]), testGroup(want[1]), testGen())
	got, err := parseTable(table)
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("parseTable() = %v, %v, want %v", got, err, want)
	}
	for name, table := range map[string][]byte{
		"empty":            nil,
		"no end":           table[:len(table)-genSize],
		"cut":              table[:len(table)-genSize-8],
		"socket before":    slices.Concat(testGen(), testRecord(76, kindSocket), testGen()),
		"incomplete group": slices.Concat(testGen(), testPCB(want[0]), testGen()),
		"two PCBs":         slices.Concat(testGen(), testPCB(want[0]), testGroup(want[0]), testGen()),
		"short PCB":        slices.Concat(testGen(), testRecord(64, kindPCB), testGen()),
		"short socket":     slices.Concat(testGen(), testPCB(want[0]), testRecord(40, kindSocket), testGen()),
		"zero length":      slices.Concat(testGen(), make([]byte, 64)),
	} {
		if got, err := parseTable(table); got != nil || !errors.Is(err, errors.ErrUnsupported) {
			t.Errorf("%s: parseTable() = %v, %v", name, got, err)
		}
	}
}

func TestOwnerOfRefuses(t *testing.T) {
	own := socket{local: testLocal, remote: testPeer, state: stateEstablished, uid: 501}
	peer := socket{local: testPeer, remote: testLocal, state: stateEstablished, uid: 502}
	with := func(change func(*socket)) socket {
		s := peer
		change(&s)
		return s
	}
	if uid, err := ownerOf([]socket{peer, own}, testLocal, testPeer); err != nil || uid != 502 {
		t.Fatalf("ownerOf() = %d, %v", uid, err)
	}
	for name, sockets := range map[string][]socket{
		"no peer":       {own},
		"no own socket": {peer},
		"other port":    {own, with(func(s *socket) { s.local = testOther })},
		"no descriptor": {own, with(func(s *socket) { s.flags = socketNoDescriptor })},
		"TIME_WAIT":     {own, with(func(s *socket) { s.state = stateTimeWait })},
		"SYN_SENT":      {own, with(func(s *socket) { s.state = 2 })},
		"two sockets":   {own, peer, peer},
	} {
		if uid, err := ownerOf(sockets, testLocal, testPeer); uid != 0 || !errors.Is(err, ErrUnidentified) {
			t.Errorf("%s: ownerOf() = %d, %v", name, uid, err)
		}
	}
}
