package launchd

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

const (
	dscl         = "/usr/bin/dscl"
	minAccountID = 300
	maxAccountID = 499 // IDs below 500 are system accounts that the login window does not show
	accountShell = "/usr/bin/false"
	accountHome  = "/var/empty"
)

func realName(service string) string { return service + " service account" }

// records lists the records of kind (Users or Groups) with the values of the numeric attribute attr.
func (o options) records(ctx context.Context, kind, attr string) (map[string][]int, error) {
	out, err := o.run(ctx, dscl, ".", "-list", "/"+kind, attr)
	if err != nil {
		return nil, fmt.Errorf("dscl cannot list the %s: %w", kind, err)
	}
	recs := map[string][]int{}
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		ids := []int{}
		for _, f := range fields[1:] {
			id, err := strconv.Atoi(f)
			if err != nil {
				return nil, fmt.Errorf("dscl listed the %s in an unknown format", kind)
			}
			ids = append(ids, id)
		}
		recs[fields[0]] = ids
	}
	return recs, nil
}

// attributes reads the record of name with its standard attributes.
func (o options) attributes(ctx context.Context, kind, name string) (map[string][]string, error) {
	out, err := o.run(ctx, dscl, "-plist", ".", "-read", "/"+kind+"/"+name)
	if err != nil {
		return nil, fmt.Errorf("dscl cannot read %s %s: %w", kind, name, err)
	}
	v, err := parsePlist(out)
	if err != nil {
		return nil, fmt.Errorf("dscl returned %s %s in an unknown format: %w", kind, name, err)
	}
	dict, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("dscl returned %s %s in an unknown format", kind, name)
	}
	// dscl reports the attributes it knows as standard and others, such as IsHidden, as native.
	attrs := map[string][]string{}
	for k, v := range dict {
		values, ok := stringList(v)
		if !ok {
			continue
		}
		key, standard := strings.CutPrefix(k, "dsAttrTypeStandard:")
		if !standard {
			key, _ = strings.CutPrefix(k, "dsAttrTypeNative:")
		}
		if _, dup := attrs[key]; dup {
			return nil, fmt.Errorf("dscl returned attribute %s of %s %s twice", key, kind, name)
		}
		attrs[key] = values
	}
	return attrs, nil
}

// checkAccount verifies that the user and group of service carry exactly the marks ensureAccount gives
// them, so the kit never takes over or deletes an account it did not create.
func (o options) checkAccount(ctx context.Context, service string, users, groups map[string][]int) (int, error) {
	name := account(service)
	refuse := func(reason string) (int, error) {
		return 0, fmt.Errorf("account %s exists but %s; the kit leaves it unchanged", name, reason)
	}
	uids, gids := users[name], groups[name]
	if len(uids) != 1 || len(gids) != 1 || uids[0] != gids[0] || uids[0] < minAccountID || uids[0] > maxAccountID {
		return refuse(fmt.Sprintf("its user and group do not share one ID from %d to %d", minAccountID, maxAccountID))
	}
	id := strconv.Itoa(uids[0])
	user, err := o.attributes(ctx, "Users", name)
	if err != nil {
		return 0, err
	}
	group, err := o.attributes(ctx, "Groups", name)
	if err != nil {
		return 0, err
	}
	want := map[string]string{
		"UniqueID": id, "PrimaryGroupID": id, "UserShell": accountShell, "NFSHomeDirectory": accountHome,
		"IsHidden": "1", "RealName": realName(service),
	}
	for key, value := range want {
		if !slices.Equal(user[key], []string{value}) {
			return refuse("its user has another " + key)
		}
	}
	if _, ok := user["AuthenticationAuthority"]; ok {
		return refuse("its user can sign in")
	}
	if !slices.Equal(group["PrimaryGroupID"], []string{id}) || !slices.Equal(group["RealName"], []string{realName(service)}) {
		return refuse("its group has other marks")
	}
	if len(group["GroupMembership"]) != 0 || len(group["GroupMembers"]) != 0 {
		return refuse("its group has members")
	}
	return uids[0], nil
}

