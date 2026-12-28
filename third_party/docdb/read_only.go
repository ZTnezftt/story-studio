package docdb

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"sync"
)

// ReadStore is a query-only handle. Documents are parsed while streaming
// through the managed files. Only query data, revisions, schemas and graph
// metadata are retained. Basis reopens the immutable content-addressed file
// and verifies its digest. If it was externally removed, it fails closed.
type ReadStore struct {
	dir  string
	mu   sync.RWMutex
	view *index
}

func OpenReadOnly(dir string) (*ReadStore, error) {
	path, e := directory(dir)
	if e != nil {
		return nil, e
	}
	s := &ReadStore{dir: path}
	if e = s.Refresh(); e != nil {
		return nil, e
	}
	return s, nil
}
func (s *ReadStore) Reader(scopes ...string) *Reader { return s.reader(false, scopes) }
func (s *ReadStore) Admin() *Reader                  { return s.reader(true, nil) }
func (s *ReadStore) reader(all bool, scopes []string) *Reader {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.view == nil {
		return reader(nil, ErrUnavailable, all, scopes)
	}
	return reader(s.view, nil, all, scopes)
}

func (s *ReadStore) Refresh() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	prior := s.view
	s.view = nil
	root, e := os.OpenRoot(s.dir)
	if e != nil {
		return e
	}
	defer root.Close()
	start, e := beginScan(root)
	if e != nil {
		return e
	}
	f, paths, dirs, e := inventory(root)
	if e != nil {
		return e
	}
	defer dirs.close()
	cfg, e := config(f[configName])
	if e != nil {
		return e
	}
	for _, p := range paths {
		f[p] = nil
	}
	// Schemas must be available before validating documents.
	for _, c := range cfg.Collections {
		if c.Schema == "" {
			continue
		}
		if b, exists := f[c.Schema]; exists && b == nil {
			sub, base := dirs.resolve(c.Schema)
			f[c.Schema], e = sub.root.ReadFile(base)
			if e != nil {
				return e
			}
		}
	}
	load := &readBatch{dir: s.dir, root: root, dirs: dirs, revisions: make(map[string][32]byte, len(f))}
	load.revisions[configName] = sha256.Sum256(f[configName])
	idx, e := buildIndex(f, prior, load)
	if e != nil {
		return e
	}
	if e = endScan(root, start); e != nil {
		return e
	}
	s.view = idx
	return nil
}

type readBatch struct {
	dir       string
	root      *os.Root
	dirs      dirRoots
	mu        sync.Mutex
	revisions map[string][32]byte
	err       error
}

// Return one input and whether its previous parse can be shared. All map
// writes to the streaming revision table happen under the same short lock.
func (load *readBatch) read(f files, p string, prior *index) ([]byte, bool) {
	raw := f[p]
	if load == nil {
		if prior == nil {
			return raw, false
		}
		old, ok := prior.files[p]
		return raw, ok && bytes.Equal(old, raw)
	}
	var err error
	if raw == nil {
		sub, base := load.dirs.resolve(p)
		raw, err = sub.root.ReadFile(base)
	}
	sum := sha256.Sum256(raw)
	load.mu.Lock()
	if err != nil && load.err == nil {
		load.err = err
	}
	load.revisions[p] = sum
	load.mu.Unlock()
	if prior == nil {
		return raw, false
	}
	old, ok := prior.revisions[p]
	return raw, ok && old == sum
}

// Attachments affect the full view fingerprint, but search never needs
// their contents. Hash them in a stream even if one is much larger than RAM.
func (load *readBatch) hashOnly(p string) {
	sub, base := load.dirs.resolve(p)
	f, e := sub.root.Open(base)
	h := sha256.New()
	if e == nil {
		_, e = io.Copy(h, f)
		f.Close()
	}
	load.mu.Lock()
	defer load.mu.Unlock()
	if e != nil && load.err == nil {
		load.err = e
	}
	load.revisions[p] = [32]byte(h.Sum(nil))
}
func (load *readBatch) finish(i *index) error {
	if load == nil {
		return nil
	}
	if load.err != nil {
		return load.err
	}
	i.readDir = load.dir
	i.revisions = load.revisions
	h := sha256.New()
	for _, p := range keys(i.revisions) {
		h.Write([]byte(p))
		h.Write([]byte{0})
		sum := i.revisions[p]
		h.Write(sum[:])
	}
	i.fingerprint = hex.EncodeToString(h.Sum(nil))
	kept := files{configName: i.files[configName]}
	for _, c := range i.cfg.Collections {
		if b, ok := i.files[c.Schema]; c.Schema != "" && ok {
			kept[c.Schema] = b
		}
	}
	i.files = kept
	return nil
}
func (i *index) revision(p string) string {
	if sum, ok := i.revisions[p]; ok {
		return hex.EncodeToString(sum[:])
	}
	return i.files.revision(p)
}
func (i *index) readEvidence(key string) (snapshot, bool) {
	r, e := os.OpenRoot(i.readDir)
	if e != nil {
		return snapshot{}, false
	}
	defer r.Close()
	b, e := plainRead(r, snapshotDir+key+".json")
	if e != nil || digest(b) != key {
		return snapshot{}, false
	}
	return decodeSnapshot(b)
}
