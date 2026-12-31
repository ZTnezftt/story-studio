// Package asset implements the local, read-only production catalog and planner.
// Only the caller can execute Studio operations. Plans are ordinary proposals.
package asset

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"story.studio/headless/internal/studio"
)

type M = studio.M
type Read func(string, M) M
type set map[string]bool
type index map[string]M
type pin struct {
	id      string
	version int
}

const (
	element   = "element-v4"
	usageType = "shot-use-v4"
	styleType = "art-style-v1"
	styleID   = "assets/art-style-v1/global.json"
)

var (
	kinds = []string{"character", "prop", "location"}
	roles = []string{"setting", "visible", "screen", "voice"}
	slug  = regexp.MustCompile("^[a-z][a-z0-9_-]{0,79}$")
)

type problem struct{ code, path, msg string }

func fail(code, path, msg string) { panic(problem{code, path, msg}) }
func need(ok bool, msg string) {
	if !ok {
		fail("", "", msg)
	}
}
func txt(a any) string         { s, _ := a.(string); return s }
func str(m M, k string) string { return txt(m[k]) }
func obj(a any) M              { m, _ := a.(M); return m }
func data(m M) M               { return obj(m["data"]) }
func has(m M, k string) bool   { _, ok := m[k]; return ok }
func num(x any) int {
	switch v := x.(type) {
	case int:
		return v
	case json.Number:
		n, e := strconv.Atoi(string(v))
		if e == nil {
			return n
		}
	}
	return -1
}
func add(m M, k string, n int) { v, _ := m[k].(int); m[k] = v + n }
func pick(m M, keys ...string) M {
	o := M{}
	for _, k := range keys {
		if has(m, k) {
			o[k] = m[k]
		}
	}
	return o
}
func merge(a, b M) M { m := maps.Clone(a); maps.Copy(m, b); return m }
func rows(x any) []M {
	switch v := x.(type) {
	case []M:
		return v
	case []any:
		out := make([]M, len(v))
		for i, a := range v {
			out[i] = obj(a)
			need(out[i] != nil, "需要对象数组")
		}
		return out
	case nil:
		return nil
	}
	fail("", "", "需要对象列表")
	return nil
}
func first(x any) M {
	a := rows(x)
	need(len(a) == 1, "读取结果与指定对象不符")
	return a[0]
}
func stringsOf(x any) []string {
	if a, ok := x.([]string); ok {
		return a
	}
	a, _ := x.([]any)
	out := make([]string, len(a))
	for i, v := range a {
		out[i] = txt(v)
	}
	return out
}
func keys(s set) []string { return slices.Sorted(maps.Keys(s)) }
func members(a ...string) set {
	s := set{}
	for _, x := range a {
		s[x] = true
	}
	return s
}
func (s set) any(a ...string) bool {
	for _, x := range a {
		if s[x] {
			return true
		}
	}
	return false
}
func (s set) sorted() []string { return append([]string{}, keys(s)...) }
func keyed(a []M, k string) index {
	out := index{}
	for _, m := range a {
		out[str(m, k)] = m
	}
	return out
}
func asset(x any) string {
	k := txt(x)
	need(slug.MatchString(k), fmt.Sprint("无效的元素短名 ", x))
	return "assets/" + element + "/" + k + ".json"
}
func short(id string) string {
	return strings.TrimSuffix(id[strings.LastIndexByte(id, '/')+1:], ".json")
}
func usage(id string) string { return "assets/" + usageType + "/s-" + id + ".json" }
func refs(o M, types ...string) []M {
	out := []M{}
	for _, r := range rows(o["refs"]) {
		if slices.Contains(types, str(r, "kind")) {
			out = append(out, r)
		}
	}
	return out
}
func parent(o M) string {
	for _, r := range rows(o["refs"]) {
		if r["kind"] == "variant_of" {
			return str(r, "target")
		}
	}
	return ""
}
func base(o M) any {
	if p := parent(o); p != "" {
		return short(p)
	}
	return nil
}
func changed(o M) []M {
	out := []M{}
	for _, r := range rows(o["refs"]) {
		if r["version"] != r["observedVersion"] {
			out = append(out, r)
		}
	}
	return out
}
func labels(o M) []string {
	d := data(o)
	return append([]string{str(d, "name")}, stringsOf(d["aliases"])...)
}
func wire(m M) M {
	b, e := json.Marshal(m)
	need(e == nil, "回执编码失败")
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	var out M
	need(d.Decode(&out) == nil, "回执格式错误")
	return out
}

type library struct {
	read                     Read
	head, selection          M
	at                       int
	chosen                   set
	cards, boards, boardRows index
	cardIDs, boardIDs        []string
	episodes                 map[int][]string
	history                  map[pin]M
	effects                  map[pin]set
	graph                    *graph
}

