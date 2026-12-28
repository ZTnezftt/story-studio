package docdb

import (
	"errors"
	"maps"
	"strconv"
	"unicode/utf8"
)

type Stats struct {
	CollectionCount int            `json:"collectionCount"`
	HasMore         bool           `json:"hasMore"`
	Next            string         `json:"next,omitempty"`
	Objects         int            `json:"objects"`
	References      int            `json:"references"`
	Collections     map[string]int `json:"collections"`
	Incomplete      bool           `json:"incomplete,omitempty"`
}

func (r *Reader) fullStats() (Stats, error) {
	s := Stats{Collections: map[string]int{}, Incomplete: r.incomplete}
	if r.err != nil {
		return s, r.err
	}
	for _, x := range r.i.list {
		if !r.visible(x) {
			continue
		}
		s.Objects++
		s.Collections[x.col]++
		for _, l := range r.i.out[x.id] {
			if _, ok := r.link(l); ok {
				s.References++
			}
		}
	}
	s.CollectionCount = len(s.Collections)
	return s, nil
}

type Status struct {
	fingerprint string
	Stats
	ChangeCount     int          `json:"changeCount"`
	DiagnosticCount int          `json:"diagnosticCount"`
	Truncated       bool         `json:"truncated,omitempty"`
	Git             GitState     `json:"git"`
	Busy            bool         `json:"busy"`
	Files           int          `json:"files"`
	Snapshots       int          `json:"snapshots"`
	Changes         []string     `json:"changes"`
	Diagnostics     []Diagnostic `json:"diagnostics"`
}

// FullStatus explicitly materializes all project-owner lists. Use Reader.Stats for scoped counts.
func (d *DB) FullStatus() (Status, error) {
	r := d.Admin()
	st, e := r.fullStats()
	if e != nil {
		return Status{}, e
	}
	s := Status{fingerprint: r.i.fingerprint, Stats: st, Files: len(r.i.files), Snapshots: len(r.i.snapshots), Diagnostics: append([]Diagnostic{}, r.i.diagnostics...)}
	if s.Busy, e = isBusy(d.dir); e != nil {
		return s, e
	}
	g := repository{dir: d.dir}
	if s.Git, e = g.state(); e != nil {
		return s, e
	}
	b, e := g.atSharing(s.Git.Base, r.i.files, d.options)
	if e != nil {
		return s, e
	}
	s.Changes = append([]string{}, fileChanges(b, r.i.files)...)
	s.ChangeCount = len(s.Changes)
	s.DiagnosticCount = len(s.Diagnostics)
	return s, nil
}

type Location struct {
	Path    string `json:"path"`
	Pointer string `json:"pointer"`
	Parent  string `json:"parent,omitempty"`
}
type ObjectChange struct {
	FieldCount      int       `json:"fieldCount,omitempty"`
	FieldsTruncated bool      `json:"fieldsTruncated,omitempty"`
	ID              string    `json:"id"`
	Collection      string    `json:"collection"`
	Changes         []string  `json:"changes"`
	Fields          []string  `json:"fields,omitempty"`
	Before          *Location `json:"before,omitempty"`
	After           *Location `json:"after,omitempty"`
}
type FileChange struct {
	Path    string `json:"path"`
	Change  string `json:"change"`
	Before  string `json:"before"`
	After   string `json:"after"`
	RawOnly bool   `json:"rawOnly,omitempty"`
}

const defaultDiffLimit = DefaultPageSize

