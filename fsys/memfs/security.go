package memfs

import (
	"bytes"
	"context"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/winacl"
)

// The accounts a host with Windows has.
const (
	// User owns every new entry.
	User          = "S-1-5-21-1-2-3-1000"
	Other         = "S-1-5-21-1-2-3-1001"
	Administrator = "S-1-5-32-544"
	System        = "S-1-5-18"
	Users         = "S-1-5-32-545"
	Everyone      = "S-1-1-0"
)

var accounts = []fsys.Account{{SID: User, Name: `HOST\user`}, {SID: Other, Name: `HOST\other`}, {SID: Administrator, Name: `BUILTIN\Administrators`},
	{SID: System, Name: `NT AUTHORITY\SYSTEM`}, {SID: Users, Name: `BUILTIN\Users`}, {SID: Everyone, Name: "Everyone"}}

// topSecurity is what the root passes on: everything for the user and the system, as in a home directory.
func topSecurity() fsys.Security {
	s := fsys.Security{Folder: true, Owner: System, Group: System, ACL: []byte{2, 0, 8, 0, 0, 0, 0, 0}, Protected: true, AutoInherited: true}
	var add []winacl.Entry
	for _, sid := range []string{System, Administrator, User} {
		add = append(add, winacl.Entry{SID: sid, Mask: winacl.Full.Mask(false), Scope: winacl.Everything})
	}
	s, err := winacl.Change{Add: add}.Of(s, nil)
	if err != nil {
		panic(err)
	}
	return s
}

// secure gives n the rights a new entry in dir gets.
func (n *node) secure(dir *node) {
	s := fsys.Security{Folder: n.mode.IsDir(), Owner: User, Group: User, ACL: []byte{2, 0, 8, 0, 0, 0, 0, 0}, AutoInherited: true}
	above := dir.rights()
	s, err := winacl.TakeOver(s, above)
	if err == nil && !above.AutoInherited {
		// Windows tells only in a folder that does so itself what comes from there.
		s, err = winacl.Change{Inherit: winacl.OffCopy}.Of(s, nil)
		s.Protected, s.AutoInherited = false, false
	}
	if err == nil {
		n.security = &s
	}
}

// rights are those of n. An entry that nobody has asked about yet has those of the root.
func (n *node) rights() fsys.Security {
	if n.security == nil {
		s := topSecurity()
		if !n.mode.IsDir() {
			s, _ = winacl.TakeOver(fsys.Security{Owner: User, Group: User, ACL: []byte{2, 0, 8, 0, 0, 0, 0, 0}, AutoInherited: true}, s)
		}
		n.security = &s
	}
	s := *n.security
	s.Link, s.ACL = n.target != "", slices.Clone(s.ACL)
	if !n.mode.IsDir() {
		if s.Attributes &^= fsys.ReadOnly; n.mode&mayWrite == 0 {
			s.Attributes |= fsys.ReadOnly
		}
	}
	return s
}

func (f *FS) Security(ctx context.Context, name string) (s fsys.Security, err error) {
	err = f.call(ctx, fsys.OpSecurity, name, func() error {
		if !f.Can(fsys.CanSecurity) {
			return fsys.ErrUnsupported
		}
		n, err := f.find(name, false)
		if err == nil {
			s = n.rights()
		}
		return err
	})
	return s, err
}

func (f *FS) SetSecurity(ctx context.Context, name string, was, now fsys.Security) error {
	return f.call(ctx, fsys.OpSetSecurity, name, func() error {
		if !f.Can(fsys.CanSecurity) {
			return fsys.ErrUnsupported
		}
		n, err := f.find(name, false)
		if err != nil {
			return err
		}
		present := n.rights()
		if !winacl.Same(present, was) || present.Folder != was.Folder || present.Link != was.Link {
			return fsys.ErrChanged
		}
		if now, err = winacl.Stored(now); err != nil {
			return fsys.ErrInvalid
		}
		if _, err := winacl.Descriptor(now); err != nil {
			return fsys.ErrInvalid
		}
		now.Group, now.Folder, now.ACL = present.Group, present.Folder, bytes.Clone(now.ACL)
		n.security = &now
		if !n.mode.IsDir() {
			if n.mode |= mayWrite; now.Attributes&fsys.ReadOnly != 0 {
				n.mode &^= 0o222
			}
		}
		return nil
	})
}

// Identity is User, who is in the groups of everybody.
func (f *FS) Identity(ctx context.Context) (fsys.Identity, error) {
	if err := f.step(ctx, fsys.OpIdentity, ""); err != nil {
		return fsys.Identity{}, err
	}
	if !f.Can(fsys.CanSecurity) {
		return fsys.Identity{}, fail(fsys.OpIdentity, "", fsys.ErrUnsupported)
	}
	return fsys.Identity{User: User, Groups: []fsys.IdentityGroup{{SID: Users}, {SID: Everyone}, {SID: Administrator, DenyOnly: true}}}, nil
}

// Accounts knows those above, also by the name without its domain.
func (f *FS) Accounts(ctx context.Context, asked []string) ([]fsys.Account, error) {
	if err := f.step(ctx, fsys.OpAccounts, ""); err != nil {
		return nil, err
	}
	if !f.Can(fsys.CanSecurity) {
		return nil, fail(fsys.OpAccounts, "", fsys.ErrUnsupported)
	}
	out := make([]fsys.Account, len(asked))
	for i, text := range asked {
		if sid, err := winacl.SID(text); err == nil {
			out[i] = fsys.Account{SID: sid, Name: sid}
			text = sid
		}
		for _, a := range accounts {
			_, short, _ := strings.Cut(a.Name, `\`)
			if a.SID == text || text != "" && (strings.EqualFold(a.Name, text) || strings.EqualFold(short, text)) {
				out[i] = a
			}
		}
	}
	return out, nil
}
