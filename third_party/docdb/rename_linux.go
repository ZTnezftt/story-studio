package docdb

import "golang.org/x/sys/unix"

func renameExclusive(from int, old string, to int, name string, swap bool) error {
	flag := uint(unix.RENAME_NOREPLACE)
	if swap {
		flag = unix.RENAME_EXCHANGE
	}
	return unix.Renameat2(from, old, to, name, flag)
}
