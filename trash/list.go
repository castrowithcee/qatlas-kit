package trash

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

const (
	infoEnding = ".trashinfo"
	infoHead   = "[Trash Info]"
	infoTime   = "2006-01-02T15:04:05"
	// keyChange holds the time of the last change of an entry. The Finder knows nothing of the information beside an
	// entry, and may have put another one in its place.
	keyChange = "X-Trash-Changed"
	maxInfo   = 64 << 10
)

// write is the information about item as the specification has it.
func (t *Trash) write(at *folder, item Item) string {
	from := item.From
	if at.top != "" {
		from = strings.TrimPrefix(strings.TrimPrefix(from, at.top), "/")
	}
	text := fmt.Sprintf("%s\nPath=%s\nDeletionDate=%s\n", infoHead, (&url.URL{Path: from}).EscapedPath(), item.Deleted.In(t.zone).Format(infoTime))
	if t.mac {
		text += fmt.Sprintf("%s=%d\n", keyChange, item.State.ModTime.Unix())
	}
	return text
}

// fields are the values of an information. The first one of each counts.
func fields(text string) map[string]string {
	lines, out := strings.Split(text, "\n"), map[string]string{}
	if strings.TrimSpace(lines[0]) != infoHead {
		return out
	}
	for _, line := range lines[1:] {
		key, value, ok := strings.Cut(line, "=")
		if _, twice := out[key]; ok && !twice {
			out[key] = value
		}
	}
	return out
}

// parse reads text into item. What makes no sense stays empty.
func (t *Trash) parse(at *folder, text string, item *Item) {
	known := fields(text)
	if changed, ok := known[keyChange]; ok && changed != strconv.FormatInt(item.State.ModTime.Unix(), 10) {
		return
	}
	if when, err := time.ParseInLocation(infoTime, known["DeletionDate"], t.zone); err == nil {
		item.Deleted = when
	}
	from, err := url.PathUnescape(known["Path"])
	if err != nil || from == "" || strings.ContainsRune(from, 0) || slices.Contains(strings.Split(from, "/"), "..") {
		return
	}
	if at.top != "" {
		// Somebody else may have written it, such as on a disk that was lent. It must not lead elsewhere.
		if !path.IsAbs(from) {
			from = path.Join(at.top, from)
		}
		if !within(from, at.top) {
			return
		}
	}
	if path.IsAbs(from) && path.Clean(from) != "/" {
		item.From = path.Clean(from)
	}
}

// parallel is how many files are read at once, so that a distant host does not answer one after the other.
const parallel = 8

