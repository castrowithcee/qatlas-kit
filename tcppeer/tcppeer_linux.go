//go:build linux

package tcppeer

import (
	"bufio"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/netip"
	"os"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// Values of the column st, from the kernel's tcp_states.h.
const (
	stateSynSent    = 0x02
	stateSynRecv    = 0x03
	stateTimeWait   = 0x06
	stateClose      = 0x07
	stateListen     = 0x0A
	stateNewSynRecv = 0x0C
)

var unconnected = []uint64{stateSynSent, stateSynRecv, stateTimeWait, stateClose, stateListen, stateNewSynRecv}

type socket struct {
	local, remote netip.AddrPort
	state         uint64
	uid           uint32
	inode         uint64
}

func userID(conn *net.TCPConn, local, peer netip.AddrPort) (string, error) {
	var own unix.Stat_t
	if err := control(conn, func(fd int) error { return unix.Fstat(fd, &own) }); err != nil {
		return "", err
	}
	// An IPv4 connection of an IPv6 socket is in the IPv6 table.
	var sockets []socket
	for _, path := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		found, err := readTable(path, local, peer)
		if errors.Is(err, fs.ErrNotExist) && path == "/proc/net/tcp6" {
			continue // IPv6 is off.
		}
		if err != nil {
			return "", unidentified("%w", err)
		}
		sockets = append(sockets, found...)
	}
	uid, err := ownerOf(sockets, local, peer, own.Ino)
	if err != nil {
		return "", err
	}
	if err := checkConnected(conn); err != nil {
		return "", err
	}
	if err := checkExpressible(uid); err != nil {
		return "", err
	}
	return strconv.FormatUint(uint64(uid), 10), nil
}

// ownerOf returns the user of the socket at peer that is connected to local.
// ownInode is the socket at local.
func ownerOf(sockets []socket, local, peer netip.AddrPort, ownInode uint64) (uint32, error) {
	own := false
	var found *socket
	for i, s := range sockets {
		switch {
		case s.local == local && s.remote == peer:
			own = own || s.inode == ownInode
		case s.local == peer && s.remote == local:
			if slices.Contains(unconnected, s.state) {
				return 0, unidentified("its socket is not connected")
			}
			// Such a row shows the user ID 0 whoever the socket belonged to.
			if s.inode == 0 {
				return 0, unidentified("its socket is closed")
			}
			if found != nil && *found != s {
				return 0, unidentified("its socket is ambiguous")
			}
			found = &sockets[i]
		}
	}
	if !own || found == nil {
		return 0, errNoSocket
	}
	return found.uid, nil
}

func readTable(path string, local, peer netip.AddrPort) ([]socket, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return parseTable(f, local, peer)
}

// parseTable returns the rows of both ends of the connection.
func parseTable(r io.Reader, local, peer netip.AddrPort) ([]socket, error) {
	var sockets []socket
	lines := bufio.NewScanner(r)
	if !lines.Scan() {
		return nil, errors.Join(errors.New("the socket table is empty"), lines.Err())
	}
	for lines.Scan() {
		s, err := parseSocket(lines.Text())
		if err != nil {
			return nil, err
		}
		if s.local == local && s.remote == peer || s.local == peer && s.remote == local {
			sockets = append(sockets, s)
		}
	}
	return sockets, lines.Err()
}

var errRow = errors.New("the socket table has an unknown format")

func parseSocket(line string) (socket, error) {
	f := strings.Fields(line)
	if len(f) < 10 {
		return socket{}, errRow
	}
	local, errLocal := parseAddr(f[1])
	remote, errRemote := parseAddr(f[2])
	state, errState := strconv.ParseUint(f[3], 16, 8)
	uid, errUID := strconv.ParseUint(f[7], 10, 32)
	inode, errInode := strconv.ParseUint(f[9], 10, 64)
	if errors.Join(errLocal, errRemote, errState, errUID, errInode) != nil {
		return socket{}, errRow
	}
	return socket{local: local, remote: remote, state: state, uid: uint32(uid), inode: inode}, nil
}

// parseAddr reads an address the kernel prints as 32-bit words in host byte
// order, followed by the port.
func parseAddr(s string) (netip.AddrPort, error) {
	host, port, ok := strings.Cut(s, ":")
	raw, err := hex.DecodeString(host)
	if !ok || err != nil || len(raw)%4 != 0 {
		return netip.AddrPort{}, errRow
	}
	for word := range slices.Chunk(raw, 4) {
		binary.NativeEndian.PutUint32(word, binary.BigEndian.Uint32(word))
	}
	addr, ok := netip.AddrFromSlice(raw)
	p, err := strconv.ParseUint(port, 16, 16)
	if !ok || err != nil {
		return netip.AddrPort{}, errRow
	}
	return unmap(netip.AddrPortFrom(addr, uint16(p))), nil
}

// checkExpressible refuses the overflow user ID, which the kernel shows for
// every user that this process's user namespace does not map.
func checkExpressible(uid uint32) error {
	overflow, err := os.ReadFile("/proc/sys/kernel/overflowuid")
	if err != nil {
		return unidentified("%w", err)
	}
	if strings.TrimSpace(string(overflow)) != strconv.FormatUint(uint64(uid), 10) {
		return nil
	}
	users, err := os.ReadFile("/proc/self/uid_map")
	if err != nil {
		return unidentified("%w", err)
	}
	if !mapsAllUsers(string(users)) {
		return unidentified("its user is unknown in this user namespace")
	}
	return nil
}

func mapsAllUsers(uidMap string) bool {
	return slices.Equal(strings.Fields(uidMap), []string{"0", "0", "4294967295"})
}
