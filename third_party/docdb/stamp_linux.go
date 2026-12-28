package docdb

import (
	"os"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

func stampOf(info os.FileInfo) fileStamp {
	s, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return fileStamp{}
	}
	return fileStamp{uint64(s.Dev), uint64(s.Ino), info.Size(), info.ModTime().UnixNano(), s.Ctim.Nano()}
}

// stampAt stats one base name inside an open directory: a single
// fstatat syscall with no FileInfo or C-string allocation. name is the
// cached NUL-terminated form of base.
func stampAt(dirfd int, base string, name []byte) (fileStamp, bool, error) {
	var st unix.Stat_t
	_, _, errno := syscall.Syscall6(unix.SYS_NEWFSTATAT, uintptr(dirfd),
		uintptr(unsafe.Pointer(&name[0])), uintptr(unsafe.Pointer(&st)),
		unix.AT_SYMLINK_NOFOLLOW, 0, 0)
	if errno != 0 {
		return fileStamp{}, false, errno
	}
	regular := st.Mode&unix.S_IFMT == unix.S_IFREG
	return fileStamp{uint64(st.Dev), uint64(st.Ino), st.Size, st.Mtim.Nano(), st.Ctim.Nano()}, regular, nil
}
