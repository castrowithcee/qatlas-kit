package syscheck

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/doctor"
)

func groupSpec(members []string, process ...uint32) GroupSpec {
	return GroupSpec{
		Group: "ops", User: "alice",
		Database:      func(string) (uint32, []string, error) { return 4242, members, nil },
		ProcessGroups: func() ([]uint32, error) { return process, nil },
	}
}

func TestGroupMember(t *testing.T) {
	wantSeverity(t, runCheck(t, NewGroupMember(base(), groupSpec([]string{"bob", "alice"}, 100, 4242))), doctor.SeverityOK)

	f := wantSeverity(t, runCheck(t, NewGroupMember(base(), groupSpec([]string{"alice"}, 100))), doctor.SeverityWarning)
	if !strings.Contains(f.NextStep, "log in again") || f.Subject != "alice in group ops" || f.Repair != nil {
		t.Fatalf("finding = %+v", f)
	}

	f = wantSeverity(t, runCheck(t, NewGroupMember(base(), groupSpec([]string{"bob"}, 100))), doctor.SeverityError)
	if !strings.Contains(f.NextStep, "usermod -aG ops alice") || f.Repair != nil {
		t.Fatalf("finding = %+v", f)
	}

	s := groupSpec(nil)
	s.Database = func(g string) (uint32, []string, error) { return 0, nil, errNoGroup }
	wantSeverity(t, runCheck(t, NewGroupMember(base(), s)), doctor.SeverityError)
}

type errString string

func (e errString) Error() string { return string(e) }

const errNoGroup = errString("group does not exist")

func TestParseGroup(t *testing.T) {
	const db = "root:x:0:\nops:x:4242:alice,bob\nbroken:x:abc:\n"
	gid, members, err := parseGroup(strings.NewReader(db), "ops")
	if err != nil || gid != 4242 || len(members) != 2 || members[1] != "bob" {
		t.Fatalf("parseGroup = %d, %v, %v", gid, members, err)
	}
	for _, name := range []string{"missing", "broken"} {
		if _, _, err := parseGroup(strings.NewReader(db), name); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}
