package docdb

import (
	"bytes"
	"io"
	"os"
	"time"
)

// ScanStats reports physical reads. Fingerprint computation and graph
// validation may still visit immutable entries that were reused.
type ScanStats struct {
	Read   int   `json:"read"`
	Reused int   `json:"reused"`
	Bytes  int64 `json:"bytes"`
}
type fileStamp struct {
	dev, ino           uint64
	size, mtime, ctime int64
}

func (s fileStamp) reliable() bool {
	// Treat coarse metadata conservatively. Always reread the named file,
	// config and schemas, regardless of timestamp resolution.
	return s.ino != 0 && s.ctime > 0 && s.ctime%1_000_000 != 0
}

func stampedRead(r *os.Root, p string) ([]byte, fileStamp, error) {
	f, e := r.Open(p)
	if e != nil {
		return nil, fileStamp{}, e
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil {
		return nil, fileStamp{}, e
	}
	if !info.Mode().IsRegular() || info.Size() < 0 {
		return nil, fileStamp{}, ErrConflict
	}
	stamp := stampOf(info)
	b := make([]byte, info.Size())
	if _, e = io.ReadFull(f, b); e != nil {
		return nil, fileStamp{}, e
	}
	var extra [1]byte
	if n, err := f.Read(extra[:]); n != 0 || err != io.EOF {
		return nil, fileStamp{}, ErrConflict
	}
	return b, stamp, nil
}

func scanFiles(dir string, prior *index, stamps map[string]fileStamp, requested string, track bool) (files, map[string]fileStamp, ScanStats, error) {
	var stats ScanStats
	root, e := os.OpenRoot(dir)
	if e != nil {
		return nil, nil, stats, e
	}
	defer root.Close()
	start, e := beginScan(root)
	if e != nil {
		return nil, nil, stats, e
	}
	all, paths, e := inventory(root)
	if e != nil {
		return nil, nil, stats, e
	}
	stats.Read = 1
	stats.Bytes = int64(len(all[configName]))
	fast := requested != "" && prior != nil && stamps != nil && bytes.Equal(all[configName], prior.files[configName])
	schemas := map[string]bool{}
	if fast {
		for _, c := range prior.cfg.Collections {
			if c.Schema != "" {
				schemas[c.Schema] = true
			}
		}
	}
	type item struct {
		raw    []byte
		stamp  fileStamp
		reused bool
		err    error
	}
	entries := make([]item, len(paths))
	cutoff := time.Now().Add(-time.Millisecond).UnixNano()
	parallel(len(paths), func(j int) {
		p := paths[j]
		cur := &entries[j]
		if fast && requested != p && !schemas[p] {
			if old, ok := stamps[p]; ok && old.reliable() && old.ctime < cutoff {
				if info, err := root.Lstat(p); err == nil && info.Mode().IsRegular() && stampOf(info) == old {
					cur.raw, cur.stamp, cur.reused = prior.files[p], old, true
					return
				}
			}
		}
		if track {
			cur.raw, cur.stamp, cur.err = stampedRead(root, p)
		} else {
			cur.raw, cur.err = root.ReadFile(p)
		}
		if prior != nil {
			if old, ok := prior.files[p]; ok && bytes.Equal(old, cur.raw) {
				cur.raw = old
			}
		}
	})
	var next map[string]fileStamp
	if track {
		next = make(map[string]fileStamp, len(paths))
	}
	for j, item := range entries {
		if item.err != nil {
			return nil, nil, stats, item.err
		}
		p := paths[j]
		all[p] = item.raw
		if track {
			next[p] = item.stamp
		}
		if item.reused {
			stats.Reused++
		} else {
			stats.Read++
			stats.Bytes += int64(len(item.raw))
		}
	}
	if e = endScan(root, start); e != nil {
		return nil, nil, stats, e
	}
	return all, next, stats, nil
}