func (l *library) call(op string, r M) M {
	reply := l.read(op, r)
	if reply["ok"] != true {
		e := obj(reply["error"])
		fail("", "", fmt.Sprintf("%s %v %v", op, e["code"], e["message"]))
	}
	return data(reply)
}
func (l *library) pages(op, field string, r M) []M {
	out := []M{}
	r["limit"] = 500
	for offset := 0; ; {
		r["offset"] = offset
		page := l.call(op, r)
		out = append(out, rows(page[field])...)
		if !has(page, "nextOffset") {
			return out
		}
		next := num(page["nextOffset"])
		need(next > offset, "分页位置无效")
		offset = next
	}
}
func (l *library) catalog(r M) []M { r["at"] = l.at; return l.pages("catalog", "items", r) }
func (l *library) users(id, space string) []M {
	return l.pages("refs", "users", M{"target": id, "at": l.at, "workspace": space})
}
func (l *library) one(id string) M {
	return first(l.call("catalog", M{"target": id, "at": l.at})["items"])
}
func (l *library) prior(p pin) M {
	if l.history[p] == nil {
		l.history[p] = first(l.call("catalog", M{"target": p.id, "version": p.version})["items"])
	}
	return l.history[p]
}
func (l *library) dependencies() *graph {
	if l.graph == nil {
		l.graph = newGraph(l.cards, l.cardIDs)
	}
	return l.graph
}
func (l *library) loadBoards() {
	if l.boards != nil {
		return
	}
	l.boards, l.boardRows, l.episodes = index{}, index{}, map[int][]string{}
	pos := index{}
	for _, s := range l.catalog(M{"kind": "screenplay", "fields": []string{"id"}}) {
		for i, ep := range l.catalog(M{"parent": s["id"], "fields": []string{"id", "title"}}) {
			pos[str(ep, "id")] = M{"episode": i + 1, "title": ep["title"], "episodeId": ep["id"], "script": s["id"]}
			l.episodes[i+1] = nil
		}
	}
	for _, b := range l.catalog(M{"kind": "storyboard", "fields": []string{"id", "refs", "children", "childCount"}}) {
		id := str(b, "id")
		links := refs(b, "basis")
		need(len(links) == 1 && pos[str(links[0], "target")] != nil, "缺少分镜依据 "+id)
		ep := pos[str(links[0], "target")]
		n := num(ep["episode"])
		l.episodes[n] = append(l.episodes[n], id)
		l.boardIDs = append(l.boardIDs, id)
		l.boardRows[id] = b
		l.boards[id] = merge(ep, M{"board": id, "shots": b["childCount"]})
	}
}
func (l *library) shots(id string, fields ...string) []M {
	l.loadBoards()
	need(l.boards[id] != nil, "找不到分镜根 "+id+"，请用 asset boards 核对 board")
	return l.catalog(M{"parent": id, "fields": append([]string{"id"}, fields...)})
}
func (l *library) episode(n int) []string {
	l.loadBoards()
	ids, ok := l.episodes[n]
	need(ok, fmt.Sprintf("没有第 %d 集，请用 catalog 核对剧本集序", n))
	return ids
}
func (l *library) locate(n int, b string) string {
	ids := l.episode(n)
	need(len(ids) > 0, fmt.Sprintf("第 %d 集已有剧本，尚无分镜。请先用 asset boards 核对已登记的稿件", n))
	choices := strings.Join(ids, "、")
	if b != "" {
		need(slices.Contains(ids, b), fmt.Sprintf("第 %d 集没有指定的 --board，请选择 %s", n, choices))
		return b
	}
	need(len(ids) == 1, fmt.Sprintf("第 %d 集有多份独立分镜，请用 --board 指定 %s", n, choices))
	return ids[0]
}
func (l *library) resolve(term string) string {
	if l.cards[term] != nil {
		return term
	}
	if slug.MatchString(term) && l.cards[asset(term)] != nil {
		return asset(term)
	}
	found := ""
	for k, c := range l.cards {
		if slices.Contains(labels(c), term) {
			need(found == "", "v4 资产重名，请用 asset find 检索后指定短名")
			found = k
		}
	}
	if found == "" {
		fail("NOT_FOUND", "/name", "v4 资产不存在或名称未精确匹配，请用 asset find 检索 "+term+" 后指定短名")
	}
	return found
}
func (l *library) style() M {
	for _, r := range l.catalog(M{"type": styleType}) {
		if r["id"] == styleID {
			return r
		}
	}
	return nil
}
func (l *library) find(text, kind string) []M {

	text = foldName(text)
	out := []M{}
	for _, id := range l.cardIDs {
		c := l.cards[id]
		d := data(c)
		if kind != "" && d["kind"] != kind {
			continue
		}
		for _, label := range append(labels(c), short(id)) {
			if strings.Contains(foldName(label), text) {
				out = append(out, M{"key": short(id), "name": d["name"], "kind": d["kind"], "version": c["version"], "parent": base(c), "depth": l.dependencies().depth[id]})
				break
			}
		}
	}
	return out
}
func (l *library) overview(summary bool) M {
	style := l.style()
	if summary {
		counts := M{"character": 0, "prop": 0, "location": 0}
		for _, c := range l.cards {
			add(counts, str(data(c), "kind"), 1)
		}
		return M{"hasStyle": style != nil, "counts": counts}
	}
	result := M{"style": nil, "character": []M{}, "prop": []M{}, "location": []M{}}
	for _, row := range l.find("", "") {
		k := str(row, "kind")
		if slices.Contains(kinds, k) {
			result[k] = append(rows(result[k]), row)
		}
	}
	if style != nil {
		result["style"] = data(style)["description"]
		result["styleInfo"] = pick(style, "id", "version", "hash", "protected", "refs")
	}
	return result
}
func (l *library) card(name string, version int) M {
	k := l.resolve(name)
	o := l.cards[k]
	if version > 0 {
		need(version <= num(o["version"]), "资产版本超出范围")
		o = l.prior(pin{k, version})
	}
	out := pick(o, "id", "version", "hash", "protected", "refs")
	out["data"] = merge(data(o), M{"key": short(k)})
	return out
}
func (l *library) why(name string) M {
	id := l.resolve(name)
	reasons := []M{}
	for _, r := range l.users(id, "both") {
		if r["kind"] == "about" && strings.HasPrefix(str(r, "id"), "workspace/assets/derivations/") {
			note := obj(wire(l.call("read", M{"target": r["id"], "version": r["version"]}))["object"])
			reasons = append(reasons, M{"path": r["id"], "version": r["usesVersion"], "text": obj(note["fields"])["text"]})
		}
	}
	slices.SortStableFunc(reasons, func(a, b M) int { return num(a["version"]) - num(b["version"]) })
	return M{"key": short(id), "current": l.cards[id]["version"], "reasons": reasons}
}

