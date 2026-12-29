package docdb

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// Op is one element of a batch. All IfMatch values refer to the files as
// originally read. Every mutation of a file present before the batch needs
// its own IfMatch. Operations within the batch see previous operations.
type Op struct {
	Op              string            `json:"op"`
	ID              string            `json:"id,omitempty"`
	Path            string            `json:"path,omitempty"`
	Parent          string            `json:"parent,omitempty"`
	Collection      string            `json:"collection,omitempty"`
	Before          string            `json:"before,omitempty"`
	Value           Doc               `json:"value,omitempty"`
	Set             Doc               `json:"$set,omitempty"`
	Unset           []string          `json:"$unset,omitempty"`
	Target          string            `json:"target,omitempty"`
	Kind            string            `json:"kind,omitempty"`
	IfMatch         string            `json:"ifMatch,omitempty"`
	TargetIfMatch   string            `json:"targetIfMatch,omitempty"`
	TargetRevisions map[string]string `json:"targetRevisions,omitempty"`
}
type Receipt struct {
	PathCount    int      `json:"pathCount"`
	HasMore      bool     `json:"hasMore"`
	Truncated    bool     `json:"truncated,omitempty"`
	ReceiptToken string   `json:"receiptToken,omitempty"`
	Next         string   `json:"next,omitempty"`
	Saved        bool     `json:"saved"`
	IndexReady   bool     `json:"indexReady"`
	Paths        []string `json:"paths"`
	Warning      string   `json:"warning,omitempty"`
}

// FileRevision returns the read version for a collection file, including
// documents that currently contain no objects, such as an empty array.
func (d *DB) FileRevision(path string) (string, error) {
	idx, err := d.snapshot()
	if err != nil {
		return "", err
	}
	if !validPath(path) || len(idx.cfg.collections(path)) == 0 {
		return "", fmt.Errorf("expected a managed collection path")
	}
	if _, exists := idx.files[path]; !exists {
		return "", ErrNotFound
	}
	return idx.revision(path), nil
}

func (d *DB) Save(ops ...Op) (Receipt, error) {
	return d.SaveInSession("", ops...)
}

// SaveInSession holds the project lock from session validation through completion.
func (d *DB) SaveInSession(session string, ops ...Op) (Receipt, error) {
	w, e := d.acquireWriter(session)
	if e != nil {
		return Receipt{}, e
	}
	defer w.Close()
	return w.Save(ops...)
}
func (w *Writer) Save(ops ...Op) (Receipt, error) {
	return w.save(ops, nil)
}

