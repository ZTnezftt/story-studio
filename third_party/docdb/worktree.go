package docdb

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
)

// Worktree is a trusted local host capability. Only pass scoped Readers to clients.
type Worktree struct {
	db *DB
	i  *index
}

func (d *DB) Worktree() (*Worktree, error) {
	i, e := d.snapshot()
	if e != nil {
		return nil, e
	}
	return &Worktree{d, i}, nil
}
func (v *Worktree) Admin() *Reader                  { return reader(v.i, nil, true, nil) }
func (v *Worktree) Reader(scopes ...string) *Reader { return reader(v.i, nil, false, scopes) }
func (v *Worktree) Fingerprint() string             { return v.i.fingerprint }
func (v *Worktree) Diagnostics() []Diagnostic       { return slices.Clone(v.i.diagnostics) }
func (v *Worktree) Revisions() map[string]string {
	m := make(map[string]string, len(v.i.files))
	for p, b := range v.i.files {
		if sum, ok := v.i.revisions[p]; ok {
			m[p] = hex.EncodeToString(sum[:])
		} else {
			m[p] = digest(b)
		}
	}
	return m
}
func (v *Worktree) Read(path string) ([]byte, error) {
	b, ok := v.i.files[path]
	if !ok {
		return nil, ErrNotFound
	}
	return bytes.Clone(b), nil
}

// PreparedEvidence binds immutable native bytes to the scan that validated them.
type PreparedEvidence struct {
	base *index
	key  string
	raw  []byte
}

func (e PreparedEvidence) Digest() string { return e.key }

func (v *Worktree) PrepareEvidence(target, collection string, data Doc) (PreparedEvidence, error) {
	var empty PreparedEvidence
	if v == nil || v.i == nil {
		return empty, ErrConflict
	}
	c, ok := v.i.cfg.Collections[collection]
	if !ok || strings.TrimSpace(target) == "" {
		return empty, fmt.Errorf("invalid evidence target %q or collection %q", target, collection)
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return empty, err
	}
	var d Doc
	if err = Decode(raw, &d); err != nil {
		return empty, err
	}
	if str(d[c.IDField]) != target || !matches(d, c.Match) {
		return empty, fmt.Errorf("evidence %s does not match %s", target, collection)
	}
	if c.Schema != "" {
		s := v.i.schemas[c.Schema]
		if s == nil {
			return empty, fmt.Errorf("unavailable schema %s", c.Schema)
		}
		if err = s.Validate(d); err != nil {
			return empty, fmt.Errorf("%s: %w", target, err)
		}
	}
	if x, exists := d[c.ParentField]; c.ParentField != "" && exists && str(x) == "" {
		return empty, fmt.Errorf("%s: invalid parent", target)
	}
	if x, exists := d[c.RefsField]; exists {
		a, ok := x.([]any)
		if !ok {
			return empty, fmt.Errorf("%s: invalid %s", target, c.RefsField)
		}
		for j, x := range a {
			edge, _ := x.(Doc)
			if str(edge["kind"]) == "" || str(edge["target"]) == "" {
				return empty, fmt.Errorf("%s: invalid %s[%d]", target, c.RefsField, j)
			}
			delete(edge, "basis")
		}
	}
	snap := v.i.capture(&record{id: target, col: collection, data: d})
	b, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return empty, err
	}
	b = append(b, '\n')
	return PreparedEvidence{v.i, digest(b), b}, nil
}

func (i *index) checkedEvidence(key string) ([]byte, error) {
	p := snapshotDir + key + ".json"
	b, exists := i.files[p]
	if !exists {
		return nil, ErrNotFound
	}
	s, ok := decodeSnapshot(b)
	c, found := i.cfg.Collections[s.Collection]
	if !ok || digest(b) != key || !found || s.Scope != c.Scope || str(s.Data[c.IDField]) != s.Target || !matches(s.Data, c.Match) {
		return nil, fmt.Errorf("invalid evidence %s", p)
	}
	return b, nil
}
func (v *Worktree) ReadEvidence(key string) ([]byte, error) {
	b, err := v.i.checkedEvidence(key)
	return bytes.Clone(b), err
}

type FileWrite struct {
	IfMatch string
	Data    []byte
}
type FileBatch struct {
	Files    map[string]FileWrite
	Evidence []PreparedEvidence
	// ConfigChange is applied under the same lock, preconditions and journal.
	ConfigChange *ConfigChange
}

