package fsystest

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/winacl"
)

const (
	everyone     = "S-1-1-0"
	users        = "S-1-5-32-545"
	known        = "S-1-5-11"
	anonymous    = "S-1-5-7"
	network      = "S-1-5-2"
	batch        = "S-1-5-3"
	creatorOwner = "S-1-3-0"
	genericAll   = 0x10000000
)

func (k *kit) security(path string) fsys.Security {
	k.Helper()
	s, err := k.FS.Security(k.ctx, path)
	k.ok(err)
	return s
}

// seen is the state of an entry with a mark on what comes from its folder, and that folder.
func (k *kit) seen(at string) (seen, folder fsys.Security) {
	k.Helper()
	folder = k.security(path.Dir(at))
	return winacl.Mark(k.security(at), folder), folder
}

// change returns the state before, as seen, and after.
func (k *kit) change(at string, c winacl.Change) (seen, now fsys.Security) {
	k.Helper()
	seen, folder := k.seen(at)
	now, err := c.Of(seen, &folder)
	k.ok(err)
	was := k.security(at)
	k.set(at, was, winacl.Unseen(was, seen, now))
	return seen, now
}

func (k *kit) set(at string, was, now fsys.Security) {
	k.Helper()
	err := k.FS.SetSecurity(k.ctx, at, was, now)
	k.explain(err)
	k.ok(err)
	k.has(at, now)
}

// explain says what a host made of rights that it did not keep.
func (k *kit) explain(err error) {
	k.Helper()
	var other interface {
		Rights() (want, got fsys.Security)
	}
	if errors.As(err, &other) {
		want, got := other.Rights()
		k.Errorf("wrote\n%s\nand read\n%s", Show(want), Show(got))
	}
}

func (k *kit) has(path string, want fsys.Security) {
	k.Helper()
	if got := k.security(path); !winacl.Same(got, want) {
		k.Errorf("the rights of %q are\n%s, want\n%s", path, Show(got), Show(want))
	}
}

// Show is s for a person who reads the output of a test, one entry in a line.
func Show(s fsys.Security) string {
	out := fmt.Sprintf("  owner %s, attributes %d, open %v, protected %v, marked %v, %d bytes", s.Owner, s.Attributes, s.Open, s.Protected, s.AutoInherited, len(s.ACL))
	list, err := winacl.Entries(s)
	if err != nil {
		return fmt.Sprintf("%s: %v in %x", out, err, s.ACL)
	}
	for _, e := range list {
		out += fmt.Sprintf("\n  deny %v, rights %x, scope %x, inherited %v, other %v, %s", e.Deny, e.Mask, uint8(e.Scope), e.Inherited, e.Other, e.SID)
	}
	return out
}

func checkSecurity(k *kit) {
	file := k.write("file", "x")
	if !k.FS.Can(fsys.CanSecurity) {
		_, read := k.FS.Security(k.ctx, file)
		_, who := k.FS.Identity(k.ctx)
		_, accounts := k.FS.Accounts(k.ctx, []string{everyone})
		for _, err := range []error{read, who, accounts, k.FS.SetSecurity(k.ctx, file, fsys.Security{}, fsys.Security{})} {
			k.is(err, fsys.ErrUnsupported)
		}
		return
	}
	checkAccounts(k)
	checkPassedOn(k)
	checkUnmarked(k)
	checkWindowsAttributes(k, file)
	checkSecurityLinks(k, file)

	// Off and on again leads back to the same rights, though in between only the owner may change them.
	was := k.security(file)
	seen, off := k.change(file, winacl.Change{Inherit: winacl.OffDrop})
	if !off.Protected || seen.Protected || was.Folder || was.Link || was.Owner == "" {
		k.Errorf("the file was\n%s and is\n%s", Show(was), Show(off))
	}
	k.change(file, winacl.Change{Inherit: winacl.On})
	k.has(file, seen)
	checkRepeated(k, file)

	// An entry that nobody picked stays to the last bit, whatever its rights are.
	k.change(file, winacl.Change{Add: []winacl.Entry{{SID: anonymous, Deny: true, Mask: 0x2}, {SID: users, Mask: 0x100081}}})
	before, err := winacl.Entries(k.security(file))
	k.ok(err)
	_, now := k.change(file, winacl.Change{Remove: before[:1], Add: []winacl.Entry{{SID: known, Mask: winacl.Read.Mask(false)}}})
	after, err := winacl.Entries(now)
	k.ok(err)
	if len(after) != len(before) || after[0] != before[1] || before[0].SID != anonymous || after[0].Level() != winacl.Special {
		k.Errorf("got\n%s", Show(now))
	}

	// What somebody else has changed stays.
	k.is(k.FS.SetSecurity(k.ctx, file, was, off), fsys.ErrChanged)
	k.has(file, now)
	_, err = k.FS.Security(k.ctx, k.path("none"))
	k.is(err, fsys.ErrNotExist)
	k.is(k.FS.SetSecurity(k.ctx, k.path("none"), was, off), fsys.ErrNotExist)
	ctx, cancel := context.WithCancel(k.ctx)
	cancel()
	_, err = k.FS.Security(ctx, file)
	k.is(err, context.Canceled)
	k.is(k.FS.SetSecurity(ctx, file, now, was), context.Canceled)
	_, err = k.FS.Identity(ctx)
	k.is(err, context.Canceled)
	k.has(file, now)
}

