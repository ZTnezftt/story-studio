package docdb

import (
	"os"
	"syscall"
)

func stampOf(info os.FileInfo) fileStamp {
	s, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return fileStamp{}
	}
	return fileStamp{uint64(s.Dev), uint64(s.Ino), info.Size(), info.ModTime().UnixNano(), s.Ctimespec.Nano()}
}