type DiffOptions struct {
	MaxBytes   int    `json:"maxBytes,omitempty"`
	From       string `json:"from,omitempty"`
	To         string `json:"to,omitempty"`
	ID         string `json:"id,omitempty"`
	Subtree    bool   `json:"subtree,omitempty"`
	Collection string `json:"collection,omitempty"`
	Path       string `json:"path,omitempty"`
	Limit      int    `json:"limit,omitempty"`
	Cursor     string `json:"cursor,omitempty"`
	// ReviewToken optionally pins a base-to-work comparison to a specific
	// review, including the first page. Repeat it with every cursor.
	ReviewToken string `json:"reviewToken,omitempty"`
}
type Diff struct {
	ConfigOnly  bool           `json:"configOnly,omitempty"`
	Scoped      bool           `json:"scoped,omitempty"`
	From        string         `json:"from"`
	To          string         `json:"to"`
	Files       []FileChange   `json:"files"`
	Objects     []ObjectChange `json:"objects"`
	FileCount   int            `json:"fileCount"`
	ObjectCount int            `json:"objectCount"`
	Incomplete  bool           `json:"incomplete,omitempty"`
	HasMore     bool           `json:"hasMore"`
	Next        string         `json:"next,omitempty"`
}

func diffFields(out []string, p string, a, b Doc, skipA, skipB string) []string {
	names := map[string]bool{}
	for k := range a {
		if k != skipA {
			names[k] = true
		}
	}
	for k := range b {
		if k != skipB {
			names[k] = true
		}
	}
	for _, key := range keys(names) {
		l, ok1 := a[key]
		rr, ok2 := b[key]
		field := pathJoin(p, key)
		if !ok1 || !ok2 {
			out = append(out, field)
			continue
		}
		x, xm := l.(Doc)
		y, ym := rr.(Doc)
		if xm && ym {
			out = diffFields(out, field, x, y, "", "")
		} else if !same(l, rr) {
			out = append(out, field)
		}
	}
	return out
}
func location(r *record) *Location {
	if r == nil {
		return nil
	}
	return &Location{r.file, pointer(r.loc), r.parent}
}
func inScope(i *index, r *record, o DiffOptions) bool {
	if r == nil || o.Path != "" && o.Path != r.file || o.Collection != "" && r.col != o.Collection {
		return false
	}
	if o.ID == "" || o.ID == r.id {
		return true
	}
	if o.Subtree {
		seen := map[string]bool{}
		for r != nil && !seen[r.id] {
			if r.parent == o.ID {
				return true
			}
			seen[r.id] = true
			r = i.objects[r.parent]
		}
	}
	return false
}
func commonRanks(a, b *index) map[string]int {
	ranks := map[string]int{}
	for _, siblings := range a.groups {
		pos := 0
		for _, x := range siblings {
			y := b.objects[x.id]
			if y != nil && x.group() == y.group() {
				ranks[x.id] = pos
				pos++
			}
		}
	}
	return ranks
}
func hasPath(i *index, p string, o DiffOptions) bool {
	if o.Path != "" && o.Path != p {
		return false
	}
	if o.Collection == "" && o.ID == "" {
		return true
	}
	if f := i.parsed[p]; f != nil {
		for _, x := range f.records {
			if inScope(i, x, o) {
				return true
			}
		}
	}
	return false
}
func compareIndexes(a, b *index, o DiffOptions) (Diff, error) {
	return comparePage(a, b, o, nil)
}

// restoreWindow binds the proposed comparison to one complete restore plan.
// Warnings use the same offset as files and objects.
type restoreWindow struct {
	plan     *RestorePlan
	warnings []Diagnostic
	token    string
}

func (w *restoreWindow) render(page Diff, lo, hi int) RestorePlan {
	p := RestorePlan{Request: w.plan.Request, Preview: page, Paths: []string{}, WarningCount: len(w.warnings)}
	p.Warnings = section(w.warnings, lo, hi)
	for _, f := range page.Files {
		p.Paths = append(p.Paths, f.Path)
	}
	if !page.HasMore {
		p.Token = w.token
	}
	return p
}

