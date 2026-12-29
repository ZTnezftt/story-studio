package docdb

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

type Diagnostic struct {
	Code   string `json:"code"`
	Path   string `json:"path"`
	ID     string `json:"id,omitempty"`
	Field  string `json:"field,omitempty"`
	Reason string `json:"reason"`
}
type Link struct {
	From   string `json:"from"`
	Kind   string `json:"kind"`
	To     string `json:"to"`
	Basis  string `json:"basis,omitempty"`
	Status string `json:"status"`
}
type record struct {
	flat                  Doc
	text                  []leaf
	id, col, file, parent string
	loc                   []string
	order                 int
	data                  Doc // own fields only, without derived inherited values or nested collection arrays
	inherited             Doc
	original              Doc // retains the embedded subtree for explicit restoration
	links                 refList
}

func (r *record) group() string {
	if r.parent != "" {
		return encodedString([]string{r.col, r.parent})
	}
	if len(r.loc) == 0 {
		return encodedString([]string{r.col})
	}
	return encodedString([]string{r.col, r.file, pointer(r.loc[:len(r.loc)-1])})
}
func encodedString(v any) string { return string(encoded(v)) }

type parsedFile struct {
	claims      []string
	records     []*record
	diagnostics []Diagnostic
	scope       string
}
type index struct {
	snapshotName string

	readDir     string
	revisions   map[string][32]byte
	scoped      bool
	files       files
	streamed    map[string]attachment
	cfg         Config
	fingerprint string
	parsed      map[string]*parsedFile
	schemas     map[string]*jsonschema.Schema
	objects     map[string]*record
	list        []*record
	find        findIndex
	groups      map[string][]*record
	out         map[string][]Link
	in          map[string][]*Link
	diagnostics []Diagnostic
	bad         map[string]bool
	snapshots   map[string]snapshotMeta
}

type snapshot struct {
	Target     string `json:"target"`
	Collection string `json:"collection"`
	Scope      string `json:"scope"`
	Data       Doc    `json:"data"`
	Schema     any    `json:"schema,omitempty"`
}

func (i *index) diagnose(d Diagnostic) {
	i.diagnostics = append(i.diagnostics, d)
	switch d.Code {
	case "dangling", "missing_basis", "unstable_id":
	default:
		i.bad[d.Path] = true
	}
}
func schemaURL(p string) string {
	return (&url.URL{Scheme: "https", Host: "docdb.invalid", Path: "/" + p}).String()
}
func (i *index) compile() {
	c := jsonschema.NewCompiler()
	c.DefaultDraft(jsonschema.Draft2020)
	c.UseLoader(jsonschema.SchemeURLLoader{}) // no HTTP or host filesystem lookups
	seen := map[string]bool{}
	for _, name := range keys(i.cfg.Collections) {
		p := i.cfg.Collections[name].Schema
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		n, e := parse(i.files[p], false)
		if e == nil {
			e = c.AddResource(schemaURL(p), n.v)
		}
		if e != nil {
			i.diagnose(Diagnostic{"schema", p, "", "", e.Error()})
		}
	}
	for _, p := range keys(seen) {
		if i.bad[p] {
			continue
		}
		s, e := c.Compile(schemaURL(p))
		if e != nil {
			i.diagnose(Diagnostic{"schema", p, "", "", e.Error()})
		} else {
			i.schemas[p] = s
		}
	}
}

func build(f files, prior *index) (*index, error) {
	return buildIndex(fileSet{files: f}, prior, nil)
}

