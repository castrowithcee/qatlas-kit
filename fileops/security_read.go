package fileops

import (
	"context"
	"maps"
	"path"
	"slices"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/winacl"
)

// Described is what Windows keeps of the rights of an entry, for a person to read.
type Described struct {
	// Security has a mark on what comes from the folder also where Windows does not tell, see winacl.Mark.
	Security fsys.Security
	Entries  []winacl.Entry
	// Access is what the user may do, see winacl.LevelOf.
	Access uint32
	// Err is why there is nothing else.
	Err error
}

// Describe reads the rights of the entries at paths, in their order, and the names of all accounts in them by SID. An
// account nobody knows has its SID for a name. It asks nothing. Each entry costs a look of its own, so it is for those
// on the screen and not for a whole folder.
func Describe(ctx context.Context, files fsys.FS, paths []string) ([]Described, map[string]string, error) {
	ctx = fsys.Quiet(ctx)
	who, err := files.Identity(ctx)
	if err != nil {
		return nil, nil, err
	}
	out, all := make([]Described, len(paths)), make([]int, len(paths))
	for i := range all {
		all[i] = i
	}
	each(all, func(i int) {
		d := &out[i]
		d.Security, d.Err = files.Security(ctx, paths[i])
	})
	mark(ctx, files, paths, out)
	for i := range out {
		if d := &out[i]; d.Err == nil {
			d.Entries, d.Err = winacl.Entries(d.Security)
			d.Access = winacl.Access(who, d.Security)
		}
	}
	names := map[string]string{}
	for _, d := range out {
		names[d.Security.Owner] = ""
		for _, e := range d.Entries {
			names[e.SID] = ""
		}
	}
	delete(names, "")
	accounts, err := files.Accounts(ctx, slices.Sorted(maps.Keys(names)))
	for _, a := range accounts {
		names[a.SID] = a.Name
	}
	return out, names, err
}

// mark reads each folder once. An entry in one that cannot be read stays as it is.
func mark(ctx context.Context, files fsys.FS, paths []string, out []Described) {
	folders := map[string]*fsys.Security{}
	for i, d := range out {
		if d.Err != nil || !winacl.Unmarked(d.Security) {
			continue
		}
		dir := path.Dir(paths[i])
		folder, known := folders[dir]
		if !known {
			if s, err := folderOf(ctx, files, paths[i]); err == nil {
				folder = &s
			}
			folders[dir] = folder
		}
		if folder != nil {
			out[i].Security = winacl.Mark(d.Security, *folder)
		}
	}
}
