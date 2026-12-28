package docdb

import (
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

func stampOf(info os.FileInfo) fileStamp {
	s, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return fileStamp{}
	}
	return fileStamp{uint64(s.Dev), uint64(s.Ino), info.Size(), info.ModTime().UnixNano(), s.Ctimespec.Nano()}
}

// stampAt stats one base name inside an open directory: a single
// fstatat syscall with no FileInfo allocation.
func stampAt(dirfd int, base string, name []byte) (fileStamp, bool, error) {
	var st unix.Stat_t
	if e := unix.Fstatat(dirfd, base, &st, unix.AT_SYMLINK_NOFOLLOW); e != nil {
		return fileStamp{}, false, e
	}
	regular := st.Mode&unix.S_IFMT == unix.S_IFREG
	return fileStamp{uint64(st.Dev), uint64(st.Ino), st.Size, st.Mtim.Nano(), st.Ctim.Nano()}, regular, nil
}
