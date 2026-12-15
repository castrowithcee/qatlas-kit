//go:build windows

package tcppeer

import (
	"encoding/binary"
	"errors"
	"net"
	"net/netip"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procGetExtendedTcpTable = windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetExtendedTcpTable")

const (
	tcpTableOwnerModuleAll = 8

	// States of MIB_TCP_STATE in which the peer is connected. In the FIN_WAIT
	// states it has ended its sending side or closed the socket; such a row can
	// outlive its process and still hold its process ID.
	rowEstablished = 5
	rowFinWait1    = 6
	rowFinWait2    = 7
	rowCloseWait   = 8

	// sioTCPInfo is SIO_TCP_INFO; its answer is a TCP_INFO_v0 of 88 bytes that
	// starts with the TCPSTATE.
	sioTCPInfo      = 0xD8000027
	tcpInfoSize     = 88
	infoEstablished = 4
	infoTimeWait    = 10
)

// layout holds the offsets of MIB_TCPROW_OWNER_MODULE or
// MIB_TCP6ROW_OWNER_MODULE. The ports are in network byte order.
type layout struct {
	family                             uint32
	state, pid, created, size          int
	local, localPort, remote, remotePt int
	addr                               int
}

var (
	layoutIPv4 = layout{family: windows.AF_INET, addr: 4, state: 0, local: 4, localPort: 8, remote: 12, remotePt: 16,
		pid: 20, created: 24, size: 160}
	layoutIPv6 = layout{family: windows.AF_INET6, addr: 16, local: 0, localPort: 20, remote: 24, remotePt: 44,
		state: 48, pid: 52, created: 56, size: 192}
)

// rowsOffset is where the 8-byte aligned rows follow the 4-byte count.
const rowsOffset = 8

type socket struct {
	local, remote netip.AddrPort
	state         uint32
	pid           uint32
	// created is when the socket was bound, as a FILETIME.
	created int64
}

func userID(conn *net.TCPConn, local, peer netip.AddrPort) (string, error) {
	found, err := lookup(local, peer)
	if err != nil {
		return "", err
	}
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, found.pid)
	if err != nil {
		return "", unidentified("its process cannot be opened: %w", err)
	}
	defer windows.CloseHandle(process)
	if err := checkCreated(process, found.created); err != nil {
		return "", err
	}
	id, err := processUser(process)
	if err != nil {
		return "", err
	}
	// The open handle keeps the process ID from being reused from here on.
	again, err := lookup(local, peer)
	if err != nil {
		return "", err
	}
	if again.pid != found.pid || again.created != found.created {
		return "", unidentified("its process changed")
	}
	if err := checkRunning(process); err != nil {
		return "", err
	}
	if err := checkConnected(conn); err != nil {
		return "", err
	}
	return id, nil
}

// checkCreated refuses a process younger than the socket: it has the process
// ID of the one that created the socket, but is another one.
func checkCreated(process windows.Handle, socketCreated int64) error {
	var created, exited, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(process, &created, &exited, &kernel, &user); err != nil {
		return unidentified("the age of its process cannot be read: %w", err)
	}
	if int64(created.HighDateTime)<<32|int64(created.LowDateTime) > socketCreated {
		return unidentified("its process has ended")
	}
	return nil
}

// checkRunning refuses a process that has ended. Such a process can still be
// opened as long as anyone holds a handle to it.
func checkRunning(process windows.Handle) error {
	event, err := windows.WaitForSingleObject(process, 0)
	if err != nil {
		return unidentified("whether its process runs cannot be read: %w", err)
	}
	if event != uint32(windows.WAIT_TIMEOUT) {
		return unidentified("its process has ended")
	}
	return nil
}

func processUser(process windows.Handle) (string, error) {
	var token windows.Token
	if err := windows.OpenProcessToken(process, windows.TOKEN_QUERY, &token); err != nil {
		return "", unidentified("its user cannot be read: %w", err)
	}
	defer token.Close()
	user, err := token.GetTokenUser()
	if err != nil {
		return "", unidentified("its user cannot be read: %w", err)
	}
	id := user.User.Sid.String()
	if id == "" {
		return "", unidentified("its user has no SID")
	}
	return id, nil
}

