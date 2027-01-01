package local

import (
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

func networkDrives(root string) []string {
	table, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return nil
	}
	return drivesIn(string(table), root)
}

// drivesIn resolves links in root, since the table has only real paths.
func drivesIn(table, root string) []string {
	if real, err := filepath.EvalSymlinks(root); err == nil {
		root = real
	}
	return below(root, networkPlaces(table), func(a, b string) bool { return a == b })
}

// networkKinds are the file systems whose files come over the network. Of FUSE, "fuse." stands before the name.
var networkKinds = []string{
	"afs", "auristorfs", "beegfs", "ceph", "cifs", "coda", "davfs", "fhgfs", "glusterfs", "gpfs", "lustre", "ncp", "ncpfs",
	"nfs", "nfs4", "orangefs", "pvfs2", "smb3", "smbfs",
	"fuse.afpfs", "fuse.blobfuse", "fuse.blobfuse2", "fuse.ceph", "fuse.ceph-fuse", "fuse.curlftpfs", "fuse.davfs2", "fuse.gcsfuse",
	"fuse.glusterfs", "fuse.goofys", "fuse.google-drive-ocamlfuse", "fuse.gvfsd-fuse", "fuse.juicefs", "fuse.kio-fuse", "fuse.lizardfs",
	"fuse.mfs", "fuse.moosefs", "fuse.mount-s3", "fuse.onedriver", "fuse.rclone", "fuse.s3fs", "fuse.seaweedfs", "fuse.smbnetfs", "fuse.sshfs",
}

// mount is a line of mountinfo(5).
type mount struct{ id, parent, at, kind, source string }

func (m mount) network() bool {
	kind := strings.ToLower(m.kind)
	return slices.Contains(networkKinds, kind) || kind == "autofs" || kind == "fuse" && strings.Contains(m.source, "://")
}

// networkPlaces returns where the drives of the network show in a table of mountinfo(5).
func networkPlaces(table string) []string {
	all, on := map[string]mount{}, map[string][]mount{}
	for line := range strings.Lines(table) {
		// A space within a name is written as \040, but other blanks are not.
		place, drive, _ := strings.Cut(strings.TrimSuffix(line, "\n"), " - ")
		left, right := strings.Split(place, " "), strings.Split(drive, " ")
		if len(left) < 6 || len(right) < 2 {
			continue
		}
		m := mount{id: left[0], parent: left[1], at: unescape(left[4]), kind: right[0], source: unescape(right[1])}
		all[m.id] = m
		// The first mount may be its own parent.
		if m.parent != m.id {
			on[m.parent] = append(on[m.parent], m)
		}
	}
	// shows says whether a path leads to m, and not to what was mounted over it later.
	shows := func(m mount) bool {
		if slices.ContainsFunc(on[m.id], func(over mount) bool { return over.at == m.at }) {
			return false
		}
		for range all {
			if slices.ContainsFunc(on[m.parent], func(over mount) bool {
				return over.at != m.at && strings.HasPrefix(m.at, strings.TrimSuffix(over.at, "/")+"/")
			}) {
				return false
			}
			parent, ok := all[m.parent]
			if !ok || parent.id == m.id {
				break
			}
			m = parent
		}
		return true
	}
	var out []string
	for _, m := range all {
		if m.network() && !partOf(m, all[m.parent]) && shows(m) {
			out = append(out, m.at)
		}
	}
	return out
}

// partOf says whether m is a folder of the drive it is mounted on. NFS mounts such a folder by itself once somebody
// enters it, where the server keeps it on another disk.
func partOf(m, drive mount) bool {
	rest, ok := strings.CutPrefix(m.at, strings.TrimSuffix(drive.at, "/")+"/")
	return ok && m.kind == drive.kind && m.source == path.Join(drive.source, rest)
}

// unescape reads \ with three octal digits, as the kernel writes a blank, a line break, a backslash and #.
func unescape(s string) string {
	var out strings.Builder
	for {
		before, after, ok := strings.Cut(s, `\`)
		out.WriteString(before)
		if !ok {
			return out.String()
		}
		if len(after) < 3 {
			out.WriteString(`\`)
			s = after
			continue
		}
		out.WriteByte((after[0]-'0')<<6 | (after[1]-'0')<<3 | (after[2] - '0'))
		s = after[3:]
	}
}
