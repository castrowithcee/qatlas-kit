//go:build darwin

package tcppeer

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strconv"

	"golang.org/x/sys/unix"
)

const tableName = "net.inet.tcp.pcblist_n"

// The table is an xinpgen, then for each socket a group of records, each with
// its length and kind and padded to 8 bytes, then another xinpgen. The offsets
// are those of xnu's xinpcb_n, xsocket_n and xtcpcb_n, which are packed to 4
// bytes. Records grow at their end between releases.
const (
	genSize = 24

	kindSocket = 0x001
	kindPCB    = 0x010
	kindTCP    = 0x020

	pcbRemotePort = 16
	pcbLocalPort  = 18
	pcbVersion    = 44
	pcbRemoteAddr = 48
	pcbLocalAddr  = 64
	pcbSize       = 80

	socketState = 26
	socketUID   = 64
	socketSize  = 68

	tcpState = 36
	tcpSize  = 40

	versionIPv4 = 0x1
	versionIPv6 = 0x2

	// socketNoDescriptor is SS_NOFDREF: no process has the socket open.
	socketNoDescriptor = 0x0001

	stateEstablished = 4
	stateTimeWait    = 10
)

var errLayout = fmt.Errorf("the table %s has an unknown format: %w", tableName, errors.ErrUnsupported)

type socket struct {
	local, remote netip.AddrPort
	state         uint32
	flags         uint16
	uid           uint32
}

func userID(conn *net.TCPConn, local, peer netip.AddrPort) (string, error) {
	table, err := readTable()
	if err != nil {
		return "", err
	}
	sockets, err := parseTable(table)
	if err != nil {
		return "", err
	}
	uid, err := ownerOf(sockets, local, peer)
	if err != nil {
		return "", err
	}
	if err := checkConnected(conn); err != nil {
		return "", err
	}
	return strconv.FormatUint(uint64(uid), 10), nil
}

func readTable() ([]byte, error) {
	for range lookupAttempts {
		table, err := unix.SysctlRaw(tableName)
		switch {
		case err == nil:
			return table, nil
		case errors.Is(err, unix.ENOMEM): // The table grew after its size was read.
		case errors.Is(err, unix.ENOENT), errors.Is(err, unix.EPERM), errors.Is(err, unix.EACCES):
			return nil, fmt.Errorf("the table %s cannot be read: %w: %w", tableName, err, errors.ErrUnsupported)
		default:
			return nil, unidentified("%w", err)
		}
	}
	return nil, unidentified("the socket table keeps growing")
}

// ownerOf returns the user of the socket at peer that is connected to local.
func ownerOf(sockets []socket, local, peer netip.AddrPort) (uint32, error) {
	ownListed := false
	var found *socket
	for i, s := range sockets {
		if s.local == local && s.remote == peer {
			ownListed = true
		}
		if s.local != peer || s.remote != local {
			continue
		}
		if s.state < stateEstablished || s.state >= stateTimeWait {
			return 0, unidentified("its socket is not connected")
		}
		if s.flags&socketNoDescriptor != 0 {
			return 0, unidentified("its socket is closed")
		}
		if found != nil {
			return 0, unidentified("its socket is ambiguous")
		}
		found = &sockets[i]
	}
	if !ownListed || found == nil {
		return 0, errNoSocket
	}
	return found.uid, nil
}

func parseTable(table []byte) ([]socket, error) {
	if len(table) < genSize {
		return nil, errLayout
	}
	var sockets []socket
	var s socket
	seen := uint32(0)
	for rest := table[genSize:]; ; {
		if len(rest) < 8 {
			return nil, errLayout
		}
		size := int(binary.NativeEndian.Uint32(rest))
		if size == genSize {
			if seen != 0 {
				return nil, errLayout
			}
			return sockets, nil
		}
		padded := (size + 7) &^ 7
		if size < 8 || padded > len(rest) {
			return nil, errLayout
		}
		record, kind := rest[:size], binary.NativeEndian.Uint32(rest[4:])
		rest = rest[padded:]
		if kind == kindPCB {
			if seen != 0 {
				return nil, errLayout
			}
			s = socket{}
		}
		if seen&kind != 0 || kind != kindPCB && seen&kindPCB == 0 {
			return nil, errLayout
		}
		switch kind {
		case kindPCB:
			if size < pcbSize {
				return nil, errLayout
			}
			s.local = endpoint(record, pcbLocalAddr, pcbLocalPort)
			s.remote = endpoint(record, pcbRemoteAddr, pcbRemotePort)
		case kindSocket:
			if size < socketSize {
				return nil, errLayout
			}
			s.flags = binary.NativeEndian.Uint16(record[socketState:])
			s.uid = binary.NativeEndian.Uint32(record[socketUID:])
		case kindTCP:
			if size < tcpSize {
				return nil, errLayout
			}
			s.state = binary.NativeEndian.Uint32(record[tcpState:])
		}
		seen |= kind
		if seen&(kindPCB|kindSocket|kindTCP) == kindPCB|kindSocket|kindTCP {
			sockets = append(sockets, s)
			seen = 0
		}
	}
}

// endpoint returns the zero value for a socket of neither version.
func endpoint(record []byte, addr, port int) netip.AddrPort {
	p := binary.BigEndian.Uint16(record[port:])
	switch raw := [16]byte(record[addr:]); {
	case record[pcbVersion]&versionIPv4 != 0:
		return netip.AddrPortFrom(netip.AddrFrom4([4]byte(raw[12:])), p)
	case record[pcbVersion]&versionIPv6 != 0:
		return unmap(netip.AddrPortFrom(netip.AddrFrom16(raw), p))
	}
	return netip.AddrPort{}
}
