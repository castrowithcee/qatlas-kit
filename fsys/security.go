package fsys

import "context"

// Security is what Windows keeps about who may do what with an entry. Package winacl reads and changes it.
type Security struct {
	// Folder and Link say what the entry is. A link may be a folder as well.
	Folder, Link bool
	Attributes   Attributes
	// Owner and Group are SIDs, such as "S-1-5-18".
	Owner, Group string
	// ACL is the access control list as Windows stores it, with its header. It is nil with Open.
	ACL []byte
	// Open says that there is no list, so that everybody may do everything. A list without entries lets nobody in.
	Open bool
	// Protected says that the entry takes nothing over from the folder it is in.
	Protected bool
	// AutoInherited is a mark of Windows for a list that tells its own entries from those of the folder.
	AutoInherited bool
}

// Attributes are the marks of an entry on Windows that a person sets.
type Attributes uint8

// The attributes.
const (
	ReadOnly Attributes = 1 << iota
	HiddenEntry
	SystemEntry
)

// Identity is who a user is to Windows.
type Identity struct {
	// User is a SID.
	User   string
	Groups []IdentityGroup
}

// IdentityGroup is a group of a user. DenyOnly marks one that takes rights away but gives none, such as that of the
// administrators in a program without their rights.
type IdentityGroup struct {
	SID      string
	DenyOnly bool
}

// Account is a user or group of Windows.
type Account struct{ SID, Name string }

// NoSecurity has the calls that need CanSecurity for a way without it.
type NoSecurity struct{}

func noSecurity(op Op, name string) error { return &Error{Op: op, Path: name, Kind: ErrUnsupported} }

// Security is Reader.Security.
func (NoSecurity) Security(_ context.Context, name string) (Security, error) {
	return Security{}, noSecurity(OpSecurity, name)
}

// SetSecurity is Writer.SetSecurity.
func (NoSecurity) SetSecurity(_ context.Context, name string, _, _ Security) error {
	return noSecurity(OpSetSecurity, name)
}

// Identity is Reader.Identity.
func (NoSecurity) Identity(context.Context) (Identity, error) {
	return Identity{}, noSecurity(OpIdentity, "")
}

// Accounts is Reader.Accounts.
func (NoSecurity) Accounts(context.Context, []string) ([]Account, error) {
	return nil, noSecurity(OpAccounts, "")
}
