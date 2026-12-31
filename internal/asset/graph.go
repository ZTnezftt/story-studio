package asset

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

type edge struct{ id, kind string }
type graph struct {
	order   []string
	depth   map[string]int
	review  set
	reverse map[string][]edge
}

// Preserve input order among ready nodes. A deep chain never consumes a
// goroutine stack. A cycle is reported with the actual dependency path.
func ordered[T comparable](ids []T, edges map[T][]T) []T {
	parents := map[T][]T{}
	waiting := map[T]int{}
	out := []T{}
	for _, id := range ids {
		waiting[id] = len(edges[id])
		if waiting[id] == 0 {
			out = append(out, id)
		}
		for _, dep := range edges[id] {
			parents[dep] = append(parents[dep], id)
		}
	}
	for i := 0; i < len(out); i++ {
		for _, id := range parents[out[i]] {
			waiting[id]--
			if waiting[id] == 0 {
				out = append(out, id)
			}
		}
	}
	if len(out) != len(ids) {
		for _, id := range ids {
			if waiting[id] == 0 {
				continue
			}
			seen := map[T]int{}
			path := []string{}
			for {
				if i, ok := seen[id]; ok {
					fail("", "", "循环依赖 "+strings.Join(append(path[i:], fmt.Sprint(id)), " → "))
				}
				seen[id] = len(path)
				path = append(path, fmt.Sprint(id))
				found := false
				for _, k := range edges[id] {
					if waiting[k] > 0 {
						id = k
						found = true
						break
					}
				}
				need(found, "依赖不完整")
			}
		}
	}
	return out
}
func declared(d M) []M {
	out := []M{}
	if has(d, "base") {
		out = append(out, M{"kind": "variant_of", "target": asset(d["base"])})
	}
	a, ok := d["references"].([]any)
	need(ok, "references 必须是列表")
	seen := map[[3]string]bool{}
	targets := set{}
	for _, v := range a {
		m := obj(v)
		need(m != nil && len(pick(m, "asset", "role", "note")) == len(m), "引用只接受 asset、role 和可选 note")
		k := asset(m["asset"])
		role, note := str(m, "role"), str(m, "note")
		need(strings.TrimSpace(role) != "", "缺少引用用途 "+k)
		need(!has(m, "note") || strings.TrimSpace(note) != "", "引用说明为空 "+k)
		need(m["asset"] != d["base"], "组成引用与派生来源重复 "+k)
		id := [3]string{k, role, note}
		need(!seen[id], "重复引用 "+k)
		seen[id] = true
		if !targets[k] {
			targets[k] = true
			out = append(out, M{"kind": "component", "target": k})
		}
	}
	return out
}
func linkID(r M) edge { return edge{str(r, "target"), str(r, "kind")} }
func linksByID(a []M) map[edge]M {
	m := map[edge]M{}
	for _, r := range a {
		m[linkID(r)] = r
	}
	return m
}
func deps(c M) []M { return refs(c, "variant_of", "component") }
func newGraph(cards index, ids []string) *graph {
	g := &graph{depth: map[string]int{}, review: set{}, reverse: map[string][]edge{}}
	edges := map[string][]string{}
	for _, id := range ids {
		c := cards[id]
		actual := deps(c)
		expected := linksByID(declared(data(c)))
		for _, r := range actual {
			e := linkID(r)
			need(expected[e] != nil, "资产正文和版本引用不一致 "+id)
			delete(expected, e)
			need(cards[e.id] != nil, "缺少被引用资产 "+e.id+" ← "+id)
			if e.kind == "variant_of" {
				need(data(c)["kind"] == data(cards[e.id])["kind"], "派生须与来源同类 "+id)
			}
			edges[id] = append(edges[id], e.id)
			g.reverse[e.id] = append(g.reverse[e.id], edge{id, e.kind})
		}
		need(len(expected) == 0, "资产正文和版本引用不一致 "+id)
	}
	g.order = ordered(ids, edges)
	for _, k := range g.order {
		if p := parent(cards[k]); p != "" {
			g.depth[k] = 1 + g.depth[p]
		}
		if len(changed(cards[k])) > 0 || g.review.any(edges[k]...) {
			g.review[k] = true
		}
	}
	return g
}

