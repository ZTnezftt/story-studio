package asset

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
)

func diff(a, b M) set {
	s := set{}
	for k, v := range a {
		if !reflect.DeepEqual(v, b[k]) {
			s[k] = true
		}
	}
	for k := range b {
		if !has(a, k) {
			s[k] = true
		}
	}
	return s
}
func speakers(d M) []string {
	s := []string{}
	for _, c := range rows(d["audio"]) {
		s = append(s, str(c, "speaker"))
	}
	return s
}
func nonAudio(d M) []M {
	out := []M{}
	for _, c := range rows(d["links"]) {
		if !has(c, "cue") {
			out = append(out, c)
		}
	}
	return out
}
func mediaChanges(a, b M) set {
	s := set{}
	for k := range diff(a, b) {
		switch k {
		case "durationMs":
			s["timing"] = true
		case "audio":
			if slices.Equal(speakers(a), speakers(b)) {
				s["audioText"] = true
			} else {
				s["speaker"] = true
			}
		case "links":
			if reflect.DeepEqual(nonAudio(a), nonAudio(b)) {
				s["audioLinks"] = true
			} else {
				s["source"] = true
			}
		case "sound":
			s["sound"] = true
		default:
			s["picture"] = true
		}
	}
	if len(s) == 0 {
		s["reference"] = true
	}
	return s
}
func production(s set, role string) bool {
	if s.any("design", "picture", "speaker", "source") {
		return true
	}
	if role == "voice" {
		return s["voice"]
	}
	return s["visual"]
}
func (l *library) cardDelta(p pin) (set, []pin) {
	now := l.cards[p.id]
	old := now
	if p.version != num(now["version"]) {
		old = l.prior(p)
	}
	impacts := set{}
	var related []pin
	for f := range diff(data(old), data(now)) {
		switch f {
		case "voice", "visual", "aliases":
			impacts[f] = true
		default:
			impacts["design"] = true
		}
	}
	before, after := linksByID(rows(old["refs"])), linksByID(rows(now["refs"]))
	if len(before) != len(after) {
		impacts["source"] = true
	}
	for e, r := range before {
		if after[e] == nil {
			impacts["source"] = true
			continue
		}
		prior, observed := refPin(r), pin{e.id, num(after[e]["observedVersion"])}
		if e.kind == "variant_of" || e.kind == "component" {
			related = append(related, prior)
			continue
		}
		if prior == observed {
			continue
		}
		a, b := l.prior(prior), l.prior(observed)
		switch {
		case e.kind == "evidence" && a["kind"] == "shot":
			s := mediaChanges(data(a), data(b))
			if s["speaker"] {
				delete(s, "speaker")
				s["evidenceSpeaker"] = true
			}
			maps.Copy(impacts, s)
		case e.kind == "evidence" && a["kind"] == "block" && (data(a)["kind"] == "dialogue" || data(a)["kind"] == "narration"):
			s := diff(data(a), data(b))
			delete(s, "text")
			if len(s) == 0 {
				impacts["audioText"] = true
			} else {
				impacts["source"] = true
			}
		default:
			impacts["source"] = true
		}
	}
	return impacts, related
}