// Native and strict requests share the same writer lock, original file
// revisions, intermediate indexes and single journal publication.
func (w *Writer) save(ops []Op, checks *saveChecks) (Receipt, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.lock == nil {
		return Receipt{}, errors.New("writer already closed")
	}
	d := w.db
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.view == nil {
		return Receipt{}, ErrUnavailable
	}
	if len(ops) == 0 {
		return Receipt{}, errors.New("empty batch")
	}
	// A strict request has already been normalized to independent JSON values.
	batch := ops
	if checks == nil {
		raw, err := json.Marshal(ops)
		if err != nil {
			return Receipt{}, err
		}
		batch = nil
		if err := Decode(raw, &batch); err != nil {
			return Receipt{}, err
		}
	}
	idx := d.view
	next := maps.Clone(idx.files)
	var e error
	first := 0
	for j, op := range batch {
		if checks != nil {
			op, e = checks.prepare(d.view, idx, j, op)
			if e != nil {
				return Receipt{}, e
			}
			batch[j] = op // includes the resolved file of a nested insertion
		}
		if e = applyOp(idx, d.view.files, next, op); e != nil {
			if checks != nil {
				return Receipt{}, saveFailure(j, e)
			}
			return Receipt{}, fmt.Errorf("operation %d: %w", j+1, e)
		}
		// Consecutive root-file creations have no ID lookup dependency.
		// The next map still catches a repeated path in the same batch.
		if op.Op == "create" && j+1 < len(batch) && batch[j+1].Op == "create" {
			continue
		}
		// Published index snapshots are immutable, even during simulation.
		// Object operations only touch collection files and evidence.
		idx, e = buildIndex(fileSet{maps.Clone(next), idx.streamed}, idx, nil)
		if e != nil {
			return Receipt{}, e
		}
		if checks != nil {
			for k := first; k <= j; k++ {
				if e = checks.verify(d.view, idx, k, batch[k]); e != nil {
					return Receipt{}, e
				}
			}
			first = j + 1
		}
	}
	if checks != nil {
		if e = checks.finish(idx); e != nil {
			return Receipt{}, e
		}
	}
	return d.saveLocked(idx)
}
func (d *DB) saveLocked(next *index) (Receipt, error) {
	return d.saveBatchLocked(next, nil)
}
func (d *DB) saveBatchLocked(next *index, upgrade *ConfigChange) (Receipt, error) {
	receipt, err := d.writeLocked(next, upgrade)
	if err == nil && receipt.Saved {
		d.boundReceipt(&receipt)
	}
	return receipt, err
}
func (d *DB) writeLocked(next *index, upgrade *ConfigChange) (Receipt, error) {
	if d.view == nil {
		return Receipt{}, ErrUnavailable
	}
	old := d.view.contents()
	paths := fileChanges(old, next.contents())
	for _, p := range paths {
		if next.bad[p] {
			for _, diag := range next.diagnostics {
				if diag.Path == p {
					return Receipt{}, fmt.Errorf("%s %s %s: %s", p, diag.ID, diag.Field, diag.Reason)
				}
			}
		}
		if (p == configName && upgrade == nil) || !next.cfg.managed(p) || d.options.excluded(next.cfg, p) {
			return Receipt{}, fmt.Errorf("unmanaged or reserved path %s", p)
		}
	}
	for _, diag := range next.diagnostics {
		if diag.Code == "duplicate_id" || diag.Code == "missing_parent" || diag.Code == "invalid_schema" || diag.Code == "validation" {
			if !slices.Contains(d.view.diagnostics, diag) {
				return Receipt{}, fmt.Errorf("%s %s: %s", diag.Path, diag.ID, diag.Reason)
			}
		}
	}
	// Re-enumerate every path, including unrelated external edits. Reuse
	// bytes only from the observed view, never the speculative next index.
	// persist also checks every destination by digest before replacement.
	prior := d.view
	d.beforeSave, d.afterSave = ScanStats{}, ScanStats{}
	disk, stamps, stats, e := scanFiles(d.dir, prior, d.stamps, configName, d.options)
	if e != nil {
		return Receipt{}, e
	}
	d.beforeSave = stats
	if changed := fileChanges(old, disk); len(changed) > 0 {
		return Receipt{}, fmt.Errorf("%w: %s; refresh and review before retrying", ErrConflict, changed[0])
	}
	if len(paths) == 0 {
		return Receipt{Saved: true, IndexReady: true, Paths: []string{}}, nil
	}
	if e = d.persist(prior, next, paths, upgrade); e != nil {
		if errors.Is(e, ErrPending) {
			d.view = nil
			d.stamps = nil
		}
		return Receipt{}, e
	}
	result := Receipt{Saved: true, Paths: paths}
	d.view = nil
	d.stamps = nil
	if e = d.inject("after-save"); e == nil {
		// The preflight stamp table is now ours alone. Force a fresh
		// read of every installed file even on coarse filesystems.
		for _, p := range paths {
			delete(stamps, p)
		}
		disk, stamps, stats, e = scanFiles(d.dir, prior, stamps, configName, d.options)
		if e == nil {
			d.afterSave = stats
			d.view, e = buildIndex(disk, next, nil)
			if e == nil {
				d.stamps, d.lastScan = stamps, stats
			}
			if e == nil && d.view.fingerprint != next.fingerprint {
				result.Warning = "external changes detected after saving; re-read the affected objects"
			}
		}
	}
	if e != nil {
		result.Warning = "saved; refresh required: " + e.Error()
		return result, nil
	}
	result.IndexReady = true
	return result, nil
}
func (i *index) require(id string) (*record, error) {
	r := i.objects[id]
	if r == nil {
		return nil, fmt.Errorf("%w: unknown or ambiguous ID %q", ErrNotFound, id)
	}
	if i.bad[r.file] {
		return nil, fmt.Errorf("repair %s before editing", r.file)
	}
	return r, nil
}
func applyOp(i *index, base, next files, op Op) error {
	if (op.Set != nil || op.Unset != nil) && op.Op != "update" ||
		op.Value != nil && op.Op != "create" && op.Op != "insert" ||
		op.Before != "" && op.Op != "move" && op.Op != "insert" ||
		op.Parent != "" && op.Op != "insert" ||
		(op.Target != "" || op.Kind != "" || op.TargetIfMatch != "" || op.TargetRevisions != nil) && op.Op != "pin" ||
		op.ID != "" && (op.Op == "insert" || op.Op == "create") {
		return fmt.Errorf("incompatible fields for %q", op.Op)
	}
	p := op.Path
	var r *record
	var c Collection
	var e error
	switch op.Op {
	case "create", "insert":
		if p == "" && op.Parent != "" {
			par, e := i.require(op.Parent)
			if e != nil {
				return e
			}
			p = par.file
		}
		if !validPath(p) || len(i.cfg.collections(p)) == 0 || p == configName {
			return fmt.Errorf("unmanaged or unsafe path %q", p)
		}
		if op.Collection != "" {
			c, exists := i.cfg.Collections[op.Collection]
			if !exists || !glob(c.Files, p) || !matches(op.Value, c.Match) {
				return fmt.Errorf("no matching collection %q", op.Collection)
			}
		}
		if op.Value == nil {
			return errors.New("value required")
		}
		if i.bad[p] {
			return fmt.Errorf("repair %s before editing", p)
		}
	case "update", "pin", "move", "delete":
		r, e = i.require(op.ID)
		if e != nil {
			return e
		}
		if p != "" && p != r.file {
			return ErrConflict
		}
		p = r.file
		c = i.cfg.Collections[r.col]
		if op.Collection != "" && op.Collection != r.col {
			return ErrConflict
		}
	default:
		return fmt.Errorf("unknown operation %q", op.Op)
	}
	// Even a new process that just opened the latest disk state must check
	// the caller's *original* read. Earlier edits in this batch never change
	// the revision we expect. New files have no previous bytes to protect.
	if _, existed := base[p]; existed && op.IfMatch == "" {
		return fmt.Errorf("%w: %s requires ifMatch from the original read of %s", ErrConflict, op.Op, p)
	}
	if op.IfMatch != "" && op.IfMatch != base.revision(p) {
		return fmt.Errorf("%w: %s", ErrConflict, p)
	}
	b := next[p]
	switch op.Op {
	case "create":
		if _, ok := next[p]; ok {
			return fmt.Errorf("%w: file %s exists", ErrConflict, p)
		}
		col := i.cfg.Collections[i.cfg.collections(p)[0]]
		if col.Format == "markdown" {
			b, e = markdown(op.Value)
		} else {
			b = pretty(op.Value)
		}
	case "insert":
		b, e = insert(i, p, op)
	case "update", "pin":
		if op.Op == "pin" {
			refs, e := pin(i, base, next, r, op)
			if e != nil {
				return e
			}
			op.Set = Doc{c.RefsField: refs}
		}
		b, e = update(b, r, i.cfg, op)
	case "move", "delete":
		if len(r.loc) == 0 {
			if op.Op == "move" {
				return errors.New("a root object has no sibling array")
			}
			delete(next, p)
			return nil
		}
		b, e = moveOrDelete(i, r, op)
	}
	if e != nil {
		return e
	}
	next[p] = b
	return nil
}

