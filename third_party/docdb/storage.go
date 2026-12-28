package docdb

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"golang.org/x/sys/unix"
)

const configName = "docdb.json"
const snapshotDir = ".docdb/snapshots/"
const journalName = ".docdb/pending.json"
const lockName = ".docdb/writer.lock"

type Config struct {
	Version     int                   `json:"version"`
	Collections map[string]Collection `json:"collections"`
	Attachments []string              `json:"attachments,omitempty"`
	Synonyms    map[string][]string   `json:"synonyms,omitempty"`

	compiled *compiledConfig
}

// compiledConfig indexes collection and attachment patterns by their
// literal first segment so matching a path only tests patterns that can
// possibly match it. Collections sharing one pattern are grouped and
// matched once. Patterns whose first segment contains meta characters
// stay in the wild list and are always tested.
type compiledPattern struct {
	pattern  string
	segments []string
	double   bool
	names    []string
}
type compiledConfig struct {
	byFirst    map[string][]*compiledPattern
	wild       []*compiledPattern
	attachBy   map[string][]*compiledPattern
	attachWild []*compiledPattern
	schemas    map[string]bool
}

func compilePattern(pattern string) *compiledPattern {
	return &compiledPattern{pattern: pattern, segments: strings.Split(pattern, "/"), double: strings.Contains(pattern, "**")}
}

func (cc *compiledConfig) add(byFirst map[string][]*compiledPattern, wild *[]*compiledPattern, cp *compiledPattern) {
	first := cp.segments[0]
	if strings.ContainsAny(first, "*?[\\") {
		*wild = append(*wild, cp)
	} else {
		byFirst[first] = append(byFirst[first], cp)
	}
}

func (c Config) compile() *compiledConfig {
	if c.compiled != nil {
		return c.compiled
	}
	cc := &compiledConfig{
		byFirst:  map[string][]*compiledPattern{},
		attachBy: map[string][]*compiledPattern{},
		schemas:  map[string]bool{},
	}
	grouped := map[string]*compiledPattern{}
	for _, name := range keys(c.Collections) {
		s := c.Collections[name]
		if s.Schema != "" {
			cc.schemas[s.Schema] = true
		}
		cp := grouped[s.Files]
		if cp == nil {
			cp = compilePattern(s.Files)
			grouped[s.Files] = cp
			cc.add(cc.byFirst, &cc.wild, cp)
		}
		cp.names = append(cp.names, name)
	}
	seen := map[string]bool{}
	for _, pattern := range c.Attachments {
		if seen[pattern] {
			continue
		}
		seen[pattern] = true
		cc.add(cc.attachBy, &cc.attachWild, compilePattern(pattern))
	}
	return cc
}

func firstSegment(p string) string {
	if i := strings.IndexByte(p, '/'); i >= 0 {
		return p[:i]
	}
	return p
}

type Collection struct {
	Files       string   `json:"files"`
	Path        string   `json:"path,omitempty"`
	Format      string   `json:"format,omitempty"`
	IDField     string   `json:"idField,omitempty"`
	RefsField   string   `json:"refsField,omitempty"`
	ParentField string   `json:"parentField,omitempty"`
	Inherit     []string `json:"inherit,omitempty"`
	Schema      string   `json:"schema,omitempty"`
	Scope       string   `json:"scope,omitempty"`
	// ExposeOnRef permits one-hop exposure via a validated historical pin
	// or ReaderWithApprovedRefs. Untrusted worktree reads stay scope-only.
	ExposeOnRef bool `json:"exposeOnRef,omitempty"`
	// Match selects records within a heterogeneous array using exact top-level fields.
	Match Doc `json:"match,omitempty"`
}

