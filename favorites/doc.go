// Package favorites keeps bookmarks of files and folders on any host in one YAML file, which several programs may
// share and a person may edit.
//
// A List is opened with the path of the file, which belongs to the caller. A favorite is a Location, a Kind, an
// optional name and optional tags, and the favorites have the order the person gave them. A path below the home of
// the user is written with "~", so that a file shared between devices fits every home. The file holds the format
// number in version (a file without one has version 1) and the list in favorites, each entry with host, path, kind
// (folder or file; folder if left out), name and tags. Host is left out for this device.
//
// A change touches only the values that differ: order, comments, keys this package does not know (per entry and at
// the top) and several entries for one place stay. The file is written again with an indentation of two, so blank
// lines and another indentation of a hand edit are not kept. Aliases are written out in full when a change is made.
// A change that changes nothing does not write.
//
// # Always enforced
//
// Every write goes through configfile: under a lock across processes, on the file as it is now, with a backup of the
// replaced bytes and by an atomic replacement, private to the current user. So two programs that write at the same
// time lose nothing.
//
// The file content is not trusted. A file that is damaged, not a regular file, larger than MaxFileBytes, holds more
// than one document, a key twice in one mapping, a merge key, an entry without a path, an unknown kind, too many
// values once its aliases are written out or more than MaxEntries entries is a *FormatError; a format number above
// Version is a *NewerError. Either way no favorite is returned and the file stays byte for byte as it is.
//
// A path can hold every character a file system allows, also a control character, and so can every other value. Mask
// them before a terminal shows them.
//
// Change, Remove and Move name a favorite by its Location as written, never through Options.SameHost, so programs
// with different comparisons do not remove each other's entries.
//
// # Options
//
//   - Options.SameHost: reports whether two written host names mean the same host; used by At and Set. Default: nil,
//     the names are compared literally.
package favorites
