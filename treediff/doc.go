// Package treediff compares two folders with everything below them, each on a host of its own: first by what the hosts
// tell of the entries (Read), and then, where a person wants it, by the content of the files (Check).
//
// Read sorts every entry by kind, size, time and the target of a link. Files of the same size and time count as the
// same, those of the same size with other times as Maybe. Check computes the checksums of all files of the same size
// with package checksum, each on the host of its side as far as that can.
//
// The package changes nothing and confines nothing: it reads what the ways reach. What the hosts tell, names,
// link targets, sizes, times and checksums, is trusted as their statement only, so quote paths before showing them.
//
// # Always enforced
//
// What could not be read never counts as the same. Links are not followed, and only regular files are read. A listed
// name that would lead out of its folder is refused, see fsys.Entries. A comparison holds at most 1,000,000 entries;
// beyond that Read fails with ErrTooMany and keeps what it found until then.
//
// # Options
//
// The package has no options. Side names the two folders, and Side.Remote says that a host is another device, so that
// its programs are asked for checksums.
package treediff