// ensureAccount creates the hidden user and group of service, or keeps them if they carry the marks of the
// kit, and returns their ID.
func (o options) ensureAccount(ctx context.Context, service string) (int, error) {
	users, err := o.records(ctx, "Users", "UniqueID")
	if err != nil {
		return 0, err
	}
	groups, err := o.records(ctx, "Groups", "PrimaryGroupID")
	if err != nil {
		return 0, err
	}
	name := account(service)
	_, hasUser := users[name]
	_, hasGroup := groups[name]
	if hasUser || hasGroup {
		return o.checkAccount(ctx, service, users, groups)
	}
	id := freeID(users, groups)
	if id == 0 {
		return 0, fmt.Errorf("no ID from %d to %d is free for user and group %s", minAccountID, maxAccountID, name)
	}
	ids := strconv.Itoa(id)
	steps := []struct{ kind, key, value string }{
		{"Groups", "", ""}, {"Groups", "PrimaryGroupID", ids}, {"Groups", "RealName", realName(service)},
		{"Groups", "Password", "*"},
		{"Users", "", ""}, {"Users", "UniqueID", ids}, {"Users", "PrimaryGroupID", ids},
		{"Users", "UserShell", accountShell}, {"Users", "NFSHomeDirectory", accountHome},
		{"Users", "RealName", realName(service)}, {"Users", "Password", "*"}, {"Users", "IsHidden", "1"},
	}
	var created []string
	for _, s := range steps {
		args := []string{".", "-create", "/" + s.kind + "/" + name}
		if s.key != "" {
			args = append(args, s.key, s.value)
		} else {
			created = append(created, s.kind)
		}
		if err := o.runQuiet(ctx, dscl, args...); err != nil {
			return 0, errors.Join(fmt.Errorf("dscl cannot create %s %s: %w", s.kind, name, err), o.deleteRecords(ctx, name, created))
		}
	}
	// Reading the account back proves it carries the marks that a later Install or Remove relies on.
	users[name], groups[name] = []int{id}, []int{id}
	if _, err := o.checkAccount(ctx, service, users, groups); err != nil {
		return 0, errors.Join(err, o.deleteRecords(ctx, name, created))
	}
	return id, nil
}

// removeAccount deletes the user and group of service if they carry the marks of the kit.
func (o options) removeAccount(ctx context.Context, service string) error {
	users, err := o.records(ctx, "Users", "UniqueID")
	if err != nil {
		return err
	}
	groups, err := o.records(ctx, "Groups", "PrimaryGroupID")
	if err != nil {
		return err
	}
	name := account(service)
	_, hasUser := users[name]
	_, hasGroup := groups[name]
	if !hasUser && !hasGroup {
		return nil
	}
	if _, err := o.checkAccount(ctx, service, users, groups); err != nil {
		return err
	}
	return o.deleteRecords(ctx, name, []string{"Groups", "Users"})
}

// deleteRecords deletes the records of name of the given kinds, the user before its group.
func (o options) deleteRecords(ctx context.Context, name string, kinds []string) error {
	var errs []error
	for _, kind := range []string{"Users", "Groups"} {
		if !slices.Contains(kinds, kind) {
			continue
		}
		if err := o.runQuiet(ctx, dscl, ".", "-delete", "/"+kind+"/"+name); err != nil {
			errs = append(errs, fmt.Errorf("dscl cannot delete %s %s: %w", kind, name, err))
		}
	}
	return errors.Join(errs...)
}

// freeID returns the highest ID in the account range that no user and no group uses, or 0.
func freeID(users, groups map[string][]int) int {
	used := map[int]bool{}
	for _, recs := range []map[string][]int{users, groups} {
		for _, ids := range recs {
			for _, id := range ids {
				used[id] = true
			}
		}
	}
	for id := maxAccountID; id >= minAccountID; id-- {
		if !used[id] {
			return id
		}
	}
	return 0
}
