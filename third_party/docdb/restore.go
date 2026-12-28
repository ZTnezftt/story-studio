package docdb

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

type RestoreRequest struct {
	Limit    int    `json:"limit,omitempty"`
	Cursor   string `json:"cursor,omitempty"`
	MaxBytes int    `json:"maxBytes,omitempty"`
	Version  string `json:"version"`
	ID       string `json:"id,omitempty"`
	Path     string `json:"path,omitempty"`
}
type RestorePlan struct {
	WarningCount int            `json:"warningCount"`
	Request      RestoreRequest `json:"request"`
	Token        string         `json:"token,omitempty"`
	Paths        []string       `json:"paths"`
	Preview      Diff           `json:"preview"`
	Warnings     []Diagnostic   `json:"warnings,omitempty"`
}

func restoreObject(old, now *index, id string, f files) error {
	src, e := old.require(id)
	if e != nil {
		return e
	}
	oldC := old.cfg.Collections[src.col]
	c, ok := now.cfg.Collections[src.col]
	if !ok || oldC.IDField != c.IDField || oldC.RefsField != c.RefsField || oldC.Format != c.Format || oldC.Scope != c.Scope || oldC.Path != c.Path {
		return errors.New("historical and current collection definitions are incompatible")
	}
	current := now.objects[id]
	if current != nil {
		if now.bad[current.file] || current.col != src.col {
			return errors.New("ambiguous or incompatible destination")
		}
		if c.Format == "markdown" {
			b, e := markdown(src.data)
			if e != nil {
				return e
			}
			f[current.file] = b
			return nil
		}
		// Restore owned fields at the current location. Leave registered descendants
		// and the current parent/order alone. File restore is explicit and separate.
		values := maps.Clone(src.data)
		if c.ParentField != "" {
			delete(values, c.ParentField)
			if parent, ok := current.data[c.ParentField]; ok {
				values[c.ParentField] = parent
			}
		}
		for key, v := range current.original {
			if !same(v, current.data[key]) {
				if _, has := current.data[key]; has {
					return errors.New("nested container mixes child collections and other fields; restore leaves or the file")
				}
				values[key] = v
			}
		}
		b := f[current.file]
		root, e := parse(b, true)
		if e != nil {
			return e
		}
		n := root.get(current.loc)
		if n == nil {
			return ErrConflict
		}
		if same(n.v, values) {
			return nil
		}
		f[current.file] = n.replace(b, values)
		return nil
	}
	for _, diag := range now.diagnostics {
		if diag.ID == id {
			return errors.New("resolve ambiguous destination before restore")
		}
	}
	if !same(src.data, src.original) {
		return errors.New("restoring this deleted container would also restore children; explicitly restore its file")
	}
	if len(src.loc) == 0 {
		if _, exists := f[src.file]; exists {
			return errors.New("destination path occupied by another object")
		}
		if !glob(c.Files, src.file) {
			return errors.New("historical path not in current collection")
		}
		f[src.file] = old.files[src.file]
		return nil
	}
	p := src.file
	if src.parent != "" {
		par, e := now.require(src.parent)
		if e != nil {
			return fmt.Errorf("missing parent: %w", e)
		}
		p = par.file
	}
	if _, ok := f[p]; !ok || now.bad[p] {
		return errors.New("destination missing or invalid; restore the file explicitly")
	}
	before := ""
	for _, peer := range old.groups[src.group()] {
		if peer.order > src.order {
			if dst := now.objects[peer.id]; dst != nil && dst.parent == src.parent && dst.file == p {
				before = peer.id
				break
			}
		}
	}
	b, e := insert(now, p, Op{Collection: src.col, Parent: src.parent, Before: before, Value: src.original})
	if e != nil {
		return e
	}
	f[p] = b
	return nil
}
func (req RestoreRequest) selection() RestoreRequest {
	req.Limit, req.Cursor, req.MaxBytes = 0, "", 0
	return req
}

