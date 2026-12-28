package docdb

import (
	"bytes"
	"io"
	"os"
	"sync"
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

// names caches NUL-terminated base names by path so the fstatat reuse
// check does not allocate a C string per file per refresh. It is
// returned pruned to the current path set.
func (options OpenOptions) scanFiles(dir string, prior *index, stamps map[string]fileStamp, names map[string][]byte, requested string, track bool) (files, map[string]fileStamp, map[string][]byte, ScanStats, error) {
	var stats ScanStats
	root, e := os.OpenRoot(dir)
	if e != nil {
		return nil, nil, nil, stats, e
	}
	defer root.Close()
	start, e := beginScan(root)
	if e != nil {
		return nil, nil, nil, stats, e
	}
	all, paths, dirs, e := options.inventory(root)
	if e != nil {
		return nil, nil, nil, stats, e
	}
	defer dirs.close()
	stats.Read = 1
	stats.Bytes = int64(len(all[configName]))
	fast := requested != "" && prior != nil && stamps != nil && bytes.Equal(all[configName], prior.files[configName])
	var schemas map[string]bool
	if fast {
		schemas = prior.cfg.compile().schemas
	}
	entries := scanItems(len(paths))
	defer recycleScanItems(entries)
	cutoff := time.Now().Add(-time.Millisecond).UnixNano()
	parallelIO(len(paths), func(j int) {
		p := paths[j]
		cur := &entries[j]
		sub, base := dirs.resolve(p)
		name := names[p]
		// A directory may move across the cache boundary between scans.
		// Never pass a cached basename to a root-relative stat (or vice versa).
		if track && len(name) != len(base)+1 {
			name = append([]byte(base), 0)
			cur.name = name
		}
		if fast && requested != p && !schemas[p] {
			if old, ok := stamps[p]; ok && old.reliable() && old.ctime < cutoff {
				if stamp, regular, err := stampAt(int(sub.file.Fd()), base, name); err == nil && regular && stamp == old {
					cur.raw, cur.stamp, cur.reused = prior.files[p], old, true
					return
				}
			}
		}
		if track {
			cur.raw, cur.stamp, cur.err = stampedRead(sub.root, base)
		} else {
			cur.raw, cur.err = sub.root.ReadFile(base)
		}
		if prior != nil {
			if old, ok := prior.files[p]; ok && bytes.Equal(old, cur.raw) {
				cur.raw = old
			}
		}
	})
	// An unchanged scan returns the prior file set and stamp table
	// themselves instead of rebuilding identical maps. Content identity
	// is exact: reused entries share the prior slice, and re-read entries
	// only share it when bytes.Equal held in the scan above.
	contentSame := fast && len(paths)+1 == len(prior.files)
	stampsSame := track && stamps != nil && len(paths) == len(stamps)
	for j, item := range entries {
		if item.err != nil {
			return nil, nil, nil, stats, item.err
		}
		p := paths[j]
		if item.reused {
			stats.Reused++
		} else {
			stats.Read++
			stats.Bytes += int64(len(item.raw))
		}
		if contentSame {
			if old, ok := prior.files[p]; !ok || !sameSlice(old, item.raw) {
				contentSame = false
			}
		}
		if stampsSame && stamps[p] != item.stamp {
			stampsSame = false
		}
	}
	if e = endScan(root, start); e != nil {
		return nil, nil, nil, stats, e
	}
	nextNames := names
	if track {
		fresh := len(names) != len(paths)
		if !fresh {
			for _, item := range entries {
				if item.name != nil {
					fresh = true
					break
				}
			}
		}
		if fresh {
			nextNames = make(map[string][]byte, len(paths))
			for j, item := range entries {
				if item.name != nil {
					nextNames[paths[j]] = item.name
				} else if name, ok := names[paths[j]]; ok {
					nextNames[paths[j]] = name
				}
			}
		}
	}
	if contentSame {
		if !track {
			return prior.files, nil, nextNames, stats, nil
		}
		if stampsSame {
			return prior.files, stamps, nextNames, stats, nil
		}
	}
	var next map[string]fileStamp
	if track {
		next = make(map[string]fileStamp, len(paths))
		for j, item := range entries {
			next[paths[j]] = item.stamp
		}
	}
	if contentSame {
		return prior.files, next, nextNames, stats, nil
	}
	for j, item := range entries {
		all[paths[j]] = item.raw
	}
	return all, next, nextNames, stats, nil
}

type scanItem struct {
	raw    []byte
	stamp  fileStamp
	name   []byte
	reused bool
	err    error
}

var scanItemPool sync.Pool

func scanItems(n int) []scanItem {
	if v := scanItemPool.Get(); v != nil {
		items := v.([]scanItem)
		if cap(items) >= n {
			return items[:n]
		}
	}
	return make([]scanItem, n)
}

func recycleScanItems(items []scanItem) {
	clear(items)
	scanItemPool.Put(items[:cap(items)])
}
