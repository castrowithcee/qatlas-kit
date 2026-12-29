package winacl

import (
	"errors"
	"slices"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// Inherit says what becomes of what an entry has from its folder.
type Inherit uint8

// What a Change does with it.
const (
	Keep Inherit = iota
	// On takes it over from the folder, now and later.
	On
	// OffCopy takes nothing over any more and makes entries of its own of what came from the folder.
	OffCopy
	// OffDrop takes nothing over any more and drops what came from the folder.
	OffDrop
)

// Change is what to change of a Security. The zero Change leaves all as it is.
type Change struct {
	Set, Clear fsys.Attributes
	// Owner is the SID of the new owner, empty for the present one.
	Owner string
	// Remove holds entries as Entries returned them. One that comes from the folder stays.
	Remove []Entry
	// Add holds new entries. Another one for the same account stays, so a changed entry is in Remove and in Add.
	Add     []Entry
	Inherit Inherit
}

// List reports whether the change is about the access control list.
func (c Change) List() bool { return len(c.Remove)+len(c.Add) > 0 || c.Inherit != Keep }

// PassesOn reports whether the change of a folder also changes what lies in it, since that takes entries over.
func (c Change) PassesOn() bool {
	inner := func(e Entry) bool { return e.Scope&Everything != 0 }
	return c.Inherit != Keep || slices.ContainsFunc(c.Remove, inner) || slices.ContainsFunc(c.Add, inner)
}

// errNoFolder means that the caller did not say what there is to take over.
var errNoFolder = errors.New("the rights of the folder are missing")

// Of is s after the change. folder is the folder of the entry, which only Inherit needs. The order Windows wants stays:
// first what an entry denies by itself, then what it allows, then what comes from the folder. A second time changes
// nothing more.
func (c Change) Of(s fsys.Security, folder *fsys.Security) (fsys.Security, error) {
	return c.of(s, folder, false)
}

// Below is Of for an entry that lies in a folder the person chose. There an entry of the list is not added where it
// comes from the folder already, and nothing stops taking over, since that would cut the whole tree into pieces.
func (c Change) Below(s fsys.Security, folder *fsys.Security) (fsys.Security, error) {
	if c.Inherit != On {
		c.Inherit = Keep
	}
	return c.of(s, folder, true)
}

func (c Change) of(s fsys.Security, folder *fsys.Security, below bool) (fsys.Security, error) {
	s.Attributes = s.Attributes&^c.Clear | c.Set
	if c.Owner != "" {
		owner, err := SID(c.Owner)
		if err != nil {
			return s, err
		}
		s.Owner = owner
	}
	if !c.List() {
		return s, nil
	}
	aces, err := c.start(s)
	if err != nil {
		return s, err
	}
	for _, e := range c.Remove {
		aces = slices.DeleteFunc(aces, func(a ace) bool { return e.is(a, s.Folder) })
	}
	if !s.Protected {
		aces = c.detach(aces)
	}
	if aces, err = c.add(aces, s.Folder, below); err != nil {
		return s, err
	}
	if s, err = withList(s, aces); err != nil {
		return s, err
	}
	s.Protected = c.Inherit == OffCopy || c.Inherit == OffDrop || s.Protected && c.Inherit != On
	if c.Inherit != On {
		return s, nil
	}
	if folder == nil {
		return s, errNoFolder
	}
	return TakeOver(s, *folder)
}

// detach is aces after Inherit for what came from the folder so far.
func (c Change) detach(aces []ace) []ace {
	switch c.Inherit {
	case OffCopy:
		return own(aces)
	case OffDrop:
		return slices.DeleteFunc(aces, ace.inherited)
	}
	return aces
}

// add puts the new entries in. On a file they have no scope, and below one that comes from the folder is enough.
func (c Change) add(aces []ace, folder, below bool) ([]ace, error) {
	for _, e := range c.Add {
		a, err := e.make()
		if err != nil {
			return nil, err
		}
		if !folder {
			if a.scope()&NotHere != 0 && a.scope()&Files == 0 {
				continue
			}
			a = a.with(0, false, a.mask())
		}
		if below && slices.ContainsFunc(aces, func(b ace) bool { return b.inherited() && slices.Equal(a, b.with(b.scope(), false, b.mask())) }) {
			continue
		}
		aces = put(aces, a)
	}
	return aces, nil
}

// start is the list to change. Where there is none, everybody may do everything, which has to stay so with the first
// entry.
func (c Change) start(s fsys.Security) ([]ace, error) {
	if !s.Open {
		return parse(s.ACL)
	}
	if len(c.Add) == 0 {
		return nil, nil
	}
	all, err := Entry{SID: everyone, Mask: maskFull}.make()
	return []ace{all}, err
}

// withList is s with another list, or without one if it had none and gets nothing.
func withList(s fsys.Security, aces []ace) (fsys.Security, error) {
	if s.Open && len(aces) == 0 {
		return s, nil
	}
	list, err := join(aces, s.ACL)
	if err != nil {
		return s, err
	}
	s.ACL, s.Open, s.AutoInherited = list, false, true
	return s, nil
}

// is reports whether a is the entry e. On a file it has no scope, whatever e has on its folder.
func (e Entry) is(a ace, folder bool) bool {
	old := ace(e.was)
	if len(old) == 0 {
		var err error
		if old, err = e.make(); err != nil {
			return false
		}
	}
	return !a.inherited() && !old.inherited() && a[0] == old[0] && slices.Equal(a[4:], old[4:]) && (!folder || a.scope() == old.scope())
}

// put adds an entry of its own at its place unless it is there already.
func put(aces []ace, a ace) []ace {
	if slices.ContainsFunc(aces, func(b ace) bool { return slices.Equal(a, b) }) {
		return aces
	}
	at := slices.IndexFunc(aces, func(b ace) bool { return b.inherited() || a.deny() && !b.deny() })
	if at < 0 {
		at = len(aces)
	}
	return slices.Insert(aces, at, a)
}

// own makes what comes from the folder entries of its own.
func own(aces []ace) []ace {
	out := slices.DeleteFunc(slices.Clone(aces), ace.inherited)
	for _, a := range aces {
		if a.inherited() {
			out = put(out, a.with(a.scope(), false, a.mask()))
		}
	}
	return out
}

// everyone and the creators are accounts that Windows has everywhere. A creator stands for who owns a new entry.
const (
	everyone     = "S-1-1-0"
	creatorOwner = "S-1-3-0"
	creatorGroup = "S-1-3-1"
	ownerRights  = "S-1-3-4"
)

// TakeOver is s with what folder passes on now in place of what s had from it before, as Windows does it. An entry
// that is Protected or Open stays as it is, also one in a folder that is Open.
func TakeOver(s, folder fsys.Security) (fsys.Security, error) {
	if s.Protected || s.Open || folder.Open {
		return s, nil
	}
	old, err := parse(s.ACL)
	if err != nil {
		return s, err
	}
	above, err := parse(folder.ACL)
	if err != nil {
		return s, err
	}
	var now, before, kept []ace
	for _, a := range above {
		now = append(now, a.passed(s)...)
	}
	for _, a := range old {
		if a.inherited() {
			before = append(before, a)
		} else {
			kept = append(kept, a)
		}
	}
	if sameAces(before, now) {
		return s, nil
	}
	return withList(s, append(kept, unrepeated(now)...))
}

// passed is what the entry of a folder becomes on to, which lies in it.
func (a ace) passed(to fsys.Security) []ace {
	scope := a.scope()
	here := a.forUse(to)
	if !to.Folder {
		if scope&Files == 0 {
			return nil
		}
		return []ace{here.with(0, true, here.mask())}
	}
	if scope&Folders == 0 {
		if scope&Files == 0 || scope&Once != 0 {
			return nil
		}
		// A folder only hands it on to its files.
		return []ace{a.with(Files|NotHere, true, a.mask())}
	}
	if scope&Once != 0 {
		return []ace{here.with(0, true, here.mask())}
	}
	scope &= Everything
	if slices.Equal(a, here) {
		return []ace{a.with(scope, true, a.mask())}
	}
	// What counts here names the owner, and what goes on has to stay open for the next one.
	return []ace{here.with(0, true, here.mask()), a.with(scope|NotHere, true, a.mask())}
}

// forUse is the entry as it counts for to, with its owner in place of a creator.
func (a ace) forUse(to fsys.Security) ace {
	a = a.with(a.scope(), a.inherited(), specific(a.mask()))
	name := map[string]string{creatorOwner: to.Owner, creatorGroup: to.Group}[a.account()]
	sid, err := sidBytes(name)
	if !a.plain() || err != nil {
		return a
	}
	return newACE(a.deny(), a.scope(), a.mask(), sid)
}