func buildIndex(set fileSet, prior *index, load *readBatch) (*index, error) {
	f := set.files
	sameAttachments := prior != nil && maps.Equal(prior.streamed, set.streamed)
	// An unchanged file set reuses the whole prior index: no rehash, no
	// reparse, no graph rebuild. sameFiles is exact (pointer identity
	// first, bytes.Equal otherwise), so external edits, deletes and
	// renames all fall through to a full build. Scoped and read-only
	// indexes hold trimmed file sets and never qualify.
	if load == nil && sameAttachments && !prior.scoped && prior.readDir == "" &&
		prior.parsed != nil && prior.groups != nil && prior.snapshots != nil &&
		prior.fingerprint != "" && sameFiles(f, prior.files) {
		return prior, nil
	}
	sorted := keys(f)
	i := &index{files: f, streamed: set.streamed, objects: map[string]*record{}, parsed: map[string]*parsedFile{}, groups: map[string][]*record{}, out: map[string][]Link{}, in: map[string][]*Link{}, bad: map[string]bool{}, snapshots: map[string]snapshotMeta{}, schemas: map[string]*jsonschema.Schema{}}
	if load == nil {
		i.revisions, i.fingerprint = set.digests(sorted, prior)
	}
	if len(f) == 0 {
		return i, nil
	}
	if load == nil && sameAttachments && prior.fingerprint == i.fingerprint && prior.parsed != nil && !prior.scoped && prior.readDir == "" {
		return prior, nil
	}
	if prior != nil && prior.cfg.compiled != nil && bytes.Equal(f[configName], prior.files[configName]) {
		i.cfg = prior.cfg
	} else {
		prior = nil
		var e error
		if i.cfg, e = config(f[configName]); e != nil {
			return nil, e
		}
	}
	if prior != nil {
		for _, s := range i.cfg.Collections {
			if s.Schema != "" && f.revision(s.Schema) != prior.files.revision(s.Schema) {
				prior = nil
				break
			}
		}
	}
	if prior == nil || len(prior.schemas) == 0 {
		i.compile()
	} else {
		// Recompile failed schemas to retain their diagnostics.
		ok := true
		for _, s := range i.cfg.Collections {
			if s.Schema != "" && prior.schemas[s.Schema] == nil {
				ok = false
				break
			}
		}
		if ok {
			i.schemas = prior.schemas
		} else {
			i.compile()
		}
	}
	var names, evidence []string
	for _, p := range sorted {
		if p == configName {
			continue
		}
		if strings.HasPrefix(p, snapshotDir) {
			evidence = append(evidence, p)
		} else {
			names = append(names, p)
		}
	}
	parts := make([]*parsedFile, len(names))
	parallel(len(names), func(j int) {
		p := names[j]
		cols := i.cfg.collections(p)
		if load != nil && len(cols) == 0 && f[p] == nil {
			load.hashOnly(p)
			return
		}
		raw, reuse := load.read(f, p, prior)
		if reuse {
			parts[j] = prior.parsed[p]
			return
		}
		if len(cols) > 0 {
			parts[j] = i.parseFile(p, cols, raw)
		}
	})
	counts := map[string]int{}
	for j, pf := range parts {
		p := names[j]
		if pf == nil {
			continue
		}
		i.parsed[p] = pf
		for _, d := range pf.diagnostics {
			i.diagnose(d)
		}
		for _, id := range pf.claims {
			counts[id]++
		}
	}
	for j, pf := range parts {
		if pf == nil {
			continue
		}
		p := names[j]
		for _, r := range pf.records {
			if counts[r.id] > 1 {
				i.diagnose(Diagnostic{"duplicate_id", p, r.id, pointer(r.loc), "ID is ambiguous"})
				continue
			}
			i.list = append(i.list, r)
			i.objects[r.id] = r
			g := r.group()
			i.groups[g] = append(i.groups[g], r)
		}
	}
	// Explicit parent fields may form cycles after manual editing. References
	// may be cyclic, but containment must still form a forest.
	finished := map[string]bool{}
	for _, obj := range i.list {
		if finished[obj.id] || obj.parent == "" {
			continue
		}
		path := []*record{}
		active := map[string]int{}
		for x := obj; x != nil && !finished[x.id]; x = i.objects[x.parent] {
			if n, found := active[x.id]; found {
				for _, p := range path[n:] {
					i.diagnose(Diagnostic{"parent_cycle", p.file, p.id, pointer(p.loc), "cyclic parent chain"})
				}
				break
			}
			active[x.id] = len(path)
			path = append(path, x)
		}
		for _, p := range path {
			finished[p.id] = true
		}
	}
	i.inspectEvidence(prior, evidence, load)
	if e := load.finish(i); e != nil {
		return nil, e
	}
	if load != nil && prior != nil && i.fingerprint == prior.fingerprint {
		return prior, nil
	}
	for _, r := range i.list {
		if r.parent != "" && i.objects[r.parent] == nil {
			i.diagnose(Diagnostic{"missing_parent", r.file, r.id, pointer(r.loc), "unknown or ambiguous parent"})
		}
		if len(r.links) == 0 {
			continue
		}
		edges := make([]Link, len(r.links))
		for j, ref := range r.links {
			link := Link{From: r.id, To: ref.To, Kind: ref.Kind, Basis: ref.Basis}
			t := i.objects[link.To]
			v, ok := i.snapshots[link.Basis]
			switch {
			case t == nil:
				link.Status = "missing"
				i.diagnose(Diagnostic{"dangling", r.file, r.id, i.cfg.Collections[r.col].RefsField, "missing or ambiguous target " + link.To})
			case link.Basis == "":
				link.Status = "untracked"
			case !ok || v.Target != t.id:
				link.Status = "basis_missing"
				i.diagnose(Diagnostic{"missing_basis", r.file, r.id, i.cfg.Collections[r.col].RefsField, "unavailable reference basis for " + link.To})
			case v.Current:
				link.Status = "current"
			default:
				link.Status = "changed"
			}
			edges[j] = link
			i.in[link.To] = append(i.in[link.To], &edges[j])
		}
		i.out[r.id] = edges
	}
	return i, nil
}

