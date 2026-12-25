package archive

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"
	"time"
)

// What is wrong with an archive or an entry; test for them with errors.Is.
var (
	// ErrNoArchive means that the content of a file is no archive of a known format.
	ErrNoArchive = errors.New("the file is no archive")
	ErrDamaged   = errors.New("the archive is damaged")
	// ErrTooLarge means that an archive goes beyond MaxEntries or MaxBytes of the options, or that its directory takes
	// too much memory.
	ErrTooLarge = errors.New("the archive is larger than allowed")
	// ErrChanged means that something else changed a file while it was read.
	ErrChanged   = errors.New("the file changed while it was read")
	ErrEncrypted = errors.New("the entry is protected by a password")
	// ErrUnsafe is the reason for an entry whose place is not allowed: an absolute name, one with "..", or one that
	// another entry takes.
	ErrUnsafe = errors.New("the place of the entry is not allowed")
	// ErrOutside is the reason for a link that leads out of the unpacked folder, or may do so.
	ErrOutside = errors.New("the link leads out of the folder")
	// ErrSpecial is the reason for a device, a pipe or a socket, and for what else is no file, folder or link.
	ErrSpecial = errors.New("a device, pipe or socket stays out")
	// ErrReplaced is the reason for an entry that a later one of the same name replaces.
	ErrReplaced = errors.New("a later entry of the archive has the same name")
)

// Info describes an entry of an archive or of a folder.
type Info struct {
	// Name is the last element of the path.
	Name string
	Size int64
	// Mode holds the type, the permissions and the setuid, setgid and sticky bits.
	Mode    fs.FileMode
	ModTime time.Time
	// UID and GID are the numbers of owner and group, -1 where unknown, User and Group their names, empty where
	// unknown.
	UID, GID    int
	User, Group string
	// Link is the target of a symlink as stored, with slashes.
	Link string
}

// sameContent reports whether i and o tell of the same content. Some ways to a file know only whole seconds, so a time
// without a fraction equals any time within its second.
func (i Info) sameContent(o Info) bool {
	if i.Size != o.Size {
		return false
	}
	if i.ModTime.Nanosecond() == 0 || o.ModTime.Nanosecond() == 0 {
		return i.ModTime.Unix() == o.ModTime.Unix()
	}
	return i.ModTime.Equal(o.ModTime)
}

// File is a regular file open for reading. It is safe for concurrent use.
type File interface {
	// ReadAt behaves like the one of io.ReaderAt and ends when ctx does.
	ReadAt(ctx context.Context, p []byte, off int64) (int, error)
	// Stat describes the open file, also after another one took its name.
	Stat(ctx context.Context) (Info, error)
	Close() error
}

// Source reads a tree of files. Names are relative with slashes, "." is the top. Local and Archive are one.
//
// An error is fs.ErrNotExist for a missing entry, and its text quotes every name, as %q does.
type Source interface {
	// Lstat describes the entry itself, also when it is a link, whose target is in Info.Link then.
	Lstat(ctx context.Context, name string) (Info, error)
	// List describes what a folder holds as Lstat does, in no particular order.
	List(ctx context.Context, name string) ([]Info, error)
	// Open opens a regular file; anything else is errors.ErrUnsupported.
	Open(ctx context.Context, name string) (File, error)
}

// Compression is a way to pack a tar archive beside gzip, which is always known.
type Compression struct {
	// Format names such an archive, for example "tar.zst".
	Format string
	// Endings are those of its files, for example ".tar.zst" and ".tzst".
	Endings []string
	// Match reports whether head, the first 512 bytes of a file or all of a shorter one, may begin such a file.
	Match func(head []byte) bool
	// NewReader unpacks. As nobody closes the result, it must not start a goroutine or hold more than memory, and
	// has to limit the memory that the packed data can ask for.
	NewReader func(packed io.Reader) (io.Reader, error)
	// Trailing is the error of the reader at data after the packed one that is packed in no such way. It is ignored
	// behind a complete archive, as programs do. Without it such data is damage.
	Trailing error
	// NewWriter packs, and nil means that Pack cannot. Its Close ends the packed data and not out. As nobody closes the
	// result after an error, it must not start a goroutine or hold more than memory.
	NewWriter func(out io.Writer) (io.WriteCloser, error)
}