func Run(read Read, op string, a M) (out M, err error) {
	defer func() {
		if v := recover(); v != nil {
			p, ok := v.(problem)
			if !ok {
				panic(v)
			}
			err = fmt.Errorf("%s", p.msg)
			out = nil
			if p.code != "" {
				out = M{"code": p.code, "path": p.path, "message": p.msg}
			}
		}
	}()
	l := &library{read: read, cards: index{}, history: map[pin]M{}, effects: map[pin]set{}}
	l.head = wire(l.call("brief", M{"limit": 1}))
	l.at = num(l.head["through"])
	if sel := obj(a["selection"]); sel != nil {
		l.selection = wire(l.call("export", merge(sel, M{"preview": true, "episodeIndex": true})))
		need(reflect.DeepEqual(l.selection["selection"], wire(sel)), "选稿与保存点不符，请重新预览")
		l.at = num(l.selection["at"])
		l.chosen = set{}
		for _, id := range obj(l.selection["boardByEpisode"]) {
			l.chosen[txt(id)] = true
		}
	}
	name := str(a, "name")
	if op == "read" && a["for-plan"] != true && slug.MatchString(name) {
		id := asset(name)
		reply := read("catalog", M{"target": id, "at": l.at})
		if reply["ok"] == true {
			l.cards[id] = first(data(reply)["items"])
		}
	}
	if len(l.cards) == 0 {
		for _, c := range l.catalog(M{"type": element}) {
			id := str(c, "id")
			l.cardIDs = append(l.cardIDs, id)
			l.cards[id] = c
		}
	}
	if op == "plan" {
		return l.plan(str(a, "file")), nil
	}
	if a["for-plan"] == true {
		return l.template(op, a), nil
	}
	out = M{"project": l.head["project"], "at": l.at, "edition": "v4", "pendingFiles": pending(l.head)}
	if l.selection != nil {
		out["scope"] = "selection"
		out["editHead"] = l.selection["editHead"]
		out["target"] = l.selection["target"]
		out["currentThrough"] = l.head["through"]
	}
	v := num(a["version"])
	summary := a["summary"] == true
	switch op {
	case "read":
		maps.Copy(out, l.card(name, v))
	case "overview":
		out["data"] = l.overview(summary)
	case "find":
		out["data"] = l.find(str(a, "text"), str(a, "kind"))
	case "show":
		out["data"] = l.show(name)
	case "why":
		out["data"] = l.why(name)
	case "resolve":
		k := l.resolve(name)
		mode := "current"
		if v > 0 {
			mode = "recorded"
			need(v <= num(l.cards[k]["version"]), "资产版本超出范围")
		} else {
			v = num(l.cards[k]["version"])
		}
		out["data"] = M{"key": short(k), "mode": mode, "nodes": l.expand([]pin{{k, v}}, mode == "recorded")}
	case "boards":
		l.loadBoards()
		bs := []M{}
		for _, id := range l.boardIDs {
			bs = append(bs, l.boards[id])
		}
		out["data"] = bs
	case "shot":
		out["data"] = l.shot(a)
	case "uses":
		out["data"] = l.uses(a)
	case "compare":
		out["data"] = l.compare(a)
	case "audit":
		out["data"] = l.audit(summary)
	default:
		fail("", "", "未知资产操作 "+op)
	}
	return out, nil
}
func pending(head M) bool {
	return len(rows(head["pendingFiles"])) > 0
}
