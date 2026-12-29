package winacl

import (
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// bare is a list that does not tell what comes from the folder.
func bare(t *testing.T, aces ...ace) fsys.Security {
	s := state(t, false, aces...)
	s.AutoInherited = false
	return s
}

func TestMark(t *testing.T) {
	above := state(t, true, line(t, "deny", 3, 2, users), line(t, "allow", 3, 0x10000000, admins), line(t, "allow", 0xb, maskFull, creatorOwner), line(t, "allow", 2, 1, system))
	deny, full, mine := line(t, "deny", 0, 2, users), line(t, "allow", 0, maskFull, admins), line(t, "allow", 0, maskFull, me)
	own := line(t, "allow", 0, maskRead, known)
	for name, c := range map[string]struct {
		aces []ace
		want string
		shut bool
	}{
		"all":               {[]ace{deny, full, mine}, "1:10:2:" + users + " 0:10:1f01ff:" + admins + " 0:10:1f01ff:" + me, false},
		"twice":             {[]ace{full, full}, "0:10:1f01ff:" + admins + " 0:10:1f01ff:" + admins, false},
		"with one more":     {[]ace{full, own, mine}, "0:0:1200a9:" + known + " 0:10:1f01ff:" + admins + " 0:10:1f01ff:" + me, false},
		"almost":            {[]ace{full, line(t, "allow", 0, maskRead, admins)}, "0:0:1200a9:" + admins + " 0:10:1f01ff:" + admins, false},
		"none":              {[]ace{own}, "0:0:1200a9:" + known, true},
		"empty":             {nil, "", true},
		"a denial in front": {[]ace{deny, own, full}, "1:0:2:" + users + " 0:0:1200a9:" + known + " 0:0:1f01ff:" + admins, true},
	} {
		s := bare(t, c.aces...)
		got := Mark(s, above)
		if text(t, got) != c.want || got.Protected != c.shut {
			t.Errorf("%s: protected %v with\n%s, want\n%s", name, got.Protected, text(t, got), c.want)
		}
		// To see it does not write it, and a change writes what is seen.
		if same := Unseen(s, got, got); !slices.Equal(same.ACL, s.ACL) || same.Protected || same.AutoInherited {
			t.Errorf("%s: written without a change: %+v", name, same)
		}
		changed, err := Change{Add: []Entry{{SID: known, Mask: 1}}}.Of(got, nil)
		if err != nil || !Same(Unseen(s, got, changed), changed) {
			t.Errorf("%s: the change is lost: %v", name, err)
		}
	}
	marked := state(t, false, full)
	open := fsys.Security{Open: true}
	shut := bare(t, full)
	shut.Protected = true
	for _, s := range []fsys.Security{marked, open, shut, bare(t, line(t, "allow", 0x10, 1, system), full), {ACL: []byte{1}}} {
		if got := Mark(s, above); Unmarked(s) || !slices.Equal(got.ACL, s.ACL) || got.Protected != s.Protected {
			t.Errorf("%+v became %+v", s, got)
		}
	}
}

// TestRepeatedEntries has what NTFS leaves out, and a denial that stays.
func TestRepeatedEntries(t *testing.T) {
	a, b, deny := line(t, "allow", 0x10, 1, me), line(t, "allow", 0, 1, me), line(t, "deny", 0x10, 2, users)
	s := state(t, false, b, a, deny, a, deny, condition(t, 0), condition(t, 0))
	once := must[fsys.Security](t)(Stored(s))
	if want := state(t, false, b, a, deny, deny, condition(t, 0)); !slices.Equal(once.ACL, want.ACL) {
		t.Errorf("got %s", text(t, once))
	}
	if !Same(s, once) || Same(s, state(t, false, b, a, deny, condition(t, 0))) || Same(s, state(t, false, a, b, deny, deny, condition(t, 0))) {
		t.Error("the comparison is wrong")
	}
	// Two entries of a folder may come to the same for a file.
	above := state(t, true, line(t, "allow", 3, maskFull, me), line(t, "allow", 0xb, 0x10000000, creatorOwner))
	file := must[fsys.Security](t)(TakeOver(state(t, false), above))
	if want := "0:10:1f01ff:" + me; text(t, file) != want {
		t.Errorf("got %s, want %s", text(t, file), want)
	}
	whole := state(t, false, line(t, "allow", 0x10, maskFull, me), line(t, "allow", 0x10, maskFull, me))
	if got := must[fsys.Security](t)(TakeOver(whole, above)); !slices.Equal(got.ACL, whole.ACL) {
		t.Errorf("written without a need: %s", text(t, got))
	}
}

// TestCoveredEntries has a folder that gives the same rights to the same account twice, once for less.
func TestCoveredEntries(t *testing.T) {
	above := state(t, true, line(t, "allow", 3, maskRead, users), line(t, "allow", 0xb, 0xa0000000, users))
	folder := must[fsys.Security](t)(TakeOver(state(t, true), above))
	if want := "0:13:1200a9:" + users + " 0:1b:a0000000:" + users; text(t, folder) != want {
		t.Errorf("got %s, want %s", text(t, folder), want)
	}
	for _, c := range []struct {
		name         string
		wide, narrow ace
		want         bool
	}{
		{"for the folder alone", line(t, "allow", 0x13, maskRead, users), line(t, "allow", 0x10, maskRead, users), true},
		{"for files", line(t, "allow", 0x13, maskRead, users), line(t, "allow", 0x11, maskRead, users), true},
		{"not for the folder", line(t, "allow", 0x13, maskRead, users), line(t, "allow", 0x1b, maskRead, users), true},
		{"not further", line(t, "allow", 0x13, maskRead, users), line(t, "allow", 0x17, maskRead, users), true},
		{"for the folder too", line(t, "allow", 0x1b, maskRead, users), line(t, "allow", 0x10, maskRead, users), false},
		{"for folders too", line(t, "allow", 0x11, maskRead, users), line(t, "allow", 0x13, maskRead, users), false},
		{"further", line(t, "allow", 0x17, maskRead, users), line(t, "allow", 0x13, maskRead, users), false},
		{"more rights", line(t, "allow", 0x13, maskRead, users), line(t, "allow", 0x10, maskModify, users), false},
		{"another right", line(t, "allow", 0x13, maskRead, users), line(t, "allow", 0x13, 0x2, users), false},
		{"fewer rights", line(t, "allow", 0x13, maskRead, users), line(t, "allow", 0x13, 0x1, users), true},
		{"fewer rights for more", line(t, "allow", 0x10, maskRead, users), line(t, "allow", 0x13, 0x1, users), false},
		{"fewer rights denied", line(t, "deny", 0x13, maskRead, users), line(t, "deny", 0x13, 0x1, users), false},
		{"another account", line(t, "allow", 0x13, maskRead, users), line(t, "allow", 0x10, maskRead, known), false},
		{"a denial", line(t, "deny", 0x13, maskRead, users), line(t, "deny", 0x10, maskRead, users), false},
		{"an own entry", line(t, "allow", 0x13, maskRead, users), line(t, "allow", 0, maskRead, users), false},
		{"below an own entry", line(t, "allow", 3, maskRead, users), line(t, "allow", 0x10, maskRead, users), false},
	} {
		if got := Same(state(t, true, c.wide, c.narrow), state(t, true, c.wide)); got != c.want {
			t.Errorf("%s: the same is %v, want %v", c.name, got, c.want)
		}
	}
	wide, narrow := line(t, "allow", 0x13, maskRead, users), line(t, "allow", 0x10, maskRead, users)
	if Same(state(t, true, narrow, wide), state(t, true, wide)) {
		t.Error("an entry counts for one before it")
	}
}

// TestOverlappingEntries has entries of a folder that share a part. The lists are those that Windows makes.
func TestOverlappingEntries(t *testing.T) {
	fewer := state(t, true, line(t, "allow", 3, maskRead, users), line(t, "allow", 3, 0x1, users))
	narrow := state(t, true, line(t, "allow", 0xb, 0xa0000000, users), line(t, "allow", 3, maskRead, users))
	for _, c := range []struct {
		name   string
		above  fsys.Security
		folder bool
		want   string
	}{
		{"fewer rights in a folder", fewer, true, "0:13:1200a9:" + users},
		{"fewer rights in a file", fewer, false, "0:10:1200a9:" + users},
		{"less first in a folder", narrow, true, "0:10:1200a9:" + users + " 0:1b:a0000000:" + users + " 0:1b:1200a9:" + users},
		{"less first in a file", narrow, false, "0:10:1200a9:" + users},
	} {
		if got := text(t, must[fsys.Security](t)(TakeOver(state(t, c.folder), c.above))); got != c.want {
			t.Errorf("%s: got %s, want %s", c.name, got, c.want)
		}
	}
	here, whole := line(t, "allow", 0x10, maskRead, users), line(t, "allow", 0x13, maskRead, users)
	if !Same(state(t, true, here, whole), state(t, true, here, line(t, "allow", 0x1b, maskRead, users))) {
		t.Error("the folder itself counts twice")
	}
	if Same(state(t, true, here, whole), state(t, true, here)) {
		t.Error("what goes on to the rest is lost")
	}
	more := line(t, "allow", 0x13, maskModify, users)
	if Same(state(t, true, here, more), state(t, true, here, line(t, "allow", 0x1b, maskModify, users))) {
		t.Error("more rights in the folder itself are lost")
	}
}
