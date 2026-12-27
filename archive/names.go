package archive

import (
	"errors"
	"fmt"

	"github.com/castrowithcee/qatlas-kit/internal/winname"
)

// ErrName is the reason for an entry with a name that Windows does not allow or takes for something else.
var ErrName = errors.New("Windows does not allow the name")

// windowsName returns why Windows does not allow name, one element of a path, for an entry.
func windowsName(name string) error {
	if why := winname.Problem(name); why != "" {
		return fmt.Errorf("%w: %s", ErrName, why)
	}
	return nil
}