// validPath is fs.ValidPath plus this project's extra rules (no
// backslash, colon, NUL, tab or newline, no .git/.docdb segment),
// checked in one pass because inventory tests every file name.
func validPath(p string) bool {
	if p == "" || p == "." || p[0] == '/' || p[len(p)-1] == '/' {
		return false
	}
	for rest := p; ; {
		seg, tail, more := strings.Cut(rest, "/")
		if !validSegment(seg) {
			return false
		}
		if !more {
			return true
		}
		rest = tail
	}
}

// validSegment checks one path segment with validPath's segment rules.
func validSegment(seg string) bool {
	if seg == "" || seg == "." || seg == ".." {
		return false
	}
	if len(seg) == 4 && strings.EqualFold(seg, ".git") || len(seg) == 6 && strings.EqualFold(seg, ".docdb") {
		return false
	}
	high := false
	for i := 0; i < len(seg); i++ {
		switch c := seg[i]; {
		case c == '\\' || c == ':' || c == 0 || c == '\t' || c == '\n' || c == '\r':
			return false
		case c >= 0x80:
			high = true
		}
	}
	return !high || utf8.ValidString(seg)
}

func validManagedPath(p string) bool {
	return validPath(p) || (strings.HasPrefix(p, snapshotDir) && validPath(strings.TrimPrefix(p, snapshotDir)) && !strings.Contains(strings.TrimPrefix(p, snapshotDir), "/") && strings.HasSuffix(p, ".json"))
}
func validPattern(p string) bool {
	_, e := path.Match(p, "")
	return validPath(p) && e == nil && p != configName
}
func segmentMatch(pattern, seg string) bool {
	if !strings.ContainsAny(pattern, "*?[\\") {
		return pattern == seg
	}
	ok, _ := path.Match(pattern, seg)
	return ok
}

// matchSegments matches pre-split pattern segments against a path.
// ** matches zero or more whole directories. A character class could
// match '/' itself in path.Match, so patterns containing '[' keep the
// exact whole-string semantics through glob.
func (cp *compiledPattern) match(s string) bool {
	if strings.Contains(cp.pattern, "[") {
		return glob(cp.pattern, s)
	}
	if !cp.double {
		rest := s
		for j, component := range cp.segments {
			seg, tail, more := strings.Cut(rest, "/")
			if more != (j < len(cp.segments)-1) || !segmentMatch(component, seg) {
				return false
			}
			rest = tail
		}
		return true
	}
	b := strings.Split(s, "/")
	ok := make([]bool, len(b)+1)
	ok[0] = true
	for _, component := range cp.segments {
		if component == "**" {
			for j := 1; j <= len(b); j++ {
				ok[j] = ok[j] || ok[j-1]
			}
			continue
		}
		for j := len(b); j > 0; j-- {
			ok[j] = ok[j-1] && segmentMatch(component, b[j-1])
		}
		ok[0] = false
	}
	return ok[len(b)]
}

