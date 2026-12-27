package preview

import (
	"errors"

	"golang.org/x/sys/windows"
)

// syscall.EADDRINUSE does not match the error of Winsock.
func addrInUse(err error) bool { return errors.Is(err, windows.WSAEADDRINUSE) }
