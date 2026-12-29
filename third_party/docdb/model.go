package docdb

import (
	"bytes"
	"fmt"
	"maps"
	"slices"
	"strconv"
)

// WithRecords constructs a detached read view over a complete set of record
// files, retaining this scan's schemas, evidence and attachments. An omitted
// record file is absent even if it exists on disk. The result cannot serve as
// a base for SaveFilesInSession.
func (v *Worktree) WithRecords(records map[string][]byte) (*Worktree, error) {
	set := v.i.fork()
	for p := range set.files {
		if len(v.i.cfg.collections(p)) != 0 {
			delete(set.files, p)
		}
	}
	for p, b := range records {
		if !v.i.cfg.writable(p) || len(v.i.cfg.collections(p)) == 0 {
			return nil, fmt.Errorf("not a record file: %q", p)
		}
		set.replace(p, bytes.Clone(b))
	}
	i, err := buildIndex(set, v.i, nil)
	if err != nil {
		return nil, err
	}
	return &Worktree{i: i}, nil
}

// ReadModel describes a trusted host's logical fields for Execute. Project
// receives a private copy of each authorized row and its 1-based sibling
// position (0 for roots). Its result must use JSON values, including
// json.Number for numbers. A different model or point in time needs a new Key.
type ReadModel struct {
	Key           string
	Schemas       map[string]Doc
	ChildrenField string
	// When set, parent queries require this declared field. It also
	// supplies the default sort for a list of direct children.
	PositionField string
	Project       func(collection string, row Doc, position int) Doc
	// PageRow and Header are applied before measuring the final JSON page.
	// PageRow must be pure. Header values override the native at label only
	// in the response. Authorization and cursor identity are unchanged.
	PageRow func(op string, row Doc) Doc
	Header  Doc
	// Prefer these top-level fields in context excerpts.
	ExcerptFields []string
}

type readProjection struct {
	header        Doc
	pageRow       func(string, Doc) Doc
	positionField string
	excerptFields []string
	key           string
	schemas       map[string]Doc
	rows          map[*record]Doc
	groups        map[string][]*record
}

// WithModel leaves the source reader, its authorization and its index intact.
// Only Execute uses logical fields. The host can still access native records
// through Get and verify the original pins through Basis.
func (r *Reader) WithModel(m ReadModel) (*Reader, error) {
	if r.err != nil {
		return nil, r.err
	}
	if m.Key == "" || m.Project == nil || r.model != nil {
		return nil, fmt.Errorf("invalid read model")
	}
	p := &readProjection{key: m.Key, schemas: map[string]Doc{}, rows: map[*record]Doc{}, groups: map[string][]*record{}}
	p.header = clone(m.Header).(Doc)
	p.pageRow = m.PageRow
	p.positionField = m.PositionField
	p.excerptFields = slices.Clone(m.ExcerptFields)
	for col, schema := range m.Schemas {
		if r.canDescribe(col) {
			p.schemas[col] = clone(schema).(Doc)
		}
	}
	// Catalogs and cursor signatures are local to the projection. Share only
	// immutable visibility decisions, never mutable cache or sync state.
	out := &Reader{i: r.i, all: r.all, allowed: r.allowed, exposed: r.exposed, exposedFiles: r.exposedFiles, approved: r.approved, incomplete: r.incomplete, model: p}
	positions := map[*record]int{}
	if m.ChildrenField != "" {
		for _, parent := range r.i.list {
			if !r.visible(parent) {
				continue
			}
			ids, _ := r.fields(parent)[m.ChildrenField].([]any)
			for _, id := range ids {
				child := r.i.objects[str(id)]
				if !r.visible(child) || child.parent != parent.id || positions[child] != 0 {
					continue
				}
				k := child.group()
				p.groups[k] = append(p.groups[k], child)
				positions[child] = len(p.groups[k])
			}
		}
	}
	for _, x := range r.i.list {
		if !r.visible(x) {
			continue
		}
		if x.parent != "" && r.visible(r.i.objects[x.parent]) && positions[x] == 0 {
			k := x.group()
			p.groups[k] = append(p.groups[k], x)
			positions[x] = len(p.groups[k])
		}
		d := m.Project(x.col, clone(r.logicalFields(x)).(Doc), positions[x])
		if str(d["id"]) != x.id {
			return nil, fmt.Errorf("read model changed identity")
		}
		p.rows[x] = d
	}
	return out, nil
}

func (r *Reader) queryText(x *record) []leaf {
	if r.model == nil {
		return x.text
	}
	return searchLeaves(&record{data: r.model.rows[x]}, r.i.cfg.Collections[x.col])
}

func (r *Reader) excerptText(x *record) []leaf {
	if r.model != nil {
		row := r.model.rows[x]
		for _, k := range r.model.excerptFields {
			if text := str(row[k]); text != "" {
				return []leaf{{path: k, s: text}}
			}
		}
	}
	return r.queryText(x)
}

func (r *Reader) envelope(at string, data any) Doc {
	d := Doc{"at": at}
	if r.model != nil {
		maps.Copy(d, clone(r.model.header).(Doc))
	}
	d["ok"], d["data"] = true, data
	return d
}

func (r *Reader) modelToken() string {
	if r.model == nil {
		return r.token()
	}
	return r.token() + ":" + strconv.Quote(r.model.key)
}
