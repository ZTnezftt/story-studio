package docdb

import (
	"bytes"
	"errors"
	"io"
	"os"
	"slices"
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

type fileBuffer [64 << 10]byte

var fileBuffers = sync.Pool{New: func() any { return new(fileBuffer) }}

// A forced refresh still reads every byte. Compare large files a chunk
// at a time so touching an attachment doesn't require a second full copy.
// Once a difference is seen, the matching prefix is already available.
func readContent(f io.Reader, size int64, old []byte) ([]byte, error) {
	if size < 0 || int64(int(size)) != size {
		return nil, errors.New("file too large to retain in memory")
	}
	if size != int64(len(old)) || size < int64(len(fileBuffer{})) {
		b := make([]byte, size)
		_, err := io.ReadFull(f, b)
		return b, err
	}
	buf := fileBuffers.Get().(*fileBuffer)
	defer fileBuffers.Put(buf)
	for start := 0; start < len(old); {
		end := start + min(len(buf), len(old)-start)
		chunk := buf[:end-start]
		if _, err := io.ReadFull(f, chunk); err != nil {
			return nil, err
		}
		if !bytes.Equal(chunk, old[start:end]) {
			b := make([]byte, size)
			copy(b, old[:start])
			copy(b[start:], chunk)
			_, err := io.ReadFull(f, b[end:])
			return b, err
		}
		start = end
	}
	return old, nil
}

func (cur *scanItem) read(sub *os.Root, base, dir string, old []byte, cfg Config, options OpenOptions) error {
	f, err := sub.Open(base)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() < 0 {
		return ErrConflict
	}
	cur.stamp = stampOf(info)
	if limit := options.StreamAttachmentsAt; limit > 0 && info.Size() >= limit && cfg.pureAttachment(cur.path) {
		sum, n, err := streamDigest(f)
		if err != nil {
			return err
		}
		if n != info.Size() {
			return ErrConflict
		}
		cur.streamed = &attachment{sum: sum, size: n, dir: dir}
	} else {
		cur.raw, err = readContent(f, info.Size(), old)
		if err != nil {
			return err
		}
		var extra [1]byte
		if n, err := f.Read(extra[:]); n != 0 || err != io.EOF {
			return ErrConflict
		}
		if old != nil && bytes.Equal(old, cur.raw) {
			cur.raw = old
		}
	}
	// Never associate bytes read during an in-place edit with a reusable
	// stamp. This also protects the verification scans surrounding a save.
	after, err := f.Stat()
	if err != nil {
		return err
	}
	if stampOf(after) != cur.stamp {
		return ErrConflict
	}
	return nil
}

func scanFiles(dir string, prior *index, stamps map[string]fileStamp, requested string, options OpenOptions) (fileSet, map[string]fileStamp, ScanStats, error) {
	var stats ScanStats
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fileSet{}, nil, stats, err
	}
	defer root.Close()
	start, err := beginScan(root)
	if err != nil {
		return fileSet{}, nil, stats, err
	}
	cutoff := time.Now().Add(-time.Millisecond).UnixNano()
	all, items, dirs, cfg, err := inventory(root, prior)
	if err != nil {
		return fileSet{}, nil, stats, err
	}
	defer dirs.close()
	defer recycleScanItems(items)
	// Inventory rejects links and non-regular managed files before filtering.
	if len(options.ExcludeAttachments) != 0 {
		items = slices.DeleteFunc(items, func(f scanItem) bool { return options.excluded(cfg, f.path) })
	}
	stats.Read = 1
	stats.Bytes = int64(len(all[configName]))
	fast := requested != "" && prior != nil && stamps != nil && bytes.Equal(all[configName], prior.files[configName])
	var changed []int
	if fast {
		schemas := cfg.compile().schemas
		for j := range items {
			cur := &items[j]
			p := cur.path
			if p == requested || schemas[p] || !cur.stamp.reliable() || cur.stamp.ctime >= cutoff || cur.stamp != stamps[p] {
				changed = append(changed, j)
				continue
			}
			cur.raw, cur.reused = prior.files[p], true
			if a, ok := prior.streamed[p]; ok {
				cur.streamed = &a
			}
		}
	}
	n := len(items)
	if fast {
		n = len(changed)
	}
	parallelIO(n, func(j int) {
		if fast {
			j = changed[j]
		}
		cur := &items[j]
		sub, base := dirs.resolve(cur.path)
		var previous []byte
		if prior != nil {
			previous = prior.files[cur.path]
		}
		cur.err = cur.read(sub, base, dir, previous, cfg, options)
		// Never cache a stamp captured in the filesystem's write window.
		if cur.stamp.ctime >= cutoff {
			cur.stamp = fileStamp{}
		}
	})
	contentSame := fast && len(items)+1 == len(prior.files)
	stampsSame := stamps != nil && len(items) == len(stamps)
	for _, item := range items {
		if item.err != nil {
			return fileSet{}, nil, stats, item.err
		}
		if item.reused {
			stats.Reused++
			continue
		}
		stats.Read++
		if item.streamed != nil {
			stats.Bytes += item.streamed.size
		} else {
			stats.Bytes += int64(len(item.raw))
		}
		if contentSame {
			old, ok := prior.files[item.path]
			a, streamed := prior.streamed[item.path]
			contentSame = ok && sameSlice(old, item.raw) && streamed == (item.streamed != nil) && (!streamed || a == *item.streamed)
		}
		if stampsSame {
			old, ok := stamps[item.path]
			stampsSame = ok && old == item.stamp
		}
	}
	if err = endScan(root, start); err != nil {
		return fileSet{}, nil, stats, err
	}
	if contentSame && stampsSame {
		return prior.contents(), stamps, stats, nil
	}
	next := make(map[string]fileStamp, len(items))
	for _, item := range items {
		next[item.path] = item.stamp
	}
	if contentSame {
		return prior.contents(), next, stats, nil
	}
	set := fileSet{files: all}
	for _, item := range items {
		if item.streamed != nil {
			set.deferFile(item.path, *item.streamed)
		} else {
			all[item.path] = item.raw
		}
	}
	return set, next, stats, nil
}

type scanItem struct {
	raw      []byte
	streamed *attachment
	stamp    fileStamp
	path     string
	reused   bool
	err      error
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
