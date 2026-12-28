package docdb

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

type value struct {
	field string
	v     any
}

// A non-numeric component after an array visits all its elements. Retain
// concrete field paths for highlights, e.g. characters.2.action.
func values(out []value, v any, parts []string, p string) []value {
	if a, ok := v.(refList); ok {
		v = a.unpack()
	}
	if len(parts) == 0 {
		return append(out, value{p, v})
	}
	switch x := v.(type) {
	case Doc:
		if n, ok := x[parts[0]]; ok {
			return values(out, n, parts[1:], pathJoin(p, parts[0]))
		}
	case []any:
		if k, e := strconv.Atoi(parts[0]); e == nil {
			if k >= 0 && k < len(x) {
				return values(out, x[k], parts[1:], pathJoin(p, parts[0]))
			}
		} else {
			for j, n := range x {
				out = values(out, n, parts, pathJoin(p, strconv.Itoa(j)))
			}
		}
	}
	return out
}
func project(v Doc, k string) (any, bool) {
	xs := values(nil, v, strings.Split(k, "."), "")
	if len(xs) == 0 {
		return nil, false
	}
	if len(xs) == 1 {
		return xs[0].v, true
	}
	a := make([]any, len(xs))
	for j, x := range xs {
		a[j] = x.v
	}
	return a, true
}
func compare(a, b any) (int, bool) {
	switch x := a.(type) {
	case json.Number:
		y, ok := b.(json.Number)
		if ok {
			return cmpNumber(x, y), true
		}
	case string:
		y, ok := b.(string)
		if ok {
			return strings.Compare(x, y), true
		}
	case bool:
		y, ok := b.(bool)
		if ok {
			if x == y {
				return 0, true
			}
			if x {
				return 1, true
			}
			return -1, true
		}
	case nil:
		if b == nil {
			return 0, true
		}
	}
	return 0, false
}

type candidate struct {
	d       Doc
	changed bool
}
type predicate func(candidate) (hit, bool)
type testValue func(value) (hit, bool)