// List returns everything in the trashes of the user, the newest first. A trash that cannot be read is left out unless
// it is the one in the home directory.
func (t *Trash) List(ctx context.Context) ([]Item, error) {
	if t.none != nil {
		return nil, &noTrash{t.none}
	}
	if t.recycler != nil {
		return t.listRecycled(ctx)
	}
	ctx = t.rights(ctx)
	out, err := t.listOne(ctx, t.home)
	if err != nil && !errors.Is(err, fsys.ErrNotExist) {
		return nil, err
	}
	tops, _ := t.tops()
	slices.Sort(tops)
	for _, top := range slices.Compact(tops) {
		for _, at := range t.foldersOf(ctx, top) {
			if at.dir == t.home.dir {
				continue
			}
			if items, err := t.listOne(ctx, at); err == nil {
				out = append(out, items...)
			}
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
	}
	newestFirst(out)
	return out, nil
}

func newestFirst(items []Item) {
	slices.SortStableFunc(items, func(a, b Item) int {
		if c := b.Deleted.Compare(a.Deleted); c != 0 {
			return c
		}
		return strings.Compare(a.Path, b.Path)
	})
}

func (t *Trash) listOne(ctx context.Context, at *folder) ([]Item, error) {
	for _, dir := range []string{at.dir, at.files} {
		if err := t.own(ctx, dir, false); err != nil {
			return nil, err
		}
	}
	found, err := fsys.Entries(ctx, t.files, at.files)
	if err != nil {
		return nil, err
	}
	infos := map[string]fsys.Info{}
	if t.own(ctx, at.infos, false) == nil {
		if infos, err = fsys.Entries(ctx, t.files, at.infos); err != nil {
			return nil, err
		}
	}
	var out []Item
	for name, state := range found {
		if t.mac && at.top == "" && (name == macInfos || name == ".DS_Store") {
			continue
		}
		item := Item{Path: path.Join(at.files, name), Dir: at.dir, State: state, Root: t.root}
		if infos[name+infoEnding].Mode.IsRegular() && infos[name+infoEnding].Name != "" {
			item.info = path.Join(at.infos, name+infoEnding)
		}
		out = append(out, item)
	}
	t.readInfos(ctx, out, func(text string, item *Item) { t.parse(at, text, item) })
	return out, ctx.Err()
}

// readInfos reads the information of every item and gives it to parse.
func (t *Trash) readInfos(ctx context.Context, out []Item, parse func(string, *Item)) {
	var workers sync.WaitGroup
	room := make(chan struct{}, parallel)
	for i := range out {
		if out[i].info == "" {
			continue
		}
		room <- struct{}{}
		workers.Go(func() {
			defer func() { <-room }()
			if text, err := read(ctx, t.files, out[i].info, maxInfo); err == nil {
				parse(text, &out[i])
			}
		})
	}
	workers.Wait()
}

// rightsOf are those for what lies in a trash. The Recycle Bin of Windows gets never more than those of the user.
func rightsOf(ctx context.Context, files fsys.FS, item Item) context.Context {
	switch {
	case files.Can(fsys.WindowsNames):
		return fsys.OwnRights(ctx)
	case item.Root:
		return fsys.AsRoot(ctx)
	}
	return ctx
}

// Restore moves item out of its trash to the path to. It replaces a file there only with over; otherwise that is
// fsys.ErrExist.
func Restore(ctx context.Context, files fsys.FS, item Item, to string, over bool) error {
	ctx = rightsOf(ctx, files, item)
	move := files.Rename
	if over {
		move = files.RenameOver
	}
	if err := move(ctx, item.Path, to); err != nil {
		return err
	}
	forget(ctx, files, item)
	return nil
}

// Delete deletes item for good.
func Delete(ctx context.Context, files fsys.FS, item Item) error {
	ctx = rightsOf(ctx, files, item)
	if err := Erase(ctx, files, item.Path); err != nil {
		return err
	}
	forget(ctx, files, item)
	return nil
}

// forget removes the information about an item that has left the trash. Without its entry nobody minds one that stays.
func forget(ctx context.Context, files fsys.FS, item Item) {
	if item.info == "" {
		return
	}
	ctx, stop := context.WithTimeout(context.WithoutCancel(ctx), cleanupTime)
	defer stop()
	_ = files.Remove(ctx, item.info)
}

// Erase deletes an entry for good, with all it holds. It deletes a link and never what that leads to.
func Erase(ctx context.Context, files fsys.FS, name string) error {
	info, err := files.Lstat(ctx, name)
	if err != nil {
		return err
	}
	return erase(ctx, files, name, info)
}

func erase(ctx context.Context, files fsys.FS, name string, info fsys.Info) error {
	if info.Mode.IsDir() {
		if err := empty(ctx, files, name); err != nil {
			return err
		}
	}
	err := files.Remove(ctx, name)
	if errors.Is(err, fsys.ErrNotExist) {
		return nil
	}
	return err
}

// empty deletes what a folder holds.
func empty(ctx context.Context, files fsys.FS, dir string) error {
	// Something may have put a link in its place since its parent was read.
	info, err := files.Lstat(ctx, dir)
	if err != nil {
		return err
	}
	if !info.Mode.IsDir() {
		return &fsys.Error{Op: fsys.OpRemove, Path: dir, Kind: fsys.ErrChanged}
	}
	const all fs.FileMode = 0o700
	if info.Mode&all != all {
		// A folder without these rights keeps its entries, also from its owner. Where this fails, the next call says so.
		_ = files.Chmod(fsys.OwnRights(ctx), dir, info.Mode|all)
	}
	found, err := fsys.Entries(ctx, files, dir)
	if err != nil {
		return err
	}
	var below []string
	for name := range found {
		below = append(below, name)
	}
	errs := make([]error, len(below))
	var workers sync.WaitGroup
	room := make(chan struct{}, parallel)
	for i, name := range below {
		if found[name].Mode.IsDir() {
			errs[i] = erase(ctx, files, path.Join(dir, name), found[name])
			continue
		}
		room <- struct{}{}
		workers.Go(func() {
			defer func() { <-room }()
			errs[i] = erase(ctx, files, path.Join(dir, name), found[name])
		})
	}
	workers.Wait()
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}