// A change only to the target's own reference evidence is not a change to
// the material cited by the next node. Never resolve a graph recursively here.
func sameSource(a, b Doc, refsField string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, x := range a {
		y, ok := b[k]
		if !ok {
			return false
		}
		if k != refsField {
			if !same(x, y) {
				return false
			}
			continue
		}
		l, ok1 := refsArray(x)
		r, ok2 := refsArray(y)
		if !ok1 || !ok2 || len(l) != len(r) {
			return false
		}
		for j, v := range l {
			old, ok1 := v.(Doc)
			current, ok2 := r[j].(Doc)
			if !ok1 || !ok2 {
				return false
			}
			for f, a := range old {
				if f != "basis" {
					b, exists := current[f]
					if !exists || !same(a, b) {
						return false
					}
				}
			}
			for f := range current {
				if f != "basis" {
					if _, exists := old[f]; !exists {
						return false
					}
				}
			}
		}
	}
	return true
}
func (i *index) capture(r *record) snapshot {
	c := i.cfg.Collections[r.col]
	v := snapshot{Target: r.id, Collection: r.col, Scope: c.Scope, Data: r.data}
	if c.Schema != "" {
		if n, e := parse(i.files[c.Schema], false); e == nil {
			v.Schema = n.v
		}
	}
	return v
}
func matches(d Doc, where Doc) bool {
	for k, v := range where {
		x, ok := d[k]
		if !ok || !same(x, v) {
			return false
		}
	}
	return true
}
func readMarkdown(b []byte, c Collection, p string) (Doc, bool, error) {
	if !utf8.Valid(b) {
		return nil, false, errors.New("invalid UTF-8")
	}
	const prefix = "<!-- docdb "
	if !bytes.HasPrefix(b, []byte(prefix)) {
		return Doc{c.IDField: "md:" + p, "text": string(b)}, true, nil
	}
	line, body, _ := strings.Cut(string(b), "\n")
	header, ok := strings.CutSuffix(strings.TrimSuffix(line, "\r"), " -->")
	if !ok {
		return nil, false, errors.New("invalid Markdown metadata header")
	}
	var d Doc
	if e := Decode([]byte(strings.TrimPrefix(header, prefix)), &d); e != nil || d == nil {
		return nil, false, errors.New("invalid Markdown metadata JSON")
	}
	if _, ok := d["text"]; ok {
		return nil, false, errors.New("metadata cannot override Markdown body")
	}
	d["text"] = body
	return d, false, nil
}
func markdown(d Doc) ([]byte, error) {
	data := clone(d).(Doc)
	s, ok := data["text"].(string)
	if !ok {
		return nil, errors.New("Markdown text must be a string")
	}
	delete(data, "text")
	return []byte("<!-- docdb " + encodedString(data) + " -->\n" + s), nil
}

