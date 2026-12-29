package docdb

import (
	"fmt"
	"slices"
	"strings"
)

// Translate only the public operators, then reuse DocDB's filter compiler.
var conditions = map[string]string{
	"=": "$eq", "!=": "$ne", ">": "$gt", ">=": "$gte", "<": "$lt", "<=": "$lte", "in": "$in",
	"contains": "$contains", "startsWith": "$startsWith", "endsWith": "$endsWith",
	"has": "$eq", "elem": "$elemMatch", "exists": "$exists",
}

func mismatch(path, expected, actual string) error {
	return &RequestError{Code: "TYPE_MISMATCH", Path: path, Expected: expected, Message: "expected " + expected + ", got " + actual}
}
func (f fieldCatalog) single(k, path string) (fieldInfo, error) {
	info, err := f.field(k, path)
	if err != nil {
		return info, err
	}
	for i := range k {
		if k[i] == '.' && f[k[:i]].Type == "array" {
			return info, invalid(path, "use elem to match a single array member")
		}
	}
	return info, nil
}

func (f fieldCatalog) filter(d Doc, path string) (Doc, error) {
	out := Doc{}
	for _, key := range keys(d) {
		arg := d[key]
		loc := path + pointer([]string{key})
		switch key {
		case "$and", "$or":
			list, ok := arg.([]any)
			if !ok || len(list) == 0 {
				return nil, invalid(loc, "expected a nonempty condition array")
			}
			for j, v := range list {
				p := fmt.Sprintf("%s/%d", loc, j)
				child, ok := v.(Doc)
				if !ok {
					return nil, invalid(p, "expected a condition")
				}
				sub, err := f.filter(child, p)
				if err != nil {
					return nil, err
				}
				list[j] = sub
			}
			out[key] = list
		case "$not":
			child, ok := arg.(Doc)
			if !ok {
				return nil, invalid(loc, "expected a condition")
			}
			sub, err := f.filter(child, loc)
			if err != nil {
				return nil, err
			}
			out[key] = sub
		default:
			info, err := f.single(key, loc)
			if err != nil {
				return nil, err
			}
			ops, explicit := arg.(Doc)
			if !explicit {
				ops = Doc{"=": arg}
			}
			if len(ops) == 0 {
				return nil, invalid(loc, "empty condition")
			}
			m := Doc{}
			for _, op := range keys(ops) {
				p := loc
				if explicit {
					p += pointer([]string{op})
				}
				name, ok := conditions[op]
				if !ok {
					return nil, &RequestError{Code: "UNKNOWN_OPERATOR", Path: p, Message: "unsupported operator", Suggestions: keys(conditions)}
				}
				if _, exists := m[name]; exists {
					return nil, invalid(p, "conflicting conditions on one field")
				}
				val := ops[op]
				switch op {
				case "exists":
					if _, ok := val.(bool); !ok || len(ops) > 1 {
						return nil, invalid(p, "exists requires a boolean and must stand alone")
					}
				case "elem":
					inner, ok := val.(Doc)
					if !ok || info.Type != "array" || info.Items != "" && info.Items != "object" {
						return nil, invalid(p, "elem requires an object condition on an array of objects")
					}
					members := fieldCatalog{}
					for k, x := range f {
						if strings.HasPrefix(k, key+".") {
							members[strings.TrimPrefix(k, key+".")] = x
						}
					}
					val, err = members.filter(inner, p)
				case "in":
					list, ok := val.([]any)
					if !ok || len(list) == 0 {
						return nil, invalid(p, "in requires a nonempty array")
					}
					for j, v := range list {
						err = info.operand(op, v, fmt.Sprintf("%s/%d", p, j))
						if err != nil {
							break
						}
					}
				case "has":
					if info.Type != "array" {
						return nil, mismatch(p, "array", info.Type)
					}
					err = fieldInfo{Type: info.Items}.operand(op, val, p)
				default:
					err = info.operand(op, val, p)
					if op == "!=" {
						m["$exists"] = true
					}
				}
				if err != nil {
					return nil, err
				}
				m[name] = val
			}
			out[key] = m
		}
	}
	return out, nil
}

func (f fieldInfo) operand(op string, v any, path string) error {
	t := scalarType(v)
	if t == "null" && (op == "=" || op == "!=") {
		return nil
	}
	if t == "array" || t == "object" || t == "null" {
		return mismatch(path, "non-null scalar", t)
	}
	if f.Type != "any" && f.Type != "" && t != f.Type && !(f.Type == "number" && t == "integer") {
		return mismatch(path, f.Type, t)
	}
	switch op {
	case "contains", "startsWith", "endsWith":
		if t != "string" {
			return mismatch(path, "string", t)
		}
	case "<", "<=", ">", ">=":
		if t != "string" && t != "number" && t != "integer" {
			return mismatch(path, "string or number", t)
		}
	default:
		if len(f.Enum) > 0 && !slices.ContainsFunc(f.Enum, func(x any) bool { return same(x, v) }) {
			return invalid(path, "not a declared enum value")
		}
	}
	return nil
}