func checkAccounts(k *kit) {
	who, err := k.FS.Identity(k.ctx)
	k.ok(err)
	if _, err := winacl.SID(who.User); err != nil || len(who.Groups) == 0 {
		k.Errorf("the user is %+v", who)
	}
	const nobody = "S-1-5-21-1-1-1-4711"
	found, err := k.FS.Accounts(k.ctx, []string{who.User, nobody, "no such account " + nobody})
	k.ok(err)
	if len(found) != 3 || found[0].SID != who.User || found[0].Name == who.User || found[1] != (fsys.Account{SID: nobody, Name: nobody}) || found[2] != (fsys.Account{}) {
		k.Fatalf("found %+v", found)
	}
	again, err := k.FS.Accounts(k.ctx, []string{found[0].Name})
	if err != nil || len(again) != 1 || again[0] != found[0] {
		k.Errorf("%q is %+v, %v", found[0].Name, again, err)
	}
}

// checkRepeated has a list with every entry twice, as older versions of Windows could leave it. A host may keep each
// only once, which means the same.
func checkRepeated(k *kit, file string) {
	was := k.security(file)
	twice, err := winacl.Change{Add: []winacl.Entry{{SID: users, Mask: 0x100081}}}.Of(was, nil)
	k.ok(err)
	const header = 8
	once := twice.ACL
	twice.ACL = append(slices.Clone(once), once[header:]...)
	binary.LittleEndian.PutUint16(twice.ACL[2:], uint16(len(twice.ACL)))
	binary.LittleEndian.PutUint16(twice.ACL[4:], 2*binary.LittleEndian.Uint16(once[4:]))
	k.set(file, was, twice)
	k.change(file, winacl.Change{Add: []winacl.Entry{{SID: known, Mask: 0x100081}}})
	k.set(file, k.security(file), was)
}

// checkUnmarked has a folder that does not tell its files what they have from it.
func checkUnmarked(k *kit) {
	dir := k.path("plain")
	k.ok(k.FS.Mkdir(k.ctx, dir, 0o755))
	now, _ := k.seen(dir)
	now, err := winacl.Change{Inherit: winacl.OffCopy, Add: []winacl.Entry{{SID: users, Mask: winacl.Read.Mask(false), Scope: winacl.Everything}}}.Of(now, nil)
	k.ok(err)
	now.Protected, now.AutoInherited = false, false
	k.set(dir, k.security(dir), now)
	k.write("plain/file", "x")
	raw := k.security(dir + "/file")
	seen, _ := k.seen(dir + "/file")
	if !winacl.Unmarked(raw) || seen.Protected || !seen.AutoInherited {
		k.Errorf("the file has\n%s, seen as\n%s", Show(raw), Show(seen))
	}
	list, err := winacl.Entries(seen)
	k.ok(err)
	for _, e := range list {
		if !e.Inherited {
			k.Errorf("not from the folder: %+v in\n%s", e, Show(seen))
		}
	}
}

