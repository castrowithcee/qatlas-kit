package local

import (
	"context"
	"path"
	"slices"
	"strings"
)

// NetworkDrives returns where network drives are below the folder root of this device, relative to root. It is for
// filesearch.Tree and textsearch.Tree. It reads the list of the system and asks no drive, since one that no longer
// answers would hold it up. The result lacks the drive that holds root, one whose kind is unknown and one that comes
// later.
//
// On Linux it knows the usual file systems for networks and clouds, also those of FUSE, and a folder that is mounted
// from one. The place of an automounter counts while nothing is mounted there, since entering it would mount what is
// mostly in the network. On macOS it is every drive the system does not call local. On Windows it is every letter of a
// network drive, for the root "/": what Windows mounts in a folder is local, and a link to a share is no folder.
func NetworkDrives(_ context.Context, root string) []string { return networkDrives(root) }

// below returns those of places that lie below root, relative to it and in order.
func below(root string, places []string, same func(a, b string) bool) []string {
	prefix := strings.TrimSuffix(path.Clean(root), "/") + "/"
	var out []string
	for _, at := range places {
		if len(at) > len(prefix) && same(at[:len(prefix)], prefix) {
			out = append(out, at[len(prefix):])
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}
