package docdb

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
)

type Reader struct {
	model   *readProjection
	i       *index
	err     error
	all     bool
	allowed map[string]bool
	// exposed holds restricted records made visible by an explicit
	// reference from a record this reader can already see
	// (Collection.ExposeOnRef). Direct references only: an exposed
	// record does not expose its own restricted targets.
	exposed      map[string]bool
	exposedFiles map[string]bool
	// An exposed target grants no authority over other pins to that target.
	// Link values are immutable and include source, target, kind and digest.
	approved   map[Link]bool
	catalogs   sync.Map // collection -> immutable fieldCatalog for this scoped view
	once       sync.Once
	stamp      string
	incomplete bool
}

func (d *DB) Reader(scopes ...string) *Reader {
	i, e := d.snapshot()
	return reader(i, e, false, scopes)
}

// Admin is intended for the trusted project owner, never for a public caller.
func (d *DB) Admin() *Reader { i, e := d.snapshot(); return reader(i, e, true, nil) }
func reader(i *index, e error, all bool, scopes []string) *Reader {
	return approvedReader(i, e, all, scopes, nil)
}

// ReaderWithApprovedRefs only exposes targets of valid pins from host-approved
// sources. An unconfirmed working file cannot publish private objects.
func (v *Worktree) ReaderWithApprovedRefs(approve func(sourcePath string, link Link) bool, scopes ...string) *Reader {
	return approvedReader(v.i, nil, false, scopes, approve)
}
func approvedReader(i *index, e error, all bool, scopes []string, approve func(string, Link) bool) *Reader {
	r := &Reader{i: i, err: e, all: all, allowed: map[string]bool{}}
	if len(scopes) == 0 {
		scopes = []string{"public"}
	}
	for _, s := range scopes {
		if s != "" {
			r.allowed[s] = true
		}
	}
	if e == nil && !all && approve != nil {
		for _, x := range i.list {
			if !r.allowed[i.cfg.Collections[x.col].Scope] {
				continue
			}
			for _, l := range i.out[x.id] {
				if t := i.objects[l.To]; t != nil && i.cfg.Collections[t.col].ExposeOnRef && !r.allowed[i.cfg.Collections[t.col].Scope] {
					meta, ok := i.snapshots[l.Basis]
					if !ok || meta.Target != t.id || meta.Collection != t.col || meta.Scope != i.cfg.Collections[t.col].Scope || !approve(x.file, l) {
						continue
					}
					if r.exposed == nil {
						r.exposed = map[string]bool{}
						r.exposedFiles = map[string]bool{}
						r.approved = map[Link]bool{}
					}
					r.exposed[t.id] = true
					r.exposedFiles[t.file] = true
					r.approved[l] = true
				}
			}
		}
	}
	if e == nil {
		for _, d := range i.diagnostics {
			if d.Code == "unstable_id" {
				continue
			}
			if all || i.parsed[d.Path] != nil && (r.allowed[i.parsed[d.Path].scope] || r.exposedFiles[d.Path]) {
				r.incomplete = true
				break
			}
		}
	}
	return r
}
func (r *Reader) visible(x *record) bool {
	return x != nil && (r.all || r.allowed[r.i.cfg.Collections[x.col].Scope] || r.exposed[x.id])
}
func (r *Reader) object(id string) (*record, error) {
	if r.err != nil {
		return nil, r.err
	}
	x := r.i.objects[id]
	if !r.visible(x) {
		return nil, ErrNotFound
	}
	return x, nil
}
func (r *Reader) token() string {
	r.once.Do(func() {
		// A host can reconstruct an older commit while retaining newer
		// ledger files and unattached evidence. Only records and links
		// in that view can affect a projected reader's pages.
		if r.all && r.model == nil {
			r.stamp = "admin:" + r.i.fingerprint
			return
		}
		h := sha256.New()
		if r.all {
			h.Write([]byte("admin:"))
		}
		h.Write(encoded(keys(r.allowed)))
		h.Write(encoded(r.i.cfg.Synonyms))
		for _, name := range keys(r.i.cfg.Collections) {
			c := r.i.cfg.Collections[name]
			if r.all || r.allowed[c.Scope] {
				h.Write(encoded(c))
			}
		}
		// Hidden files and their counts do not influence a public page cursor.
		for _, p := range keys(r.i.parsed) {
			if r.all || r.allowed[r.i.parsed[p].scope] || r.exposedFiles[p] {
				h.Write(encoded(p))
				h.Write([]byte(r.i.revision(p)))
			}
		}
		for _, x := range r.i.list {
			if r.visible(x) {
				h.Write(encoded([]string{x.id, x.col, x.parent}))
				for _, l := range r.i.out[x.id] {
					if edge, ok := r.link(l); ok {
						h.Write(encoded(edge))
					}
				}
			}
		}
		r.stamp = hex.EncodeToString(h.Sum(nil))
	})
	return r.stamp
}
func (r *Reader) link(l Link) (Link, bool) {
	if r.all {
		return l, true
	}
	if !r.visible(r.i.objects[l.From]) || !r.visible(r.i.objects[l.To]) {
		return Link{}, false
	}
	if r.exposed[l.To] && !r.approved[l] {
		return Link{}, false
	}
	if v, ok := r.i.snapshots[l.Basis]; ok && !r.allowed[v.Scope] && !r.approved[l] {
		l.Basis = ""
		l.Status = "untracked"
	}
	return l, true
}
func (r *Reader) fields(x *record) Doc {
	c := r.i.cfg.Collections[x.col]
	if r.all {
		return x.flat
	}
	hide := c.ParentField != "" && !r.visible(r.i.objects[x.parent])
	if !hide {
		for _, l := range r.i.out[x.id] {
			if v, ok := r.link(l); !ok || v.Basis != l.Basis {
				hide = true
				break
			}
		}
	}
	if !hide {
		return x.flat
	}
	d := maps.Clone(x.flat)
	if !r.all {
		if c.ParentField != "" && !r.visible(r.i.objects[x.parent]) {
			delete(d, c.ParentField)
		}
		if vals, ok := refsArray(d[c.RefsField]); ok {
			safe := []any{}
			for j, v := range vals {
				if l, yes := r.link(r.i.out[x.id][j]); yes {
					if l.Basis == "" {
						ref := maps.Clone(v.(Doc))
						delete(ref, "basis")
						v = ref
					}
					safe = append(safe, v)
				}
			}
			d[c.RefsField] = safe
		}
	}
	return d
}
func (r *Reader) changed(x *record) bool {
	for _, l := range r.i.out[x.id] {
		if v, ok := r.link(l); ok && v.Status == "changed" {
			return true
		}
	}
	return false
}
func (r *Reader) meta(x *record) Doc {
	m := Doc{"id": x.id, "collection": x.col, "path": x.file, "pointer": pointer(x.loc)}
	if k := str(x.data["key"]); k != "" && r.i.cfg.Collections[x.col].ParentField != "key" {
		m["key"] = short(k, 80)
	}
	if x.parent != "" && (r.all || r.visible(r.i.objects[x.parent])) {
		m["parent"] = x.parent
	}
	return m
}
func (r *Reader) Get(id string) (Doc, error) {
	x, e := r.object(id)
	if e != nil {
		return nil, e
	}
	m := r.meta(x)
	m["revision"] = r.i.revision(x.file)
	m["data"] = clone(r.fields(x))
	refs := []Link{}
	for _, l := range r.i.out[id] {
		if v, ok := r.link(l); ok {
			refs = append(refs, v)
		}
	}
	if len(refs) > 0 {
		m["references"] = refs
	}
	return m, nil
}

