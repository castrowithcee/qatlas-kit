package winacl

import (
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

const (
	me     = "S-1-5-21-1-2-3-1000"
	admins = "S-1-5-32-544"
	system = "S-1-5-18"
	users  = "S-1-5-32-545"
	known  = "S-1-5-11"
)

func must[T any](t *testing.T) func(T, error) T {
	return func(v T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

// line is an entry for tests: "allow" or "deny", flags, mask, account.
func line(t *testing.T, kind string, flags byte, mask uint32, sid string) ace {
	a := newACE(kind == "deny", 0, mask, must[[]byte](t)(sidBytes(sid)))
	a[1] = flags
	return a
}

func state(t *testing.T, folder bool, aces ...ace) fsys.Security {
	return fsys.Security{Folder: folder, Owner: me, Group: users, ACL: must[[]byte](t)(join(aces, nil)), AutoInherited: true}
}

func text(t *testing.T, s fsys.Security) string {
	t.Helper()
	var out []string
	for _, a := range must[[]ace](t)(parse(s.ACL)) {
		out = append(out, fmt.Sprintf("%d:%x:%x:%s", a[0], a[1], a.mask(), a.account()))
	}
	return strings.Join(out, " ")
}

// condition is an entry that only counts for some, with an odd mask.
func condition(t *testing.T, flags byte) ace {
	a := line(t, "allow", flags, 0x120081, users)
	a[0] = typeAllowCondition
	a = append(a, "artx\x00\x00\x00\x00"...)
	binary.LittleEndian.PutUint16(a[2:], uint16(len(a)))
	return a
}

// strange is an entry of a type nobody knows.
func strange() ace { return ace{77, 0, 12, 0, 1, 2, 3, 4, 5, 6, 7, 8} }

func TestSID(t *testing.T) {
	for _, sid := range []string{me, admins, system, "S-1-1-0", "S-1-0x010000000000-7", "S-1-5-4294967295"} {
		raw := must[[]byte](t)(sidBytes(sid))
		if got, n := sidText(raw); got != sid || n != len(raw) {
			t.Errorf("%s became %s with %d of %d bytes", sid, got, n, len(raw))
		}
	}
	if got := must[string](t)(SID("s-1-5-18")); got != system {
		t.Errorf("got %s", got)
	}
	for _, wrong := range []string{"", "user", "S-1", "S-2-5-18", "S-1-5-x", "S-1-5-4294967296", "S-1-5" + strings.Repeat("-1", 16)} {
		if _, err := SID(wrong); !errors.Is(err, ErrSID) {
			t.Errorf("%q: %v", wrong, err)
		}
	}
}

// TestDamagedLists cuts and breaks a list in every place and wants an error or the whole list, never a part.
func TestDamagedLists(t *testing.T) {
	list := state(t, true, line(t, "deny", 0, 2, users), condition(t, 3), strange(), line(t, "allow", 0x13, maskFull, me)).ACL
	if aces := must[[]ace](t)(parse(list)); len(aces) != 4 {
		t.Fatalf("%d entries", len(aces))
	}
	for n := range len(list) {
		if _, err := parse(list[:n]); !errors.Is(err, ErrDamaged) {
			t.Errorf("%d bytes: %v", n, err)
		}
	}
	for i := range list {
		for _, b := range []byte{0, 1, 3, 0xff} {
			broken := slices.Clone(list)
			broken[i] = b
			if aces, err := parse(broken); err == nil && len(aces) != int(binary.LittleEndian.Uint16(broken[4:])) {
				t.Errorf("byte %d as %d gives %d entries", i, b, len(aces))
			}
		}
	}
	if _, err := Entries(fsys.Security{}); !errors.Is(err, ErrDamaged) {
		t.Errorf("a missing list that is not open: %v", err)
	}
	if _, err := (Change{Add: []Entry{{SID: me}}}).Of(fsys.Security{ACL: list[:20]}, nil); !errors.Is(err, ErrDamaged) {
		t.Errorf("a change of it: %v", err)
	}
}

func TestDescriptor(t *testing.T) {
	list := state(t, false, condition(t, 0), strange())
	list.Protected = true
	for name, s := range map[string]fsys.Security{"list": list, "empty": state(t, false), "open": {Owner: me, Open: true}} {
		raw := must[[]byte](t)(Descriptor(s))
		got := must[fsys.Security](t)(ParseDescriptor(raw))
		if got.Owner != s.Owner || got.Open != s.Open || got.Protected != s.Protected || got.AutoInherited != s.AutoInherited || !slices.Equal(got.ACL, s.ACL) {
			t.Errorf("%s: got %+v, want %+v", name, got, s)
		}
		for n := range len(raw) {
			if s, err := ParseDescriptor(raw[:n]); err == nil && !s.Open && len(s.ACL) != len(got.ACL) {
				t.Errorf("%s: %d bytes give %+v", name, n, s)
			}
		}
	}
	if Same(state(t, false), fsys.Security{Owner: me, Open: true}) {
		t.Error("an empty list is the same as none")
	}
}

func TestLevels(t *testing.T) {
	for mask, want := range map[uint32]Level{
		0x1f01ff: Full, 0x10000000: Full, 0x1301bf: Modify, 0xe0010000: Modify, 0x1200a9: Read, 0x120089: Read, 0xa0000000: Read,
		0x1200a8: Special, 0x100116: Special, 0: Special, Modify.Mask(true): Modify, Full.Mask(true): Full,
	} {
		if got := LevelOf(mask); got != want {
			t.Errorf("%x is %d, want %d", mask, got, want)
		}
	}
	if Read.Mask(true)&rightWait != 0 {
		t.Error("to deny reading also denies waiting")
	}
}

// TestPassedOn has the lists that Windows makes itself below the top of a drive and below a folder with creators.
func TestPassedOn(t *testing.T) {
	const name = known
	above := state(t, true, line(t, "allow", 3, maskFull, admins), line(t, "allow", 0xb, 0xe0010000, name), line(t, "allow", 0, 4, name),
		line(t, "allow", 0xb, 0x10000000, creatorOwner), line(t, "deny", 1, 2, users), line(t, "allow", 2, 6, users), line(t, "allow", 6, 1, users), line(t, "allow", 5, 1, system),
		line(t, "allow", 2, maskRead, creatorGroup))
	folder := must[fsys.Security](t)(TakeOver(state(t, true, line(t, "allow", 3, 1, me)), above))
	if got, want := text(t, folder), strings.Join([]string{
		"0:3:1:" + me, "0:13:1f01ff:" + admins, "0:10:1301bf:" + name, "0:1b:e0010000:" + name, "0:10:1f01ff:" + me, "0:1b:10000000:" + creatorOwner,
		"1:19:2:" + users, "0:12:6:" + users, "0:10:1:" + users, "0:10:1200a9:" + users, "0:1a:1200a9:" + creatorGroup,
	}, " "); got != want {
		t.Errorf("the folder has\n%s, want\n%s", got, want)
	}
	file := must[fsys.Security](t)(TakeOver(state(t, false, line(t, "allow", 0x10, 1, system)), above))
	if got, want := text(t, file), strings.Join([]string{
		"0:10:1f01ff:" + admins, "0:10:1301bf:" + name, "0:10:1f01ff:" + me, "1:10:2:" + users, "0:10:1:" + system,
	}, " "); got != want {
		t.Errorf("the file has\n%s, want\n%s", got, want)
	}
	open := fsys.Security{Open: true}
	shut := file
	shut.Protected = true
	for _, s := range [][2]fsys.Security{{file, above}, {folder, above}, {open, above}, {file, open}, {shut, state(t, true)}} {
		if got := must[fsys.Security](t)(TakeOver(s[0], s[1])); got.Open != s[0].Open || !slices.Equal(got.ACL, s[0].ACL) {
			t.Errorf("%s became %s", text(t, s[0]), text(t, got))
		}
	}
}

// TestChangeKeepsTheRest changes one entry beside others that fit no level and wants those to the last bit.
func TestChangeKeepsTheRest(t *testing.T) {
	rest := []ace{line(t, "deny", 0, 0x2, users), strange(), condition(t, 3), line(t, "allow", 3, 0x1200a8, system)}
	from := []ace{line(t, "deny", 0x13, 0x10000, system), line(t, "allow", 0x13, maskFull, admins)}
	old := line(t, "allow", 3, maskRead, known)
	s := state(t, true, slices.Concat(rest, []ace{old}, from)...)
	entries := must[[]Entry](t)(Entries(s))
	if e := entries[1]; !e.Other || e.SID != "" || e.Level() != Special || !entries[2].Other || entries[2].SID != users || !entries[5].Inherited || !entries[5].Deny {
		t.Errorf("got %+v", entries)
	}
	c := Change{Remove: []Entry{entries[4], entries[6]}, Add: []Entry{
		{SID: known, Mask: Modify.Mask(false), Scope: Everything}, {SID: me, Deny: true, Mask: Read.Mask(true), Scope: Folders},
	}}
	got := must[fsys.Security](t)(c.Of(s, nil))
	want := state(t, true, rest[0], line(t, "deny", 2, 0x200a9, me), rest[1], rest[2], rest[3], line(t, "allow", 3, maskModify, known), from[0], from[1])
	if !slices.Equal(got.ACL, want.ACL) {
		t.Errorf("got\n%s, want\n%s", text(t, got), text(t, want))
	}
	if again := must[fsys.Security](t)(c.Of(got, nil)); !slices.Equal(again.ACL, got.ACL) {
		t.Errorf("a second time gives\n%s", text(t, again))
	}
	if !c.PassesOn() || (Change{Add: []Entry{{SID: me}}}).PassesOn() || (Change{Set: fsys.ReadOnly, Owner: me}).List() {
		t.Error("what the change is about is wrong")
	}
}

func TestInheritance(t *testing.T) {
	above := state(t, true, line(t, "deny", 3, 2, users), line(t, "allow", 3, maskFull, admins))
	s := must[fsys.Security](t)(TakeOver(state(t, false, line(t, "allow", 0, maskRead, me)), above))
	off := must[fsys.Security](t)(Change{Inherit: OffCopy}.Of(s, nil))
	if got, want := text(t, off), "1:0:2:"+users+" 0:0:1200a9:"+me+" 0:0:1f01ff:"+admins; got != want || !off.Protected {
		t.Errorf("a copy is %s, want %s", got, want)
	}
	if again := must[fsys.Security](t)(Change{Inherit: OffDrop}.Of(off, nil)); !Same(again, off) {
		t.Errorf("off a second time gives %s", text(t, again))
	}
	drop := must[fsys.Security](t)(Change{Inherit: OffDrop}.Of(s, nil))
	if got, want := text(t, drop), "0:0:1200a9:"+me; got != want || !drop.Protected {
		t.Errorf("without a copy it is %s, want %s", got, want)
	}
	if on := must[fsys.Security](t)(Change{Inherit: On}.Of(drop, &above)); !Same(on, s) {
		t.Errorf("on again gives %s, want %s", text(t, on), text(t, s))
	}
	if _, err := (Change{Inherit: On}).Of(drop, nil); err == nil {
		t.Error("it took something over from nowhere")
	}
}

// TestNoList keeps an entry without a list open to all when it gets its first entry.
func TestNoList(t *testing.T) {
	s := fsys.Security{Folder: true, Owner: system, Open: true}
	if got := must[fsys.Security](t)(Change{Remove: []Entry{{SID: me}}, Inherit: OffDrop}.Of(s, nil)); !got.Open {
		t.Errorf("got %+v", got)
	}
	got := must[fsys.Security](t)(Change{Add: []Entry{{SID: me, Mask: maskRead, Scope: Everything}}}.Of(s, nil))
	if want := "0:0:1f01ff:S-1-1-0 0:3:1200a9:" + me; got.Open || text(t, got) != want {
		t.Errorf("got %s, want %s", text(t, got), want)
	}
	all := must[[]Entry](t)(Entries(got))
	empty := must[fsys.Security](t)(Change{Remove: all}.Of(got, nil))
	if empty.Open || text(t, empty) != "" || Access(fsys.Identity{User: me}, empty) != 0 {
		t.Errorf("without entries it is %+v", empty)
	}
}

func TestBelow(t *testing.T) {
	above := state(t, true, line(t, "allow", 3, maskRead, users))
	entry := Entry{SID: users, Mask: maskRead, Scope: Everything}
	old := must[[]Entry](t)(Entries(state(t, true, line(t, "allow", 3, 1, known))))
	c := Change{Add: []Entry{entry}, Remove: old, Inherit: OffDrop, Set: fsys.HiddenEntry}
	file := must[fsys.Security](t)(TakeOver(state(t, false, line(t, "allow", 0, 1, known)), above))
	got := must[fsys.Security](t)(c.Below(file, &above))
	if want := "0:10:1200a9:" + users; text(t, got) != want || got.Protected || got.Attributes != fsys.HiddenEntry {
		t.Errorf("got %+v with %s, want %s", got, text(t, got), want)
	}
	file.Protected, file.ACL = true, state(t, false).ACL
	if got, want := text(t, must[fsys.Security](t)(c.Below(file, &above))), "0:0:1200a9:"+users; got != want {
		t.Errorf("one that takes nothing over has %s, want %s", got, want)
	}
	only := Change{Add: []Entry{{SID: me, Mask: 1, Scope: Folders | NotHere}}}
	if got := text(t, must[fsys.Security](t)(only.Below(file, nil))); got != "" {
		t.Errorf("a file got an entry for folders: %s", got)
	}
}

func TestAccess(t *testing.T) {
	who := fsys.Identity{User: me, Groups: []fsys.IdentityGroup{{SID: users}, {SID: admins, DenyOnly: true}}}
	for _, c := range []struct {
		name  string
		owner string
		aces  []ace
		want  uint32
	}{
		{"nothing", system, nil, 0},
		{"the owner", me, nil, 0x60000},
		{"the owner without", me, []ace{line(t, "allow", 0, 0x20000, ownerRights)}, 0x20000},
		{"a group", system, []ace{line(t, "allow", 0, 0x80000000, users), line(t, "allow", 0, maskFull, admins), line(t, "allow", 0xb, maskFull, users)}, maskReadOnly},
		{"a denial first", system, []ace{line(t, "deny", 0, 2, users), line(t, "allow", 0, 7, everyone)}, 5},
		{"a denial last", system, []ace{line(t, "allow", 0, 7, me), line(t, "deny", 0, 2, users)}, 7},
		{"a denial for administrators", system, []ace{line(t, "deny", 0, 2, admins), line(t, "allow", 0, 7, me)}, 5},
		{"a condition", system, []ace{condition(t, 0)}, 0},
	} {
		s := state(t, false, c.aces...)
		s.Owner = c.owner
		if got := Access(who, s); got != c.want {
			t.Errorf("%s: %x, want %x", c.name, got, c.want)
		}
	}
	if Access(who, fsys.Security{Open: true}) != maskFull {
		t.Error("an entry without a list is not open")
	}
	for _, c := range []struct {
		before, after uint32
		want          bool
	}{{maskFull, maskFull, false}, {maskFull, maskModify, true}, {maskModify, maskRead, true}, {maskRead, 0x60000, true}, {0x60000, 0x60000, false}, {0, maskFull, false}, {maskRead, maskReadOnly, false}} {
		if got := Loses(c.before, c.after); got != c.want {
			t.Errorf("%x to %x: %v", c.before, c.after, got)
		}
	}
}

func TestTooLong(t *testing.T) {
	s := state(t, false)
	var add []Entry
	for i := range 4000 {
		add = append(add, Entry{SID: fmt.Sprintf("S-1-5-21-%d", i), Mask: 1})
	}
	if _, err := (Change{Add: add}).Of(s, nil); !errors.Is(err, ErrTooLong) {
		t.Errorf("got %v", err)
	}
}
