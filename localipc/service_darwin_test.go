//go:build darwin

package localipc

import (
	"slices"
	"testing"

	"golang.org/x/sys/unix"
)

func TestServiceAdmissionDarwin(t *testing.T) {
	const group = 4242
	for name, tc := range map[string]struct {
		peer   Peer
		reason RefusalReason
	}{
		"root":                {Peer{UID: 0, GID: 0, Groups: []uint32{0}}, ""},
		"primary group":       {Peer{UID: 501, GID: group, Groups: []uint32{group}}, ""},
		"supplementary group": {Peer{UID: 501, GID: 20, Groups: []uint32{20, 7, group}}, ""},
		"outsider":            {Peer{UID: 501, GID: 20, Groups: []uint32{20, 7}}, RefusedOtherUser},
	} {
		err := admitPeer(tc.peer, group)
		if tc.reason == "" {
			if err != nil {
				t.Errorf("%s: admitPeer() = %v", name, err)
			}
			continue
		}
		t.Logf("case %s", name)
		requireRefusal(t, err, tc.reason)
	}
}

func TestPeerOfXucred(t *testing.T) {
	cred := &unix.Xucred{Uid: 501, Ngroups: 3}
	cred.Groups[0], cred.Groups[1], cred.Groups[2], cred.Groups[3] = 20, 12, 4242, 99
	p, err := peerOfXucred(cred, 77)
	if err != nil || p.PID != 77 || p.UID != 501 || p.GID != 20 || !slices.Equal(p.Groups, []uint32{20, 12, 4242}) {
		t.Fatalf("peerOfXucred() = %+v, %v", p, err)
	}
	for _, n := range []int16{0, -1, 17} {
		cred.Ngroups = n
		_, err := peerOfXucred(cred, 77)
		requireRefusal(t, err, RefusedUnidentified)
	}
}