// Basis reads the pinned material for one outgoing edge. A non-admin reader
// also needs permission on the current target and on the archived material.
func (r *Reader) Basis(from, to, kind string) (Doc, error) {
	if _, e := r.object(from); e != nil {
		return nil, e
	}
	var selected *Link
	for _, l := range r.i.out[from] {
		if l.To == to && (kind == "" || l.Kind == kind) {
			if v, ok := r.link(l); ok {
				if selected != nil {
					return nil, errors.New("ambiguous reference; specify a unique kind")
				}
				selected = &v
			}
		}
	}
	if selected == nil || selected.Basis == "" {
		return nil, ErrNotFound
	}
	v, ok := r.i.evidence(selected.Basis)
	if !ok || v.Target != to {
		return nil, ErrNotFound
	}
	data := v.Data
	if !r.all {
		col, ok := r.i.cfg.Collections[v.Collection]
		if !ok || (!r.allowed[col.Scope] || !r.allowed[v.Scope]) && !r.approved[*selected] {
			return nil, ErrNotFound
		}
		delete(data, col.RefsField)
		if col.ParentField != "" {
			delete(data, col.ParentField)
		}
	}
	return Doc{"reference": *selected, "data": data}, nil
}

type Query struct {
	MaxBytes   int      `json:"maxBytes,omitempty"`
	Collection string   `json:"collection,omitempty"`
	Parent     string   `json:"parent,omitempty"`
	Path       string   `json:"path,omitempty"`
	Filter     Doc      `json:"filter,omitempty"`
	Search     any      `json:"$search,omitempty"`
	Text       string   `json:"text,omitempty"`
	Fields     []string `json:"fields,omitempty"`
	Sort       []string `json:"sort,omitempty"`
	Limit      int      `json:"limit,omitempty"`
	Cursor     string   `json:"cursor,omitempty"`
	CountOnly  bool     `json:"countOnly,omitempty"`
}
type Page struct {
	Total      int    `json:"total"`
	Items      []Doc  `json:"items"`
	HasMore    bool   `json:"hasMore"`
	Next       string `json:"next,omitempty"`
	Incomplete bool   `json:"incomplete,omitempty"`
}

