package trash

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"io/fs"
	"math"
	"path"
	"slices"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/recyclebin"
)

// The Recycle Bin keeps each entry as $R with six random characters and its old ending, and beside it the information
// under the same name with $I.
const (
	dataMark = "$R"
	infoMark = "$I"
	// The information is the version, the size in bytes and the time as 64 bit, and since version 2 the length of the old
	// path in UTF-16 units with the zero behind it. The path comes last. Version 1 gives it a fixed room.
	versionFixed, versionLength = 1, 2
	infoFixed                   = 24
	infoLength                  = infoFixed + 4
)

// recycler finds the Recycle Bins.
type recycler interface {
	all() ([]recyclebin.Bin, error)
	// of returns the one for the entries of the folder dir, a path without links.
	of(dir string) (recyclebin.Bin, error)
	check(recyclebin.Bin) error
	make(recyclebin.Bin) error
}

// device is the recycler of this device.
type device struct{}

func (device) all() ([]recyclebin.Bin, error)        { return recyclebin.All() }
func (device) of(dir string) (recyclebin.Bin, error) { return recyclebin.Of(dir) }
func (device) check(b recyclebin.Bin) error          { return b.Check() }
func (device) make(b recyclebin.Bin) error           { return b.Make() }

// recycle moves the entry at name into the Recycle Bin of its volume.
func (t *Trash) recycle(ctx context.Context, name string) (Item, error) {
	state, err := t.files.Lstat(ctx, name)
	if err != nil {
		return Item{}, err
	}
	parent, err := fsys.RealPath(ctx, t.files, path.Dir(name))
	if err != nil {
		return Item{}, err
	}
	src := path.Join(parent, path.Base(name))
	if parent == "/" {
		return Item{}, &noTrash{ErrInTrash} // a whole drive
	}
	bin, err := t.recycler.of(parent)
	if err != nil {
		return Item{}, &noTrash{recycleReason(err)}
	}
	if top := path.Dir(bin.Dir); inFold(src, top) || inFold(top, src) {
		return Item{}, &noTrash{ErrInTrash}
	}
	size, err := t.sizeOf(ctx, src, state)
	if err != nil {
		return Item{}, err
	}
	// Windows would delete it for good as soon as it tidies up.
	if size > bin.Limit {
		return Item{}, &noTrash{ErrTooLarge}
	}
	if err := t.makeBin(bin); err != nil {
		return Item{}, &noTrash{recycleReason(err)}
	}
	item := Item{Dir: bin.Dir, From: src, Deleted: time.Now().Truncate(time.Second), State: state}
	info := recycleInfo(item, size)
	for range maxTries {
		rest := rand.Text()[:6] + endingOf(src)
		item.Path, item.info = path.Join(bin.Dir, dataMark+rest), path.Join(bin.Dir, infoMark+rest)
		// The information comes first: it reserves the name.
		err := t.files.Create(ctx, item.info, 0o600, strings.NewReader(info))
		if errors.Is(err, fsys.ErrExist) {
			continue
		}
		if err != nil {
			return Item{}, unusable(ctx, err)
		}
		if err = t.files.Rename(ctx, src, item.Path); err == nil {
			item.State.Name = path.Base(item.Path)
			return item, nil
		}
		t.drop(ctx, item.info)
		if !errors.Is(err, fsys.ErrExist) {
			return Item{}, err
		}
	}
	return Item{}, &noTrash{&fsys.Error{Op: fsys.OpCreate, Path: bin.Dir, Kind: fsys.ErrExist}}
}

// makeBin lets only one call make a Recycle Bin.
func (t *Trash) makeBin(b recyclebin.Bin) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.recycler.make(b)
}

// recycleReason is err as a reason of this package where it has one.
func recycleReason(err error) error {
	for _, known := range [][2]error{{recyclebin.ErrNone, ErrFileSystem}, {recyclebin.ErrOff, ErrOff}, {recyclebin.ErrForeign, ErrForeign},
		{fs.ErrPermission, fsys.ErrPermission}} {
		if errors.Is(err, known[0]) {
			return known[1]
		}
	}
	return err
}