// checkPassedOn compares what the host gives new entries in a folder with what winacl makes of that folder.
func checkPassedOn(k *kit) {
	dir := k.path("dir")
	k.ok(k.FS.Mkdir(k.ctx, dir, 0o755))
	k.write("dir/old", "x")
	old := k.security(dir + "/old")
	_, now := k.change(dir, winacl.Change{Add: []winacl.Entry{
		{SID: users, Mask: winacl.Read.Mask(false), Scope: winacl.Everything},
		// Many drives pass this on as well. In a folder it gives what the entry above already does.
		{SID: users, Mask: 0xa0000000, Scope: winacl.Everything | winacl.NotHere},
		// The same the other way round, and an entry with a part of the rights.
		{SID: network, Mask: 0xa0000000, Scope: winacl.Everything | winacl.NotHere},
		{SID: network, Mask: winacl.Read.Mask(false), Scope: winacl.Everything},
		{SID: batch, Mask: winacl.Read.Mask(false), Scope: winacl.Everything},
		{SID: batch, Mask: 0x1, Scope: winacl.Everything},
		{SID: creatorOwner, Mask: genericAll, Scope: winacl.Everything | winacl.NotHere},
		{SID: known, Mask: 0xe0010000, Scope: winacl.Everything | winacl.NotHere},
		{SID: known, Mask: 0x4},
		{SID: anonymous, Deny: true, Mask: 0x2, Scope: winacl.Files},
		{SID: anonymous, Deny: true, Mask: 0x4, Scope: winacl.Folders | winacl.Once},
	}})
	if !now.Folder {
		k.Errorf("the folder is %+v", now)
	}
	k.has(dir+"/old", old)
	k.write("dir/new", "x")
	k.ok(k.FS.Mkdir(k.ctx, dir+"/sub", 0o755))
	k.write("dir/sub/deep", "x")
	for _, pair := range [][2]string{{dir, dir + "/new"}, {dir, dir + "/sub"}, {dir + "/sub", dir + "/sub/deep"}} {
		folder, entry := k.security(pair[0]), k.security(pair[1])
		list, err := winacl.Entries(entry)
		k.ok(err)
		if len(list) == 0 || !list[0].Inherited {
			k.Errorf("%q has %+v", pair[1], list)
		}
		bare := entry
		bare.ACL = []byte{2, 0, 8, 0, 0, 0, 0, 0}
		made, err := winacl.TakeOver(bare, folder)
		k.ok(err)
		if !winacl.Same(made, entry) {
			k.Errorf("%q has\n%s from its folder, want\n%s", pair[1], Show(entry), Show(made))
		}
	}
}

func checkWindowsAttributes(k *kit, file string) {
	const all = fsys.ReadOnly | fsys.HiddenEntry | fsys.SystemEntry
	for _, path := range []string{file, k.path("dir")} {
		was := k.security(path)
		k.change(path, winacl.Change{Set: all})
		info, listed := k.stat(path), fsys.Info{}
		for _, entry := range k.list(k.Dir) {
			if entry.Name == info.Name {
				listed = entry
			}
		}
		if info.Attributes != all || listed.Attributes != all || !info.Hidden {
			k.Errorf("got %+v and %+v", info, listed)
		}
		k.change(path, winacl.Change{Clear: all})
		if now := k.stat(path); now.Attributes != 0 || now.Hidden || now.ModTime != info.ModTime {
			k.Errorf("got %+v after %+v", now, info)
		}
		k.has(path, was)
	}
}

// checkSecurityLinks wants the rights of a link to be its own, so that a change never reaches what it leads to.
func checkSecurityLinks(k *kit, file string) {
	link := k.path("link")
	if err := k.FS.Symlink(k.ctx, file, link); errors.Is(err, fsys.ErrUnsupported) {
		return
	}
	target := k.security(file)
	was := k.security(link)
	k.change(link, winacl.Change{Add: []winacl.Entry{{SID: users, Mask: winacl.Read.Mask(false)}}})
	if !was.Link {
		k.Errorf("the link is %+v", was)
	}
	k.has(file, target)
	info, err := k.FS.Lstat(k.ctx, link)
	if err != nil || info.Mode.Type() != fs.ModeSymlink {
		k.Errorf("the link is %+v, %v", info, err)
	}
}