// readPage materializes projections for at most one page. A budget stop
// advances to the first omitted row rather than skipping to the row limit.
func (r *Reader) readPage(total int, opts PageOptions, spec any, row func(int) Doc) (Page, error) {
	return r.mappedPage(total, opts, spec, row, nil)
}

type projection func(Doc) (Doc, error)

func (r *Reader) mappedPage(total int, opts PageOptions, spec any, row func(int) Doc, mapper projection) (Page, error) {
	limit, budget, err := opts.bounds(20)
	if err != nil {
		return Page{}, err
	}
	token := func(n int) string { return strconv.Itoa(n) + "." + digest(encoded([]any{spec, r.token(), n})) }
	lo, err := pageStart(opts.Cursor, total, token)
	if err != nil {
		return Page{}, err
	}
	items := []Doc{}
	used := 0
	for j := lo; j < min(lo+limit, total); j++ {
		item := row(j)
		if mapper != nil {
			item, err = mapper(item)
			if err != nil {
				return Page{}, err
			}
			if item == nil {
				return Page{}, errors.New("projection returned nil")
			}
			raw, e := json.Marshal(item)
			if e != nil {
				return Page{}, e
			}
			item = nil
			if e = Decode(raw, &item); e != nil {
				return Page{}, e
			}
		}
		used += len(encoded(item)) + 1
		if used > budget && len(items) > 0 {
			break
		}
		if used > budget {
			return Page{}, ErrPageTooSmall
		}
		items = append(items, item)
	}
	at := func(end int) Page {
		p := Page{Total: total, Items: items[:end-lo], HasMore: end < total, Incomplete: r.incomplete}
		if p.HasMore {
			p.Next = token(end)
		}
		return p
	}
	stop, err := fitEnd(lo, lo+len(items), budget, func(n int) any { return at(n) })
	if err != nil {
		return Page{}, err
	}
	return at(stop), nil
}

type result struct {
	x     *record
	d     Doc
	h     hit
	order []any
}

// Postings belong to one immutable view. Build them on demand and leave
// i.list in its original order for other readers and scoped cursor hashes.
type findIndex struct {
	once                     sync.Once
	all                      []*record
	collection, parent, path map[string][]*record
	keyOnce                  sync.Once
	key                      map[string][]*record
}

// String equality also matches elements of nested arrays. A repeated key
// within one record must not duplicate that record in results or counts.
func (f *findIndex) addKey(x *record, v any) {
	switch v := v.(type) {
	case string:
		a := f.key[v]
		if len(a) == 0 || a[len(a)-1] != x {
			f.key[v] = append(a, x)
		}
	case []any:
		for _, item := range v {
			f.addKey(x, item)
		}
	}
}