func update(b []byte, r *record, cfg Config, op Op) ([]byte, error) {
	c := cfg.Collections[r.col]
	fields := append(keys(op.Set), op.Unset...)
	slices.Sort(fields)
	if len(fields) == 0 {
		return nil, errors.New("update needs $set or $unset")
	}
	var outer []byte
	var start, end int
	if c.Format == "markdown" {
		b = encoded(r.data)
	} else if len(r.loc) > 0 {
		var err error
		start, end, err = recordSpan(b, r.loc)
		if err != nil {
			return nil, err
		}
		outer, b = b, b[start:end]
	}
	var children [][]string
	for _, name := range cfg.collections(r.file) {
		path, _ := selector(cfg.Collections[name].Path)
		if sub := childField(r.loc, path); len(sub) > 0 {
			children = append(children, sub)
		}
	}
	for j, key := range fields {
		parts := strings.Split(key, ".")
		for _, s := range parts {
			if !validField(s) {
				return nil, fmt.Errorf("invalid field %q", key)
			}
		}
		// A sibling like "a-" can sort between "a" and "a.b".
		idx, _ := slices.BinarySearch(fields, key+".")
		if j > 0 && fields[j-1] == key || idx < len(fields) && strings.HasPrefix(fields[idx], key+".") {
			return nil, fmt.Errorf("overlapping patch %q", key)
		}
		top := parts[0]
		if top == c.IDField || slices.Contains(c.Inherit, top) || top == c.ParentField {
			return nil, fmt.Errorf("protected field %q", key)
		}
		if _, matchField := c.Match[top]; matchField {
			return nil, fmt.Errorf("cannot change collection discriminator %q", key)
		}
		for _, child := range children {
			n := min(len(parts), len(child))
			if slices.Equal(parts[:n], child[:n]) {
				return nil, fmt.Errorf("%q overlaps a mapped child collection; edit children by ID", key)
			}
		}
		n, e := parse(b, true)
		if e != nil {
			return nil, e
		}
		if data, ok := n.v.(Doc); !ok || str(data[c.IDField]) != r.id {
			return nil, ErrConflict
		}
		v, set := op.Set[key]
		b, e = n.patch(b, parts, v, !set)
		if e != nil {
			return nil, e
		}
	}
	if c.Format == "markdown" {
		n, e := parse(b, false)
		if e != nil {
			return nil, e
		}
		return markdown(n.v.(Doc))
	}
	if outer != nil {
		return splice(outer, start, end, b), nil
	}
	return b, nil
}

