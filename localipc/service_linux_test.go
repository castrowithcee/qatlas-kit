//go:build linux

package localipc

import (
	"errors"
	"os"
	"strings"
	"syscall"
	"testing"
)

func TestServiceAdmission(t *testing.T) {
	const group = 4242
	member := func(int32, uint32, uint32) ([]uint32, error) { return []uint32{7, group}, nil }
	outsider := func(int32, uint32, uint32) ([]uint32, error) { return []uint32{7}, nil }
	unreadable := func(int32, uint32, uint32) ([]uint32, error) { return nil, errors.New("hidden") }
	for name, tc := range map[string]struct {
		cred   syscall.Ucred
		groups groupsReader
		ok     bool
		reason RefusalReason
	}{
		"root":                {syscall.Ucred{Pid: 10, Uid: 0, Gid: 0}, unreadable, true, ""},
		"primary group":       {syscall.Ucred{Pid: 10, Uid: 1000, Gid: group}, unreadable, true, ""},
		"supplementary group": {syscall.Ucred{Pid: 10, Uid: 1000, Gid: 1000}, member, true, ""},
		"outsider":            {syscall.Ucred{Pid: 10, Uid: 1000, Gid: 1000}, outsider, false, RefusedOtherUser},
		"unreadable groups":   {syscall.Ucred{Pid: 10, Uid: 1000, Gid: 1000}, unreadable, false, RefusedUnidentified},
		"unknown process":     {syscall.Ucred{Pid: 0, Uid: 1000, Gid: 1000}, member, false, RefusedUnidentified},
	} {
		err := admit(&tc.cred, group, tc.groups)
		if tc.ok {
			if err != nil {
				t.Errorf("%s: admit() = %v", name, err)
			}
			continue
		}
		t.Logf("case %s", name)
		requireRefusal(t, err, tc.reason)
	}
}

func TestStatusGroups(t *testing.T) {
	const status = "Name:\tapp\nUid:\t1000\t1001\t1001\t1001\nGid:\t50\t51\t51\t51\nGroups:\t7 51 4242 \n"
	groups, err := statusGroups(strings.NewReader(status), 1001, 51)
	if err != nil || len(groups) != 3 || groups[2] != 4242 {
		t.Fatalf("statusGroups() = %v, %v", groups, err)
	}
	for name, tc := range map[string]struct {
		status   string
		uid, gid uint32
	}{
		"reused uid":    {status, 1000, 51},
		"reused gid":    {status, 1001, 50},
		"malformed":     {"Uid:\t1 1 1 1\nGid:\t1 1 1 1\nGroups:\t7 x\n", 1, 1},
		"no group list": {"Uid:\t1 1 1 1\nGid:\t1 1 1 1\n", 1, 1},
	} {
		if _, err := statusGroups(strings.NewReader(tc.status), tc.uid, tc.gid); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if groups, err := procGroups(int32(os.Getpid()), uint32(os.Geteuid()), uint32(os.Getegid())); err != nil {
		t.Fatalf("own groups = %v, %v", groups, err)
	}
}