func (i *index) candidates(q Query, ordered bool) []*record {
	f := &i.find
	best := i.list
	v := q.Filter["key"]
	if ops, ok := v.(Doc); ok {
		v = ops["$eq"]
	}
	if key, ok := v.(string); ok {
		f.keyOnce.Do(func() {
			f.key = make(map[string][]*record)
			for _, x := range i.list {
				f.addKey(x, x.flat["key"])
			}
		})
		best = f.key[key]
		if len(best) <= 1 {
			return best
		}
	}
	// Full scans such as counting changed references need no auxiliary
	// index. Filters and custom ranking sort their own results below.
	if !ordered && q.Collection == "" && q.Path == "" && q.Parent == "" {
		return best
	}
	f.once.Do(func() {
		f.all = slices.Clone(i.list)
		slices.SortFunc(f.all, func(a, b *record) int { return strings.Compare(a.id, b.id) })
		f.collection = make(map[string][]*record)
		f.parent = make(map[string][]*record)
		f.path = make(map[string][]*record)
		for _, x := range f.all {
			f.collection[x.col] = append(f.collection[x.col], x)
			f.path[x.file] = append(f.path[x.file], x)
			if x.parent != "" {
				f.parent[x.parent] = append(f.parent[x.parent], x)
			}
		}
	})
	if ordered {
		best = f.all
	}
	narrow := func(rows []*record) {
		if len(rows) < len(best) {
			best = rows
		}
	}
	if q.Collection != "" {
		narrow(f.collection[q.Collection])
	}
	if q.Parent != "" {
		narrow(f.parent[q.Parent])
	}
	if q.Path != "" {
		narrow(f.path[q.Path])
	}
	return best
}

func (r *Reader) Find(q Query) (Page, error) { return r.find(q, "", nil) }

// FindMapped applies a one-to-one projection before measuring the final JSON page.
// Include all visible external dependencies in projectionKey.
func (r *Reader) FindMapped(q Query, projectionKey string, project func(Doc) (Doc, error)) (Page, error) {
	if projectionKey == "" || project == nil {
		return Page{}, errors.New("projection key and callback required")
	}
	return r.find(q, projectionKey, project)
}
func (r *Reader) find(q Query, key string, mapper projection) (Page, error) {
	if r.err != nil {
		return Page{}, r.err
	}
	// Normalize Go numeric and list types exactly as for JSON clients.
	b, e := json.Marshal(q)
	if e != nil {
		return Page{}, e
	}
	q = Query{}
	if e = Decode(b, &q); e != nil {
		return Page{}, e
	}
	if _, _, err := (PageOptions{Limit: q.Limit, MaxBytes: q.MaxBytes}).bounds(20); err != nil {
		return Page{}, err
	}
	if q.CountOnly && q.Cursor != "" {
		return Page{}, ErrInvalidCursor
	}
	if q.Text != "" {
		if q.Search != nil {
			return Page{}, errors.New("use text or $search, not both")
		}
		q.Search = q.Text
	}
	for _, k := range q.Sort {
		if strings.TrimPrefix(k, "-") == "" {
			return Page{}, errors.New("invalid sort key")
		}
	}
	if len(q.Sort) > 12 || len(q.Fields) > 100 {
		return Page{}, errors.New("too many sort or projection fields")
	}
	filter, e := compileFilter(q.Filter)
	if e != nil {
		return Page{}, e
	}
	search, e := compileSearch(q.Search, r.i.cfg)
	if e != nil {
		return Page{}, e
	}
	needsChange := bytes.Contains(b, []byte("$refsChanged"))
	var rows []result
	plain := len(q.Sort) == 0 && search == nil && len(q.Filter) == 0
	candidates := r.i.candidates(q, plain && !q.CountOnly)
	var selected []*record
	total := 0
	// The shortest posting is only a candidate set. Recheck every constraint,
	// including visibility and redacted fields, before counting a row.
	for j, x := range candidates {
		if !r.visible(x) || q.Collection != "" && q.Collection != x.col || q.Path != "" && x.file != q.Path || q.Parent != "" && (x.parent != q.Parent || !r.visible(r.i.objects[x.parent])) {
			continue
		}
		if plain {
			total++
			if !q.CountOnly {
				// Share the sorted prefix until the first gap. Clip to keep
				// subsequent appends from overwriting a shared posting.
				if total == j+1 {
					selected = slices.Clip(candidates[:total])
				} else {
					selected = append(selected, x)
				}
			}
			continue
		}
		var d Doc
		var h hit
		if len(q.Filter) > 0 {
			d = r.fields(x)
			var ok bool
			h, ok = filter(candidate{d, needsChange && r.changed(x)})
			if !ok {
				continue
			}
		}
		if search != nil {
			m, yes := search.match(x.text)
			if !yes {
				continue
			}
			h = m
		}
		total++
		if q.CountOnly {
			continue
		}
		if d == nil && (len(q.Fields) > 0 || len(q.Sort) > 0) {
			d = r.fields(x)
		}
		res := result{x: x, d: d, h: h}
		for _, k := range q.Sort {
			v, _ := project(d, strings.TrimPrefix(k, "-"))
			res.order = append(res.order, v)
		}
		rows = append(rows, res)
	}
	if q.CountOnly {
		return Page{Items: []Doc{}, Total: total, Incomplete: r.incomplete}, nil
	}
	slices.SortFunc(rows, func(a, b result) int {
		for j, k := range q.Sort {
			l, rr := a.order[j], b.order[j]
			diff, ok := compare(l, rr)
			if !ok {
				diff = strings.Compare(fmt.Sprintf("%T:%s", l, encoded(l)), fmt.Sprintf("%T:%s", rr, encoded(rr)))
			}
			if diff != 0 {
				if strings.HasPrefix(k, "-") {
					return -diff
				}
				return diff
			}
		}
		if len(q.Sort) == 0 && a.h.cost != b.h.cost {
			return a.h.cost - b.h.cost
		}
		if len(q.Sort) == 0 && a.h.phonetic != b.h.phonetic {
			if a.h.phonetic {
				return -1
			}
			return 1
		}
		return strings.Compare(a.x.id, b.x.id)
	})
	cursor := q.Cursor
	q.Cursor = ""
	var spec any = q
	if mapper != nil {
		spec = []any{"mapped", q, key}
	}
	return r.mappedPage(total, PageOptions{q.Limit, cursor, q.MaxBytes}, spec, func(j int) Doc {
		var x result
		if plain {
			x.x = selected[j]
			if len(q.Fields) > 0 {
				x.d = r.fields(x.x)
			}
		} else {
			x = rows[j]
		}
		var m Doc
		if len(q.Fields) > 0 {
			m = Doc{"id": x.x.id}
			for _, k := range q.Fields {
				if k == "id" {
					continue
				}
				if v, ok := project(x.d, k); ok {
					m[k] = clone(v)
				}
			}
		} else {
			m = r.meta(x.x)
			x.h.annotate(m)
		}
		return m
	}, mapper)
}