// PinOp binds a pin to the exact reader used to inspect the source and
// its targets. Carry the returned Op across calls, including after reopening.
func (r *Reader) PinOp(id, target, kind string) (Op, error) {
	src, err := r.object(id)
	if err != nil {
		return Op{}, err
	}
	op := Op{Op: "pin", ID: id, Target: target, Kind: kind, IfMatch: r.i.revision(src.file)}
	revisions := make(map[string]string)
	for _, l := range r.i.out[id] {
		if target != "" && l.To != target || kind != "" && l.Kind != kind {
			continue
		}
		if _, ok := r.link(l); !ok {
			return Op{}, ErrNotFound
		}
		t, err := r.object(l.To)
		if err != nil {
			return Op{}, err
		}
		revisions[t.id] = r.i.revision(t.file)
	}
	if len(revisions) == 0 {
		return Op{}, ErrNotFound
	}
	if target != "" {
		op.TargetIfMatch = revisions[target]
	} else {
		op.TargetRevisions = revisions
	}
	return op, nil
}

func pin(i *index, base, next files, r *record, op Op) ([]any, error) {
	if op.IfMatch == "" || (op.TargetIfMatch == "" && len(op.TargetRevisions) == 0) {
		return nil, fmt.Errorf("%w: pin requires ifMatch and targetIfMatch (or targetRevisions) from the original reads", ErrConflict)
	}
	if op.TargetIfMatch != "" && (op.Target == "" || op.TargetRevisions != nil) {
		return nil, errors.New("targetIfMatch requires one explicit target and excludes targetRevisions")
	}
	target, kind := op.Target, op.Kind
	seen := map[string]bool{}
	field := i.cfg.Collections[r.col].RefsField
	a, ok := clone(r.data[field]).([]any)
	if !ok {
		return nil, errors.New("object has no references")
	}
	count := 0
	for j, l := range r.links {
		if target != "" && l.To != target || kind != "" && kind != l.Kind {
			continue
		}
		t, e := i.require(l.To)
		if e != nil {
			return nil, fmt.Errorf("%w: target %s unavailable: %v", ErrConflict, l.To, e)
		}
		expected := op.TargetIfMatch
		if op.TargetRevisions != nil {
			expected = op.TargetRevisions[l.To]
		}
		if expected == "" || expected != base.revision(t.file) {
			return nil, fmt.Errorf("%w: pin target %s changed or has no revision", ErrConflict, l.To)
		}
		seen[l.To] = true
		if i.cfg.Collections[t.col].Scope != i.cfg.Collections[r.col].Scope && i.cfg.Collections[r.col].Scope == "public" && !i.cfg.Collections[t.col].ExposeOnRef {
			return nil, errors.New("cannot pin restricted content into a public object")
		}
		b := pretty(i.capture(t))
		hash := digest(b)
		path := snapshotDir + hash + ".json"
		if existing, ok := next[path]; ok && !bytes.Equal(existing, b) {
			return nil, fmt.Errorf("%w: modified evidence %s", ErrConflict, path)
		}
		next[path] = b
		a[j].(Doc)["basis"] = hash
		count++
	}
	if count == 0 || op.TargetRevisions != nil && len(seen) != len(op.TargetRevisions) {
		return nil, fmt.Errorf("%w: pin targets no longer match the supplied revisions", ErrConflict)
	}
	return a, nil
}
func arrayPath(i *index, p string, op Op) ([]string, error) {
	c, ok := i.cfg.Collections[op.Collection]
	if !ok || !glob(c.Files, p) || !matches(op.Value, c.Match) {
		return nil, errors.New("insert needs a matching collection, path/parent and value")
	}
	parts, _ := selector(c.Path)
	if len(parts) == 0 || parts[len(parts)-1] != "[*]" {
		return nil, errors.New("insert requires an array collection")
	}
	a := slices.Clone(parts[:len(parts)-1])
	if op.Parent != "" {
		parent, e := i.require(op.Parent)
		if e != nil {
			return nil, e
		}
		if parent.file != p || len(parent.loc) > len(a) {
			return nil, errors.New("inconsistent parent path")
		}
		for j, s := range parent.loc {
			if a[j] != "[*]" && a[j] != s {
				return nil, errors.New("inconsistent parent")
			}
			a[j] = s
		}
	}
	if slices.Contains(a, "[*]") {
		return nil, errors.New("specify the immediate parent ID")
	}
	return a, nil
}

