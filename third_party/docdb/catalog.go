package docdb

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"
)

// Keep declared optional fields even in empty collections. For open
// documents, describe only paths seen in the authorized view.
type fieldInfo struct {
	Type     string `json:"type"`
	Source   string `json:"source"`
	Unit     string `json:"unit,omitempty"`
	Items    string `json:"items,omitempty"`
	Enum     []any  `json:"enum,omitempty"`
	Required bool   `json:"required,omitempty"`
}

type fieldCatalog map[string]fieldInfo

func (r *Reader) canDescribe(name string) bool {
	c, ok := r.i.cfg.Collections[name]
	if !ok {
		return false
	}
	if r.all || r.allowed[c.Scope] {
		return true
	}
	for id := range r.exposed {
		if r.i.objects[id].col == name {
			return true
		}
	}
	return false
}

func (r *Reader) describe(name string) (Doc, error) {
	if name == "" {
		names := []string{}
		for _, k := range keys(r.i.cfg.Collections) {
			if r.canDescribe(k) {
				names = append(names, k)
			}
		}
		ops := Doc{}
		for op := range readParams {
			ops[op] = ReadParameters(op)
		}
		return Doc{"language": "0.1", "collections": names, "operations": ops, "operators": keys(conditions), "logic": []string{"$and", "$or", "$not"}, "defaults": Doc{"at": "work", "limit": 20, "maxBytes": DefaultPageBytes}, "incomplete": r.incomplete}, nil
	}
	if !r.canDescribe(name) {
		return nil, ErrNotFound
	}
	fields := maps.Clone(r.catalog(name))
	for path, field := range fields {
		if field.Enum != nil {
			field.Enum = clone(field.Enum).([]any)
			fields[path] = field
		}
	}
	return Doc{"collection": name, "fields": fields, "incomplete": r.incomplete}, nil
}

func scalarType(v any) string {
	switch x := v.(type) {
	case string:
		return "string"
	case bool:
		return "boolean"
	case json.Number:
		if !strings.ContainsAny(string(x), ".eE") {
			return "integer"
		}
		return "number"
	case []any, refList:
		return "array"
	case Doc:
		return "object"
	case nil:
		return "null"
	}
	return "any"
}

func mergeTypes(a, b string) string {
	switch {
	case a == "" || a == "null":
		return b
	case b == "null" || a == b:
		return a
	case a == "number" && b == "integer" || a == "integer" && b == "number":
		return "number"
	default:
		return "mixed"
	}
}

func (f fieldCatalog) observe(prefix string, d Doc) {
	for k, v := range d {
		if strings.Contains(k, ".") || k == "" || strings.HasPrefix(k, "-") {
			continue
		}
		path := pathJoin(prefix, k)
		entry := f[path]
		if entry.Source == "" {
			entry.Source = "observed"
		}
		if entry.Source == "observed" {
			entry.Type = mergeTypes(entry.Type, scalarType(v))
		}
		if sub, ok := v.(Doc); ok {
			f.observe(path, sub)
		}
		if list, ok := v.([]any); ok {
			for _, val := range list {
				if entry.Source == "observed" {
					entry.Items = mergeTypes(entry.Items, scalarType(val))
				}
				if sub, ok := val.(Doc); ok {
					f.observe(path, sub)
				}
			}
		}
		f[path] = entry
	}
}

// Some schemas use a const or a closed enum instead of spelling out
// type. A homogeneous scalar enum is also a valid sort and group key.
func schemaType(schema Doc) string {
	if typ := str(schema["type"]); typ != "" {
		return typ
	}
	if value, ok := schema["const"]; ok {
		return scalarType(value)
	}
	var typ string
	if values, ok := schema["enum"].([]any); ok {
		for _, v := range values {
			typ = mergeTypes(typ, scalarType(v))
		}
	} else if choices, ok := schema["oneOf"].([]any); ok {
		for _, v := range choices {
			other, _ := v.(Doc)
			typ = mergeTypes(typ, schemaType(other))
		}
	}
	if typ == "" || typ == "mixed" {
		return "any"
	}
	return typ
}

func (f fieldCatalog) declare(prefix string, schema Doc) {
	// Variant-specific fields are queryable even before the first row.
	// A property required only by one variant is not required on every row.
	if choices, ok := schema["oneOf"].([]any); ok {
		for _, choice := range choices {
			option, _ := choice.(Doc)
			sub := fieldCatalog{}
			sub.declare(prefix, option)
			for k, entry := range sub {
				entry.Required = false
				if old, exists := f[k]; exists {
					if old.Type != entry.Type {
						entry.Type = "any"
					}
					if old.Items != entry.Items {
						entry.Items = ""
					}
					if old.Unit != entry.Unit {
						entry.Unit = ""
					}
					if !same(old.Enum, entry.Enum) {
						entry.Enum = nil
					}
				}
				f[k] = entry
			}
		}
	}
	properties, _ := schema["properties"].(Doc)
	required, _ := schema["required"].([]any)
	for k, v := range properties {
		if k == "" || strings.Contains(k, ".") || strings.HasPrefix(k, "-") {
			continue
		}
		prop, _ := v.(Doc)
		path := pathJoin(prefix, k)
		info := fieldInfo{Source: "schema", Type: schemaType(prop), Unit: str(prop["unit"]), Required: slices.Contains(required, any(k))}
		info.Enum, _ = prop["enum"].([]any)
		if v, ok := prop["const"]; ok {
			info.Enum = []any{v}
		}
		if items, ok := prop["items"].(Doc); ok {
			info.Items = schemaType(items)
			f.declare(path, items)
		}
		f[path] = info
		f.declare(path, prop)
	}
}

