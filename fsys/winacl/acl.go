package winacl

import (
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

var (
	// ErrDamaged is an access control list that cannot be read as a whole, so that a change could lose a part of it.
	ErrDamaged = errors.New("the access control list is damaged")
	// ErrTooLong is a list with more entries than Windows can store.
	ErrTooLong = errors.New("the access control list is too long")
	// ErrSID is a text that is no SID.
	ErrSID = errors.New("no valid SID")
)

// The layout of a list: revision, 0, size, count, 0 and then the entries, each with type, flags, size and mask.
const (
	listHeader  = 8
	entryHeader = 8
	maxList     = 1<<16 - 1
	revision    = 2
)

// The types of an entry. Those with a condition hold it behind the SID.
const (
	typeAllow           = 0
	typeDeny            = 1
	typeAllowCompound   = 4
	typeAllowObject     = 5
	typeDenyObject      = 6
	typeAllowCondition  = 9
	typeDenyCondition   = 10
	typeAllowObjectCond = 11
	typeDenyObjectCond  = 12
)

// flagInherited marks an entry that comes from the folder. The other flags are a Scope.
const flagInherited = 0x10

// ace is an entry of a list as Windows stores it.
type ace []byte

func (a ace) inherited() bool { return a[1]&flagInherited != 0 }
func (a ace) scope() Scope    { return Scope(a[1]) & scopeBits }
func (a ace) mask() uint32    { return binary.LittleEndian.Uint32(a[4:]) }

func (a ace) deny() bool {
	return slices.Contains([]byte{typeDeny, typeDenyObject, typeDenyCondition, typeDenyObjectCond}, a[0])
}

// plain says that the entry is nothing but an account and what it may or may not do.
func (a ace) plain() bool { return a[0] == typeAllow || a[0] == typeDeny }

// account is the SID, or "" for a type that keeps it somewhere else.
func (a ace) account() string {
	if !a.plain() && a[0] != typeAllowCondition && a[0] != typeDenyCondition {
		return ""
	}
	sid, _ := sidText(a[entryHeader:])
	return sid
}

// with is the entry with other flags and another mask.
func (a ace) with(scope Scope, inherited bool, mask uint32) ace {
	out := slices.Clone(a)
	out[1] = out[1]&^(byte(scopeBits)|flagInherited) | byte(scope)
	if inherited {
		out[1] |= flagInherited
	}
	binary.LittleEndian.PutUint32(out[4:], mask)
	return out
}

func newACE(deny bool, scope Scope, mask uint32, sid []byte) ace {
	out := make(ace, entryHeader, entryHeader+len(sid))
	if deny {
		out[0] = typeDeny
	}
	out[1] = byte(scope & scopeBits)
	binary.LittleEndian.PutUint16(out[2:], uint16(entryHeader+len(sid)))
	binary.LittleEndian.PutUint32(out[4:], mask)
	return append(out, sid...)
}

// parse reads a whole list or fails.
func parse(list []byte) ([]ace, error) {
	if len(list) < listHeader || list[0] < revision || list[0] > 4 {
		return nil, ErrDamaged
	}
	size, count := int(binary.LittleEndian.Uint16(list[2:])), int(binary.LittleEndian.Uint16(list[4:]))
	if size < listHeader || size > len(list) {
		return nil, ErrDamaged
	}
	rest := list[listHeader:size]
	out := make([]ace, 0, count)
	for range count {
		if len(rest) < entryHeader {
			return nil, ErrDamaged
		}
		n := int(binary.LittleEndian.Uint16(rest[2:]))
		if n < entryHeader || n%4 != 0 || n > len(rest) {
			return nil, ErrDamaged
		}
		a := ace(rest[:n:n])
		if a.plain() && a.account() == "" {
			return nil, ErrDamaged
		}
		out = append(out, a)
		rest = rest[n:]
	}
	return out, nil
}

// join makes a list of entries. old is the one before, whose revision says which types it may hold.
func join(aces []ace, old []byte) ([]byte, error) {
	out := make([]byte, listHeader)
	out[0] = revision
	if len(old) > 0 {
		out[0] = old[0]
	}
	for _, a := range aces {
		if a[0] >= typeAllowObject && a[0] <= 8 || a[0] == typeAllowObjectCond || a[0] == typeDenyObjectCond {
			out[0] = 4
		}
		out = append(out, a...)
	}
	if len(out) > maxList {
		return nil, ErrTooLong
	}
	binary.LittleEndian.PutUint16(out[2:], uint16(len(out)))
	binary.LittleEndian.PutUint16(out[4:], uint16(len(aces)))
	return out, nil
}

// Same reports whether a and b say the same about the entry: owner, attributes and every entry of the list in its
// order. What Windows may put another way by itself does not count, such as a right that stands for several, or
// an entry that is there twice.
func Same(a, b fsys.Security) bool {
	if a.Owner != b.Owner || a.Attributes != b.Attributes {
		return false
	}
	return SameList(a, b)
}

// SameList is Same for the list alone.
func SameList(a, b fsys.Security) bool {
	if a.Open != b.Open || a.Protected != b.Protected {
		return false
	}
	if a.Open {
		return true
	}
	left, err := parse(a.ACL)
	if err != nil {
		return false
	}
	right, err := parse(b.ACL)
	return err == nil && sameAces(left, right)
}

func (a ace) same(b ace) bool { return slices.Equal(a.settled(), b.settled()) }

// settled is the entry with the mask Windows gives it once it is in use.
func (a ace) settled() ace {
	if a.scope()&NotHere != 0 || specific(a.mask()) == a.mask() {
		return a
	}
	return a.with(a.scope(), a.inherited(), specific(a.mask()))
}

// sidText reads the SID at the beginning of raw and returns it with its length, or "".
func sidText(raw []byte) (string, int) {
	const head = 8
	if len(raw) < head || raw[0] != 1 || raw[1] > 15 || len(raw) < head+4*int(raw[1]) {
		return "", 0
	}
	var authority uint64
	for _, b := range raw[2:head] {
		authority = authority<<8 | uint64(b)
	}
	var out strings.Builder
	if authority < 1<<32 {
		fmt.Fprintf(&out, "S-1-%d", authority)
	} else {
		fmt.Fprintf(&out, "S-1-0x%012X", authority)
	}
	n := head + 4*int(raw[1])
	for at := head; at < n; at += 4 {
		fmt.Fprintf(&out, "-%d", binary.LittleEndian.Uint32(raw[at:]))
	}
	return out.String(), n
}

// sidBytes is the SID as Windows stores it.
func sidBytes(text string) ([]byte, error) {
	parts := strings.Split(strings.ToUpper(text), "-")
	if len(parts) < 3 || len(parts) > 3+15 || parts[0] != "S" || parts[1] != "1" {
		return nil, fmt.Errorf("%q: %w", text, ErrSID)
	}
	authority, err := strconv.ParseUint(parts[2], 0, 48)
	if err != nil {
		return nil, fmt.Errorf("%q: %w", text, ErrSID)
	}
	out := binary.BigEndian.AppendUint64(nil, authority)
	out[0], out[1] = 1, byte(len(parts)-3)
	for _, part := range parts[3:] {
		n, err := strconv.ParseUint(part, 10, 32)
		if err != nil {
			return nil, fmt.Errorf("%q: %w", text, ErrSID)
		}
		out = binary.LittleEndian.AppendUint32(out, uint32(n))
	}
	return out, nil
}

// SID returns text as a SID in its usual form, or ErrSID.
func SID(text string) (string, error) {
	raw, err := sidBytes(text)
	if err != nil {
		return "", err
	}
	sid, _ := sidText(raw)
	return sid, nil
}
