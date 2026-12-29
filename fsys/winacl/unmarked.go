package winacl

import (
	"slices"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// Unmarked reports whether the list of s does not tell which of its entries come from the folder. Windows makes such
// lists in a folder that has no AutoInherited itself, as on many drives for data.
func Unmarked(s fsys.Security) bool {
	if s.AutoInherited || s.Protected || s.Open {
		return false
	}
	aces, err := parse(s.ACL)
	return err == nil && !slices.ContainsFunc(aces, ace.inherited)
}

// Mark is an Unmarked s with what it has from folder marked as Inherited and behind its own entries, as Windows itself
// takes such a list. folder is as it was when s got its entries. Where nothing comes from the folder, or where that
// order would mean something else, s is Protected. Any other s stays as it is.
//
// This is a way to see the list and no reason to write it, see Unseen.
func Mark(s, folder fsys.Security) fsys.Security {
	if !Unmarked(s) {
		return s
	}
	aces, err := parse(s.ACL)
	if err != nil {
		return s
	}
	var above []ace
	if !folder.Open {
		if above, err = parse(folder.ACL); err != nil {
			return s
		}
	}
	var passed, kept, taken []ace
	for _, a := range above {
		for _, p := range a.passed(s) {
			passed = append(passed, p.settled())
		}
	}
	shut := s
	shut.Protected = true
	for _, a := range aces {
		marked := a.with(a.scope(), true, a.mask())
		if slices.ContainsFunc(passed, marked.same) {
			taken = append(taken, marked)
			continue
		}
		if slices.ContainsFunc(taken, func(t ace) bool { return t.deny() != a.deny() }) {
			return shut
		}
		kept = append(kept, a)
	}
	if len(taken) == 0 {
		return shut
	}
	marked, err := withList(s, append(kept, taken...))
	if err != nil {
		return s
	}
	return marked
}

// Unseen is now with the list of was where nothing but Mark has changed it. seen is was after Mark, and now is seen
// after a change.
func Unseen(was, seen, now fsys.Security) fsys.Security {
	if SameList(seen, now) {
		now.ACL, now.Open, now.Protected, now.AutoInherited = was.ACL, was.Open, was.Protected, was.AutoInherited
	}
	return now
}

// Stored is s as the file system keeps it: without an entry that allows what one before it allows in the same way.
func Stored(s fsys.Security) (fsys.Security, error) {
	if s.Open {
		return s, nil
	}
	aces, err := parse(s.ACL)
	if err != nil {
		return s, err
	}
	if once := unrepeated(aces); len(once) < len(aces) {
		s.ACL, err = join(once, s.ACL)
	}
	return s, err
}

// unrepeated leaves out entries that are there twice and mean nothing the second time. NTFS does the same, since it
// keeps each list once for all entries that have it. Of what comes from the folder, Windows also leaves out an entry
// when one before it gives at least its rights to at least as much, and takes the folder itself out of one whose rights
// it has there already.
func unrepeated(aces []ace) []ace {
	out := make([]ace, 0, len(aces))
	for _, a := range aces {
		allows := slices.Contains([]byte{typeAllow, typeAllowCompound, typeAllowObject, typeAllowCondition, typeAllowObjectCond}, a[0])
		if allows && a.scope()&Everything != 0 && slices.ContainsFunc(out, func(b ace) bool { return b.scope()&NotHere == 0 && a.givenBy(b) }) {
			a = a.settled()
			a = a.with(a.scope()|NotHere, true, a.mask())
		}
		if !allows || !slices.ContainsFunc(out, func(b ace) bool { return a.same(b) || a.coveredBy(b) }) {
			out = append(out, a)
		}
	}
	return out
}

// givenBy reports whether a and b come from the folder and b gives the same account all the rights of a, whatever either
// is for.
func (a ace) givenBy(b ace) bool {
	a, b = a.settled(), b.settled()
	return a.inherited() && b.inherited() && a.mask()&^b.mask() == 0 && slices.Equal(a.with(0, true, 0), b.with(0, true, 0))
}

// coveredBy reports whether b gives all that a gives, and to at least as much.
func (a ace) coveredBy(b ace) bool {
	if !a.givenBy(b) {
		return false
	}
	wide, narrow := b.scope(), a.scope()
	here := wide&NotHere == 0 || narrow&NotHere != 0
	below := narrow&Everything&^wide == 0
	deeper := narrow&Everything == 0 || wide&Once == 0 || narrow&Once != 0
	return here && below && deeper
}

func sameAces(a, b []ace) bool { return slices.EqualFunc(unrepeated(a), unrepeated(b), ace.same) }