type paths map[string][]M

func (g *graph) consumers(id string, components, detail bool) paths {
	queue := []string{id}
	p := paths{id: {}}
	for i := 0; i < len(queue); i++ {
		src := queue[i]
		for _, e := range g.reverse[src] {
			if _, ok := p[e.id]; ok || e.kind == "component" && !components {
				continue
			}
			p[e.id] = []M{}
			if detail {
				p[e.id] = append([]M{{"kind": e.kind, "target": short(src)}}, p[src]...)
			}
			queue = append(queue, e.id)
		}
	}
	return p
}
func (l *library) expand(stack []pin, recorded bool) []M {
	l.dependencies()
	records := map[pin]M{}
	edges := map[pin][]pin{}
	ids := []pin{}
	for len(stack) > 0 {
		i := len(stack) - 1
		p := stack[i]
		stack = stack[:i]
		if records[p] != nil {
			continue
		}
		c := l.cards[p.id]
		if p.version != num(c["version"]) {
			need(recorded, "展开时版本不匹配 "+p.id)
			c = l.prior(p)
		}
		records[p] = c
		ids = append(ids, p)
		for _, r := range deps(c) {
			k := str(r, "target")
			v := num(r["version"])
			if !recorded {
				v = num(l.cards[k]["version"])
			}
			edges[p] = append(edges[p], pin{k, v})
		}
		stack = append(stack, edges[p]...)
	}
	out := []M{}
	for _, p := range ordered(ids, edges) {
		c := records[p]
		d := data(c)
		resolved := map[string]int{}
		for _, r := range edges[p] {
			resolved[short(r.id)] = r.version
		}
		node := pick(d, "name", "kind", "profile", "visual", "voice", "description")
		node["key"], node["version"] = short(p.id), p.version
		if k := short(parent(c)); k != "" {
			node["base"] = M{"asset": k, "version": resolved[k]}
		}
		for _, r := range rows(d["references"]) {
			node["references"] = append(rows(node["references"]), merge(r, M{"version": resolved[str(r, "asset")]}))
		}
		out = append(out, node)
	}
	return out
}
func (l *library) show(name string) M {
	k := l.resolve(name)
	c := l.cards[k]
	out := pick(c, "id", "version", "hash", "protected", "data", "refs")
	variants, by, ev := []M{}, []string{}, []M{}
	g := l.dependencies()
	for _, e := range g.reverse[k] {
		o := l.cards[e.id]
		if e.kind == "component" {
			by = append(by, short(e.id))
		} else {
			variants = append(variants, M{"key": short(e.id), "name": data(o)["name"], "version": o["version"]})
		}
	}
	for _, r := range refs(c, "evidence") {
		o := l.prior(refPin(r))
		d := data(o)
		text := str(d, "text")
		if text == "" {
			var a []string
			for _, f := range []string{"start", "action", "end"} {
				if has(d, f) {
					a = append(a, str(d, f))
				}
			}
			text = strings.Join(a, " → ")
		}
		if text == "" {
			text = str(d, "location")
		}
		if text == "" {
			text = str(d, "title")
		}
		row := pick(o, "kind", "key", "id", "version")
		chars := []rune(text)
		row["excerpt"] = string(chars[:min(len(chars), 150)])
		ev = append(ev, row)
	}
	maps.Copy(out, M{"variants": variants, "referencedBy": by, "evidence": ev, "depth": g.depth[k], "review": l.cardReview(k), "referenceChanged": g.review[k]})
	return out
}
func refPin(r M) pin { return pin{str(r, "target"), num(r["version"])} }
func sameLinks(a, b []M) bool {
	if len(a) != len(b) {
		return false
	}
	i := linksByID(a)
	return slices.IndexFunc(b, func(r M) bool { s := i[linkID(r)]; return s == nil || num(s["version"]) != num(r["version"]) }) < 0
}