type RefQuery struct {
	MaxBytes  int      `json:"maxBytes,omitempty"`
	Direction string   `json:"direction,omitempty"`
	Depth     int      `json:"depth,omitempty"`
	Kinds     []string `json:"kinds,omitempty"`
	Cursor    string   `json:"cursor,omitempty"`
	Limit     int      `json:"limit,omitempty"`
}

func (r *Reader) Refs(id string, q RefQuery) (Page, error) {
	if _, e := r.object(id); e != nil {
		return Page{}, e
	}
	if q.Depth == 0 {
		q.Depth = 1
	}
	if q.Depth < 1 || q.Depth > 32 {
		return Page{}, errors.New("depth must be 1–32")
	}
	if q.Direction == "" {
		q.Direction = "incoming"
	}
	if q.Direction != "incoming" && q.Direction != "outgoing" {
		return Page{}, errors.New("direction must be incoming or outgoing")
	}
	if _, _, err := (PageOptions{Limit: q.Limit, MaxBytes: q.MaxBytes}).bounds(20); err != nil {
		return Page{}, err
	}
	total, row := r.refRows(id, q, false)
	cursor := q.Cursor
	q.Cursor = ""
	return r.readPage(total, PageOptions{q.Limit, cursor, q.MaxBytes}, []any{id, q}, row)
}