func glob(p, s string) bool {
	if !strings.Contains(p, "**") {
		ok, _ := path.Match(p, s)
		return ok
	}
	// ** matches zero or more whole directories.
	a, b := strings.Split(p, "/"), strings.Split(s, "/")
	ok := make([]bool, len(b)+1)
	ok[0] = true
	for _, component := range a {
		if component == "**" {
			for j := 1; j <= len(b); j++ {
				ok[j] = ok[j] || ok[j-1]
			}
			continue
		}
		for j := len(b); j > 0; j-- {
			m, _ := path.Match(component, b[j-1])
			ok[j] = ok[j-1] && m
		}
		ok[0] = false
	}
	return ok[len(b)]
}
func validField(f string) bool { return f != "" && !strings.ContainsAny(f, ".$[]\x00") }
func selector(p string) ([]string, error) {
	if p == "$" || p == "" {
		return nil, nil
	}
	if !strings.HasPrefix(p, "$.") && !strings.HasPrefix(p, "$[*]") {
		return nil, fmt.Errorf("invalid selector %q", p)
	}
	var parts []string
	for _, s := range strings.Split(strings.TrimPrefix(strings.TrimPrefix(p, "$"), "."), ".") {
		if strings.HasSuffix(s, "[*]") {
			f := strings.TrimSuffix(s, "[*]")
			if f != "" {
				if !validField(f) {
					return nil, fmt.Errorf("bad field %q", f)
				}
				parts = append(parts, f)
			} else if len(parts) > 0 {
				return nil, fmt.Errorf("invalid selector %q", p)
			}
			parts = append(parts, "[*]")
		} else {
			if !validField(s) {
				return nil, fmt.Errorf("invalid selector %q", p)
			}
			parts = append(parts, s)
		}
	}
	return parts, nil
}
func config(b []byte) (Config, error) {
	var c Config
	if err := Decode(b, &c); err != nil {
		return c, fmt.Errorf("docdb.json: %w", err)
	}
	if c.Version != 1 || len(c.Collections) == 0 {
		return c, errors.New("docdb.json needs version 1 and at least one collection")
	}
	for name, s := range c.Collections {
		if !validField(name) || !validPattern(s.Files) {
			return c, fmt.Errorf("invalid collection or pattern: %s %q", name, s.Files)
		}
		if s.Scope == "" {
			s.Scope = "public"
		}
		if s.Path == "" {
			s.Path = "$"
		}
		if s.IDField == "" {
			s.IDField = "id"
		}
		if s.RefsField == "" {
			s.RefsField = "refs"
		}
		if s.Format == "" {
			if strings.HasSuffix(s.Files, ".md") {
				s.Format = "markdown"
			} else {
				s.Format = "json"
			}
		}
		if s.Format != "json" && s.Format != "markdown" || s.Format == "markdown" && s.Path != "$" {
			return c, fmt.Errorf("bad format/path for %s", name)
		}
		if s.Schema != "" && (!validPath(s.Schema) || s.Schema == configName) {
			return c, fmt.Errorf("invalid schema %s", s.Schema)
		}
		badParent := s.ParentField != "" && (!validField(s.ParentField) || s.ParentField == s.IDField || s.ParentField == s.RefsField)
		bodyConflict := s.Format == "markdown" && (s.IDField == "text" || s.RefsField == "text" || s.ParentField == "text")
		if !validField(s.IDField) || !validField(s.RefsField) || s.IDField == s.RefsField || badParent || bodyConflict {
			return c, fmt.Errorf("%s: invalid or overlapping field names", name)
		}
		for _, f := range s.Inherit {
			if !validField(f) || f == s.IDField || f == s.RefsField || f == s.ParentField {
				return c, fmt.Errorf("%s: invalid inherited field %s", name, f)
			}
		}
		if _, err := selector(s.Path); err != nil {
			return c, fmt.Errorf("%s: %w", name, err)
		}
		c.Collections[name] = s
	}
	for _, p := range c.Attachments {
		if !validPattern(p) {
			return c, fmt.Errorf("bad attachment pattern %q", p)
		}
	}
	for word, syn := range c.Synonyms {
		if word == "" || slices.Contains(syn, "") {
			return c, errors.New("empty synonym")
		}
	}
	c.compiled = c.compile()
	return c, nil
}
func (c Config) collections(p string) []string {
	if p == configName || strings.HasPrefix(p, snapshotDir) {
		return nil
	}
	cc := c.compile()
	var names []string
	for _, cp := range cc.byFirst[firstSegment(p)] {
		if cp.match(p) {
			names = append(names, cp.names...)
		}
	}
	for _, cp := range cc.wild {
		if cp.match(p) {
			names = append(names, cp.names...)
		}
	}
	slices.Sort(names)
	return names
}
func (c Config) attachment(p string) bool {
	cc := c.compile()
	for _, cp := range cc.attachBy[firstSegment(p)] {
		if cp.match(p) {
			return true
		}
	}
	for _, cp := range cc.attachWild {
		if cp.match(p) {
			return true
		}
	}
	return false
}
func (c Config) managed(p string) bool {
	if p == configName {
		return true
	}
	if rest, ok := strings.CutPrefix(p, snapshotDir); ok {
		// validPath(p) is always false here (.docdb segment); only the
		// snapshot branch of validManagedPath can accept p.
		return !strings.Contains(rest, "/") && strings.HasSuffix(rest, ".json") && validPath(rest)
	}
	if !validPath(p) {
		return false
	}
	return c.managedChecked(p)
}