// sizeOf is the size of an entry with all it holds. What the user may not read counts as nothing.
func (t *Trash) sizeOf(ctx context.Context, name string, info fsys.Info) (int64, error) {
	if !info.Mode.IsDir() {
		return info.Size, nil
	}
	found, err := fsys.Entries(ctx, t.files, name)
	if errors.Is(err, fsys.ErrPermission) || errors.Is(err, fsys.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	var sum int64
	for _, one := range found {
		size, err := t.sizeOf(ctx, path.Join(name, one.Name), one)
		if err != nil {
			return 0, err
		}
		sum += size
	}
	return sum, nil
}

// endingOf is the ending Windows keeps, which also is the whole of a name such as ".profile".
func endingOf(name string) string {
	ending := path.Ext(name)
	if len(ending) > 100 || strings.Contains(ending, " ") {
		return ""
	}
	return ending
}

// The time of Windows counts 100 nanoseconds from 1601 on.
const (
	ticksPerSecond = 10_000_000
	ticksToUnix    = 11_644_473_600
)

func recycleInfo(item Item, size int64) string {
	old := append(utf16.Encode([]rune(windowsPath(item.From))), 0)
	out := binary.LittleEndian.AppendUint64(nil, versionLength)
	out = binary.LittleEndian.AppendUint64(out, uint64(size))
	out = binary.LittleEndian.AppendUint64(out, uint64((item.Deleted.Unix()+ticksToUnix)*ticksPerSecond))
	out = binary.LittleEndian.AppendUint32(out, uint32(len(old)))
	for _, unit := range old {
		out = binary.LittleEndian.AppendUint16(out, unit)
	}
	return string(out)
}

// parseRecycled reads text into item. What makes no sense stays empty.
func parseRecycled(top, text string, item *Item) {
	raw := []byte(text)
	if len(raw) < infoFixed {
		return
	}
	var old []byte
	switch binary.LittleEndian.Uint64(raw) {
	case versionFixed:
		old = raw[infoFixed:]
	case versionLength:
		if len(raw) < infoLength {
			return
		}
		old = raw[infoLength:]
		if n := uint64(binary.LittleEndian.Uint32(raw[infoFixed:])) * 2; n < uint64(len(old)) {
			old = old[:n]
		}
	default:
		return
	}
	if ticks := binary.LittleEndian.Uint64(raw[16:]); ticks <= math.MaxInt64 {
		item.Deleted = time.Unix(int64(ticks)/ticksPerSecond-ticksToUnix, 0)
	}
	var units []uint16
	for i := 0; i+1 < len(old); i += 2 {
		unit := binary.LittleEndian.Uint16(old[i:])
		if unit == 0 {
			break
		}
		units = append(units, unit)
	}
	item.From = originOnVolume(top, string(utf16.Decode(units)))
}

// originOnVolume is the path of fsys for an old path on the volume at top, or "" where it leads elsewhere. The drive may
// have had another letter then.
func originOnVolume(top, old string) string {
	drive, rest, ok := strings.Cut(old, `:\`)
	if !ok || len(drive) != 1 || rest == "" || strings.Contains(rest, "/") {
		return ""
	}
	for elem := range strings.SplitSeq(rest, `\`) {
		if fsys.WindowsName(elem) != nil || elem == "" {
			return ""
		}
	}
	rest = strings.ReplaceAll(rest, `\`, "/")
	if at := "/" + strings.ToUpper(drive) + ":/" + rest; inFold(at, top) && len(at) > len(top)+1 {
		return at
	}
	if path.Dir(top) == "/" {
		return path.Join(top, rest)
	}
	return ""
}

// windowsPath writes a path on a drive as Windows does, on any system.
func windowsPath(name string) string {
	return strings.ReplaceAll(strings.TrimPrefix(name, "/"), "/", `\`)
}

// inFold is within for the names of Windows, which ignore case.
func inFold(p, dir string) bool { return within(strings.ToLower(p), strings.ToLower(dir)) }

// listRecycled is List on Windows. A Recycle Bin that cannot be read is left out.
func (t *Trash) listRecycled(ctx context.Context) ([]Item, error) {
	ctx = t.rights(ctx)
	bins, err := t.recycler.all()
	if err != nil {
		return nil, err
	}
	var out []Item
	for _, bin := range bins {
		if t.recycler.check(bin) != nil {
			continue
		}
		found, err := fsys.Entries(ctx, t.files, bin.Dir)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			continue
		}
		var items []Item
		for name, state := range found {
			rest, ok := strings.CutPrefix(name, dataMark)
			// The Explorer shows nothing without its information either.
			if info, known := found[infoMark+rest]; ok && known && info.Mode.IsRegular() {
				items = append(items, Item{Path: path.Join(bin.Dir, name), Dir: bin.Dir, State: state, info: path.Join(bin.Dir, info.Name)})
			}
		}
		t.readInfos(ctx, items, func(text string, item *Item) { parseRecycled(bin.Top, text, item) })
		out = append(out, slices.DeleteFunc(items, func(i Item) bool { return i.Deleted.IsZero() })...)
	}
	newestFirst(out)
	return out, ctx.Err()
}
