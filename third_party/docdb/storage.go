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
	// Match selects records within a heterogeneous array using exact top-level fields.
	Match Doc `json:"match,omitempty"`
}

func validPath(p string) bool {
	if !fs.ValidPath(p) || p == "." || !utf8.ValidString(p) || strings.ContainsAny(p, "\\\x00\t\n\r:") {
		return false
	}
	for _, s := range strings.Split(p, "/") {
		if strings.EqualFold(s, ".git") || strings.EqualFold(s, ".docdb") {
			return false
		}
	}
	return true
}
func validManagedPath(p string) bool {
	return validPath(p) || (strings.HasPrefix(p, snapshotDir) && validPath(strings.TrimPrefix(p, snapshotDir)) && !strings.Contains(strings.TrimPrefix(p, snapshotDir), "/") && strings.HasSuffix(p, ".json"))
}
func validPattern(p string) bool {
	_, e := path.Match(p, "")
	return validPath(p) && e == nil && p != configName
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
		if !validField(s.IDField) || !validField(s.RefsField) || s.IDField == s.RefsField || s.ParentField != "" && !validField(s.ParentField) {
			return c, fmt.Errorf("%s: invalid or overlapping field names", name)
		}
		for _, f := range s.Inherit {
			if !validField(f) || f == s.IDField || f == s.RefsField {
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
	return c, nil
}
func (c Config) collections(p string) []string {
	var names []string
	if p == configName || strings.HasPrefix(p, snapshotDir) {
		return nil
	}
	for n, s := range c.Collections {
		if glob(s.Files, p) {
			names = append(names, n)
		}
	}
	slices.Sort(names)
	return names
}
func (c Config) attachment(p string) bool {
	for _, pattern := range c.Attachments {
		if glob(pattern, p) {
			return true
		}
	}
	return false
}
func (c Config) managed(p string) bool {
	if !validManagedPath(p) {
		return false
	}
	if p == configName || strings.HasPrefix(p, snapshotDir) {
		return true
	}
	for _, s := range c.Collections {
		if p == s.Schema || glob(s.Files, p) {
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
func (f files) revision(p string) string {
	if b, ok := f[p]; ok {
		return digest(b)
	}
	return "absent"
}

// visitFileChanges compares managed bytes once. Summary callers can count
// changes without retaining or sorting all the paths.
func visitFileChanges(a, b files, visit func(path, change string)) {
	for p, x := range a {
		if y, ok := b[p]; !ok {
			visit(p, "deleted")
		} else if !bytes.Equal(x, y) {
			visit(p, "modified")
		}
	}
	for p := range b {
		if _, ok := a[p]; !ok {
			visit(p, "added")
		}
	}
}
func fileChanges(a, b files) []string {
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
	workers := min(runtime.GOMAXPROCS(0), 6)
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

func inventory(r *os.Root) (files, []string, error) {
	raw, e := plainRead(r, configName)
	if errors.Is(e, os.ErrNotExist) {
		return nil, nil, fmt.Errorf("%w: %w", ErrConfig, e)
	}
	if e != nil {
		return nil, nil, e
	}
	c, e := config(raw)
	if e != nil {
		return nil, nil, fmt.Errorf("%w: %w", ErrConfig, e)
	}
	all := files{configName: raw}
	var paths []string
	e = fs.WalkDir(r.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == "." || p == configName {
			return nil
		}
		if d.IsDir() {
			if strings.EqualFold(d.Name(), ".git") {
				return fs.SkipDir
			}
			if p == ".docdb" || p == ".docdb/snapshots" {
				return nil
			}
			if !validPath(p) {
				return fs.SkipDir
			}
			return nil
		}
		if !c.managed(p) {
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("managed path must be a regular file: %s", p)
		}
		paths = append(paths, p)
		return nil
	})
	if e != nil {
		return nil, nil, e
	}
	return all, paths, nil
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
	f, _, _, err := scanFiles(dir, nil, nil, "", false)
	return f, err
}

// A DB owns an immutable in-memory view. Refresh swaps it out in one step.
// A Reader remains bound to its original snapshot across later refreshes.
type DB struct {
	dir      string
	mu       sync.RWMutex
	view     *index
	stamps   map[string]fileStamp
	lastScan ScanStats
	fault    func(string) error // same-package tests inject failures at durability boundaries
}

func Open(dir string) (*DB, error) {
	dir, e := directory(dir)
	if e != nil {
		return nil, e
	}
	d := &DB{dir: dir}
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
	f, next, stats, e := scanFiles(d.dir, prior, stamps, requested, true)
	if e != nil {
		return e
	}
	d.view, e = build(f, prior)
	if e == nil {
		d.stamps = next
		d.lastScan = stats
	}
	return e
}
func (d *DB) LastScan() ScanStats {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.lastScan
}
func (d *DB) Refresh() error { d.mu.Lock(); defer d.mu.Unlock(); return d.reload(false) }
func (d *DB) Rebuild() error { d.mu.Lock(); defer d.mu.Unlock(); return d.reload(true) }

// RefreshPath also checks other files for moves, duplicates, and deleted targets.
func (d *DB) RefreshPath(p string) error {
	if !validManagedPath(p) {
		return errors.New("unsafe path")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.view != nil && !d.view.cfg.managed(p) {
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
