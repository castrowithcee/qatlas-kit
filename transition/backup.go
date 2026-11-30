package transition

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const manifestName = "manifest.json"

const (
	kindFile = "file"
	kindDir  = "dir"
	kindLink = "link"
	// kindSpecial is a file of another kind found while restoring; it never enters a manifest.
	kindSpecial = "special"
)

// modeBits are the parts of a mode that a backup keeps.
const modeBits = fs.ModePerm | fs.ModeSetuid | fs.ModeSetgid | fs.ModeSticky

// backupManifest describes the backup of one transition. It is written last, so a backup without it is
// incomplete.
type backupManifest struct {
	Paths []backupPath `json:"paths"`
}

type backupPath struct {
	// Path has the root prepended.
	Path string `json:"path"`
	// Metadata marks a path whose entries are backed up without contents and restored in place.
	Metadata bool `json:"metadata,omitempty"`
	// Entries are the path itself and everything below it, each directory before its contents. A missing
	// path has none.
	Entries []backupEntry `json:"entries,omitempty"`
}

type backupEntry struct {
	// Rel is the entry below the path, empty for the path itself.
	Rel  string      `json:"rel,omitempty"`
	Kind string      `json:"kind"`
	Mode fs.FileMode `json:"mode,omitempty"`
	// UID and GID are -1 where the platform has no owners.
	UID    int    `json:"uid"`
	GID    int    `json:"gid"`
	Target string `json:"target,omitempty"`
	// Security is the DACL as SDDL where the platform has one (Windows).
	Security string `json:"security,omitempty"`
	// Data names the file of the backup that holds the contents.
	Data string `json:"data,omitempty"`
}

// backupRun hands out the backup directories of one run: <backups>/<run>/<transition>, both numbered, so
// that no later run and no reserved Windows name can collide with them. Nothing is created before the
// first save.
type backupRun struct {
	ops     fileOps
	root    string
	backups string // resolved
	dir     string // the run's directory once created
	saved   int
}

func newBackupRun(ops fileOps, root, backups string) *backupRun {
	return &backupRun{ops: ops, root: root, backups: backups}
}