func (d *DB) planLocked(req RestoreRequest) (RestorePlan, *index, error) {
	var plan RestorePlan
	if req.Version == "" || req.Version == "work" || req.Version == "empty" || (req.ID == "") == (req.Path == "") {
		return plan, nil, errors.New("specify a formal version and exactly one of id or path")
	}
	if e := d.reload(false); e != nil {
		return plan, nil, e
	}
	s, e := (repository{dir: d.dir}).state()
	if e != nil {
		return plan, nil, e
	}
	old, e := d.atSharing(s, req.Version, d.view)
	if e != nil {
		return plan, nil, e
	}
	now := d.view
	f := maps.Clone(now.files)
	if req.Path != "" {
		p := req.Path
		if !validPath(p) || p == configName || !now.cfg.managed(p) {
			return plan, nil, errors.New("unsafe or unmanaged document path")
		}
		b, ok := old.files[p]
		if !ok {
			return plan, nil, ErrNotFound
		}
		if old.bad[p] {
			return plan, nil, errors.New("historical file is invalid")
		}
		if src := old.parsed[p]; src != nil {
			for _, name := range now.cfg.collections(p) {
				if now.cfg.Collections[name].Scope != src.scope {
					return plan, nil, errors.New("scope differs between versions")
				}
			}
		}
		f[p] = b
	} else if e = restoreObject(old, now, req.ID, f); e != nil {
		return plan, nil, e
	}
	// Include missing historical evidence in the preview. Do not change a
	// referenced target, a sibling or any unrelated working file.
	for _, l := range old.out {
		for _, edge := range l {
			if req.ID != "" && edge.From != req.ID || req.Path != "" && old.objects[edge.From].file != req.Path || edge.Basis == "" {
				continue
			}
			p := snapshotDir + edge.Basis + ".json"
			if _, ok := f[p]; !ok {
				if b, ok := old.files[p]; ok {
					f[p] = b
				}
			}
		}
	}
	next, e := build(f, now)
	if e != nil {
		return plan, nil, e
	}
	if req.ID != "" {
		r := next.objects[req.ID]
		if r == nil || next.bad[r.file] {
			return plan, nil, errors.New("restored object fails the current schema or ID rules")
		}
	}
	plan.Request = req
	plan.Request.Cursor = ""
	plan.Paths = fileChanges(now.files, next.files)
	for _, p := range plan.Paths {
		if next.bad[p] {
			return plan, nil, fmt.Errorf("incompatible restored file: %s", p)
		}
	}
	for _, v := range next.diagnostics {
		if !slices.Contains(now.diagnostics, v) {
			plan.Warnings = append(plan.Warnings, v)
		}
	}
	plan.Token = digest(encoded([]any{"restore-v2", req.selection(), now.fingerprint, old.fingerprint, next.fingerprint, s.Head, s.Base, s.Branch}))
	return plan, next, nil
}

func (d *DB) PlanRestore(req RestoreRequest) (RestorePlan, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	p, next, e := d.planLocked(req)
	if e != nil {
		return RestorePlan{}, e
	}
	w := restoreWindow{plan: &p, warnings: p.Warnings, token: p.Token}
	o := DiffOptions{From: "work", To: "proposed", Limit: req.Limit, Cursor: req.Cursor, MaxBytes: req.MaxBytes}
	if _, e = comparePage(d.view, next, o, &w); e != nil {
		return RestorePlan{}, e
	}
	return p, nil
}

// RestoreFields expands the field names for one object in a proposed restore.
// It never issues an apply token or changes the plan.
func (d *DB) RestoreFields(req RestoreRequest, id string) (ListPage[string], error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	p, next, err := d.planLocked(req)
	if err != nil {
		return ListPage[string]{}, err
	}
	return fieldDetails(d.view, next, id, PageOptions{req.Limit, req.Cursor, req.MaxBytes}, p.Token)
}

func (d *DB) Restore(req RestoreRequest, token string) (Receipt, error) {
	return d.RestoreInSession("", req, token)
}

// RestoreInSession holds the project lock from session validation through completion.
func (d *DB) RestoreInSession(session string, req RestoreRequest, token string) (Receipt, error) {
	if strings.TrimSpace(token) == "" {
		return Receipt{}, errors.New("preview restore and supply its token")
	}
	w, e := d.acquireWriter(session)
	if e != nil {
		return Receipt{}, e
	}
	defer w.Close()
	d.mu.Lock()
	defer d.mu.Unlock()
	p, idx, e := d.planLocked(req)
	if e != nil {
		return Receipt{}, e
	}
	if p.Token != token {
		return Receipt{}, fmt.Errorf("%w: restore preview has expired", ErrConflict)
	}
	return d.saveLocked(idx)
}
