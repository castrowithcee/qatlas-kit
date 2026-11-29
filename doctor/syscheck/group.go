package syscheck

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/user"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-kit/doctor"
)

// GroupSpec is the group an operator needs.
type GroupSpec struct {
	// Group is the name of the group.
	Group string
	// User is the operator. Empty means the user of this process.
	User string
	// Database returns the id and the member names of a group from the group database. Nil reads /etc/group,
	// which does not see groups that only a directory service provides.
	Database func(group string) (gid uint32, members []string, err error)
	// ProcessGroups returns the primary and supplementary group ids of this process. Nil uses the process.
	ProcessGroups func() ([]uint32, error)
}

// NewGroupMember returns the check that the operator is a member of the group. A member by the database
// whose process lacks the group is a warning that names a new login as the next step. A user who is not a
// member gets an error with the command that adds the membership; no repair is offered, because the
// membership grants access and the administrator decides on it. base supplies ID, Title, Area, Requires and
// Timeout; its Run is replaced.
func NewGroupMember(base doctor.Check, s GroupSpec) doctor.Check {
	return prepare(base, func(context.Context) ([]doctor.Finding, error) { return s.run() })
}

func (s GroupSpec) run() ([]doctor.Finding, error) {
	name := s.User
	if name == "" {
		u, err := user.Current()
		if err != nil {
			return nil, fmt.Errorf("current user unknown: %w", err)
		}
		name = u.Username
	}
	primary := ""
	if u, err := user.Lookup(name); err == nil {
		primary = u.Gid
	}
	db := s.Database
	if db == nil {
		db = etcGroup
	}
	gid, members, err := db(s.Group)
	if err != nil {
		return []doctor.Finding{{Severity: doctor.SeverityError, Subject: s.Group, Cause: "group database: " + err.Error(),
			NextStep: "Create the group the application needs."}}, nil
	}
	inDB := slices.Contains(members, name) || primary == strconv.FormatUint(uint64(gid), 10)
	groups := s.ProcessGroups
	if groups == nil {
		groups = processGroups
	}
	have, err := groups()
	if err != nil {
		return nil, fmt.Errorf("groups of the process: %w", err)
	}
	inProcess := slices.Contains(have, gid)
	subject := name + " in group " + s.Group
	add := "usermod -aG " + shell(s.Group) + " " + shell(name)
	switch {
	case inDB && inProcess:
		return nil, nil
	case inDB:
		return []doctor.Finding{{Severity: doctor.SeverityWarning, Subject: subject,
			Cause:    "the group database lists the user, but this process does not have the group yet",
			NextStep: "Log out and log in again, then run the check again."}}, nil
	default:
		return []doctor.Finding{{Severity: doctor.SeverityError, Subject: subject,
			Cause:    "the user is not a member of the group",
			NextStep: "As an administrator run `" + add + "`, then log out and log in again."}}, nil
	}
}

func processGroups() ([]uint32, error) {
	gs, err := os.Getgroups()
	if err != nil {
		return nil, err
	}
	out := []uint32{uint32(os.Getgid()), uint32(os.Getegid())}
	for _, g := range gs {
		out = append(out, uint32(g))
	}
	return out, nil
}

// etcGroup reads one entry of /etc/group: name:password:gid:member,member.
func etcGroup(group string) (uint32, []string, error) {
	f, err := os.Open("/etc/group")
	if err != nil {
		return 0, nil, err
	}
	defer f.Close()
	return parseGroup(f, group)
}

func parseGroup(r io.Reader, group string) (uint32, []string, error) {
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		f := strings.Split(sc.Text(), ":")
		if len(f) < 4 || f[0] != group {
			continue
		}
		id, err := strconv.ParseUint(f[2], 10, 32)
		if err != nil {
			return 0, nil, errors.New("entry has no numeric id")
		}
		var members []string
		if f[3] != "" {
			members = strings.Split(f[3], ",")
		}
		return uint32(id), members, nil
	}
	if err := sc.Err(); err != nil {
		return 0, nil, err
	}
	return 0, nil, fmt.Errorf("group %q does not exist", group)
}