// managedChecked is managed for a path already known to satisfy
// validPath and to be neither the config nor a snapshot.
func (c Config) managedChecked(p string) bool {
	cc := c.compile()
	if cc.schemas[p] {
		return true
	}
	for _, cp := range cc.byFirst[firstSegment(p)] {
		if cp.match(p) {
			return true
		}
	}
	for _, cp := range cc.wild {
		if cp.match(p) {
			return true
		}
	}
	return c.attachment(p)
}

type files map[string][]byte

func (f files) hash() string {
	h := sha256.New()
	for _, p := range keys(f) {
		h.Write([]byte(p))
		h.Write([]byte{0})
		sum := sha256.Sum256(f[p])
		h.Write(sum[:])
	}
	return hex.EncodeToString(h.Sum(nil))
}

// sameSlice reports whether two byte slices share one backing array.
// Scan reuses the prior slice for every unchanged file, so this is the
// common case; equal contents in a fresh allocation still compare equal
// through bytes.Equal in the callers that need exactness.
func sameSlice(a, b []byte) bool {
	return len(a) == len(b) && (len(a) == 0 || &a[0] == &b[0])
}

// sameFiles reports whether two file sets hold identical bytes at
// identical paths. Pointer equality is checked first so the unchanged
// refresh path never memcmps file contents.
func sameFiles(a, b files) bool {
	if len(a) != len(b) {
		return false
	}
	for p, x := range a {
		y, ok := b[p]
		if !ok || !sameSlice(x, y) && !bytes.Equal(x, y) {
			return false
		}
	}
	return true
}

// digests returns the per-file SHA-256 table and the view fingerprint
// (identical to files.hash) for f in sorted path order. A digest is
// reused from prior whenever the file bytes are unchanged, so a refresh
// that touched one file hashes only that file instead of the project.
func (s fileSet) digests(sorted []string, prior *index) (map[string][32]byte, string) {
	f := s.files
	revisions := make(map[string][32]byte, len(f))
	type job struct {
		p string
		b []byte
	}
	var jobs []job
	for _, p := range sorted {
		if a, ok := s.streamed[p]; ok {
			revisions[p] = a.sum
			continue
		}
		b := f[p]
		if prior != nil {
			if sum, ok := prior.revisions[p]; ok {
				_, streamed := prior.streamed[p]
				if old, exists := prior.files[p]; exists && !streamed && (sameSlice(old, b) || bytes.Equal(old, b)) {
					revisions[p] = sum
					continue
				}
			}
		}
		jobs = append(jobs, job{p, b})
	}
	sums := make([][32]byte, len(jobs))
	parallel(len(jobs), func(j int) { sums[j] = sha256.Sum256(jobs[j].b) })
	for j, job := range jobs {
		revisions[job.p] = sums[j]
	}
	h := sha256.New()
	for _, p := range sorted {
		h.Write([]byte(p))
		h.Write([]byte{0})
		sum := revisions[p]
		h.Write(sum[:])
	}
	return revisions, hex.EncodeToString(h.Sum(nil))
}
func (f files) revision(p string) string {
	if b, ok := f[p]; ok {
		return digest(b)
	}
	return "absent"
}

