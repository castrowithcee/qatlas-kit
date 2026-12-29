package winacl

import "github.com/castrowithcee/qatlas-kit/fsys"

// Access is the set of rights that s gives to who. Where it cannot tell, as with a condition, it says less. What the
// folder of an entry or a privilege allows on top is not in it.
func Access(who fsys.Identity, s fsys.Security) uint32 {
	if s.Open {
		return maskFull
	}
	aces, err := parse(s.ACL)
	if err != nil {
		return 0
	}
	gives, takes := map[string]bool{who.User: true, everyone: true}, map[string]bool{who.User: true, everyone: true}
	for _, g := range who.Groups {
		takes[g.SID] = true
		if !g.DenyOnly {
			gives[g.SID] = true
		}
	}
	var granted, denied uint32
	if gives[s.Owner] {
		gives[ownerRights], takes[ownerRights] = true, true
		granted = rightReadACL | rightWriteACL
		for _, a := range aces {
			if a.scope()&NotHere == 0 && a.account() == ownerRights {
				granted = 0
			}
		}
	}
	for _, a := range aces {
		mask := specific(a.mask())
		switch {
		case a.scope()&NotHere != 0:
		case a.deny() && takes[a.account()]:
			denied |= mask &^ granted
		case a[0] == typeAllow && gives[a.account()]:
			granted |= mask &^ denied
		}
	}
	return granted
}

// Loses reports whether who can read, write or give out rights before a change but not after it.
func Loses(before, after uint32) bool {
	for _, may := range []uint32{rightReadData, rightWriteData | rightAppend, rightWriteACL} {
		if before&may == may && after&may != may {
			return true
		}
	}
	return false
}