// checkConnected fails once the connection has ended, from when on its
// addresses and ports may belong to another one.
func checkConnected(conn *net.TCPConn) error {
	raw, err := conn.SyscallConn()
	if err != nil {
		return unidentified("%w", err)
	}
	var version, returned uint32
	var info [tcpInfoSize / 8]uint64
	var failed error
	err = raw.Control(func(fd uintptr) {
		failed = windows.WSAIoctl(windows.Handle(fd), sioTCPInfo, (*byte)(unsafe.Pointer(&version)),
			uint32(unsafe.Sizeof(version)), (*byte)(unsafe.Pointer(&info[0])), tcpInfoSize, &returned, nil, 0)
	})
	if err := errors.Join(err, failed); err != nil {
		return unidentified("the state of the connection cannot be read: %w", err)
	}
	if state := uint32(info[0]); returned < 4 || state < infoEstablished || state >= infoTimeWait {
		return unidentified("the connection has ended")
	}
	return nil
}

func lookup(local, peer netip.AddrPort) (socket, error) {
	// An IPv4 connection of an IPv6 socket may be in either table.
	var sockets []socket
	for _, l := range []layout{layoutIPv4, layoutIPv6} {
		table, err := readTable(l.family)
		if err != nil {
			return socket{}, unidentified("the socket table cannot be read: %w", err)
		}
		found, err := parseTable(table, l)
		if err != nil {
			return socket{}, err
		}
		sockets = append(sockets, found...)
	}
	return ownerOf(sockets, local, peer)
}

// ownerOf returns the socket at peer that is connected to local.
func ownerOf(sockets []socket, local, peer netip.AddrPort) (socket, error) {
	var found *socket
	for i, s := range sockets {
		if s.local != peer || s.remote != local {
			continue
		}
		switch s.state {
		case rowEstablished, rowFinWait1, rowFinWait2, rowCloseWait:
		default:
			return socket{}, unidentified("its socket is closed or not connected")
		}
		if s.pid == 0 || s.created <= 0 {
			return socket{}, unidentified("its socket has no process")
		}
		if found != nil && *found != s {
			return socket{}, unidentified("its socket is ambiguous")
		}
		found = &sockets[i]
	}
	if found == nil {
		return socket{}, errNoSocket
	}
	return *found, nil
}

func readTable(family uint32) ([]byte, error) {
	size := uint32(64 << 10)
	for range 10 {
		// The rows hold 64-bit values, so the buffer must be aligned for them.
		buf := make([]uint64, size/8+1)
		size = uint32(len(buf) * 8)
		code, _, _ := procGetExtendedTcpTable.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0,
			uintptr(family), tcpTableOwnerModuleAll, 0)
		switch windows.Errno(code) {
		case 0:
			return unsafe.Slice((*byte)(unsafe.Pointer(&buf[0])), len(buf)*8), nil
		case windows.ERROR_INSUFFICIENT_BUFFER:
			size += size / 4 // The table may grow until the next call.
		default:
			return nil, windows.Errno(code)
		}
	}
	return nil, errors.New("it keeps growing")
}

func parseTable(table []byte, l layout) ([]socket, error) {
	if len(table) < rowsOffset {
		return nil, unidentified("the socket table is incomplete")
	}
	count := int(binary.NativeEndian.Uint32(table))
	rows := table[rowsOffset:]
	if count > len(rows)/l.size {
		return nil, unidentified("the socket table is incomplete")
	}
	sockets := make([]socket, count)
	for i := range sockets {
		row := rows[i*l.size:][:l.size]
		addr := func(at, port int) netip.AddrPort {
			ip, _ := netip.AddrFromSlice(row[at : at+l.addr])
			return unmap(netip.AddrPortFrom(ip, binary.BigEndian.Uint16(row[port:])))
		}
		sockets[i] = socket{
			local:   addr(l.local, l.localPort),
			remote:  addr(l.remote, l.remotePt),
			state:   binary.NativeEndian.Uint32(row[l.state:]),
			pid:     binary.NativeEndian.Uint32(row[l.pid:]),
			created: int64(binary.NativeEndian.Uint64(row[l.created:])),
		}
	}
	return sockets, nil
}
