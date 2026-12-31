package asset

import (
	"fmt"
	"iter"
	"maps"
	"slices"
	"strings"
)

type evidence map[string][]string

func observe(names set, e evidence, literal bool) set {
	out := set{}
	if len(names) == 0 {
		return out
	}
	for field, values := range e {
		for _, v := range values {
			if !literal && (field == "speaker" || field == "cast") {
				if names[strings.TrimSpace(v)] {
					out[field] = true
					break
				}
				continue
			}
			for label := range names {
				if strings.Contains(v, label) {
					out[field] = true
					break
				}
			}
			if out[field] {
				break
			}
		}
	}
	return out
}
func castOnly(scene M, names set) bool {
	if !observe(names, evidence{"cast": stringsOf(scene["cast"])}, false)["cast"] {
		return false
	}
	for _, b := range rows(scene["blocks"]) {
		if names[strings.TrimSpace(str(b, "speaker"))] {
			return false
		}
		if b["kind"] == "action" {
			for name := range names {
				if strings.Contains(str(b, "text"), name) {
					return false
				}
			}
		}
	}
	return true
}
func observations(shot M, scenes, blocks index) evidence {
	e := evidence{"picture": {str(shot, "start"), str(shot, "action"), str(shot, "end")}, "speaker": speakers(shot)}
	for _, cue := range rows(shot["audio"]) {
		e["audioText"] = append(e["audioText"], str(cue, "text"))
	}
	for _, k := range stringsOf(shot["sources"]) {
		if b := blocks[k]; b["kind"] == "action" {
			e["action"] = append(e["action"], str(b, "text"))
		}
	}
	for _, k := range stringsOf(shot["scriptScenes"]) {
		e["cast"] = append(e["cast"], stringsOf(scenes[k]["cast"])...)
	}
	return e
}
func discrepancies(hits, roles, maybe set, kind string, text bool) ([]string, []string) {
	var reasons, clues []string
	if kind == "character" {
		if hits["speaker"] && !roles["voice"] {
			reasons = append(reasons, "speakerWithoutVoice")
		}
		if roles["voice"] && !hits["speaker"] && !maybe["speaker"] {
			reasons = append(reasons, "voiceWithoutSpeaker")
		}
	}
	if text {
		if hits["picture"] && !roles.any("visible", "screen") {
			clues = append(clues, "pictureNameOnly")
		}
		if roles["visible"] && !hits["picture"] && !maybe["picture"] {
			clues = append(clues, "visibleNoName")
		}
		if kind == "character" && hits["action"] && !hits["cast"] && !maybe["cast"] && !roles["screen"] {
			clues = append(clues, "actionNameOutsideCast")
		}
	}
	return reasons, clues
}

type families struct {
	roots         map[string]string
	names, shared map[string]set
	order         []string
}

func (l *library) families() families {
	f := families{roots: map[string]string{}, names: map[string]set{}, shared: map[string]set{}}
	owners := map[string]set{}
	for _, k := range l.dependencies().order {
		c := l.cards[k]
		if data(c)["kind"] != "character" && data(c)["kind"] != "prop" {
			continue
		}
		root := k
		if p := parent(c); p != "" {
			root = f.roots[p]
		}
		f.roots[k] = root
		if f.names[root] == nil {
			f.names[root] = set{}
			f.order = append(f.order, root)
		}
		for _, label := range labels(c) {
			s := strings.TrimSpace(label)
			if s == "" {
				continue
			}
			if owners[s] == nil {
				owners[s] = set{}
			}
			owners[s][root] = true
		}
	}
	for label, roots := range owners {
		if len(roots) > 1 {
			f.shared[label] = roots
		} else {
			for id := range roots {
				f.names[id][label] = true
			}
		}
	}
	return f
}
func (l *library) selected(a M) []string {
	l.loadBoards()
	ids := l.boardIDs
	if l.selection != nil {
		ids = []string{}
		for _, ep := range rows(l.selection["episodeIndex"]) {
			if ep["missingBoard"] != true {
				ids = append(ids, str(ep, "board"))
			}
		}
	}
	if ep := num(a["episode"]); ep > 0 {
		if l.selection != nil {
			need(ep <= num(l.selection["episodes"]), fmt.Sprintf("所选剧本没有第 %d 集", ep))
		} else {
			l.episode(ep)
		}
		ids = slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return num(l.boards[id]["episode"]) != ep })
	}
	if b := str(a, "board"); b != "" {
		need(slices.Contains(ids, b), "指定的分镜不在范围内，请用 asset boards 核对入选稿")
		ids = []string{b}
	}
	return ids
}

type cut struct {
	pos             M
	scenes, shots   []M
	byScene, blocks index
}

