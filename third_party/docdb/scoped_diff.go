package docdb

import (
	"errors"
	"maps"
)

// Project BEFORE comparing, counting, grouping or constructing cursors.
// This view has no raw project bytes, diagnostics from other scopes,
// attachments, schema files, archived evidence, or unresolved edges.
func (r *Reader) projection() *index {
	v := &index{files: files{}, objects: map[string]*record{}, parsed: map[string]*parsedFile{},
		groups: map[string][]*record{}, cfg: r.i.cfg, bad: map[string]bool{}, scoped: true}
	for _, path := range keys(r.i.parsed) {
		pf := r.i.parsed[path]
		if pf.scope == "" || !r.allowed[pf.scope] {
			continue
		}
		if r.i.bad[path] {
			// A broken visible document has unknown membership. Report
			// incompleteness without pretending its old contents were deleted.
			v.bad[path] = true
			continue
		}
		out := &parsedFile{scope: pf.scope}
		rows := []any{}
		for _, x := range pf.records {
			if !r.visible(x) || r.i.objects[x.id] != x {
				continue
			}
			own := maps.Clone(r.fields(x))
			for k := range own {
				if _, present := x.data[k]; !present {
					delete(own, k)
				}
			}
			refField := r.i.cfg.Collections[x.col].RefsField
			if a, ok := refsArray(own[refField]); ok && len(a) == 0 {
				delete(own, refField)
			}
			m := &record{id: x.id, col: x.col, loc: x.loc, file: x.file, order: x.order, data: own}
			if r.visible(r.i.objects[x.parent]) {
				m.parent = x.parent
			}
			v.objects[m.id] = m
			v.list = append(v.list, m)
			out.records = append(out.records, m)
			group := m.group()
			v.groups[group] = append(v.groups[group], m)
			rows = append(rows, []any{m.id, m.col, m.loc, m.parent, m.data})
		}
		if len(rows) == 0 {
			continue
		}
		v.parsed[path] = out
		// Digest only the visible logical contents. Never expose the raw
		// hash of a file that may contain filtered reference attributes.
		v.files[path] = encoded(rows)
	}
	v.fingerprint = digest(encoded([]any{"scoped-diff-1", keys(r.allowed), v.files.hash(), keys(v.bad)}))
	return v
}
func (d *DB) scopedEndpoints(o *DiffOptions, scopes []string) (*index, *index, error) {
	if o.ReviewToken != "" {
		return nil, nil, errors.New("reviewToken requires project-owner access")
	}
	a, b, err := d.endpoints(o)
	if err != nil {
		return nil, nil, err
	}
	return reader(a, nil, false, scopes).projection(), reader(b, nil, false, scopes).projection(), nil
}

// ScopedDiff compares only the records available in each endpoint's scopes.
// The host supplies the scopes. Never accept an untrusted --all flag.
func (d *DB) ScopedDiff(o DiffOptions, scopes ...string) (Diff, error) {
	a, b, e := d.scopedEndpoints(&o, scopes)
	if e != nil {
		return Diff{}, e
	}
	return compareIndexes(a, b, o)
}
func (d *DB) ScopedDiffFields(o DiffOptions, scopes ...string) (ListPage[string], error) {
	a, b, e := d.scopedEndpoints(&o, scopes)
	if e != nil {
		return ListPage[string]{}, e
	}
	return diffFieldPage(a, b, o)
}
