package local

import (
	"slices"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

func TestNetworkPlaces(t *testing.T) {
	drive := func(at string, flags uint32) unix.Statfs_t {
		d := unix.Statfs_t{Flags: flags}
		copy(d.Mntonname[:], at)
		return d
	}
	places := networkPlaces([]unix.Statfs_t{
		drive("/", unix.MNT_LOCAL), drive(dataVolume, unix.MNT_LOCAL), drive("/Volumes/Disk", unix.MNT_LOCAL),
		drive("/Volumes/My Share", 0), drive("/Users/u/nas", unix.MNT_NOSUID), drive(dataVolume+"/home", unix.MNT_AUTOMOUNTED),
	})
	for root, want := range map[string][]string{
		"/Volumes": {"My Share"}, "/Users/U": {"nas"}, "/Users/u/nas": nil, dataVolume + "/Users": {"u/nas"},
		"/": {"System/Volumes/Data/Users/u/nas", "System/Volumes/Data/Volumes/My Share", "System/Volumes/Data/home",
			"Users/u/nas", "Volumes/My Share", "home"},
	} {
		if got := below(root, places, strings.EqualFold); !slices.Equal(got, want) {
			t.Errorf("below %s: got %q, want %q", root, got, want)
		}
	}
}

// TestNetworkDrivesOfThisDevice asks the system itself. Its own volumes are local.
func TestNetworkDrivesOfThisDevice(t *testing.T) {
	for _, at := range NetworkDrives(t.Context(), "/") {
		if "/"+at == dataVolume || at == "Users" {
			t.Errorf("%s counts as a network drive", at)
		}
	}
}