// The same membership and change rules serve diff and history. Check both
// endpoints so that a move appears in the old and the new parent's history.
func visitObjectChanges(a, b *index, o DiffOptions, visit func(ObjectChange, *record, *record)) {
	all := maps.Clone(a.objects)
	maps.Copy(all, b.objects)
	rankA, rankB := commonRanks(a, b), commonRanks(b, a)
	for _, id := range keys(all) {
		x, y := a.objects[id], b.objects[id]
		if x == y && rankA[id] == rankB[id] {
			continue
		}
		if !inScope(a, x, o) && !inScope(b, y, o) {
			continue
		}
		// A parse error makes object membership unknown, not a mass deletion.
		if x != nil && (a.bad[x.file] || b.bad[x.file]) || y != nil && (a.bad[y.file] || b.bad[y.file]) {
			continue
		}
		row := ObjectChange{ID: id, Collection: all[id].col}
		if x == nil {
			row.Changes = []string{"added"}
		} else if y == nil {
			row.Changes = []string{"deleted"}
		} else {
			if x.file != y.file || x.parent != y.parent || x.col != y.col {
				row.Changes = append(row.Changes, "moved")
			}
			if rankA[id] != rankB[id] {
				row.Changes = append(row.Changes, "reordered")
			}
			af := a.cfg.Collections[x.col].RefsField
			bf := b.cfg.Collections[y.col].RefsField
			if !same(x.data[af], y.data[bf]) {
				row.Changes = append(row.Changes, "references")
			}
			row.Fields = diffFields(nil, "", x.data, y.data, af, bf)
			if len(row.Fields) > 0 {
				row.Changes = append(row.Changes, "modified")
			}
		}
		if len(row.Changes) > 0 {
			visit(row, x, y)
		}
	}
}

func comparePage(a, b *index, o DiffOptions, w *restoreWindow) (Diff, error) {
	limit, budget, err := (PageOptions{Limit: o.Limit, MaxBytes: o.MaxBytes}).bounds(defaultDiffLimit)
	if err != nil {
		return Diff{}, err
	}
	cursor := o.Cursor
	o.Cursor = ""
	token := func(n int) string {
		spec := []any{o, n, a.fingerprint, b.fingerprint}
		if w != nil {
			spec = append(spec, w.token)
		}
		return strconv.Itoa(n) + "." + digest(encoded(spec))
	}
	maxRows := max(len(a.objects)+len(b.objects), len(a.files)+len(b.files))
	if w != nil {
		maxRows = max(maxRows, len(w.warnings))
	}
	start, err := pageStart(cursor, maxRows, token)
	if err != nil {
		return Diff{}, err
	}
	end := start + limit
	// Count both lists in full, but only retain the requested page. The two
	// lists share an offset and may run out on different pages.
	result := Diff{Scoped: a.scoped || b.scoped, From: o.From, To: o.To, Files: []FileChange{}, Objects: []ObjectChange{}, Incomplete: len(a.bad)+len(b.bad) > 0}
	for _, p := range fileChanges(a.files, b.files) {
		if !hasPath(a, p, o) && !hasPath(b, p, o) {
			continue
		}
		result.FileCount++
		if result.FileCount <= start || result.FileCount > end {
			continue
		}
		file := FileChange{Path: p, Change: "modified", Before: a.files.revision(p), After: b.files.revision(p), RawOnly: a.bad[p] || b.bad[p]}
		if file.Before == "absent" {
			file.Change = "added"
		} else if file.After == "absent" {
			file.Change = "deleted"
		}
		result.Files = append(result.Files, file)
	}
	visitObjectChanges(a, b, o, func(row ObjectChange, x, y *record) {
		result.ObjectCount++
		if result.ObjectCount <= start || result.ObjectCount > end {
			return
		}
		row.Before, row.After = location(x), location(y)
		row.limitFields(budget)
		result.Objects = append(result.Objects, row)
	})
	total := max(result.FileCount, result.ObjectCount)
	if w != nil {
		total = max(total, len(w.warnings))
	}
	if cursor != "" && start >= total {
		return Diff{}, ErrInvalidCursor
	}
	at := func(n int) Diff {
		p := result
		p.Files = section(p.Files, 0, n-start)
		p.Objects = section(p.Objects, 0, n-start)
		p.HasMore = n < total
		if p.HasMore {
			p.Next = token(n)
		}
		return p
	}
	stop, err := fitEnd(start, min(end, total), budget, func(n int) any {
		if w != nil {
			return w.render(at(n), start, n)
		}
		return at(n)
	})
	if err != nil {
		return Diff{}, err
	}
	page := at(stop)
	if w != nil {
		*w.plan = w.render(page, start, stop)
	}
	return page, nil
}