func (r *record) inArray(p string, a []string) bool {
	return r != nil && r.file == p && len(r.loc) == len(a)+1 && slices.Equal(r.loc[:len(a)], a)
}

func insert(i *index, p string, op Op) ([]byte, error) {
	a, err := arrayPath(i, p, op)
	if err != nil {
		return nil, err
	}
	var before *record
	if op.Before != "" {
		before, err = i.require(op.Before)
		if err != nil {
			return nil, err
		}
		if before.col != op.Collection || !before.inArray(p, a) {
			return nil, errors.New("before must identify a member of this array")
		}
	}
	return insertValue(i.files[p], a, op.Value, before)
}

func insertValue(raw []byte, a []string, value Doc, before *record) ([]byte, error) {
	root, e := parse(raw, true)
	if e != nil {
		return nil, e
	}
	array := root.get(a)
	if array == nil {
		if before != nil {
			return nil, ErrNotFound
		}
		return patch(raw, a, []any{value}, false)
	}
	if _, ok := array.v.([]any); !ok {
		return nil, errors.New("invalid array collection")
	}
	j := len(array.members)
	if before != nil {
		j = before.order
	}
	return array.insertRaw(raw, j, encoded(value)), nil
}
func moveOrDelete(i *index, r *record, op Op) ([]byte, error) {
	b := i.files[r.file]
	root, e := parse(b, true)
	if e != nil {
		return nil, e
	}
	a := r.loc[:len(r.loc)-1]
	arr := root.get(a)
	if arr == nil {
		return nil, ErrNotFound
	}
	if _, ok := arr.v.([]any); !ok {
		return nil, errors.New("expected an array item")
	}
	pos, e := strconv.Atoi(r.loc[len(a)])
	if e != nil || pos < 0 || pos >= len(arr.members) {
		return nil, ErrNotFound
	}
	if op.Op == "delete" {
		return arr.remove(b, pos), nil
	}
	to := len(arr.members)
	if op.Before != "" {
		peer, e := i.require(op.Before)
		if e != nil {
			return nil, e
		}
		if peer.col != r.col || !peer.inArray(r.file, a) {
			return nil, errors.New("move only supports array siblings")
		}
		to = peer.order
	}
	if to > pos {
		to--
	}
	if to == pos {
		return b, nil
	}
	// Permute existing byte spans while retaining all separators and indentation.
	src := slices.Clone(arr.members)
	entry := src[pos]
	src = slices.Delete(src, pos, pos+1)
	src = slices.Insert(src, to, entry)
	out := make([]byte, 0, len(b))
	last := 0
	for j, m := range arr.members {
		n := src[j].n
		out = append(out, b[last:m.n.start]...)
		out = append(out, b[n.start:n.end]...)
		last = m.n.end
	}
	return append(out, b[last:]...), nil
}
