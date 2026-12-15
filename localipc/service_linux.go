//go:build linux

package localipc

import (
	"bufio"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
)

// groupsReader returns the supplementary groups of process pid, failing if it
// no longer runs with the effective uid and gid the kernel reported.
type groupsReader func(pid int32, uid, gid uint32) ([]uint32, error)

func admitService(conn net.Conn, gid uint32) (int, error) { return admitClient(conn, gid, procGroups) }

func admitClient(conn net.Conn, gid uint32, groupsOf groupsReader) (int, error) {
	cred, err := peerCred(conn)
	if err != nil {
		return 0, err
	}
	return int(cred.Pid), admit(cred, gid, groupsOf)
}

func admit(cred *syscall.Ucred, gid uint32, groupsOf groupsReader) error {
	if cred.Uid == 0 || cred.Gid == gid {
		return nil
	}
	if cred.Pid <= 0 {
		return refusal(RefusedUnidentified, "peer process cannot be identified")
	}
	groups, err := groupsOf(cred.Pid, cred.Uid, cred.Gid)
	if err != nil {
		return refusal(RefusedUnidentified, "peer groups cannot be read: %v", err)
	}
	if !slices.Contains(groups, gid) {
		return refusal(RefusedOtherUser, "peer is neither root nor a member of the group")
	}
	return nil
}

func peerOf(conn net.Conn) (Peer, error) {
	cred, err := peerCred(conn)
	if err != nil {
		return Peer{}, err
	}
	p := Peer{PID: int(cred.Pid), UID: cred.Uid, GID: cred.Gid}
	if cred.Pid <= 0 {
		return p, refusal(RefusedUnidentified, "peer process cannot be identified")
	}
	if p.Groups, err = procGroups(cred.Pid, cred.Uid, cred.Gid); err != nil {
		return p, refusal(RefusedUnidentified, "peer groups cannot be read: %v", err)
	}
	return p, nil
}

func procGroups(pid int32, uid, gid uint32) ([]uint32, error) {
	f, err := os.Open(filepath.Join("/proc", strconv.Itoa(int(pid)), "status"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return statusGroups(f, uid, gid)
}

// statusGroups parses /proc/<pid>/status. Matching the effective ids guards
// against a process id that was reused since the peer connected.
func statusGroups(r io.Reader, uid, gid uint32) ([]uint32, error) {
	var groups []uint32
	seen := map[string]bool{}
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		key, value, ok := strings.Cut(sc.Text(), ":")
		if !ok {
			continue
		}
		fields := strings.Fields(value)
		switch key {
		case "Uid", "Gid":
			want := uid
			if key == "Gid" {
				want = gid
			}
			if len(fields) < 2 || fields[1] != strconv.FormatUint(uint64(want), 10) {
				return nil, errors.New("the process changed since it connected")
			}
		case "Groups":
			for _, field := range fields {
				id, err := strconv.ParseUint(field, 10, 32)
				if err != nil {
					return nil, errors.New("malformed group list")
				}
				groups = append(groups, uint32(id))
			}
		default:
			continue
		}
		seen[key] = true
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if !seen["Uid"] || !seen["Gid"] || !seen["Groups"] {
		return nil, errors.New("incomplete process status")
	}
	return groups, nil
}