func conjunction(ps []predicate) predicate {
	return func(c candidate) (hit, bool) {
		var chosen hit
		for _, p := range ps {
			h, ok := p(c)
			if !ok {
				return hit{}, false
			}
			if h.reason != "" && (chosen.reason == "" || h.reason == "$fuzzy") {
				chosen = h
			}
		}
		return chosen, true
	}
}
func logic(k string, v any) (predicate, error) {
	switch k {
	case "$refsChanged":
		want, ok := v.(bool)
		if !ok {
			return nil, errors.New("$refsChanged expects true or false")
		}
		return func(c candidate) (hit, bool) { return hit{}, c.changed == want }, nil
	case "$not":
		m, ok := v.(Doc)
		if !ok {
			return nil, errors.New("$not requires a filter")
		}
		p, e := compileFilter(m)
		if e != nil {
			return nil, e
		}
		return func(c candidate) (hit, bool) { _, ok := p(c); return hit{}, !ok }, nil
	case "$or", "$and":
		arr, ok := v.([]any)
		if !ok || len(arr) == 0 {
			return nil, fmt.Errorf("%s needs filters", k)
		}
		var ps []predicate
		for _, item := range arr {
			m, ok := item.(Doc)
			if !ok {
				return nil, fmt.Errorf("%s requires objects", k)
			}
			p, e := compileFilter(m)
			if e != nil {
				return nil, e
			}
			ps = append(ps, p)
		}
		if k == "$and" {
			return conjunction(ps), nil
		}
		return func(c candidate) (hit, bool) {
			for _, p := range ps {
				if h, ok := p(c); ok {
					return h, true
				}
			}
			return hit{}, false
		}, nil
	}
	return nil, fmt.Errorf("unknown logical operator %s", k)
}
func compileFilter(filter Doc) (predicate, error) {
	var ps []predicate
	for _, k := range keys(filter) {
		if strings.HasPrefix(k, "$") {
			p, e := logic(k, filter[k])
			if e != nil {
				return nil, e
			}
			ps = append(ps, p)
			continue
		}
		parts := strings.Split(k, ".")
		for _, part := range parts {
			if part == "" {
				return nil, fmt.Errorf("bad field path %q", k)
			}
		}
		opMap, is := filter[k].(Doc)
		useOps := false
		if is {
			for op := range opMap {
				if strings.HasPrefix(op, "$") {
					useOps = true
				}
			}
		}
		if !useOps {
			opMap = Doc{"$eq": filter[k]}
		}
		var tests []testValue
		var exists *bool
		for _, op := range keys(opMap) {
			if op == "$exists" {
				x, ok := opMap[op].(bool)
				if !ok {
					return nil, errors.New("$exists requires boolean")
				}
				exists = &x
				continue
			}
			t, e := compileValue(op, opMap[op])
			if e != nil {
				return nil, fmt.Errorf("%s: %w", k, e)
			}
			tests = append(tests, t)
		}
		ps = append(ps, func(c candidate) (hit, bool) {
			xs := values(nil, c.d, parts, "")
			if exists != nil && *exists != (len(xs) > 0) {
				return hit{}, false
			}
			if len(tests) == 0 {
				return hit{}, true
			}
			// Negative conditions apply to the whole field, including array values.
			for _, op := range []string{"$ne", "$nin"} {
				if arg, yes := opMap[op]; yes {
					for _, x := range xs {
						if equalOrIn(x.v, arg, op == "$nin") {
							return hit{}, false
						}
					}
				}
			}
			if len(xs) == 0 {
				for op := range opMap {
					if op != "$ne" && op != "$nin" && op != "$exists" {
						return hit{}, false
					}
				}
				return hit{}, true
			}
			var attempt func(value) (hit, bool)
			attempt = func(x value) (hit, bool) {
				var h hit
				pass := true
				for _, t := range tests {
					r, ok := t(x)
					if !ok {
						pass = false
						break
					}
					if r.reason != "" {
						h = r
					}
				}
				if pass {
					return h, true
				}
				var best hit
				if a, ok := x.v.([]any); ok {
					for j, v := range a {
						if r, yes := attempt(value{pathJoin(x.field, strconv.Itoa(j)), v}); yes {
							if r.cost == 0 {
								return r, true
							}
							if best.reason == "" || better(r, best) {
								best = r
							}
						}
					}
				}
				return best, best.reason != ""
			}
			var best hit
			for _, x := range xs {
				if h, ok := attempt(x); ok {
					if h.cost == 0 {
						return h, true
					}
					if best.reason == "" || better(h, best) {
						best = h
					}
				}
			}
			return best, best.reason != ""
		})
	}
	return conjunction(ps), nil
}
func equalOrIn(a, b any, many bool) bool {
	if many {
		arr, _ := b.([]any)
		for _, v := range arr {
			if same(a, v) {
				return true
			}
		}
	} else if same(a, b) {
		return true
	}
	if xs, ok := a.([]any); ok {
		for _, x := range xs {
			if equalOrIn(x, b, many) {
				return true
			}
		}
	}
	return false
}
func compileValue(op string, arg any) (testValue, error) {
	switch op {
	case "$contains", "$startsWith", "$endsWith", "$regex", "$like", "$fuzzy":
		m, e := pattern(op, arg)
		if e != nil {
			return nil, e
		}
		return func(x value) (hit, bool) {
			s, ok := x.v.(string)
			if !ok {
				return hit{}, false
			}
			h, ok := m(s)
			h.field = x.field
			return h, ok
		}, nil
	case "$eq", "$ne", "$in", "$nin":
		many := op == "$in" || op == "$nin"
		neg := op == "$ne" || op == "$nin"
		if _, ok := arg.([]any); many && !ok {
			return nil, fmt.Errorf("%s needs an array", op)
		}
		return func(x value) (hit, bool) {
			if neg {
				return hit{}, true
			} // checked across all elements by compileFilter
			if many {
				for _, v := range arg.([]any) {
					if same(x.v, v) {
						return hit{}, true
					}
				}
				return hit{}, false
			}
			return hit{}, same(x.v, arg)
		}, nil
	case "$gt", "$gte", "$lt", "$lte":
		switch arg.(type) {
		case string, json.Number:
		default:
			return nil, fmt.Errorf("%s needs string or number", op)
		}
		return func(x value) (hit, bool) {
			d, ok := compare(x.v, arg)
			return hit{}, ok && (op == "$gt" && d > 0 || op == "$gte" && d >= 0 || op == "$lt" && d < 0 || op == "$lte" && d <= 0)
		}, nil
	case "$elemMatch":
		inner, ok := arg.(Doc)
		if !ok {
			return nil, errors.New("$elemMatch requires an object")
		}
		p, e := compileFilter(inner)
		if e != nil {
			return nil, e
		}
		return func(x value) (hit, bool) {
			a, _ := x.v.([]any)
			for j, it := range a {
				if o, ok := it.(Doc); ok {
					if h, yes := p(candidate{d: o}); yes {
						h.field = pathJoin(pathJoin(x.field, strconv.Itoa(j)), h.field)
						return h, true
					}
				}
			}
			return hit{}, false
		}, nil
	}
	return nil, fmt.Errorf("unknown field operator %q", op)
}
