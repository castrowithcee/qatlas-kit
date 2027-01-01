package local

import (
	"slices"
	"strings"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

func TestNetworkPlaces(t *testing.T) {
	kinds := map[string]uint32{`A:\`: windows.DRIVE_REMOVABLE, `C:\`: windows.DRIVE_FIXED, `N:\`: windows.DRIVE_REMOTE, `X:\`: windows.DRIVE_UNKNOWN,
		`Z:\`: windows.DRIVE_REMOTE}
	// Y is a network drive without a bit, so it is not there.
	kinds[`Y:\`] = windows.DRIVE_REMOTE
	letters := uint32(1<<0 | 1<<2 | 1<<('N'-'A') | 1<<('X'-'A') | 1<<('Z'-'A'))
	places := networkPlaces(letters, func(drive string) uint32 { return kinds[drive] })
	if got := below("/", places, strings.EqualFold); !slices.Equal(got, []string{"N:", "Z:"}) {
		t.Errorf("got %q", got)
	}
}

// TestNetworkDrivesOfThisDevice asks the system itself.
func TestNetworkDrivesOfThisDevice(t *testing.T) {
	_, dir := place(t)
	volume, _, _ := fsys.Volume(dir)
	if got := NetworkDrives(t.Context(), "/"); slices.Contains(got, volume) {
		t.Errorf("%s counts as a network drive", volume)
	}
	for _, root := range []string{dir, `/\\server.example\share`} {
		if got := NetworkDrives(t.Context(), root); got != nil {
			t.Errorf("%s: got %q", root, got)
		}
	}
}
