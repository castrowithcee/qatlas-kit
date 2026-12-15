//go:build darwin

package localipc

import (
	"net"
	"slices"

	"golang.org/x/sys/unix"
)

func admitService(conn net.Conn, gid uint32) (int, error) {
	p, err := peerOf(conn)
	if err != nil {
		return p.PID, err
	}
	return p.PID, admitPeer(p, gid)
}

func admitPeer(p Peer, gid uint32) error {
	if p.UID == 0 || p.GID == gid || slices.Contains(p.Groups, gid) {
		return nil
	}
	return refusal(RefusedOtherUser, "peer is neither root nor a member of the group")
}

func peerOf(conn net.Conn) (Peer, error) {
	cred, pid, err := peerXucred(conn)
	if err != nil {
		return Peer{}, err
	}
	return peerOfXucred(cred, pid)
}

// The kernel lists the effective group first.
func peerOfXucred(cred *unix.Xucred, pid int) (Peer, error) {
	if cred.Ngroups < 1 || int(cred.Ngroups) > len(cred.Groups) {
		return Peer{PID: pid}, refusal(RefusedUnidentified, "peer groups cannot be read")
	}
	groups := slices.Clone(cred.Groups[:cred.Ngroups])
	return Peer{PID: pid, UID: cred.Uid, GID: groups[0], Groups: groups}, nil
}
