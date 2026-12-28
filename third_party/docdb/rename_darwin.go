package docdb

import "golang.org/x/sys/unix"

func renameExclusive(from int, old string, to int, name string, swap bool) error {
	flag := uint32(unix.RENAME_EXCL)
	if swap {
		flag = unix.RENAME_SWAP
	}
	return unix.RenameatxNp(from, old, to, name, flag)
}
