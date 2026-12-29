package docdb

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
)

type metric struct {
	alias string
	sum   []string // nil counts rows
}

type bucket struct {
	key    []any
	values []int64
}

type aggregation struct {
	paths   [][]string
	metrics []metric
	groups  map[string]*bucket
}

func (q *readRequest) aggregation(f fieldCatalog) (*aggregation, error) {
	if len(q.Metrics) < 1 || len(q.Metrics) > 32 {
		return nil, invalid("/metrics", "expected 1–32 named metrics")
	}
	a := &aggregation{groups: map[string]*bucket{}}
	for j, k := range q.GroupBy {
		p := fmt.Sprintf("/groupBy/%d", j)
		field, err := f.single(k, p)
		if err != nil {
			return nil, err
		}
		switch field.Type {
		case "string", "boolean", "integer":
		default:
			return nil, invalid(p, "group keys must be strings, booleans or integers")
		}
		a.paths = append(a.paths, strings.Split(k, "."))
	}
	for _, alias := range keys(q.Metrics) {
		p := "/metrics" + pointer([]string{alias})
		m, ok := q.Metrics[alias].(Doc)
		if !ok || len(m) != 1 || alias == "" || strings.HasPrefix(alias, "-") {
			return nil, invalid(p, "expected a single named count or sum")
		}
		item := metric{alias: alias}
		if m["count"] != true {
			k := str(m["sum"])
			if k == "" {
				return nil, invalid(p, "expected count:true or sum with a field")
			}
			field, err := f.single(k, p+"/sum")
			if err != nil {
				return nil, err
			}
			if field.Type != "integer" && field.Type != "number" {
				return nil, mismatch(p+"/sum", "integer", field.Type)
			}
			item.sum = strings.Split(k, ".")
		}
		a.metrics = append(a.metrics, item)
	}
	for j, k := range q.Sort {
		if _, ok := q.Metrics[strings.TrimPrefix(k, "-")]; !ok {
			return nil, invalid(fmt.Sprintf("/sort/%d", j), "sort by a metric alias")
		}
	}
	if len(a.paths) == 0 {
		a.groups["[]"] = &bucket{key: []any{}, values: make([]int64, len(a.metrics))}
	}
	return a, nil
}

func (a *aggregation) add(row Doc) error {
	key := make([]any, len(a.paths))
	for j, path := range a.paths {
		v, _ := lookup(row, path)
		if v == nil {
			return &RequestError{Code: "MISSING_VALUE", Path: fmt.Sprintf("/groupBy/%d", j), Message: "missing or null group key"}
		}
		if v == json.Number("-0") {
			v = json.Number("0")
		}
		key[j] = v
	}
	token := encodedString(key)
	b := a.groups[token]
	if b == nil {
		b = &bucket{key: key, values: make([]int64, len(a.metrics))}
		a.groups[token] = b
	}
	for i, m := range a.metrics {
		n := int64(1)
		if m.sum != nil {
			v, _ := lookup(row, m.sum)
			p := "/metrics" + pointer([]string{m.alias, "sum"})
			if v == nil {
				return &RequestError{Code: "MISSING_VALUE", Path: p, Message: "missing or null summand"}
			}
			num, ok := v.(json.Number)
			if !ok {
				return mismatch(p, "integer", scalarType(v))
			}
			var err error
			if scalarType(num) != "integer" {
				return mismatch(p, "integer", "number")
			}
			n, err = num.Int64()
			if err != nil || n > 0 && b.values[i] > math.MaxInt64-n || n < 0 && b.values[i] < math.MinInt64-n {
				return &RequestError{Code: "OVERFLOW", Path: p, Message: "sum must fit int64"}
			}
		}
		b.values[i] += n
	}
	return nil
}

func (a *aggregation) result(q *readRequest, r *Reader) (Doc, error) {
	rows := make([]*bucket, 0, len(a.groups))
	for _, b := range a.groups {
		rows = append(rows, b)
	}
	var order []int
	for _, k := range q.Sort {
		order = append(order, slices.IndexFunc(a.metrics, func(m metric) bool { return m.alias == strings.TrimPrefix(k, "-") }))
	}
	slices.SortFunc(rows, func(x, y *bucket) int {
		for j, i := range order {
			if n := cmp.Compare(x.values[i], y.values[i]); n != 0 {
				if q.Sort[j][0] == '-' {
					return -n
				}
				return n
			}
		}
		for j, k := range x.key {
			if n := orderValue(k, y.key[j], false); n != 0 {
				return n
			}
		}
		return strings.Compare(encodedString(x.key), encodedString(y.key))
	})
	return q.page(r, len(rows), func(i int) Doc {
		b := rows[i]
		group, metrics := Doc{}, Doc{}
		for j, k := range q.GroupBy {
			group[k] = b.key[j]
		}
		for j, m := range a.metrics {
			metrics[m.alias] = b.values[j]
		}
		return Doc{"group": group, "metrics": metrics}
	})
}
