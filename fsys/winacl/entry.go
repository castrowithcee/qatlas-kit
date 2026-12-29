package winacl

import "github.com/castrowithcee/qatlas-kit/fsys"

// Scope says what an entry of a folder is for. One of a file has none.
type Scope uint8

// The parts of a Scope. 0 is the folder alone, Everything the folder with all it holds.
const (
	Files   Scope = 0x1
	Folders Scope = 0x2
	// Once keeps what lies in the folder from passing the entry on.
	Once Scope = 0x4
	// NotHere leaves out the folder itself.
	NotHere Scope = 0x8

	Everything = Files | Folders
	scopeBits  = Files | Folders | Once | NotHere
)

// Level is one of the usual sets of rights.
type Level uint8

// The levels.
const (
	// Special is every set of rights that is none of the others.
	Special Level = iota
	// Read is to read, and to run programs and enter folders.
	Read
	// Modify is Read with writing and deleting.
	Modify
	// Full is everything, also to change these rights and the owner.
	Full
)

// The rights to a file or folder, as Windows numbers them.
const (
	rightReadData  = 0x1
	rightWriteData = 0x2
	rightAppend    = 0x4
	rightReadACL   = 0x20000
	rightWriteACL  = 0x40000
	rightWait      = 0x100000

	maskReadOnly = 0x120089
	maskRead     = 0x1200a9
	maskModify   = 0x1301bf
	maskFull     = 0x1f01ff
)

// generic are the rights that stand for several others.
var generic = map[uint32]uint32{0x80000000: maskReadOnly, 0x40000000: 0x120116, 0x20000000: 0x1200a0, 0x10000000: maskFull}

// specific is mask with the rights that stand for others replaced by those.
func specific(mask uint32) uint32 {
	for bit, rights := range generic {
		if mask&bit != 0 {
			mask = mask&^bit | rights
		}
	}
	return mask
}

// Mask is the set of rights of l for a new entry, 0 for Special.
func (l Level) Mask(deny bool) uint32 {
	mask := map[Level]uint32{Read: maskRead, Modify: maskModify, Full: maskFull}[l]
	if deny && l != Full {
		// Without the right to wait for an entry hardly any program can open it, whatever else it may do.
		mask &^= rightWait
	}
	return mask
}

// LevelOf is the level of a set of rights. Read also stands for one that does not run programs.
func LevelOf(mask uint32) Level {
	switch specific(mask) | rightWait {
	case maskReadOnly, maskRead:
		return Read
	case maskModify:
		return Modify
	case maskFull:
		return Full
	}
	return Special
}

// Entry is an entry of an access control list.
type Entry struct {
	// SID is whom it is about, empty for a kind of entry this package cannot read.
	SID string
	// Deny takes the rights away instead of giving them.
	Deny  bool
	Mask  uint32
	Scope Scope
	// Inherited says that it comes from the folder the entry is in, where alone it can change.
	Inherited bool
	// Other marks an entry with a condition or of a kind this package cannot read. It can go, but not change.
	Other bool

	// was is the entry as Windows stores it, empty for a new one.
	was string
}

// Level is the level of its rights.
func (e Entry) Level() Level {
	if e.Other {
		return Special
	}
	return LevelOf(e.Mask)
}

// Alike reports whether e and o, which Entries returned, say the same about the same account, apart from their Scope and
// from where they come.
func (e Entry) Alike(o Entry) bool {
	return len(e.was) > 4 && len(o.was) > 4 && e.was[0] == o.was[0] && e.was[4:] == o.was[4:]
}

// Entries are those of the list in their order. With s.Open there are none.
func Entries(s fsys.Security) ([]Entry, error) {
	if s.Open {
		return nil, nil
	}
	aces, err := parse(s.ACL)
	if err != nil {
		return nil, err
	}
	out := make([]Entry, len(aces))
	for i, a := range aces {
		out[i] = Entry{SID: a.account(), Deny: a.deny(), Mask: a.mask(), Scope: a.scope(), Inherited: a.inherited(), Other: !a.plain(), was: string(a)}
	}
	return out, nil
}

// make is a new entry of a list with the fields of e.
func (e Entry) make() (ace, error) {
	sid, err := sidBytes(e.SID)
	if err != nil {
		return nil, err
	}
	return newACE(e.Deny, e.Scope, e.Mask, sid), nil
}
