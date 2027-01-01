package fsys

import (
	"context"
	"io"
	"io/fs"
	"time"
)

// FS reaches the files and commands of one host.
//
// Paths are absolute and separated by slashes; anything else is ErrInvalid. A way does not clean a path, so ".."
// after a symlink means what it means to the host. Every failed call returns an *Error, except io.EOF and what
// the reader or writer of the caller returned.
//
// Every call ends when its context does, at the latest after the block or entry in progress.
type FS interface {
	// Can reports whether this way offers c. Without it the calls that need c fail with ErrUnsupported.
	Can(c Capability) bool
	// Home is the home directory of the user on the host.
	Home(ctx context.Context) (string, error)
	Reader
	Writer
	Runner
}

// Rooted is a way that can be handed a service with the rights of root. Root reports whether it was: then all calls on
// files have those rights and none those of the user, so calls with OwnRights fail. The rights of commands are those of
// whatever runs them. A way that reaches a host as a user who is root is not meant: those are the rights of its user.
type Rooted interface{ Root() bool }

// Capability is something not every way offers.
type Capability int

const (
	// CanRun is Runner.Run.
	CanRun Capability = iota + 1
	// CanSpace is Reader.Space.
	CanSpace
	// CanSymlink is Writer.Symlink.
	CanSymlink
	// CanRoot means that the way can get the rights of root, or of an administrator on Windows, where those of the user
	// do not do. A Rooted way has no rights of the user to go beyond and does not offer it.
	CanRoot
	// CanRights is Writer.Chmod and Writer.Chown. Without it the permissions in Info.Mode say only whether the entry
	// may be changed at all and are what a copy on another host gets, and UID and GID are -1.
	CanRights
	// WindowsNames is a limit: the way makes only entries with a name that Windows allows, see CheckName. A host with
	// it runs Windows, so its commands are not those of Unix.
	WindowsNames
	// CanSecurity is Reader.Security, Reader.Identity, Reader.Accounts and Writer.SetSecurity, which only Windows has.
	CanSecurity
)

// Reader reads files and directories.
type Reader interface {
	// List opens a directory for reading in parts.
	List(ctx context.Context, path string) (Listing, error)
	// Stat describes what path leads to, following symlinks. A link that leads nowhere is ErrNotExist.
	Stat(ctx context.Context, path string) (Info, error)
	// Lstat describes path itself, also when it is a symlink.
	Lstat(ctx context.Context, path string) (Info, error)
	// ReadLink returns the target of a symlink exactly as stored, on Windows with slashes and the paths of this package.
	ReadLink(ctx context.Context, path string) (string, error)
	// Open opens a regular file for reading; anything else is ErrUnsupported.
	Open(ctx context.Context, path string) (File, error)
	// Space describes the file system that holds path.
	Space(ctx context.Context, path string) (Space, error)
	// Security describes what Windows keeps about who may do what with the entry at path. Unlike Stat it never follows
	// a symlink at the end of path: the rights are those of the link itself.
	Security(ctx context.Context, path string) (Security, error)
	// Identity is the user with all groups, as Windows knows them.
	Identity(ctx context.Context) (Identity, error)
	// Accounts finds an account of Windows for each of asked, which is a name or a SID. A SID without a name is its own
	// name, and a name nobody has gives an Account without a SID.
	Accounts(ctx context.Context, asked []string) ([]Account, error)
}

// Writer changes files and directories.
type Writer interface {
	// Create makes a new file with everything content returns until io.EOF. The file appears under path only
	// when it is complete, and never in place of something else: that is ErrExist. The host takes its umask off
	// perm. A Read of content that blocks delays the end of the context.
	Create(ctx context.Context, path string, perm fs.FileMode, content io.Reader) error
	// Replace puts content in place of what the regular file at path holds and returns its new state. It
	// follows symlinks and keeps the inode, and with it owner, mode, ACL, security context and hard links. The
	// user needs the right to read and write the file.
	//
	// A file whose state is not expected stays untouched and gives ErrChanged. The new content is read back
	// before Replace succeeds. An error that is ErrIncomplete as well means the file may hold a mix of old and
	// new content; after any other error path leads to none of the new content. Keep content until Replace succeeds.
	Replace(ctx context.Context, path string, content Content, expected Version) (Info, error)
	// Rename moves from to to and never replaces anything: that is ErrExist. A change of only the letter case
	// works on file systems that ignore case. Another file system is ErrUnsupported.
	Rename(ctx context.Context, from, to string) error
	// RenameOver moves the file from to to in one step, also in place of an existing file.
	RenameOver(ctx context.Context, from, to string) error
	// Remove deletes one file, symlink or empty directory for good.
	Remove(ctx context.Context, path string) error
	// Mkdir makes one directory. The host takes its umask off perm.
	Mkdir(ctx context.Context, path string, perm fs.FileMode) error
	// Symlink makes path a symlink that stores target as given.
	Symlink(ctx context.Context, target, path string) error
	// Chmod sets the permissions with the setuid, setgid and sticky bits. Like Chown and SetModTime it follows
	// symlinks, so a walk through a tree has to leave them out.
	Chmod(ctx context.Context, path string, mode fs.FileMode) error
	// Chown sets owner and group by number; -1 keeps the present one.
	Chown(ctx context.Context, path string, uid, gid int) error
	// SetModTime sets the time of the last change, as finely as the way can.
	SetModTime(ctx context.Context, path string, t time.Time) error
	// SetSecurity makes was, which Security returned, to now and writes nothing but what differs. Group, Folder and Link
	// do not change. What lies in a folder keeps its own rights, also those it has from the folder.
	//
	// Unlike Chmod and Chown it never follows a symlink at the end of path, so that nobody can lead a change somewhere
	// else by putting a link in place of the entry. An entry that is not as was any more stays untouched and gives
	// ErrChanged; Windows leaves a moment between that look and the change. After any other error the entry is as was,
	// as far as the host allows to go back. A drive itself is ErrOnlyDrives.
	SetSecurity(ctx context.Context, path string, was, now Security) error
}

