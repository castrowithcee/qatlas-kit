package local

import "golang.org/x/sys/unix"

// searchOnly opens a folder without the right to read it.
const searchOnly = unix.O_PATH

func renameExclusive(from, to string) error {
	return unix.Renameat2(unix.AT_FDCWD, from, unix.AT_FDCWD, to, unix.RENAME_NOREPLACE)
}

func moveExclusive(from, to spot) error {
	return unix.Renameat2(int(from.dir.Fd()), from.name, int(to.dir.Fd()), to.name, unix.RENAME_NOREPLACE)
}