type located struct {
	data    Doc
	loc     []string
	parents []Doc
}

// Relative path owned by a nested collection. Use the selector even when
// the optional container has never been written. The first array and all
// its elements belong to the child, not the enclosing object.
func childField(loc, parts []string) []string {
	if len(parts) <= len(loc) {
		return nil
	}
	for j, k := range loc {
		if parts[j] != "[*]" && parts[j] != k {
			return nil
		}
	}
	sub := parts[len(loc):]
	if cut := slices.Index(sub, "[*]"); cut >= 0 {
		sub = sub[:cut]
	}
	return sub
}

func locate(v any, parts, loc []string, ancestors []Doc, fn func(located), bad func([]string, string)) {
	if len(parts) == 0 {
		if d, ok := v.(Doc); ok {
			fn(located{d, loc, ancestors})
		} else {
			bad(loc, "object expected")
		}
		return
	}
	if parts[0] == "[*]" {
		a, ok := v.([]any)
		if !ok {
			bad(loc, "array expected")
			return
		}
		for j, x := range a {
			locate(x, parts[1:], childPath(loc, strconv.Itoa(j)), ancestors, fn, bad)
		}
		return
	}
	d, ok := v.(Doc)
	if !ok {
		bad(loc, "object expected on collection path")
		return
	}
	x, ok := d[parts[0]]
	if !ok {
		return
	} // optional nested collection
	locate(x, parts[1:], childPath(loc, parts[0]), append(ancestors, d), fn, bad)
}
func (i *index) parseFile(p string, cols []string, raw []byte) *parsedFile {
	first := i.cfg.Collections[cols[0]]
	pf := &parsedFile{scope: first.Scope}
	issue := func(code, id, field, msg string) {
		pf.diagnostics = append(pf.diagnostics, Diagnostic{code, p, id, field, msg})
	}
	for _, n := range cols {
		c := i.cfg.Collections[n]
		if c.Scope != first.Scope || c.Format != first.Format {
			pf.scope = ""
			issue("scope", "", "", "all collections in one file must use the same scope and format")
			return pf
		}
	}
	var root any
	if first.Format == "markdown" {
		v, bare, e := readMarkdown(raw, first, p)
		if e != nil {
			issue("parse", "", "", e.Error())
			return pf
		}
		if bare {
			issue("unstable_id", str(v[first.IDField]), "", "plain Markdown uses a temporary path ID")
		}
		root = v
	} else {
		n, e := parse(raw, false)
		if e != nil {
			issue("parse", "", "", e.Error())
			return pf
		}
		root = n.v
	}
	locations := map[string]*record{}
	var selectors [][]string
	for _, name := range cols {
		c := i.cfg.Collections[name]
		parts, _ := selector(c.Path)
		if len(parts) > 0 {
			selectors = append(selectors, parts)
		}
		locate(root, parts, nil, nil, func(x located) {
			d := x.data
			if !matches(d, c.Match) {
				return
			}
			ptr := pointer(x.loc)
			id := str(d[c.IDField])
			if strings.TrimSpace(id) == "" {
				issue("missing_id", "", ptr+"/"+c.IDField, "nonempty string ID required")
				return
			}
			// Reserve the ID even if schema or reference validation later fails.
			pf.claims = append(pf.claims, id)
			if old := locations[ptr]; old != nil {
				issue("ambiguous_collection", id, ptr, "also matches "+old.col)
				return
			}
			if c.Schema != "" {
				s := i.schemas[c.Schema]
				if s == nil {
					issue("invalid_schema", id, ptr, "unavailable schema "+c.Schema)
					return
				}
				if e := s.Validate(d); e != nil {
					issue("validation", id, ptr, e.Error())
					return
				}
			}
			r := &record{id: id, col: name, file: p, loc: x.loc, data: d, original: d}
			if c.ParentField != "" {
				r.parent = str(d[c.ParentField])
				if _, present := d[c.ParentField]; present && r.parent == "" {
					issue("invalid_parent", id, c.ParentField, "nonempty string parent ID required")
					return
				}
			}
			if len(x.loc) > 0 {
				r.order, _ = strconv.Atoi(x.loc[len(x.loc)-1])
			}
			for _, key := range c.Inherit {
				if _, ok := d[key]; ok {
					continue
				}
				for j := len(x.parents) - 1; j >= 0; j-- {
					if v, ok := x.parents[j][key]; ok {
						switch v.(type) {
						case []any, Doc:
							issue("inherit", id, key, "only scalar fields may be inherited")
						default:
							if r.inherited == nil {
								r.inherited = Doc{}
							}
							r.inherited[key] = v
						}
						break
					}
				}
			}
			if v, present := d[c.RefsField]; present {
				a, ok := v.([]any)
				if !ok {
					issue("refs", id, c.RefsField, "expected an array of references")
					return
				}
				for j, item := range a {
					ref, _ := item.(Doc)
					kind, to := str(ref["kind"]), str(ref["target"])
					_, has := ref["basis"]
					basis, is := ref["basis"].(string)
					if kind == "" || to == "" || has && (!is || basis == "") {
						issue("refs", id, fmt.Sprintf("%s[%d]", c.RefsField, j), "expected kind, target and optional basis strings")
						return
					}
				}
				r.links = packRefs(a)

			}
			locations[ptr] = r
			pf.records = append(pf.records, r)
		}, func(loc []string, msg string) { issue("path", "", pointer(loc), msg) })
	}
	// Omit mapped child arrays even when currently empty. A change in a shot
	// must not cause a spurious parent content diff or duplicate search hit.
	for _, r := range pf.records {
		if r.parent == "" {
			for j := len(r.loc) - 1; j >= 0; j-- {
				if a := locations[pointer(r.loc[:j])]; a != nil {
					r.parent = a.id
					break
				}
			}
		}
		for _, parts := range selectors {
			if sub := childField(r.loc, parts); len(sub) > 0 {
				r.data = omit(r.data, sub)
			}
		}
	}
	for _, r := range pf.records {
		// All schema checks have finished before any representation changes.
		refKey := i.cfg.Collections[r.col].RefsField
		if r.links != nil {
			if _, exists := r.data[refKey]; exists {
				r.data[refKey] = r.links
			}
			r.original[refKey] = r.links
		}
		r.text = searchLeaves(r, i.cfg.Collections[r.col])
		r.flat = r.data
		if len(r.inherited) > 0 {
			r.flat = maps.Clone(r.data)
			maps.Copy(r.flat, r.inherited)
			r.inherited = nil // the flattened view owns the scalar values now
		}
	}
	// Flat arrays selected by several collection names must retain file order.
	slices.SortStableFunc(pf.records, func(a, b *record) int { return a.order - b.order })
	return pf
}
func omit(d Doc, p []string) Doc {
	if _, ok := d[p[0]]; !ok {
		return d
	}
	out := make(Doc, len(d))
	for k, v := range d {
		if k != p[0] {
			out[k] = v
		}
	}
	if len(p) > 1 {
		if m, ok := d[p[0]].(Doc); ok {
			out[p[0]] = omit(m, p[1:])
		}
	}
	return out
}