// The limits that apply where the options set none.
const (
	DefaultMaxEntries = 100_000
	DefaultMaxBytes   = 4 << 30
)

// Options tune Read. The zero value is safe.
type Options struct {
	// Compressions are read beside gzip.
	Compressions []Compression
	// MaxEntries is how many entries an archive may have, with the folders that only the names of others tell of; 0
	// means DefaultMaxEntries.
	MaxEntries int
	// MaxBytes is how much an archive may unpack to; 0 means DefaultMaxBytes. What counts is what really comes out:
	// one pass through a packed tar archive with its headers, and all that Unpack writes.
	MaxBytes int64
	// Cache is shared with other archives; nil means one of its own.
	Cache *Cache
	// Progress takes how much of the file is read, which only takes long for a packed tar archive.
	Progress func(done, total int64)
}

func (o Options) check() (Options, error) {
	if o.MaxEntries < 0 || o.MaxBytes < 0 {
		return o, errors.New("archive: a limit is negative")
	}
	o.MaxEntries = cmp.Or(o.MaxEntries, DefaultMaxEntries)
	o.MaxBytes = cmp.Or(o.MaxBytes, DefaultMaxBytes)
	if o.Cache == nil {
		o.Cache = &Cache{}
	}
	return o, checkCompressions(o.Compressions)
}

func checkCompressions(more []Compression) error {
	for _, c := range more {
		if c.Format == "" || c.Match == nil || c.NewReader == nil {
			return fmt.Errorf("archive: the compression %q is incomplete", c.Format)
		}
	}
	return nil
}

// Archive is the directory of an archive that is open. It is a Source of what the archive holds and safe for
// concurrent use. The file stays with the caller, who closes it after the last use.
//
// An entry whose name is absolute or holds "..", or that collides with another one, is in the top folder under a name
// that tells where it wanted to go, with fs.ModeIrregular in its mode, and cannot be opened.
type Archive struct {
	cat   *catalog
	file  File
	cache *Cache
}

var _ Source = (*Archive)(nil)

// Read reads the directory of the archive in file. A packed tar archive is unpacked once for that.
func Read(ctx context.Context, file File, opts Options) (*Archive, error) {
	opts, err := opts.check()
	if err != nil {
		return nil, err
	}
	info, err := file.Stat(ctx)
	if err != nil {
		return nil, err
	}
	cat, err := load(ctx, file, info, opts)
	if err != nil {
		return nil, err
	}
	return &Archive{cat: cat, file: file, cache: opts.Cache}, nil
}

// Over is the same archive read through file, so that a directory can be kept while its file is closed. A file with
// other content is ErrChanged.
func (a *Archive) Over(ctx context.Context, file File) (*Archive, error) {
	info, err := file.Stat(ctx)
	if err != nil {
		return nil, err
	}
	if !info.sameContent(a.cat.archive) {
		return nil, ErrChanged
	}
	return &Archive{cat: a.cat, file: file, cache: a.cache}, nil
}

// Format is "zip", "tar", "tar.gz" or that of a Compression.
func (a *Archive) Format() string { return a.cat.format.name }

// Detect tells by the content what file is, as Archive.Format does, or "" for no archive. Of the options only the
// compressions count.
func Detect(ctx context.Context, file File, opts Options) (string, error) {
	if err := checkCompressions(opts.Compressions); err != nil {
		return "", err
	}
	info, err := file.Stat(ctx)
	if err != nil {
		return "", err
	}
	src := newSource(ctx, file, info.Size)
	found, err := detect(src, info.Name, formats(opts.Compressions))
	if err != nil {
		return "", src.fail("", err)
	}
	return found.name, nil
}

// Stem is name without the ending of an archive, such as for the folder it goes to. It is not ok for any other name.
func Stem(name string, more ...Compression) (stem string, ok bool) {
	for _, f := range formats(more) {
		if stem, ok := f.stem(name); ok {
			return stem, true
		}
	}
	return name, false
}

func (f format) stem(name string) (string, bool) {
	for _, ending := range f.endings {
		if at := len(name) - len(ending); at > 0 && strings.EqualFold(name[at:], ending) {
			return name[:at], true
		}
	}
	return name, false
}
