package local

import "golang.org/x/sys/unix"

// searchOnly opens a folder without the right to read it.
const searchOnly = unix.O_SEARCH

func renameExclusive(from, to string) error {
	return unix.RenamexNp(from, to, unix.RENAME_EXCL)
}

func moveExclusive(from, to spot) error {
	return unix.RenameatxNp(int(from.dir.Fd()), from.name, int(to.dir.Fd()), to.name, unix.RENAME_EXCL)
}