// Cache inherited effects by the actual revision, not only the asset name.
func (l *library) changes(p pin) set {
	if s := l.effects[p]; s != nil {
		return s
	}
	stack := []pin{p}
	ids := []pin{}
	edges := map[pin][]pin{}
	direct := map[pin]set{}
	for len(stack) > 0 {
		i := len(stack) - 1
		k := stack[i]
		stack = stack[:i]
		if l.effects[k] != nil || direct[k] != nil {
			continue
		}
		c := l.cards[k.id]
		if c == nil {
			l.effects[k] = members("source")
			continue
		}
		if k.version == num(c["version"]) && !l.dependencies().review[k.id] {
			l.effects[k] = set{}
			continue
		}
		ids = append(ids, k)
		var child []pin
		direct[k], child = l.cardDelta(k)
		stack = append(stack, child...)
		edges[k] = child
	}
	for k, deps := range edges {
		for _, d := range deps {
			if s := l.effects[d]; s != nil {
				maps.Copy(direct[k], s)
			}
		}
		edges[k] = slices.DeleteFunc(deps, func(d pin) bool { return l.effects[d] != nil })
	}
	for _, k := range ordered(ids, edges) {
		s := direct[k]
		for _, d := range edges[k] {
			maps.Copy(s, l.effects[d])
		}
		if len(s) == 0 {
			s["reference"] = true
		}
		l.effects[k] = s
	}
	return l.effects[p]
}
func (l *library) cardReview(id string) bool {
	s := l.changes(pin{id, num(l.cards[id]["version"])})
	return production(s, "visible") || production(s, "voice")
}
func (l *library) binding(shot, item M) M {
	delta := M{}
	impacts, reasons := set{}, set{}
	if a := refs(item, "of_shot"); len(a) == 1 && a[0]["target"] == shot["id"] && num(a[0]["version"]) < num(shot["version"]) {
		before, after := data(l.prior(refPin(a[0]))), data(shot)
		fields := diff(before, after)
		delta["changedFields"], delta["durationOnly"] = fields.sorted(), len(fields) == 1 && fields["durationMs"]
		if x, y := speakers(before), speakers(after); !slices.Equal(x, y) {
			delta["speakerChange"] = M{"before": x, "after": y}
		}
		impacts = mediaChanges(before, after)
		if impacts.any("picture", "speaker") {
			reasons["binding"] = true
		}
		if impacts.any("audioLinks", "source") {
			reasons["source"] = true
		}
	}
	for _, link := range refs(item, roles...) {
		s := l.changes(refPin(link))
		maps.Copy(impacts, s)
		if production(s, str(link, "kind")) {
			if link["version"] != link["observedVersion"] {
				reasons["binding"] = true
			} else {
				reasons["dependency"] = true
			}
		}
	}
	if len(changed(shot)) != 0 {
		reasons["source"], impacts["source"] = true, true
	}
	delta["reasons"], delta["impacts"] = reasons.sorted(), impacts.sorted()
	return delta
}
func containsNumber(v any, n int) bool {
	if a, ok := v.([]int); ok {
		return slices.Contains(a, n)
	}
	a, _ := v.([]any)
	return slices.ContainsFunc(a, func(x any) bool { return num(x) == n })
}
func (l *library) shot(a M) M {
	ep, n := num(a["episode"]), num(a["number"])
	bid := l.locate(ep, str(a, "board"))
	count := num(l.boards[bid]["shots"])
	need(n >= 1 && n <= count, fmt.Sprintf("第 %d 集镜号 %d 超出范围，请指定 1 到 %d", ep, n, count))
	s := first(l.call("catalog", M{"at": l.at, "parent": bid, "offset": n - 1, "limit": 1})["items"])
	id := str(s, "id")
	view := first(wire(l.call("shot-context", M{"target": id, "at": l.at, "outline": true, "neighbors": 0}))["items"])
	picture := first(view["shots"])
	k := usage(id)
	var item M
	for _, r := range l.users(id, "creative") {
		if r["id"] == k && r["kind"] == "of_shot" {
			item = l.one(k)
			break
		}
	}
	out := M{"board": bid, "episode": ep, "number": n, "shotId": id, "key": s["key"], "version": s["version"], "picture": picture, "linked": item != nil, "sourceChanges": changed(s), "assets": []M{}}
	parents := stringsOf(picture["sourceScenes"])
	for _, d := range rows(view["pendingScriptChanges"]) {
		scope, scene := str(d, "scope"), str(d, "scene")
		if scope == "shots" && !containsNumber(d["shots"], n) {
			continue
		}
		if scope == "scene" && !slices.Contains(stringsOf(picture["scriptScenes"]), scene) && !slices.Contains(parents, scene) {
			continue
		}
		inferred := scope == "scene" && (d["type"] != "scene" || !slices.Contains(parents, scene) && picture["sceneSource"] == "title")
		field := "sourceChanges"
		if inferred || containsNumber(d["suggestedShots"], n) {
			field = "sourceSuggestions"
		}
		out[field] = append(rows(out[field]), d)
	}
	if item == nil {
		return out
	}
	maps.Copy(out, l.binding(s, item))
	need(data(item)["boardId"] == bid, "关联了其他分镜 "+k)
	maps.Copy(out, M{"mapping": k, "hash": item["hash"], "mappingVersion": item["version"], "usedShotVersion": first(refs(item, "of_shot"))["version"], "changes": changed(item), "detail": str(data(item), "detail")})
	mode := str(a, "expand")
	roots := []pin{}
	for _, r := range refs(item, roles...) {
		p := refPin(r)
		c := l.cards[p.id]
		need(c != nil, fmt.Sprintf("第 %d 集第 %d 镜的资产缺失，请核对 %s", ep, n, p.id))
		impacts := l.changes(p)
		out["assets"] = append(rows(out["assets"]), M{"role": r["kind"], "key": short(p.id), "name": data(c)["name"], "used": r["version"], "current": c["version"], "parent": base(c), "changes": changed(c), "impacts": impacts.sorted(), "review": production(impacts, str(r, "kind"))})
		if mode != "recorded" {
			p.version = num(c["version"])
		}
		roots = append(roots, p)
	}
	if mode != "" {
		out["expansion"] = M{"mode": mode, "nodes": l.expand(roots, mode == "recorded")}
	}
	return out
}
