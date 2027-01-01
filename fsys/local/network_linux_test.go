package local

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

const mounts = `44 1 8:2 / / rw,relatime shared:1 - ext4 /dev/sda2 rw
53 44 0:25 / /proc rw shared:12 - proc proc rw
28 53 0:34 / /proc/sys/fs/binfmt_misc rw shared:14 - autofs systemd-1 rw,direct
273 28 0:51 / /proc/sys/fs/binfmt_misc rw shared:238 - binfmt_misc binfmt_misc rw
60 44 0:60 / /mnt/nas rw shared:40 master:3 - nfs4 server.example:/export rw,vers=4.2
61 60 0:61 / /mnt/nas/photos rw - nfs4 server.example:/export/photos rw
62 60 0:62 / /mnt/nas/other rw - cifs //other.example/share rw
63 44 0:60 / /srv/bound\040folder rw - nfs4 server.example:/export/bound rw
64 44 0:64 / /home/u/back\134slash\012line rw - fuse.sshfs server.example:/ rw,user_id=1000
65 44 0:65 / /home/u/cloud rw - fuse https://dav.example/files rw
66 44 0:66 / /home/u/vault rw - fuse.gocryptfs /home/u/a:b rw
67 44 0:67 / /home/u/strange rw - newfs server.example:/x rw
68 44 8:17 / /mnt/disk rw - ext4 /dev/sdb1 rw
69 44 8:17 /sub /srv/local rw - ext4 /dev/sdb1 rw
70 44 0:70 / /net rw - autofs /etc/auto.net rw,indirect
71 44 0:71 / /auto/disk rw - autofs systemd-1 rw,direct
72 71 8:33 / /auto/disk rw - ext4 /dev/sdc1 rw
73 44 0:73 / /auto/nas rw - autofs systemd-1 rw,direct
74 73 0:74 / /auto/nas rw - nfs server.example:/b rw
80 44 0:80 / /over/nas rw - nfs server.example:/c rw
81 44 8:49 / /over rw - ext4 /dev/sdd1 rw
too short
`

func TestNetworkPlaces(t *testing.T) {
	places := networkPlaces(mounts)
	same := func(a, b string) bool { return a == b }
	for root, want := range map[string][]string{
		"/":    {"auto/nas", "home/u/back\\slash\nline", "home/u/cloud", "mnt/nas", "mnt/nas/other", "net", "srv/bound folder"},
		"/mnt": {"nas", "nas/other"},
		// The root itself is never one of them, nor is what the same drive holds.
		"/mnt/nas":        {"other"},
		"/mnt/nas/photos": nil,
		"/mnt/na":         nil,
		"/proc":           nil,
	} {
		if got := below(root, places, same); !slices.Equal(got, want) {
			t.Errorf("below %s: got %q, want %q", root, got, want)
		}
	}
	// The first mount can be its own parent, and a container may not see that of the first.
	for _, parent := range []string{"1", "2"} {
		table := "1 " + parent + " 0:1 / / rw - rootfs rootfs rw\n5 1 0:5 / /nas rw - nfs server.example:/ rw"
		if got := networkPlaces(table); !slices.Equal(got, []string{"/nas"}) {
			t.Errorf("parent %s: got %q", parent, got)
		}
	}
	if got := networkPlaces(""); got != nil {
		t.Errorf("an empty table gives %q", got)
	}
}

// TestNetworkDriveBelowALink has a root that is a link, as the system lists only real paths.
func TestNetworkDriveBelowALink(t *testing.T) {
	real, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	table := "1 0 0:1 / / rw - ext4 /dev/sda1 rw\n2 1 0:2 / " + real + "/nas rw - nfs server.example:/ rw"
	if got := drivesIn(table, link); !slices.Equal(got, []string{"nas"}) {
		t.Errorf("got %q", got)
	}
}
