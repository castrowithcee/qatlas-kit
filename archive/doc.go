// Package archive packs files and folders into .zip and .tar.gz archives, and reads and unpacks these and .tar without
// letting an entry out of the folder it goes to. It knows an archive by its content. Other ways to pack a tar archive,
// such as zstd, come from the application as a Compression.
//
// Read opens an archive and reads its directory, Archive shows what it holds, and Archive.Unpack makes a new folder of
// it. An archive is read from a File and unpacked to a Target, two narrow interfaces, so it can lie on this device or
// behind any other way to files. OpenLocal gives a folder of this device as a Target and as a Source, and OSFile an open
// file as a File:
//
//	dir, err := archive.OpenLocal("/srv/data", archive.LocalOptions{TempPrefix: ".mytool-"})
//	file, err := dir.Open(ctx, "photos.zip")
//	a, err := archive.Read(ctx, file, archive.Options{})
//	made, err := a.Unpack(ctx, dir, "photos", archive.UnpackOptions{})
//
// Unpacked.Left names every entry that stays out with the reason. Entries with a password, damaged content and a full
// disk are no such reason: they end the unpacking, as does the end of ctx, and nothing appears.
//
// # Packing
//
// Pack makes an archive in a Target of entries that a Source has, such as two folders side by side:
//
//	made, err := archive.Pack(ctx, dir, []string{"photos", "notes"}, dir, "backup.zip", archive.PackOptions{})
//
// Devices, pipes and sockets stay out, and Packed.Left names them. What cannot be read is no reason to leave something
// out: Pack then makes no archive, and Packed.Unread names everything of that kind. A file that gets shorter or other
// content while it is read counts as unread. One that only grows, such as a log, is in the archive as it was when it
// was opened.
//
// Links stay links, also those that lead out of what is packed, and a file with several hard links is packed for each. An
// archive keeps the permissions, the setuid, setgid and sticky bits and the time in whole seconds, and all but zip the
// owner. In a zip file a time before 1970 or after 2106 becomes the nearest one it has a number for. Read and Unpack take
// what Pack makes with the same limits, and so with the defaults.
//
// # Names
//
// Everything an archive says is untrusted. The errors of this package quote names, so they cannot control a terminal.
// The names in Entry, Info, Left and Progress and the targets of links are as the archive has them: escape them before
// they are shown, for example with tui.Escape. A Source, Target or Stage of the application has to quote names in its
// errors as well.
//
// Of two entries with the same name the later one counts, as for tar, and the other one is in Unpacked.Left with
// ErrReplaced. Two names that differ only in case, or in the way an accent is written, are two entries where the file
// system of the target tells them apart. Where it does not, the unpacking fails with fs.ErrExist, because one would
// replace the other. Names that Windows does not allow or keeps for a device, such as aux.c, stay out with ErrName
// where the target is on Windows. They are ordinary names on every other system.
//
// # Links
//
// Links stay links, and a hard link becomes a file of its own with the same content. A link that leads out of the new
// folder stays out with ErrOutside. So does one whose way cannot be told, such as through more than 40 links or with
// ".." behind a name the archive does not hold. Where the system lets the user make no links, as on Windows without
// developer mode, they stay out as well.
//
// # Rights
//
// Files and folders get the permissions and the time of the archive, less what the umask takes. The setuid, setgid and
// sticky bits and the owner are not taken over, and a time before 1970 or after 2106 is left out.
//
// # Always enforced
//
// An entry with an absolute name, with ".." in it, or in a place that another entry has taken is not unpacked, and
// neither is a device, a pipe or a socket. Links are made last and names are never taken twice, so nothing is written
// through a link of the archive. Local works through os.Root, so a link that another program puts into the target
// meanwhile does not lead out of the new folder either.
//
// Pack looks for its entries before it writes anything, so an archive never holds itself. A name from a Source that is
// empty, "." or "..", or that holds "/" or a zero byte, is an entry that cannot be read, and a path of more than 4096
// bytes ends the packing, so it also ends for a Source whose folders hold themselves.
//
// The new folder is filled under a temporary name in a folder with mode 0700. It gets its name in one step, only when
// it is complete and the archive has not changed since Read, and it never replaces anything, not even an empty folder.
// Only on a file system without an exclusive rename an empty folder can be replaced that appears in the very last
// moment. A new archive is written in such a folder as well, and also gets its name in one step and only when it is
// complete. It replaces nothing on any file system: one with neither an exclusive rename nor hard links is an
// errors.ErrUnsupported. After an error or a stop the temporary folder is removed, and Leftover of Unpacked and Packed
// tells where that fails.
//
// The limits count what is really read, unpacked and written, not what the archive or the Source says. The names of an
// archive may take 64 MiB, and the part of a zip file that lists its entries as well. An entry with a path of more than
// 4096 bytes ends the unpacking. Zip entries are checked against their size and checksum.
//
// # Options
//
//   - Options.Compressions: further ways to pack a tar archive. Default: only gzip is known.
//   - Options.MaxEntries: how many entries an archive may have, with the folders only the names of others tell of.
//     Default: 100,000. A negative value is an error.
//   - Options.MaxBytes: how much an archive may unpack to. Default: 4 GiB. A negative value is an error.
//   - Options.Cache: shares unpacked content between archives, up to 64 MiB. Default: every archive has its own.
//   - Options.Progress: takes how much of the file is read. Default: nobody is told.
//   - UnpackOptions.Progress: takes how many files and bytes are unpacked. Default: nobody is told.
//   - UnpackOptions.Another: gives another name where one is taken. Default: a taken name is fs.ErrExist.
//   - UnpackOptions.OutsideLinks: also makes the links that lead out of the folder. Unpack still writes nothing through
//     them, but a program that follows one later leaves the folder. Default: they stay out.
//   - PackOptions.Format: the format of the new archive. Default: the one that the ending of its name tells, and any
//     other ending is errors.ErrUnsupported.
//   - PackOptions.Compressions: further ways to pack a tar archive, those with a NewWriter. Default: only gzip is known.
//   - PackOptions.MaxEntries: how many entries go into an archive, counted as for Options.MaxEntries. Default: 100,000. A
//     negative value is an error.
//   - PackOptions.MaxBytes: how much goes into an archive, for a tar archive with its headers. Default: 4 GiB. A negative
//     value is an error.
//   - PackOptions.Progress: takes how many files and bytes are packed. Default: nobody is told.
//   - LocalOptions.TempPrefix: begins the name of the temporary folder. Default: ".archive-".
package archive