func (r *Reader) logicalFields(x *record) Doc {
	if r.model != nil {
		return r.model.rows[x]
	}
	d := r.fields(x)
	c := r.i.cfg.Collections[x.col]
	refs, packed := d[c.RefsField].(refList)
	if c.IDField == "id" && !packed {
		return d
	}
	d = maps.Clone(d)
	d["id"] = x.id
	if packed {
		d[c.RefsField] = refs.unpack()
	}
	return d
}

func (r *Reader) catalog(name string) fieldCatalog {
	if f, ok := r.catalogs.Load(name); ok {
		return f.(fieldCatalog)
	}
	c := r.i.cfg.Collections[name]
	f := fieldCatalog{}
	if r.model != nil {
		f.declare("", r.model.schemas[name])
	} else if c.Schema != "" && (r.all || r.allowed[c.Scope]) {
		if n, e := parse(r.i.files[c.Schema], false); e == nil {
			d, _ := n.v.(Doc)
			f.declare("", d)
		}
	}
	for _, x := range r.i.candidates(Query{Collection: name}, false) {
		if x.col == name && r.visible(x) {
			f.observe("", r.logicalFields(x))
		}
	}
	f["id"] = fieldInfo{Type: "string", Source: "identity", Required: true}
	r.catalogs.Store(name, f)
	return f
}

func (f fieldCatalog) field(k, path string) (fieldInfo, error) {
	for _, p := range strings.Split(k, ".") {
		if p == "" || strings.HasPrefix(p, "-") {
			return fieldInfo{}, &RequestError{Code: "UNSUPPORTED_PATH", Path: path, Message: "invalid path " + k}
		}
	}
	if info, ok := f[k]; ok {
		return info, nil
	}
	e := &RequestError{Code: "UNKNOWN_FIELD", Path: path, Message: fmt.Sprintf("unknown field %q. Use describe to inspect the collection", k)}
	for _, candidate := range keys(f) {
		if strings.HasPrefix(candidate, k) || strings.HasPrefix(k, candidate) || strings.EqualFold(candidate, k) {
			e.Suggestions = append(e.Suggestions, candidate)
			if len(e.Suggestions) == 5 {
				break
			}
		}
	}
	// Suggest short spelling corrections using the same bounded full-term
	// distance as text search. Never inspect a field outside this catalog.
	if n := utf8.RuneCountInString(k); len(e.Suggestions) == 0 && n >= 3 && n <= 96 {
		budget := 1
		if n >= 6 {
			budget = 2
		}
		match := whole(k, budget)
		best := budget + 1
		for _, candidate := range keys(f) {
			if strings.HasSuffix(k, "."+candidate) {
				e.Suggestions = []string{candidate}
				break
			}
			hit, ok := match(candidate)
			if !ok || hit.cost > best {
				continue
			}
			if hit.cost < best {
				e.Suggestions = nil
				best = hit.cost
			}
			if len(e.Suggestions) < 5 {
				e.Suggestions = append(e.Suggestions, candidate)
			}
		}
	}
	if len(e.Suggestions) == 1 {
		info := f[e.Suggestions[0]]
		e.Expected, e.Unit = info.Type, info.Unit
	}
	return fieldInfo{}, e
}

func (q *readRequest) checkProjection(f fieldCatalog) error {
	for j, k := range q.Select {
		path := fmt.Sprintf("/select/%d", j)
		if _, err := f.field(k, path); err != nil {
			return err
		}
		for _, other := range q.Select {
			if strings.HasPrefix(k, other+".") {
				return invalid(path, "overlapping projection fields")
			}
		}
	}
	return nil
}

// Project the requested paths as a tree. Recurse through arrays without
// collapsing their length or joining values from different members.
func projectFields(d Doc, paths []string) Doc {
	out := Doc{}
	nested := map[string][]string{}
	for _, p := range paths {
		k, rest, more := strings.Cut(p, ".")
		if v, ok := d[k]; ok {
			if !more {
				out[k] = clone(v)
			} else {
				nested[k] = append(nested[k], rest)
			}
		}
	}
	for k, sub := range nested {
		switch v := d[k].(type) {
		case Doc:
			out[k] = projectFields(v, sub)
		case []any:
			rows := make([]any, len(v))
			for i, val := range v {
				if member, ok := val.(Doc); ok {
					rows[i] = projectFields(member, sub)
				}
			}
			out[k] = rows
		}
	}
	return out
}