func (r *Reader) refRows(id string, q RefQuery, lexical bool) (int, func(int) Doc) {
	// Keep only each node's first predecessor. A wide graph can have many
	// thousands of shared prefixes, even when a page only needs ten paths.
	type step struct {
		id            string
		parent, depth int
		edge          *Link
	}
	queue := []step{{id: id}}
	seen := map[string]bool{id: true}
	out := q.Direction == "outgoing"
	var ordered []*Link
	for j := 0; j < len(queue); j++ {
		cur := queue[j]
		if cur.depth >= q.Depth {
			break // breadth-first order
		}
		incoming := r.i.in[cur.id]
		outgoing := r.i.out[cur.id]
		size := len(incoming)
		if out {
			size = len(outgoing)
		}
		edgeAt := func(k int) *Link {
			if out {
				return &outgoing[k]
			}
			return incoming[k]
		}
		// Ordered parents and ordered edges give the first shortest path
		// in (from, kind, to) order. Never reorder the shared index or
		// change the native Refs command's original traversal order.
		if lexical && size > 1 {
			ordered = ordered[:0]
			for k := 0; k < size; k++ {
				ordered = append(ordered, edgeAt(k))
			}
			slices.SortFunc(ordered, func(a, b *Link) int {
				if a.From != b.From {
					return strings.Compare(a.From, b.From)
				}
				if a.Kind != b.Kind {
					return strings.Compare(a.Kind, b.Kind)
				}
				return strings.Compare(a.To, b.To)
			})
			edgeAt = func(k int) *Link { return ordered[k] }
		}
		for k := 0; k < size; k++ {
			edge := edgeAt(k)
			next := edge.From
			if out {
				next = edge.To
			}
			if seen[next] || len(q.Kinds) > 0 && !slices.Contains(q.Kinds, edge.Kind) {
				continue
			}
			if _, ok := r.link(*edge); !ok {
				continue
			}
			seen[next] = true
			queue = append(queue, step{id: next, parent: j, depth: cur.depth + 1, edge: edge})
		}
	}
	return len(queue) - 1, func(j int) Doc {
		s := queue[j+1]
		m := Doc{"id": s.id}
		if x := r.i.objects[s.id]; x != nil {
			m = r.meta(x)
		}
		via := make([]Link, s.depth)
		for k := s; k.depth > 0; k = queue[k.parent] {
			// Apply the same scope redactions used during traversal.
			via[k.depth-1], _ = r.link(*k.edge)
		}
		m["depth"] = s.depth
		m["via"] = via
		m["status"] = via[len(via)-1].Status
		return m
	}
}

type ContextOptions struct {
	PageOptions
	Radius int      `json:"radius"`
	Fields []string `json:"fields,omitempty"`
}

func (r *Reader) Context(id string, radius int, fields ...string) (Page, error) {
	return r.ContextPage(id, ContextOptions{Radius: radius, Fields: fields})
}
func (r *Reader) ContextPage(id string, o ContextOptions) (Page, error) {
	radius, fields := o.Radius, o.Fields
	if len(fields) > 100 {
		return Page{}, errors.New("too many context fields")
	}
	x, e := r.object(id)
	if e != nil {
		return Page{}, e
	}
	if radius < 0 || radius > 50 {
		return Page{}, errors.New("radius must be 0–50")
	}
	window, center, err := r.neighbors(x, radius, radius, false)
	if err != nil {
		return Page{}, err
	}
	opts := o.PageOptions
	o.Cursor = ""
	return r.readPage(len(window), opts, []any{"context", id, o}, func(n int) Doc {
		y := window[n]
		m := r.meta(y)
		m["offset"] = n - center
		if len(fields) == 0 {
			for _, l := range y.text {
				if l.s != "" {
					m["excerpt"] = short(l.s, 100)
					m["field"] = l.path
					break
				}
			}
		} else {
			data := Doc{}
			visible := r.fields(y)
			for _, k := range fields {
				if v, ok := project(visible, k); ok {
					data[k] = clone(v)
				}
			}
			m["data"] = data
		}
		return m
	})
}

func (r *Reader) neighbors(x *record, before, after int, sameFile bool) ([]*record, int, error) {
	group := r.i.groups[x.group()]
	if r.model != nil && x.parent != "" && r.visible(r.i.objects[x.parent]) {
		group = r.model.groups[x.group()]
	}
	pos := slices.Index(group, x)
	if pos < 0 {
		return nil, 0, ErrNotFound
	}
	// Count only visible neighbors. The result is bounded by the radius,
	// even for a root collection with tens of thousands of siblings.
	window := make([]*record, 0, min(len(group), before+after+1))
	for j := pos - 1; j >= 0 && len(window) < before; j-- {
		if (!sameFile || x.parent != "" || group[j].file == x.file) && r.visible(group[j]) {
			window = append(window, group[j])
		}
	}
	slices.Reverse(window)
	center := len(window)
	window = append(window, x)
	for j := pos + 1; j < len(group) && len(window) <= center+after; j++ {
		if (!sameFile || x.parent != "" || group[j].file == x.file) && r.visible(group[j]) {
			window = append(window, group[j])
		}
	}

	return window, center, nil
}
