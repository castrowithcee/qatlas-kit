//go:build !windows

package recyclebin

import (
	"errors"
	"fmt"
)

var errNotWindows = fmt.Errorf("the Recycle Bin of Windows: %w", errors.ErrUnsupported)

// All returns the Recycle Bins of the volumes of this device, also those whose folder is missing.
func All() ([]Bin, error) { return nil, errNotWindows }

// Of returns the Recycle Bin for the entries of the folder dir, a path without links.
func Of(string) (Bin, error) { return Bin{}, errNotWindows }

// Check returns nil where the folder of b is there and belongs to the user alone.
func (b Bin) Check() error { return errNotWindows }

// Make is Check, but makes the folder first where it is missing.
func (b Bin) Make() error { return errNotWindows }
