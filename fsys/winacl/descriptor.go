package winacl

import (
	"encoding/binary"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// A security descriptor in one piece begins with revision, 0, the control bits and where in it owner, group, the list
// for the log and the access control list are, 0 for none.
const (
	descriptorHeader = 20
	atControl        = 2
	atOwner          = 4
	atGroup          = 8
	atList           = 16

	hasList          = 0x0004
	autoInheritAsked = 0x0100
	autoInherited    = 0x0400
	protected        = 0x1000
	onePiece         = 0x8000
)

// ParseDescriptor reads a security descriptor in one piece, without attributes and the kind of the entry. A list that
// cannot be read as a whole is ErrDamaged.
func ParseDescriptor(raw []byte) (fsys.Security, error) {
	if len(raw) < descriptorHeader || raw[0] != 1 {
		return fsys.Security{}, ErrDamaged
	}
	control := binary.LittleEndian.Uint16(raw[atControl:])
	if control&onePiece == 0 {
		return fsys.Security{}, ErrDamaged
	}
	s := fsys.Security{Protected: control&protected != 0, AutoInherited: control&autoInherited != 0}
	part := func(at int) []byte {
		from := int(binary.LittleEndian.Uint32(raw[at:]))
		if from < descriptorHeader || from > len(raw) {
			return nil
		}
		return raw[from:]
	}
	s.Owner, _ = sidText(part(atOwner))
	s.Group, _ = sidText(part(atGroup))
	if control&hasList == 0 || binary.LittleEndian.Uint32(raw[atList:]) == 0 {
		s.Open = true
		return s, nil
	}
	list := part(atList)
	if _, err := parse(list); err != nil {
		return fsys.Security{}, err
	}
	s.ACL = append([]byte(nil), list[:binary.LittleEndian.Uint16(list[2:])]...)
	return s, nil
}

// Descriptor makes a security descriptor in one piece with the owner and the list of s.
func Descriptor(s fsys.Security) ([]byte, error) {
	owner, err := sidBytes(s.Owner)
	if err != nil {
		return nil, err
	}
	out := make([]byte, descriptorHeader, descriptorHeader+len(owner)+len(s.ACL))
	control := uint16(onePiece | hasList)
	if s.Protected {
		control |= protected
	}
	if s.AutoInherited {
		// Windows takes the mark over only from who also asks for it.
		control |= autoInherited | autoInheritAsked
	}
	out[0] = 1
	binary.LittleEndian.PutUint16(out[atControl:], control)
	binary.LittleEndian.PutUint32(out[atOwner:], descriptorHeader)
	out = append(out, owner...)
	if s.Open {
		return out, nil
	}
	if _, err := parse(s.ACL); err != nil {
		return nil, err
	}
	binary.LittleEndian.PutUint32(out[atList:], uint32(len(out)))
	return append(out, s.ACL...), nil
}