// visitFileChanges compares managed bytes once. Summary callers can count
// changes without retaining or sorting all the paths.
func visitFileChanges(a, b fileSet, visit func(path, change string)) {
	for p := range a.files {
		if _, ok := b.files[p]; !ok {
			visit(p, "deleted")
		} else if !a.sameAt(p, b) {
			visit(p, "modified")
		}
	}
	for p := range b.files {
		if _, ok := a.files[p]; !ok {
			visit(p, "added")
		}
	}
}
func fileChanges(a, b fileSet) []string {
	var paths []string
	visitFileChanges(a, b, func(p, _ string) { paths = append(paths, p) })
	slices.Sort(paths)
	return paths
}

func directory(dir string) (string, error) {
	dir, e := filepath.Abs(dir)
	if e != nil {
		return "", e
	}
	return filepath.EvalSymlinks(dir)
}
func checkComponents(r *os.Root, p string) error {
	if !fs.ValidPath(p) || p == "." {
		return fmt.Errorf("invalid path %q", p)
	}
	parts := strings.Split(p, "/")
	cur := "."
	for i, s := range parts {
		cur = path.Join(cur, s)
		info, e := r.Lstat(cur)
		if errors.Is(e, os.ErrNotExist) {
			return nil
		}
		if e != nil {
			return e
		}
		if i < len(parts)-1 && !info.IsDir() || i == len(parts)-1 && !info.Mode().IsRegular() {
			return fmt.Errorf("not a plain file path: %s", cur)
		}
	}
	return nil
}
func plainRead(r *os.Root, p string) ([]byte, error) {
	if e := checkComponents(r, p); e != nil {
		return nil, e
	}
	return r.ReadFile(p)
}
func pending(r *os.Root) error {
	if e := checkComponents(r, journalName); e != nil {
		return e
	}
	_, e := r.Lstat(journalName)
	if e == nil {
		return ErrPending
	}
	if errors.Is(e, os.ErrNotExist) {
		return nil
	}
	return e
}

// The order of completion never affects index order or diagnostics.
func parallel(n int, fn func(int)) {
	parallelWorkers(n, min(runtime.GOMAXPROCS(0), 8), fn)
}

// parallelIO is for syscall-bound work (stat/read of thousands of
// files), where more workers than cores still hide kernel latency.
func parallelIO(n int, fn func(int)) {
	parallelWorkers(n, min(runtime.GOMAXPROCS(0)*4, 32), fn)
}

func parallelWorkers(n, workers int, fn func(int)) {
	if n < 32 || workers <= 1 {
		for j := 0; j < n; j++ {
			fn(j)
		}
		return
	}
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Go(func() {
			for j := w; j < n; j += workers {
				fn(j)
			}
		})
	}
	wg.Wait()
}

// Retain a bounded set of directory roots so opening a document usually
// needs only its basename. Overflow paths resolve from the project root.
type dirRoots map[string]*os.Root

func (dirs dirRoots) close() {
	for dir, h := range dirs {
		if dir != "" {
			h.Close()
		}
	}
}

func (dirs dirRoots) resolve(p string) (*os.Root, string) {
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		if sub := dirs[p[:i]]; sub != nil {
			return sub, p[i+1:]
		}
	}
	return dirs[""], p
}

type inventoryEntry struct {
	name  string
	kind  uint32
	stamp fileStamp
	err   error
}

// Read names and obtain type and stamp from the same no-follow stat.
// Each name is a single directory entry relative to this open handle.
// Keep one descriptor per directory, independent of its entry count.
func inventoryEntries(f *os.File) ([]inventoryEntry, error) {
	names, err := f.Readdirnames(-1)
	if err != nil {
		return nil, err
	}
	slices.Sort(names)
	fd := int(f.Fd())
	entries := make([]inventoryEntry, len(names))
	parallelWorkers(len(names), min(runtime.GOMAXPROCS(0), 4), func(j int) {
		name := names[j]
		var st unix.Stat_t
		err := unix.Fstatat(fd, name, &st, unix.AT_SYMLINK_NOFOLLOW)
		for err == unix.EINTR {
			err = unix.Fstatat(fd, name, &st, unix.AT_SYMLINK_NOFOLLOW)
		}
		if err == unix.ENOENT {
			return // disappeared between readdir and stat
		}
		if err != nil {
			entries[j].err = &os.PathError{Op: "lstat", Path: name, Err: err}
			return
		}
		entries[j] = inventoryEntry{
			name: name, kind: uint32(st.Mode) & unix.S_IFMT,
			stamp: fileStamp{uint64(st.Dev), uint64(st.Ino), st.Size, st.Mtim.Nano(), st.Ctim.Nano()},
		}
	})
	runtime.KeepAlive(f)
	return entries, nil
}

