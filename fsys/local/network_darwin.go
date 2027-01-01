package local

import (
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

func networkDrives(root string) []string {
	n, err := unix.Getfsstat(nil, unix.MNT_NOWAIT)
	if err != nil {
		return nil
	}
	// Some may come meanwhile.
	drives := make([]unix.Statfs_t, n+8)
	if n, err = unix.Getfsstat(drives, unix.MNT_NOWAIT); err != nil {
		return nil
	}
	if real, err := filepath.EvalSymlinks(root); err == nil {
		root = real
	}
	// A person may write the root in other letters than the system does.
	return below(root, networkPlaces(drives[:min(n, len(drives))]), strings.EqualFold)
}

// dataVolume holds most folders of the device a second time, without a link that would show it.
const dataVolume = "/System/Volumes/Data"

// networkPlaces returns where the drives that are not local show.
func networkPlaces(drives []unix.Statfs_t) []string {
	var out []string
	for _, d := range drives {
		if d.Flags&unix.MNT_LOCAL != 0 {
			continue
		}
		at := unix.ByteSliceToString(d.Mntonname[:])
		if short, ok := strings.CutPrefix(at, dataVolume+"/"); ok {
			out = append(out, at, "/"+short)
		} else {
			out = append(out, at, dataVolume+at)
		}
	}
	return out
}
