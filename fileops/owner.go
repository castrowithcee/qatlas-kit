package fileops

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// owners says which owner a new entry gets.
type owners struct {
	files fsys.FS
	// same says that source and destination are one host, where numbers mean the same.
	same bool

	read          sync.Once
	users, groups map[string]int
	mu            sync.Mutex
	// refused holds the pairs the host did not let the user give an entry to.
	refused map[[2]int]bool
}

// windowsTick is how finely Windows keeps the time of a file.
const windowsTick = 100 * time.Nanosecond

const specialBits = fs.ModeSetuid | fs.ModeSetgid

// dress gives a new file or folder the owner, rights and time of src as far as the host lets the user, and returns
// its state. made is its state before. One from an archive belongs to who copies it.
func (r *run) dress(ctx context.Context, at string, src, made fsys.Info, archived bool) (fsys.Info, error) {
	// Owner and rights are kept where that works; they are no reason to ask for more rights.
	ctx = fsys.Quiet(ctx)
	kept := false
	if !archived {
		var err error
		if made, kept, err = r.giveTo(ctx, at, src, made); err != nil {
			return made, err
		}
	}
	const rights = fs.ModePerm | specialBits | fs.ModeSticky
	mode := src.Mode & rights
	if !kept {
		// They would run the file as somebody else than at the source.
		mode &^= specialBits
	}
	// A change of the owner may take the special bits away.
	if r.to.Can(fsys.CanRights) && (mode != made.Mode&rights || mode&specialBits != 0) {
		if err := r.to.Chmod(ctx, at, mode); err == nil {
			made.Mode = made.Mode.Type() | mode
		} else if fatal(ctx, err) {
			return made, err
		}
	}
	if err := r.to.SetModTime(ctx, at, src.ModTime); err == nil {
		if made.ModTime = src.ModTime; r.to.Can(fsys.WindowsNames) {
			made.ModTime = src.ModTime.Truncate(windowsTick)
		}
	} else if fatal(ctx, err) {
		return made, err
	}
	return made, nil
}

// giveTo gives an entry the owner and group of src, or the group alone. kept says that both are as at the source.
func (r *run) giveTo(ctx context.Context, at string, src, made fsys.Info) (now fsys.Info, kept bool, err error) {
	uid, gid, known := r.owners.of(ctx, src)
	if !known || uid == made.UID && gid == made.GID {
		return made, known, nil
	}
	for _, want := range [][2]int{{uid, gid}, {-1, gid}} {
		if r.owners.isRefused(want) {
			continue
		}
		err := r.to.Chown(ctx, at, want[0], want[1])
		if err == nil {
			if want[0] != -1 {
				made.UID, made.User = uid, src.User
			}
			made.GID, made.Group = gid, src.Group
			return made, made.UID == uid, nil
		}
		if fatal(ctx, err) {
			return made, false, err
		}
		r.owners.refuse(want)
	}
	return made, false, nil
}

// fatal tells what ends a copy from a file system or user that cannot keep a property.
func fatal(ctx context.Context, err error) bool {
	return ctx.Err() != nil || !errors.Is(err, fsys.ErrPermission) && !errors.Is(err, fsys.ErrUnsupported) && !errors.Is(err, fsys.ErrInvalid)
}

func (o *owners) isRefused(ids [2]int) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.refused[ids]
}

func (o *owners) refuse(ids [2]int) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.refused == nil {
		o.refused = map[[2]int]bool{}
	}
	o.refused[ids] = true
}

// of returns the numbers the owner and group of src have at the destination. Between two hosts only names count,
// since the same number may belong to someone else there.
func (o *owners) of(ctx context.Context, src fsys.Info) (uid, gid int, known bool) {
	if o.same {
		return src.UID, src.GID, true
	}
	o.read.Do(func() {
		o.users, o.groups = ids(ctx, o.files, "/etc/passwd"), ids(ctx, o.files, "/etc/group")
	})
	uid, isUser := o.users[src.User]
	gid, isGroup := o.groups[src.Group]
	return uid, gid, isUser && isGroup
}

// maxAccounts bounds the list of users a host sends.
const maxAccounts = 4 << 20

// ids reads the numbers by name from a file such as /etc/passwd. A host without one knows no names.
func ids(ctx context.Context, files fsys.FS, name string) map[string]int {
	f, err := files.Open(ctx, name)
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()
	text, err := io.ReadAll(io.NewSectionReader(fsys.ReaderAt(ctx, f), 0, maxAccounts))
	if err != nil {
		return nil
	}
	return parseIDs(string(text))
}

func parseIDs(text string) map[string]int {
	out := map[string]int{}
	for line := range strings.Lines(text) {
		if fields := strings.Split(line, ":"); len(fields) > 2 && fields[0] != "" {
			if id, err := strconv.Atoi(fields[2]); err == nil {
				out[fields[0]] = id
			}
		}
	}
	return out
}