func (c Config) writable(p string) bool {
	if !validPath(p) || strings.EqualFold(p, configName) {
		return false
	}
	for _, col := range c.Collections {
		if strings.EqualFold(p, col.Schema) {
			return false
		}
	}
	return c.managed(p)
}

// SaveFilesInSession validates a complete proposed view before publishing one journal.
func (d *DB) SaveFilesInSession(token string, v *Worktree, b FileBatch) (Receipt, error) {
	var zero Receipt
	w, err := d.AcquireWriterInSession(token)
	if err != nil {
		return zero, err
	}
	defer w.Close()
	d.mu.Lock()
	defer d.mu.Unlock()
	if v == nil || v.db != d || v.i == nil || v.i != d.view || len(b.Files)+len(b.Evidence) == 0 {
		return zero, ErrConflict
	}
	root, err := os.OpenRoot(d.dir)
	if err != nil {
		return zero, err
	}
	defer root.Close()
	f := maps.Clone(v.i.files)
	var change *ConfigChange
	if b.ConfigChange != nil {
		spec := *b.ConfigChange
		change = &spec
		f[configName], err = spec.apply(f[configName])
		if err != nil {
			return zero, err
		}
	}
	for _, p := range keys(b.Files) {
		edit := b.Files[p]
		if !v.i.cfg.writable(p) || edit.Data == nil {
			return zero, fmt.Errorf("invalid replacement %q", p)
		}
		if edit.IfMatch != v.i.files.revision(p) {
			return zero, fmt.Errorf("%w: %s", ErrConflict, p)
		}
		if err = checkComponents(root, p); err != nil {
			return zero, err
		}
		f[p] = bytes.Clone(edit.Data)
	}
	for _, ev := range b.Evidence {
		if ev.base != v.i || digest(ev.raw) != ev.key {
			return zero, fmt.Errorf("%w: invalid evidence handle", ErrConflict)
		}
		p := snapshotDir + ev.key + ".json"
		if prior, ok := f[p]; ok && !bytes.Equal(prior, ev.raw) {
			return zero, fmt.Errorf("%w: modified evidence %s", ErrConflict, p)
		}
		f[p] = ev.raw
	}
	next, err := build(f, v.i)
	if err != nil {
		return zero, err
	}
	for _, diag := range next.diagnostics {
		if diag.Code == "dangling" {
			continue
		}
		if _, edited := b.Files[diag.Path]; edited || !slices.Contains(v.i.diagnostics, diag) {
			return zero, fmt.Errorf("%s %s %s: %s", diag.Path, diag.ID, diag.Code, diag.Reason)
		}
	}
	checked := map[string]bool{}
	for id, links := range next.out {
		src := next.objects[id]
		if _, edited := b.Files[src.file]; !edited {
			continue
		}
		for _, l := range links {
			if l.Basis == "" {
				continue
			}
			if !checked[l.Basis] {
				if _, err := next.checkedEvidence(l.Basis); err != nil {
					return zero, fmt.Errorf("%s %s: invalid basis for %s: %w", src.file, id, l.To, err)
				}
				checked[l.Basis] = true
			}
			meta := next.snapshots[l.Basis]
			t := next.objects[l.To]
			if meta.Target != l.To || t != nil && meta.Collection != t.col || next.cfg.Collections[src.col].Scope == "public" && meta.Scope != "public" && !(t != nil && next.cfg.Collections[t.col].ExposeOnRef) {
				return zero, fmt.Errorf("%s %s: incompatible basis for %s", src.file, id, l.To)
			}
		}
	}
	return d.saveBatchLocked(next, change)
}

// IncomingIDs returns unique direct sources including a self-reference.
func (r *Reader) IncomingIDs(target string, opts PageOptions) (ListPage[string], error) {
	if _, err := r.object(target); err != nil {
		return ListPage[string]{}, err
	}
	seen := map[string]bool{}
	var ids []string
	for _, l := range r.i.in[target] {
		if _, ok := r.link(*l); ok && !seen[l.From] {
			seen[l.From] = true
			ids = append(ids, l.From)
		}
	}
	return listPage(ids, opts, []any{"incomingIDs", target, r.token()})
}
