package local

import "golang.org/x/sys/unix"

func renameExclusive(from, to string) error {
	return unix.RenamexNp(from, to, unix.RENAME_EXCL)
}

func moveExclusive(from, to spot) error {
	return unix.RenameatxNp(int(from.dir.Fd()), from.name, int(to.dir.Fd()), to.name, unix.RENAME_EXCL)
}
