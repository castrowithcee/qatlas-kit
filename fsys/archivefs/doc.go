// Package archivefs shows what an archive holds as folders and files below its path, for reading only, over any
// fsys.FS.
//
//	files, err := archivefs.New(way, archivefs.Options{})
//
// "/srv/a.zip/docs/x" is the entry docs/x of the archive /srv/a.zip. "/srv/a.zip/" is the top folder of the archive,
// which List of "/srv/a.zip" gives as well; without the slash every other call means the file. Every other path goes to
// the way below unchanged, also for its checksums (fsys.Summer). It reads zip, and tar as it is or packed with gzip or with a Compression of the options, and
// tells them by their content. Entries and Kind describe an archive as a whole, and WithProgress reports how far a long
// read is. File, ToKit, FromKit, Translate and Named join fsys and package archive, for packing and unpacking over a
// way.
//
// An archive is not trusted. The package checks what package archive checks: an entry whose name is absolute or holds
// "..", or that collides with another one, is in the top folder under a name that tells where it wanted to go, with
// fs.ModeIrregular in its mode, and cannot be opened. Devices, pipes and sockets cannot be opened either, and no link
// leads out of the archive. Owners, permissions and the setuid, setgid and sticky bits are only what the archive
// claims: whoever copies an entry must not take them over.
//
// The way below decides what may be read: every call opens the archive through it, also when its directory is known. A
// change of the archive, told by its size and time, makes the next call read it again. Reading an open entry gives
// fsys.ErrChanged at its end or at a failure if the archive has changed meanwhile, so an entry is only good once it
// has been read to the end.
//
// # Always enforced
//
// Every change and every command in an archive fails; where the archive can be read, the error is fsys.ErrUnsupported
// with ErrReadOnly. The checks of package archive for names, links, sizes and checksums apply. MaxBytes bounds a packed
// tar archive as a whole and each entry that is opened, not what all entries of a zip or plain tar archive hold
// together. At most 8 directories of archives are kept, together at most MaxEntries entries unless one alone has more.
//
// # Options
//
//   - Options.Compressions: further ways to pack a tar archive. Default: only gzip is known.
//   - Options.MaxEntries: how many entries an archive may have. Default: that of package archive, 100,000. A
//     negative value is an error.
//   - Options.MaxBytes: how much a packed tar archive may unpack to and how large an entry may be to be opened.
//     Default: that of package archive, 4 GiB. A negative value is an error.
//   - WithProgress: reports how far a call has read through a packed tar archive. Default: nobody is told.
package archivefs