// save backs up the host paths of one transition, paths with their contents and metadata without, into a
// new directory of the run and returns it. A file of another kind anywhere under the paths is an
// ErrSpecialFile error before anything is created.
func (r *backupRun) save(paths, metadata []string) (string, error) {
	m := backupManifest{Paths: make([]backupPath, 0, len(paths)+len(metadata))}
	for i, p := range slices.Concat(paths, metadata) {
		bp, err := scan(r.ops, join(r.root, p))
		if err != nil {
			return "", err
		}
		bp.Metadata = i >= len(paths)
		m.Paths = append(m.Paths, bp)
	}
	if r.dir == "" {
		dir, err := newRunDir(r.ops, r.backups)
		if err != nil {
			return "", err
		}
		r.dir = dir
	}
	r.saved++
	dir := filepath.Join(r.dir, strconv.Itoa(r.saved))
	if err := r.ops.mkdir(dir, dirMode, true); err != nil {
		return "", fmt.Errorf("create backup directory: %w", err)
	}
	files := 0
	for i := range m.Paths {
		if m.Paths[i].Metadata {
			continue
		}
		for j := range m.Paths[i].Entries {
			e := &m.Paths[i].Entries[j]
			if e.Kind != kindFile {
				continue
			}
			src := filepath.Join(m.Paths[i].Path, e.Rel)
			// shortcut: a file is copied in memory, stream it once transitions back up large files.
			data, err := r.ops.readFile(src)
			if err == nil {
				files++
				e.Data = strconv.Itoa(files)
				err = r.ops.writeFile(filepath.Join(dir, e.Data), data, fileMode, true)
			}
			if err != nil {
				return "", fmt.Errorf("back up %s: %w", src, err)
			}
		}
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err == nil {
		err = r.ops.writeFile(filepath.Join(dir, manifestName), append(data, '\n'), fileMode, true)
	}
	if err != nil {
		return "", fmt.Errorf("write backup manifest: %w", err)
	}
	return dir, nil
}

// scan describes path and everything below it without following a link.
func scan(ops fileOps, path string) (backupPath, error) {
	bp := backupPath{Path: path}
	var walk func(rel string) error
	walk = func(rel string) error {
		p := filepath.Join(path, rel)
		info, err := ops.lstat(p)
		if rel == "" && errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		uid, gid := owner(info)
		e := backupEntry{Rel: rel, Mode: info.Mode() & modeBits, UID: uid, GID: gid}
		switch {
		case info.Mode()&fs.ModeSymlink != 0:
			e.Kind, e.Mode = kindLink, 0
			if e.Target, err = ops.readlink(p); err != nil {
				return err
			}
		case info.IsDir():
			e.Kind = kindDir
		case info.Mode().IsRegular():
			e.Kind = kindFile
		default:
			return &fs.PathError{Op: "back up", Path: p, Err: ErrSpecialFile}
		}
		if e.Kind != kindLink {
			if e.Security, err = ops.security(p); err != nil {
				return err
			}
		}
		bp.Entries = append(bp.Entries, e)
		if e.Kind != kindDir {
			return nil
		}
		names, err := ops.readDir(p)
		if err != nil {
			return err
		}
		for _, name := range names {
			if err := walk(filepath.Join(rel, name)); err != nil {
				return err
			}
		}
		return nil
	}
	return bp, walk("")
}

func newRunDir(ops fileOps, backups string) (string, error) {
	if err := ops.mkdirAll(backups, dirMode, true); err != nil {
		return "", fmt.Errorf("create backups directory: %w", err)
	}
	names, err := ops.readDir(backups)
	if err != nil {
		return "", err
	}
	last := 0
	for _, name := range names {
		if n, ok := runNumber(name); ok && n > last {
			last = n
		}
	}
	dir := filepath.Join(backups, strconv.Itoa(last+1))
	if err := ops.mkdir(dir, dirMode, true); err != nil {
		return "", fmt.Errorf("create backup directory: %w", err)
	}
	return dir, nil
}

// runNumber reports whether name is the directory of a run.
func runNumber(name string) (int, bool) {
	n, err := strconv.Atoi(name)
	return n, err == nil && n > 0 && strconv.Itoa(n) == name
}

// change is an entry below a metadata path that the run created or removed and the restore left as it is.
type change struct {
	// base is the metadata path with the root prepended, rel the entry below it.
	base, rel string
	created   bool
}

// restore puts every path of the backup in dir back to its backed-up state and returns the changes it left
// under metadata paths. It stops at the first path that fails, names it, and never changes the backup.
func restore(ops fileOps, dir string) ([]change, error) {
	data, err := ops.readFile(filepath.Join(dir, manifestName))
	var m backupManifest
	if err == nil {
		err = json.Unmarshal(data, &m)
	}
	if err != nil {
		return nil, fmt.Errorf("read backup %s: %w", dir, err)
	}
	var changes []change
	for _, bp := range m.Paths {
		if bp.Metadata {
			var c []change
			c, err = restoreMetadata(ops, bp)
			changes = append(changes, c...)
		} else {
			err = restorePath(ops, dir, bp)
		}
		if err != nil {
			return changes, fmt.Errorf("restore %s: %w", bp.Path, err)
		}
	}
	return changes, nil
}

// restorePath replaces whatever is at the path with the backed-up tree. A missing parent directory is an
// error, not created. Directories and files come before links, so that a link's target is in place, which
// Windows needs to tell a directory link from a file link. Files and directories are created private, so
// that none is more open than backed up before its permissions are set. Owners, modes and DACLs come last,
// contents before their directory, so that a directory without search permission does not shut out its
// contents, and the owner before the mode, because a change of owner clears setuid and setgid.
func restorePath(ops fileOps, dir string, bp backupPath) error {
	if err := ops.removeAll(bp.Path); err != nil {
		return err
	}
	for _, e := range bp.Entries {
		p := filepath.Join(bp.Path, e.Rel)
		var err error
		switch e.Kind {
		case kindDir:
			err = ops.mkdir(p, dirMode, true)
		case kindFile:
			var data []byte
			if data, err = ops.readFile(filepath.Join(dir, e.Data)); err == nil {
				err = ops.writeFile(p, data, fileMode, true)
			}
		case kindLink:
		default:
			err = fmt.Errorf("backup of %s has unknown kind %q", p, e.Kind)
		}
		if err != nil {
			return err
		}
	}
	for _, e := range bp.Entries {
		if e.Kind == kindLink {
			if err := ops.symlink(e.Target, filepath.Join(bp.Path, e.Rel)); err != nil {
				return err
			}
		}
	}
	for i := len(bp.Entries) - 1; i >= 0; i-- {
		if err := setMetadata(ops, bp.Path, bp.Entries[i]); err != nil {
			return err
		}
	}
	return nil
}

// setMetadata sets owner, mode and DACL of the entry e below path, in this order, and of a link only the
// owner. The caller has checked that the entry there has the kind of e, so that chmod never follows a link.
func setMetadata(ops fileOps, path string, e backupEntry) error {
	p := filepath.Join(path, e.Rel)
	if e.UID >= 0 || e.GID >= 0 {
		if err := ops.lchown(p, e.UID, e.GID); err != nil {
			return err
		}
	}
	if e.Kind != kindLink {
		if err := ops.chmod(p, e.Mode); err != nil {
			return err
		}
	}
	if e.Security != "" {
		if err := ops.setSecurity(p, e.Security); err != nil {
			return err
		}
	}
	return nil
}

// restoreMetadata puts owners, modes and DACLs of the backed-up entries back on the tree at the metadata
// path without replacing anything. It compares the backup with the tree as it is now, both in pre-order: an
// entry only in the backup is removed, one only in the tree is created, and one whose kind changed is both;
// such an entry and everything below it stay as they are, and only the entry itself is returned. Entries
// come before their directory, as in restorePath.
func restoreMetadata(ops fileOps, bp backupPath) ([]change, error) {
	now, err := listKinds(ops, bp.Path)
	if err != nil {
		return nil, err
	}
	var changes []change
	var same []backupEntry
	old := bp.Entries
	for i, j := 0, 0; i < len(old) || j < len(now); {
		c := 1
		switch {
		case i == len(old):
		case j == len(now):
			c = -1
		default:
			c = compareRel(old[i].Rel, now[j].Rel)
		}
		if c == 0 && old[i].Kind == now[j].Kind {
			same = append(same, old[i])
			i, j = i+1, j+1
			continue
		}
		if c <= 0 {
			changes = append(changes, change{base: bp.Path, rel: old[i].Rel})
			i = pastSubtree(old, i)
		}
		if c >= 0 {
			changes = append(changes, change{base: bp.Path, rel: now[j].Rel, created: true})
			j = pastSubtree(now, j)
		}
	}
	for i := len(same) - 1; i >= 0; i-- {
		if err := setMetadata(ops, bp.Path, same[i]); err != nil {
			return changes, err
		}
	}
	return changes, nil
}

// listKinds lists path and everything below it in pre-order by Rel and Kind, without following a link. A
// file of another kind is listed as kindSpecial and, like a link, not entered.
func listKinds(ops fileOps, path string) ([]backupEntry, error) {
	var list []backupEntry
	var walk func(rel string) error
	walk = func(rel string) error {
		p := filepath.Join(path, rel)
		info, err := ops.lstat(p)
		if rel == "" && errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		kind := kindSpecial
		switch info.Mode().Type() {
		case fs.ModeSymlink:
			kind = kindLink
		case fs.ModeDir:
			kind = kindDir
		case 0:
			kind = kindFile
		}
		list = append(list, backupEntry{Rel: rel, Kind: kind})
		if kind != kindDir {
			return nil
		}
		names, err := ops.readDir(p)
		if err != nil {
			return err
		}
		for _, name := range names {
			if err := walk(filepath.Join(rel, name)); err != nil {
				return err
			}
		}
		return nil
	}
	return list, walk("")
}

// compareRel orders two entries as a walk in sorted names visits them: byte by byte, with the separator
// before every other byte, so that a directory's contents come before its next sibling.
func compareRel(a, b string) int {
	for i := 0; i < len(a) && i < len(b); i++ {
		x, y := a[i], b[i]
		if x == filepath.Separator {
			x = 0
		}
		if y == filepath.Separator {
			y = 0
		}
		if x != y {
			return int(x) - int(y)
		}
	}
	return len(a) - len(b)
}

// pastSubtree returns the index after the entry at i and everything below it.
func pastSubtree(list []backupEntry, i int) int {
	prefix := list[i].Rel + string(filepath.Separator)
	j := i + 1
	for j < len(list) && (list[i].Rel == "" || strings.HasPrefix(list[j].Rel, prefix)) {
		j++
	}
	return j
}

// removeBackups removes the directories of all runs below the resolved backups directory without
// following a link. Anything else there stays.
func removeBackups(ops fileOps, backups string) error {
	info, err := ops.lstat(backups)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err == nil {
		err = dirOnly(backups, info)
	}
	if err != nil {
		return err
	}
	names, err := ops.readDir(backups)
	if err != nil {
		return err
	}
	for _, name := range names {
		if _, ok := runNumber(name); ok {
			if err := ops.removeAll(filepath.Join(backups, name)); err != nil {
				return fmt.Errorf("remove backups: %w", err)
			}
		}
	}
	return nil
}