func inventory(r *os.Root, prior *index) (files, []scanItem, dirRoots, Config, error) {
	raw, e := plainRead(r, configName)
	if errors.Is(e, os.ErrNotExist) {
		return nil, nil, nil, Config{}, fmt.Errorf("%w: %w", ErrConfig, e)
	}
	if e != nil {
		return nil, nil, nil, Config{}, e
	}
	var c Config
	hint := 0
	if prior != nil {
		hint = len(prior.revisions)
	}
	if prior != nil && prior.cfg.compiled != nil && bytes.Equal(raw, prior.files[configName]) {
		c = prior.cfg
		raw = prior.files[configName]
	} else {
		c, e = config(raw)
		if e != nil {
			return nil, nil, nil, Config{}, fmt.Errorf("%w: %w", ErrConfig, e)
		}
	}
	all := files{configName: raw}
	dirs := dirRoots{"": r}
	items := scanItems(hint)[:0]
	const maxCachedDirs = 32
	var walk func(string, *os.Root) error
	walk = func(dir string, h *os.Root) error {
		var f *os.File
		var err error
		if h == nil {
			f, err = r.Open(dir)
		} else {
			f, err = h.Open(".")
		}
		if err != nil {
			return err
		}
		entries, err := inventoryEntries(f)
		f.Close()
		if err != nil {
			return err
		}
		for _, d := range entries {
			if d.err != nil {
				return d.err
			}
			name := d.name
			if name == "" {
				continue
			}
			if d.kind == unix.S_IFDIR {
				if strings.EqualFold(name, ".git") {
					continue
				}
				p := name
				if dir != "" {
					p = dir + "/" + name
				}
				if p != ".docdb" && p != ".docdb/snapshots" && !validPath(p) {
					continue
				}
				if len(dirs) >= maxCachedDirs {
					if err := walk(p, nil); err != nil {
						return err
					}
					continue
				}
				child, e := h.OpenRoot(name)
				if e != nil {
					return e
				}
				dirs[p] = child
				if e := walk(p, child); e != nil {
					return e
				}
				continue
			}
			if dir == ".docdb" {
				continue
			}
			p := name
			if dir != "" {
				p = dir + "/" + name
			}
			if p == configName {
				continue
			}
			var managed bool
			if dir == ".docdb/snapshots" {
				managed = strings.HasSuffix(name, ".json") && validSegment(name)
			} else {
				// The directory chain was validated during the walk, so
				// the file segment alone decides validPath(p).
				managed = validSegment(name) && c.managedChecked(p)
			}
			if !managed {
				continue
			}
			if d.kind != unix.S_IFREG {
				return fmt.Errorf("managed path must be a regular file: %s", p)
			}
			items = append(items, scanItem{path: p, stamp: d.stamp})
		}
		return nil
	}
	if e := walk("", dirs[""]); e != nil {
		dirs.close()
		recycleScanItems(items)
		return nil, nil, nil, Config{}, e
	}
	return all, items, dirs, c, nil
}