// Keep a small preview for wide objects. Full field paths have their own
// cursor so paging them never duplicates the object in the main diff.
func (row *ObjectChange) limitFields(budget int) {
	size := 0
	for j, name := range row.Fields {
		size += len(encoded(name)) + 1
		if j >= 32 || size > min(2048, budget/4) {
			row.FieldCount = len(row.Fields)
			row.FieldsTruncated = true
			row.Fields = append([]string(nil), row.Fields[:j]...)
			break
		}
	}
}
func fieldDetails(a, b *index, id string, opts PageOptions, domain any) (ListPage[string], error) {
	x, y := a.objects[id], b.objects[id]
	if id == "" || x == nil || y == nil || a.bad[x.file] || b.bad[y.file] || b.bad[x.file] || a.bad[y.file] {
		return ListPage[string]{}, ErrNotFound
	}
	fields := diffFields(nil, "", x.data, y.data, a.cfg.Collections[x.col].RefsField, b.cfg.Collections[y.col].RefsField)
	return listPage(fields, opts, []any{"fields", domain, a.fingerprint, b.fingerprint, id})
}

func (d *DB) DiffFields(o DiffOptions) (ListPage[string], error) {
	a, b, e := d.endpoints(&o)
	if e != nil {
		return ListPage[string]{}, e
	}
	return diffFieldPage(a, b, o)
}
func diffFieldPage(a, b *index, o DiffOptions) (ListPage[string], error) {
	if o.ID == "" || o.Path != "" || o.Collection != "" || o.Subtree {
		return ListPage[string]{}, errors.New("diff-fields needs one id without other filters")
	}
	opts := PageOptions{o.Limit, o.Cursor, o.MaxBytes}
	o.Cursor = ""
	return fieldDetails(a, b, o.ID, opts, o)
}

// A review refers only to the complete formal baseline and workspace. Display
// filters narrow the page, never the set of bytes covered by the token.
func (d *DB) checkDiffReview(o *DiffOptions, s GitState, work *index) error {
	from, err := s.resolve(o.From)
	if err != nil || from != s.Base || o.To != "work" {
		return errors.New("reviewToken requires the formal base and current work endpoints")
	}
	if reviewReady(work, s) != nil || reviewToken(work, s) != o.ReviewToken {
		return ErrConflict
	}
	// An embedded caller may still hold the reviewed view after an external
	// edit. Check disk without replacing that caller's snapshot on failure.
	disk, err := d.scan()
	if err != nil {
		return err
	}
	if disk.hash() != work.fingerprint {
		return ErrConflict
	}
	return nil
}

func (d *DB) endpoints(o *DiffOptions) (*index, *index, error) {
	if o.From == "" {
		o.From = "base"
	}
	if o.To == "" {
		o.To = "work"
	}
	s, e := (repository{dir: d.dir}).state()
	if e != nil {
		return nil, nil, e
	}
	b, e := d.at(s, o.To)
	if e != nil {
		return nil, nil, e
	}
	if o.ReviewToken != "" {
		if e = d.checkDiffReview(o, s, b); e != nil {
			return nil, nil, e
		}
	}
	a, e := d.atSharing(s, o.From, b)
	if e != nil {
		return nil, nil, e
	}
	if o.From == "base" {
		o.From = s.Version
		if o.From == "" {
			o.From = "empty"
		}
	}
	if o.To == "base" {
		o.To = s.Version
		if o.To == "" {
			o.To = "empty"
		}
	}
	return a, b, nil
}

