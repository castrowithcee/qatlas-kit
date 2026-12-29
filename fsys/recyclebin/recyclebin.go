package recyclebin

import "errors"

var (
	// ErrNone means that Windows keeps no Recycle Bin for the volume, such as a share or a memory stick.
	ErrNone = errors.New("the volume has no Recycle Bin")
	// ErrOff means that the person or the administrator turned it off.
	ErrOff = errors.New("the Recycle Bin is turned off")
	// ErrForeign means that its folder is a link or belongs to somebody else.
	ErrForeign = errors.New("the Recycle Bin is a link or belongs to somebody else")
)

// Bin is the Recycle Bin of the user on one volume.
type Bin struct {
	// Top is the root of the volume, and Dir the folder with the entries. Both are paths of fsys.
	Top, Dir string
	// Limit is the size in bytes from which on Windows deletes an entry for good instead.
	Limit int64
}