// A reader must not silently span a managed transaction.
func beginScan(r *os.Root) (string, error) {
	if e := pending(r); e != nil {
		return "", e
	}
	return epoch(r)
}
func endScan(r *os.Root, start string) error {
	if e := pending(r); e != nil {
		return e
	}
	end, e := epoch(r)
	if e != nil {
		return e
	}
	if end != start {
		return ErrConflict
	}
	return nil
}
func scan(dir string) (files, error) {
	f, _, _, err := scanFiles(dir, nil, nil, "", OpenOptions{})
	return f.files, err
}

// A DB owns an immutable in-memory view. Refresh swaps it out in one step.
// A Reader remains bound to its original snapshot across later refreshes.
type DB struct {
	dir                   string
	options               OpenOptions
	mu                    sync.RWMutex
	view                  *index
	stamps                map[string]fileStamp
	lastScan              ScanStats
	beforeSave, afterSave ScanStats
	fault                 func(string) error // same-package tests inject failures at durability boundaries
}

func Open(dir string) (*DB, error) { return OpenWithOptions(dir, OpenOptions{}) }

// OpenWithOptions opens a writable database with the requested attachment policy.
func OpenWithOptions(dir string, options OpenOptions) (*DB, error) {
	dir, e := directory(dir)
	if e != nil {
		return nil, e
	}
	options.ExcludeAttachments = slices.Clone(options.ExcludeAttachments)
	d := &DB{dir: dir, options: options}
	if e = d.Refresh(); e != nil {
		return nil, e
	}
	return d, nil
}
func (d *DB) snapshot() (*index, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	if d.view == nil {
		return nil, ErrUnavailable
	}
	return d.view, nil
}
func (d *DB) reload(full bool) error { return d.reloadPath(full, "") }
func (d *DB) reloadPath(full bool, requested string) error {
	prior := d.view
	stamps := d.stamps
	d.view = nil
	d.stamps = nil
	d.lastScan = ScanStats{}
	if full {
		prior = nil
		stamps = nil
	}
	f, next, stats, e := scanFiles(d.dir, prior, stamps, requested, d.options)
	if e != nil {
		return e
	}
	d.view, e = buildIndex(f, prior, nil)
	if e == nil {
		d.stamps = next
		d.lastScan = stats
	}
	return e
}

// verifyDisk forces every byte through a new read. It shares the current
// snapshot for comparison only, and never advances the caller's view.
func (d *DB) verifyDisk(view *index) error {
	disk, _, _, err := scanFiles(d.dir, view, nil, "", d.options)
	if err != nil {
		return err
	}
	if changed := fileChanges(view.contents(), disk); len(changed) != 0 {
		return fmt.Errorf("%w: %s changed since review", ErrConflict, changed[0])
	}
	return nil
}

func (d *DB) LastScan() ScanStats {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.lastScan
}

// LastSaveScans reports the two worktree scans of the last batch that
// reached disk verification. Journal I/O is separate. A skipped or failed
// scan has zero counters.
func (d *DB) LastSaveScans() (before, after ScanStats) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.beforeSave, d.afterSave
}
func (d *DB) Refresh() error { d.mu.Lock(); defer d.mu.Unlock(); return d.reload(false) }

// RefreshCached reuses unchanged files using stamps. Refresh always reads
// all bytes, while Rebuild additionally discards parsed records.
func (d *DB) RefreshCached() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.reloadPath(false, configName)
}
func (d *DB) Rebuild() error { d.mu.Lock(); defer d.mu.Unlock(); return d.reload(true) }

// RefreshPath also checks other files for moves, duplicates, and deleted targets.
func (d *DB) RefreshPath(p string) error {
	if !validManagedPath(p) {
		return errors.New("unsafe path")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.view != nil && (!d.view.cfg.managed(p) || d.options.excluded(d.view.cfg, p)) {
		return fmt.Errorf("unmanaged path %s", p)
	}
	return d.reloadPath(false, p)
}
func (d *DB) inject(s string) error {
	if d.fault != nil {
		return d.fault(s)
	}
	return nil
}
