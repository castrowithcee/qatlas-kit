package local

import (
	"strings"

	"golang.org/x/sys/windows"
)

func networkDrives(root string) []string {
	if !isTop(root) {
		return nil
	}
	letters, err := windows.GetLogicalDrives()
	if err != nil {
		return nil
	}
	return below("/", networkPlaces(letters, func(drive string) uint32 {
		at, err := windows.UTF16PtrFromString(drive)
		if err != nil {
			return windows.DRIVE_UNKNOWN
		}
		return windows.GetDriveType(at)
	}), strings.EqualFold)
}

// networkPlaces returns the network drives among letters, which has a bit for each, as List names them.
func networkPlaces(letters uint32, kind func(drive string) uint32) []string {
	var out []string
	for i := range 26 {
		if name := string(rune('A'+i)) + ":"; letters&(1<<i) != 0 && kind(name+`\`) == windows.DRIVE_REMOTE {
			out = append(out, "/"+name)
		}
	}
	return out
}