// Diff compares managed bytes and stable logical objects. Git staging has
// its own representation in Status and never substitutes for working bytes.
func (d *DB) Diff(o DiffOptions) (Diff, error) {
	a, b, e := d.endpoints(&o)
	if e != nil {
		return Diff{}, e
	}
	return compareIndexes(a, b, o)
}

// RawDiff explicitly returns the two complete texts. Binary attachments are
// represented by length and digest, without converting arbitrary bytes to UTF-8.
func (d *DB) RawDiff(p, from, to string) (Doc, error) {
	o := DiffOptions{From: from, To: to}
	a, b, e := d.endpoints(&o)
	if e != nil {
		return nil, e
	}
	item := func(i *index) any {
		raw, ok := i.files[p]
		if !ok {
			return nil
		}
		m := Doc{"bytes": len(raw), "digest": digest(raw)}
		if utf8.Valid(raw) && !i.cfg.attachment(p) {
			m["text"] = string(raw)
		}
		return m
	}
	l, rr := item(a), item(b)
	if l == nil && rr == nil {
		return nil, ErrNotFound
	}
	return Doc{"path": p, "from": o.From, "to": o.To, "before": l, "after": rr}, nil
}

type HistoryItem struct {
	Version
	Change ObjectChange `json:"change"`
}

// SubtreeHistoryItem is one formal version, never a list of children.
// Pass From and Name as the two diff endpoints to inspect all changes.
type SubtreeHistoryItem struct {
	Version
	From        string `json:"from"`
	ObjectCount int    `json:"objectCount"`
	RootChanged bool   `json:"rootChanged"`
}

func (d *DB) traceHistory(id string, subtree bool, visit func(Version, string, ObjectChange, *record, *record)) ([]Version, error) {
	if id == "" {
		return nil, errors.New("specify an ID")
	}
	s, err := (repository{dir: d.dir}).state()
	if err != nil {
		return nil, err
	}
	prior, err := build(files{}, nil)
	if err != nil {
		return nil, err
	}
	from := "empty"
	for _, v := range s.versions {
		next, e := d.atSharing(s, v.Name, prior)
		if e != nil {
			return nil, e
		}
		visitObjectChanges(prior, next, DiffOptions{ID: id, Subtree: subtree}, func(row ObjectChange, x, y *record) {
			visit(v, from, row, x, y)
		})
		from, prior = v.Name, next
	}
	return s.versions, nil
}

func (d *DB) History(id string) ([]HistoryItem, error) {
	var out []HistoryItem
	_, err := d.traceHistory(id, false, func(v Version, _ string, row ObjectChange, x, y *record) {
		row.Before, row.After = location(x), location(y)
		row.limitFields(DefaultPageBytes)
		out = append(out, HistoryItem{v, row})
	})
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, ErrNotFound
	}
	return out, nil
}

// SubtreeHistoryPage counts each version once, including only object-level
// differences. Pagination of the corresponding diff is independent.
func (d *DB) SubtreeHistoryPage(id string, opts PageOptions) (ListPage[SubtreeHistoryItem], error) {
	var empty ListPage[SubtreeHistoryItem]
	if _, _, err := opts.bounds(DefaultPageSize); err != nil {
		return empty, err
	}
	var items []SubtreeHistoryItem
	versions, err := d.traceHistory(id, true, func(v Version, from string, row ObjectChange, _, _ *record) {
		if len(items) == 0 || items[len(items)-1].Name != v.Name {
			items = append(items, SubtreeHistoryItem{Version: v, From: from})
		}
		it := &items[len(items)-1]
		it.ObjectCount++
		it.RootChanged = it.RootChanged || row.ID == id
	})
	if err != nil {
		return empty, err
	}
	if len(items) == 0 {
		return empty, ErrNotFound
	}
	return listPage(items, opts, []any{"subtree-history", id, versions, items})
}
