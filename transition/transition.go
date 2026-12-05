package transition

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var (
	// ErrInvalid marks a register or options that are refused before anything is touched.
	ErrInvalid = errors.New("invalid transition register or options")
	// ErrLink marks a link at a path that the package does not follow.
	ErrLink = errors.New("path is a link")
	// ErrLogDamaged marks a log that cannot be read as a log of this package.
	ErrLogDamaged = errors.New("transition log is damaged")
	// ErrLogNewer marks a log written in a newer format than this program knows.
	ErrLogNewer = errors.New("transition log has a newer format")
	// ErrSpecialFile marks a device, socket, FIFO or other file under a transition's path that is neither a
	// regular file, a directory nor a link and therefore cannot be backed up.
	ErrSpecialFile = errors.New("file of a kind that cannot be backed up")
	// ErrBackupsKept marks a run that made and recorded every transition but could not remove the backups.
	ErrBackupsKept = errors.New("transitions are made, but the backups could not be removed")

	idPattern = regexp.MustCompile(`^[a-z0-9]+(?:[.-][a-z0-9]+)*$`)
)

const maxIDLength = 64

// Transition is one step that brings a host from an earlier release to the current one.
type Transition struct {
	// ID names the transition in the log for good.
	ID string
	// Done reports whether the host already has the transition.
	Done func(ctx context.Context, h Host) (bool, error)
	// Apply makes the transition.
	Apply func(ctx context.Context, h Host) error
	// Paths are the host paths that Apply may change. They are backed up with their contents.
	Paths []string
	// MetadataPaths are host paths below which Apply changes only owners and permissions. They are backed up
	// without contents.
	MetadataPaths []string
	// Undo takes back what Apply changed outside Paths, including any change below MetadataPaths other than
	// owners and permissions. It is optional.
	Undo func(ctx context.Context, h Host) error
}

// Options configure one run.
type Options struct {
	// Root is prepended to every host path. It is empty in production.
	Root string
	// Log is the host path of the log file.
	Log string
	// Backups is the host path of the directory that holds the backups of runs.
	Backups string
	// Version is the program version recorded with each transition.
	Version string
	// Report receives one line per transition and the transitions' own lines.
	Report io.Writer

	ops fileOps
}

// layout holds the resolved paths of a run, with Root prepended.
type layout struct {
	log, lock, backups string
}

const lockSuffix = ".lock"

// check refuses an invalid register or options before anything is touched.
func check(list []Transition, o Options) (layout, error) {
	if o.Root != "" && (!filepath.IsAbs(o.Root) || filepath.Clean(o.Root) != o.Root) {
		return layout{}, fmt.Errorf("%w: root %q is not an absolute, clean path", ErrInvalid, o.Root)
	}
	if err := checkHostPath(o.Log); err != nil {
		return layout{}, fmt.Errorf("%w: log: %v", ErrInvalid, err)
	}
	if err := checkHostPath(o.Backups); err != nil {
		return layout{}, fmt.Errorf("%w: backups: %v", ErrInvalid, err)
	}
	if o.Version == "" {
		return layout{}, fmt.Errorf("%w: program version is empty", ErrInvalid)
	}
	lock := o.Log + lockSuffix
	reserved := []string{o.Log, lock, o.Backups}
	if overlap(o.Backups, o.Log) || overlap(o.Backups, lock) {
		return layout{}, fmt.Errorf("%w: backups %s overlap the log %s or its lock file", ErrInvalid, o.Backups, o.Log)
	}
	seen := make(map[string]bool, len(list))
	for i, t := range list {
		if err := checkID(t.ID); err != nil {
			return layout{}, fmt.Errorf("%w: transition %d: %v", ErrInvalid, i+1, err)
		}
		if seen[t.ID] {
			return layout{}, fmt.Errorf("%w: transition %s is registered twice", ErrInvalid, t.ID)
		}
		seen[t.ID] = true
		if t.Done == nil || t.Apply == nil {
			return layout{}, fmt.Errorf("%w: transition %s lacks Done or Apply", ErrInvalid, t.ID)
		}
		paths := slices.Concat(t.Paths, t.MetadataPaths)
		for j, p := range paths {
			if err := checkHostPath(p); err != nil {
				return layout{}, fmt.Errorf("%w: transition %s: %v", ErrInvalid, t.ID, err)
			}
			for _, r := range reserved {
				if overlap(p, r) {
					return layout{}, fmt.Errorf("%w: transition %s: path %s overlaps %s", ErrInvalid, t.ID, p, r)
				}
			}
			for _, q := range paths[:j] {
				if overlap(p, q) {
					return layout{}, fmt.Errorf("%w: transition %s: paths %s and %s overlap", ErrInvalid, t.ID, q, p)
				}
			}
		}
	}
	return layout{
		log:     join(o.Root, o.Log),
		lock:    join(o.Root, lock),
		backups: join(o.Root, o.Backups),
	}, nil
}

func checkID(id string) error {
	if len(id) > maxIDLength || !idPattern.MatchString(id) {
		return fmt.Errorf("id %q is not 1 to %d lower-case letters and digits separated by single dots or hyphens",
			id, maxIDLength)
	}
	return nil
}

func checkHostPath(p string) error {
	if p == "" || !filepath.IsAbs(p) || filepath.Clean(p) != p {
		return fmt.Errorf("path %q is not an absolute, clean path", p)
	}
	if filepath.Dir(p) == p {
		return fmt.Errorf("path %q is the root of a file system", p)
	}
	return nil
}

// overlap reports whether a and b are the same path or one lies inside the other.
func overlap(a, b string) bool {
	inside := func(p, dir string) bool { return strings.HasPrefix(p, dir+string(filepath.Separator)) }
	return a == b || inside(a, b) || inside(b, a)
}

// join prepends root to a checked host path. Under a root the volume name is dropped, so that a Windows
// path such as C:\data lands at <root>\data.
func join(root, p string) string {
	if root == "" {
		return p
	}
	return filepath.Join(root, p[len(filepath.VolumeName(p)):])
}

func hostPath(root, p string) (string, error) {
	if err := checkHostPath(p); err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	return join(root, p), nil
}
