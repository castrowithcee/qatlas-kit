//go:build !windows

package cli

import "os"

// enableColor reports whether the terminal behind f takes colour sequences.
func enableColor(*os.File) bool { return true }