// Runner runs commands on the host.
type Runner interface {
	// Run starts cmd, waits for its end and returns its exit code, which means nothing beside an error. A code
	// other than 0 is no error. A command ended by a signal has the code 128 plus the signal. When the context
	// ends, the command ends with everything it started in its process group.
	//
	// A program the host does not have is ErrNotExist, one the user may not run ErrPermission. Shells say the
	// same with the codes 127 and 126, so a command that returns those gives these errors as well.
	Run(ctx context.Context, cmd Command) (int, error)
}

// PowerShell as the program of a Command is the one of a host with WindowsNames: PowerShell 7 where it has that, else
// Windows PowerShell.
const PowerShell = "powershell"

// Command is one program call. No shell reads Args, so they need no quoting.
type Command struct {
	// Args holds the program, looked up in the PATH of the host unless it has a slash, and its arguments. The program env
	// with settings and the option -u works on every host.
	Args []string
	// Dir is the working directory; empty means the home directory.
	Dir string
	// Stdin is the input; nil means none. An error of it ends the command. Run does not wait for a Read that
	// still blocks when the command has ended.
	Stdin io.Reader
	// Stdout and Stderr take the output; nil discards it. One writer may serve both only if it is safe for
	// concurrent use.
	Stdout, Stderr io.Writer
	// LowPriority lets the command give way to other programs. A way that cannot do that takes no notice.
	LowPriority bool
}

// Listing reads the entries of a directory in parts and in no particular order.
type Listing interface {
	// Next returns the next entries without "." and "..", at least one, or io.EOF after the last. An entry that
	// vanishes meanwhile may be missing.
	Next(ctx context.Context) ([]Info, error)
	Close() error
}

// File is a regular file open for reading.
type File interface {
	// ReadAt behaves like io.ReaderAt.
	ReadAt(ctx context.Context, p []byte, off int64) (int, error)
	// Stat describes the open file, also after another one took its name.
	Stat(ctx context.Context) (Info, error)
	Close() error
}

// Content is the new content of a file; bytes.Reader, strings.Reader and io.SectionReader are one. It must not
// change while it is in use.
type Content interface {
	io.ReaderAt
	Size() int64
}

// Info describes a file, directory or other entry.
type Info struct {
	// Name is the last element of the path.
	Name string
	Size int64
	// Mode holds the type, the permissions and the setuid, setgid and sticky bits.
	Mode    fs.FileMode
	ModTime time.Time
	// UID and GID are the numbers of owner and group, User and Group their names, empty where unknown.
	UID, GID    int
	User, Group string
	// Link is the target of a symlink as stored, empty for anything else.
	Link string
	// Hidden marks an entry the system hides whatever its name is. One with a dot in front is hidden without it.
	Hidden bool
	// Attributes are those of Windows, without any on other hosts.
	Attributes Attributes
	// NameOnly marks an entry of a directory that lets the user see only Name and the type in Mode.
	NameOnly bool
	// Disk is what the file system keeps for the entry.
	Disk Disk
}

// Disk is the room an entry takes and what tells it apart. A way that does not know leaves all of it zero.
type Disk struct {
	Known bool
	// Used is the room in bytes, without what an entry holds. It can be less than Info.Size, as with holes.
	Used int64
	// Device and Inode tell entries apart whatever their names are, and Links counts the names.
	Device, Inode, Links uint64
}

// Version is the state of the content the info describes.
func (i Info) Version() Version { return Version{Size: i.Size, ModTime: i.ModTime} }

// Version tells two states of the content of a file apart.
type Version struct {
	Size    int64
	ModTime time.Time
}

// Same reports whether v and o describe the same state. Some ways know only whole seconds, so a time without a
// fraction equals any time within its second.
func (v Version) Same(o Version) bool {
	if v.Size != o.Size {
		return false
	}
	if v.ModTime.Nanosecond() == 0 || o.ModTime.Nanosecond() == 0 {
		return v.ModTime.Unix() == o.ModTime.Unix()
	}
	return v.ModTime.Equal(o.ModTime)
}

// Space is the room on a file system in bytes.
type Space struct {
	Total int64
	// Free is what the user can still fill.
	Free int64
}

// ReaderAt binds f to ctx for code that takes an io.ReaderAt, such as io.NewSectionReader.
func ReaderAt(ctx context.Context, f File) io.ReaderAt { return boundFile{ctx, f} }

type boundFile struct {
	ctx context.Context
	f   File
}

func (b boundFile) ReadAt(p []byte, off int64) (int, error) { return b.f.ReadAt(b.ctx, p, off) }