func (q *readRequest) linkTest(r *Reader) (func(*record) bool, error) {
	if q.Link == nil {
		return func(*record) bool { return true }, nil
	}
	dir := str(q.Link["direction"])
	if dir != "in" && dir != "out" {
		return nil, invalid("/link/direction", "use in or out")
	}
	end := "to"
	if dir == "in" {
		end = "from"
	}
	if err := checkKeys(q.Link, "/link", "direction kind status "+end); err != nil {
		return nil, err
	}
	for k, v := range q.Link {
		if str(v) == "" {
			return nil, invalid("/link/"+k, "nonempty string required")
		}
	}
	status := str(q.Link["status"])
	switch status {
	case "", "current", "changed", "untracked", "dangling", "basis_missing":
	default:
		return nil, invalid("/link/status", "unknown reference status")
	}
	kind, other := str(q.Link["kind"]), str(q.Link[end])
	if other != "" {
		if _, err := r.object(other); err != nil {
			return nil, err
		}
	}
	match := func(edge Link) bool {
		l, ok := r.link(edge)
		return ok && (status == "" || status == l.Status) && (kind == "" || kind == l.Kind) && (other == "" || dir == "in" && l.From == other || dir == "out" && l.To == other)
	}
	return func(x *record) bool {
		if dir == "out" {
			return slices.ContainsFunc(r.i.out[x.id], match)
		}
		for _, l := range r.i.in[x.id] {
			if match(*l) {
				return true
			}
		}
		return false
	}, nil
}

func orderValue(a, b any, desc bool) int {
	if a == nil || b == nil {
		if a == b {
			return 0
		}
		if a == nil {
			return 1
		}
		return -1
	}
	n, _ := compare(a, b)
	if desc {
		return -n
	}
	return n
}

func (q *readRequest) find(r *Reader) (Doc, error) {
	f := r.catalog(q.Collection)
	if q.Parent != "" && r.model != nil && r.model.positionField != "" {
		field := r.model.positionField
		if f[field].Source != "schema" {
			return nil, invalid("/parent", "collection has no parent")
		}
		if q.Op == "find" && len(q.Sort) == 0 {
			q.Sort = []string{field}
		}
	}
	if err := q.checkProjection(f); err != nil {
		return nil, err
	}
	// A custom IDField is mapped to the logical id in the visible row.
	condition, err := f.filter(clone(q.Where).(Doc), "/where")
	if err != nil {
		return nil, err
	}
	pred, err := compileFilter(condition)
	if err != nil {
		return nil, invalid("/where", err.Error())
	}
	if search, ok := q.Search.(Doc); ok {
		if err := checkKeys(search, "/search", "all any exclude"); err != nil {
			return nil, err
		}
	}
	search, err := compileSearch(q.Search, r.i.cfg)
	if err != nil {
		return nil, invalid("/search", err.Error())
	}
	match, err := q.linkTest(r)
	if err != nil {
		return nil, err
	}
	if q.Parent != "" {
		if _, err := r.object(q.Parent); err != nil {
			return nil, err
		}
	}
	var agg *aggregation
	var sortKeys [][]string
	if q.Op == "aggregate" {
		agg, err = q.aggregation(f)
		if err != nil {
			return nil, err
		}
	} else {
		for j, key := range q.Sort {
			k := strings.TrimPrefix(key, "-")
			p := fmt.Sprintf("/sort/%d", j)
			info, err := f.single(k, p)
			if err != nil {
				return nil, err
			}
			switch info.Type {
			case "string", "integer", "number", "boolean", "null":
			default:
				return nil, invalid(p, "expected a comparable field")
			}
			sortKeys = append(sortKeys, strings.Split(k, "."))
		}
	}
	type selected struct {
		id   string
		data Doc
		hit  hit
	}
	var rows []selected
	for _, x := range r.i.candidates(Query{Collection: q.Collection, Parent: q.Parent}, false) {
		if x.col != q.Collection || !r.visible(x) || q.Parent != "" && x.parent != q.Parent || !match(x) {
			continue
		}
		d := r.logicalFields(x)
		if _, ok := pred(candidate{d: d}); !ok {
			continue
		}
		var text []leaf
		if q.Search != nil {
			text = r.queryText(x)
		}
		h, ok := search.match(text)
		if !ok {
			continue
		}
		if agg != nil {
			if err := agg.add(d); err != nil {
				return nil, err
			}
		} else {
			rows = append(rows, selected{x.id, d, h})
		}
	}
	if agg != nil {
		return agg.result(q, r)
	}
	slices.SortFunc(rows, func(a, b selected) int {
		for j, k := range sortKeys {
			v1, ok1 := lookup(a.data, k)
			v2, ok2 := lookup(b.data, k)
			if ok1 != ok2 {
				if ok1 {
					return -1
				}
				return 1
			}
			if n := orderValue(v1, v2, q.Sort[j][0] == '-'); n != 0 {
				return n
			}
		}
		return strings.Compare(a.id, b.id)
	})
	return q.page(r, len(rows), func(i int) Doc {
		row := rows[i]
		d := Doc{"id": row.id}
		if len(q.Select) > 0 {
			fields := projectFields(row.data, q.Select)
			delete(fields, "id")
			d["data"] = fields
		}
		row.hit.annotate(d)
		return d
	})
}