// Batch the script and shots at each board's own basis, even after rewrites.
func (l *library) cuts(ids []string) iter.Seq2[string, cut] {
	return func(yield func(string, cut) bool) {
		for batch := range slices.Chunk(ids, 20) {
			page := l.call("shot-context", M{"boardIds": batch, "at": l.at, "limit": len(batch), "outline": true, "includeScript": true})
			items := rows(page["items"])
			const mismatch = "分镜清单和选稿不匹配"
			need(len(items) == len(batch), mismatch)
			for i, view := range items {
				id := batch[i]
				need(view["board"] == id, mismatch)
				c := cut{pos: M{"episode": l.boards[id]["episode"], "board": id, "basisAt": view["basisAt"]}, shots: rows(view["shots"]), byScene: index{}, blocks: index{}}
				for _, row := range rows(view["script"]) {
					key := str(row, "key")
					switch row["type"] {
					case "scene":
						c.scenes = append(c.scenes, row)
						c.byScene[key] = row
					case "block":
						c.blocks[key] = row
						scene := c.byScene[str(row, "scene")]
						need(scene != nil, "剧本内容块缺少所属场次")
						scene["blocks"] = append(rows(scene["blocks"]), row)
					}
				}
				if !yield(id, c) {
					return
				}
			}
		}
	}
}
func validBinding(o M, bid, sid string) bool {
	pins := refs(o, "of_shot")
	return data(o)["boardId"] == bid && len(pins) == 1 && pins[0]["target"] == sid
}
func (l *library) compareAll(a M, links index, sample int) M {
	ids := l.selected(a)
	f := l.families()
	summary, text := a["summary"] == true, a["text"] == true
	ambiguous := set{}
	counts, textCounts := M{}, M{}
	gaps, items, clues := []M{}, []M{}, []M{}
	checked, skipped, suspects, total := 0, 0, 0, 0
	for id, c := range l.cuts(ids) {
		silent := map[string]set{}
		for _, s := range c.shots {
			for _, k := range stringsOf(s["scriptScenes"]) {
				if silent[k] != nil {
					continue
				}
				silent[k] = set{}
				for root, names := range f.names {
					if data(l.cards[root])["kind"] == "character" && castOnly(c.byScene[k], names) {
						silent[k][root] = true
					}
				}
			}
		}
		for _, shot := range c.shots {
			sid := str(shot, "id")
			link := links[usage(sid)]
			scenes := stringsOf(shot["scriptScenes"])
			if !validBinding(link, id, sid) {
				skipped++
				for _, k := range scenes {
					clear(silent[k])
				}
				continue
			}
			checked++
			registered := map[string][]M{}
			for _, r := range refs(link, roles...) {
				if root := f.roots[str(r, "target")]; root != "" {
					registered[root] = append(registered[root], r)
				}
			}
			e := observations(shot, c.byScene, c.blocks)
			uncertain := map[string]set{}
			for label, owners := range f.shared {
				matches := observe(members(label), e, false)
				if len(matches) > 0 {
					ambiguous[label] = true
					for root := range owners {
						if uncertain[root] == nil {
							uncertain[root] = set{}
						}
						maps.Copy(uncertain[root], matches)
					}
				}
			}
			flagged := false
			for _, root := range f.order {
				hits := observe(f.names[root], e, false)
				binding := registered[root]
				if len(binding) > 0 || hits.any("picture", "speaker") {
					for _, k := range scenes {
						delete(silent[k], root)
					}
				}
				used := set{}
				for _, r := range binding {
					used[str(r, "kind")] = true
				}
				reasons, contrasts := discrepancies(hits, used, uncertain[root], str(data(l.cards[root]), "kind"), text)
				record := func(counter M, dest *[]M, why []string) {
					for _, r := range why {
						add(counter, r, 1)
					}
					if summary || len(*dest) >= sample {
						return
					}
					bound := []string{}
					for _, r := range binding {
						bound = append(bound, str(r, "kind")+"="+short(str(r, "target")))
					}
					slices.Sort(bound)
					*dest = append(*dest, merge(c.pos, M{"no": shot["number"], "key": shot["key"], "asset": short(root), "bindings": bound, "evidence": hits.sorted(), "reasons": why}))
				}
				if len(reasons) > 0 {
					total += len(reasons)
					flagged = true
					record(counts, &items, reasons)
				}
				if len(contrasts) > 0 {
					record(textCounts, &clues, contrasts)
				}
			}
			if flagged {
				suspects++
			}
		}
		for _, scene := range c.scenes {
			k := str(scene, "key")
			for _, root := range keys(silent[k]) {
				gaps = append(gaps, merge(c.pos, M{"scene": k, "asset": short(root)}))
			}
		}
	}
	out := M{"boardCount": len(ids), "checkedFamilies": len(f.names), "checkedShots": checked, "skippedShots": skipped, "suspectShots": suspects, "findingCount": total, "counts": counts, "ambiguousLabelCount": len(ambiguous), "castGapCount": len(gaps), "notice": "发声按卡名与明确别名核对，合并派生。重名、名单及选用和文字的差异另列。实际出镜请逐镜查画面。"}
	if text {
		out["textCounts"] = textCounts
		if !summary {
			out["textItems"] = clues
		}
	}
	if !summary {
		out["items"], out["omittedFindings"], out["ambiguousLabels"], out["castGaps"] = items, total-len(items), ambiguous.sorted()[:min(sample, len(ambiguous))], gaps[:min(sample, len(gaps))]
	}
	return out
}
func (l *library) compare(a M) M {
	literal, summary, text := a["literal"] == true, a["summary"] == true, a["text"] == true
	if a["all"] == true {
		need(!literal, "--literal 只配合单个待查文字，不能与 --all 同用")
		return l.compareAll(a, keyed(l.usageRows(), "id"), int(^uint(0)>>1))
	}
	name := str(a, "name")
	need(name != "", "asset compare 需要卡名或 --all")
	checkText(name, "名称")
	k := ""
	names, ambiguous := set{}, set{}
	result := M{"key": nil, "scope": "literal", "notice": "仅列原文命中，不判断登记。"}
	if literal {
		names[strings.TrimSpace(name)] = true
	} else {
		k = l.resolve(name)
		f := l.families()
		for _, v := range labels(l.cards[k]) {
			s := strings.TrimSpace(v)
			if f.shared[s] != nil {
				ambiguous[s] = true
			} else if s != "" {
				names[s] = true
			}
		}
		result["key"], result["scope"], result["notice"] = short(k), "direct", "只算本卡直接绑定。画面、动作与声音按卡名和别名匹配，剧本用分镜原依据。词面命中不代表出镜。"
	}
	all := maps.Clone(names)
	maps.Copy(all, ambiguous)
	ids := l.selected(a)
	var links index
	if !literal {
		links = keyed(l.usageRows(), "id")
	}
	counts, examples := M{}, M{}
	flag := func(why string, where M) {
		add(counts, why, 1)
		if !summary && len(rows(examples[why])) < 8 {
			examples[why] = append(rows(examples[why]), where)
		}
	}
	for id, c := range l.cuts(ids) {
		for _, scene := range c.scenes {
			if observe(all, evidence{"cast": stringsOf(scene["cast"])}, literal)["cast"] {
				add(counts, "castScenes", 1)
			}
			if !literal && castOnly(scene, names) {
				flag("castWithoutActionOrSpeech", merge(c.pos, M{"scene": scene["key"]}))
			}
		}
		for _, shot := range c.shots {
			add(counts, "shots", 1)
			sid := str(shot, "id")
			link := links[usage(sid)]
			used := set{}
			if !literal && link == nil {
				add(counts, "unregisteredShots", 1)
			} else if !literal {
				need(validBinding(link, id, sid), "登记与镜头绑定不符，请先核对 asset audit")
				for _, r := range refs(link, roles...) {
					if r["target"] == k {
						used[str(r, "kind")] = true
					}
				}
			}
			where := merge(c.pos, M{"no": shot["number"], "key": shot["key"], "roles": used.sorted()})
			e := observations(shot, c.byScene, c.blocks)
			hits, maybe := observe(names, e, literal), observe(ambiguous, e, false)
			for h := range hits {
				if h != "cast" {
					flag(h, where)
				}
			}
			for h := range maybe {
				if h != "cast" && !hits[h] {
					flag(h, where)
				}
			}
			if literal {
				continue
			}
			if shot["scriptChanged"] == true || len(changed(link)) > 0 {
				flag("versionChanged", where)
			}
			for r := range used {
				add(counts, r, 1)
			}
			if text && hits.any("picture", "audioText") {
				flag("mention", where)
			}
			if link == nil {
				continue
			}
			reasons, clues := discrepancies(hits, used, maybe, str(data(l.cards[k]), "kind"), text)
			for _, r := range append(reasons, clues...) {
				flag(r, where)
			}
		}
	}
	result["labels"], result["boardCount"], result["counts"], result["ambiguousLabels"] = all.sorted(), len(ids), counts, ambiguous.sorted()
	if !summary {
		truncated := set{}
		for k, v := range examples {
			if num(counts[k]) > len(rows(v)) {
				truncated[k] = true
			}
		}
		result["examples"], result["truncated"] = examples, truncated.sorted()
	}
	return result
}
