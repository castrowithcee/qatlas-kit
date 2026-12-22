package syscheck

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/user"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-kit/doctor"
)

// PathSpec is the wanted state of one directory or file.
type PathSpec struct {
	// ID is the finding suffix: a segment that follows doctor.IDPattern and is unique within the check.
	ID string
	// Path is the absolute POSIX path of the host, without links to follow at the last component.
	Path string
	// Dir wants a directory; false wants a regular file.
	Dir bool
	// Owner and Group are names. Empty means the owner or group is not checked.
	Owner, Group string
	// Mode is the wanted permission bits, including setuid, setgid and sticky, compared exactly.
	Mode fs.FileMode
}

// PathsSpec is the wanted state of a set of directories and files.
type PathsSpec struct {
	Paths []PathSpec
	// Root is prepended to every path, to examine a copy of the tree. Empty means the real file system root.
	Root string
	// LookupUser and LookupGroup resolve a name to an id. Nil uses the system databases.
	LookupUser, LookupGroup func(name string) (uint32, error)
	// Runner runs the commands of a repair. Nil uses ExecRunner.
	Runner Runner
}

const modeMask = fs.ModePerm | fs.ModeSetuid | fs.ModeSetgid | fs.ModeSticky

// NewPaths returns the check of the owner, group and mode of the paths in s. It never follows a link at the
// last component: a link in place of the path is a finding, as is a missing path or a wrong type. Each
// deviating path is one finding with the ID suffix of its PathSpec; a path that matches reports nothing. A
// repair, offered for an existing path of the right type that is no link, sets owner, group and mode.
// Ownership and mode are not available on every platform, where the check is unchecked. base supplies ID,
// Title, Area, Requires and Timeout; its Run is replaced.
func NewPaths(base doctor.Check, s PathsSpec) doctor.Check {
	return prepare(base, func(ctx context.Context) ([]doctor.Finding, error) { return s.run() })
}

func (s PathsSpec) run() ([]doctor.Finding, error) {
	seen := map[string]bool{}
	for _, p := range s.Paths {
		if !segmentPattern.MatchString(p.ID) || seen[p.ID] || !path.IsAbs(p.Path) {
			return nil, fmt.Errorf("invalid path specification %q: ID must follow the pattern and be unique, path must be absolute", p.ID)
		}
		seen[p.ID] = true
	}
	var out []doctor.Finding
	for _, p := range s.Paths {
		f, err := s.examine(p)
		if err != nil {
			return nil, err
		}
		if f != nil {
			out = append(out, *f)
		}
	}
	return out, nil
}

func (s PathsSpec) examine(p PathSpec) (*doctor.Finding, error) {
	full := filepath.Join(s.Root, p.Path)
	bad := func(cause, next string) *doctor.Finding {
		return &doctor.Finding{ID: "", Severity: doctor.SeverityError, Subject: p.Path, Cause: cause, NextStep: next}
	}
	suffix := func(f *doctor.Finding) *doctor.Finding { f.ID = p.ID; return f }
	info, err := os.Lstat(full)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return suffix(bad("the path does not exist", "Create it as the application's installation describes.")), nil
	case err != nil:
		return suffix(bad("the path cannot be examined: "+err.Error(), "Fix the access to the path and run the check again.")), nil
	}
	uid, gid, ok := ownerOf(info)
	if !ok {
		return suffix(&doctor.Finding{Severity: doctor.SeverityUnchecked, Subject: p.Path,
			Reason: "owner and mode are not available on this platform"}), nil
	}
	kind := "a regular file"
	if p.Dir {
		kind = "a directory"
	}
	if info.Mode().Type() == fs.ModeSymlink {
		return suffix(bad("the path is a symbolic link, not "+kind, "Replace the link with "+kind+" after checking where it points.")), nil
	}
	if p.Dir != info.IsDir() || !p.Dir && !info.Mode().IsRegular() {
		return suffix(bad("the path is not "+kind, "Move the path away and create "+kind+" in its place.")), nil
	}
	var causes []string
	if p.Owner != "" {
		id, err := lookupID(p.Owner, s.LookupUser, func(n string) (string, error) { u, err := user.Lookup(n); return idOf(u, err) })
		if err != nil {
			return suffix(bad("owner "+strconv.Quote(p.Owner)+" cannot be resolved: "+err.Error(), "Create the account or fix the specification.")), nil
		}
		if uid != id {
			causes = append(causes, fmt.Sprintf("owner is uid %d instead of %s (%d)", uid, p.Owner, id))
		}
	}
	if p.Group != "" {
		id, err := lookupID(p.Group, s.LookupGroup, func(n string) (string, error) { g, err := user.LookupGroup(n); return gidOf(g, err) })
		if err != nil {
			return suffix(bad("group "+strconv.Quote(p.Group)+" cannot be resolved: "+err.Error(), "Create the group or fix the specification.")), nil
		}
		if gid != id {
			causes = append(causes, fmt.Sprintf("group is gid %d instead of %s (%d)", gid, p.Group, id))
		}
	}
	if got := info.Mode() & modeMask; got != p.Mode&modeMask {
		causes = append(causes, fmt.Sprintf("mode is %04o instead of %04o", unixMode(got), unixMode(p.Mode&modeMask)))
	}
	if len(causes) == 0 {
		return nil, nil
	}
	f := suffix(bad(strings.Join(causes, ", "), "Set the owner, group and mode as listed."))
	f.Repair = s.repair(p, full)
	return f, nil
}

// unixMode renders the bits of m the way chmod writes them.
func unixMode(m fs.FileMode) uint32 {
	v := uint32(m.Perm())
	for bit, mask := range map[fs.FileMode]uint32{fs.ModeSetuid: 0o4000, fs.ModeSetgid: 0o2000, fs.ModeSticky: 0o1000} {
		if m&bit != 0 {
			v |= mask
		}
	}
	return v
}

func (s PathsSpec) repair(p PathSpec, full string) *doctor.Repair {
	if p.Owner != "" && !accountName.MatchString(p.Owner) || p.Group != "" && !accountName.MatchString(p.Group) {
		return nil
	}
	own := p.Owner
	switch {
	case p.Group != "" && p.Owner != "":
		own += ":" + p.Group
	case p.Group != "":
		own = ":" + p.Group
	}
	var cmds []command
	if own != "" {
		cmds = append(cmds, command{"chown", []string{"-h", own, full}})
	}
	cmds = append(cmds, command{"chmod", []string{fmt.Sprintf("%04o", unixMode(p.Mode&modeMask)), full}})
	r := rootRepair("Set owner, group and mode of "+p.Path, s.Runner, cmds...)
	run := r.Run
	r.Run = func(ctx context.Context) error {
		// The chown and chmod follow a link, so refuse a path that became one after the plan was shown.
		if info, err := os.Lstat(full); err != nil || info.Mode().Type() == fs.ModeSymlink {
			return fmt.Errorf("%s is no longer a plain path. Run the check again", p.Path)
		}
		return run(ctx)
	}
	return r
}

func lookupID(name string, inject func(string) (uint32, error), system func(string) (string, error)) (uint32, error) {
	if inject != nil {
		return inject(name)
	}
	s, err := system(name)
	if err != nil {
		return 0, err
	}
	id, err := strconv.ParseUint(s, 10, 32)
	if err != nil {
		return 0, errors.New("the account has no numeric id")
	}
	return uint32(id), nil
}

func idOf(u *user.User, err error) (string, error) {
	if err != nil {
		return "", err
	}
	return u.Uid, nil
}

func gidOf(g *user.Group, err error) (string, error) {
	if err != nil {
		return "", err
	}
	return g.Gid, nil
}
