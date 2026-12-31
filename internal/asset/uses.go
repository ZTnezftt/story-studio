package asset

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"story.studio/headless/third_party/docdb"
	"strings"
)

type match struct {
	links []M
	item  M
}
type query struct {
	key, role string
	paths     paths
	boards    []string
	found     map[string]map[string]match
}

func (l *library) batchKey(name string, i int) string {
	defer func() {
		if v := recover(); v != nil {
			if p, ok := v.(problem); ok {
				if p.code == "" {
					p.code = "INVALID_REQUEST"
				}
				fail(p.code, fmt.Sprintf("/batch/%d/name", i), fmt.Sprintf("--batch 第 %d 项：%s", i+1, p.msg))
			}
			panic(v)
		}
	}()
	return l.resolve(name)
}
func (l *library) usageRows() []M {
	items := l.catalog(M{"type": usageType, "fields": []string{"id", "refPins", "data"}})
	for _, item := range items {
		item["refs"] = item["refPins"]
		delete(item, "refPins")
	}
	return items
}
func (l *library) uses(a M) any {
	batch, related, detail := has(a, "batch"), a["related"] == true, a["detail"] == true
	items := []any{pick(a, "name")}
	if batch {
		var x any
		if err := docdb.Decode([]byte(str(a, "batch")), &x); err != nil {
			if errors.Is(err, docdb.ErrDuplicateKey) {
				fail("INVALID_REQUEST", "/batch", "--batch JSON 重复键")
			}
			fail("INVALID_REQUEST", "/batch", "--batch 需要 JSON 数组")
		}
		items, _ = x.([]any)
		if len(items) < 1 || len(items) > 100 {
			fail("INVALID_REQUEST", "/batch", "--batch 需要 1 至 100 项")
		}
	}
	queries := make([]query, len(items))
	consumers := map[string][]int{}
	for i, item := range items {
		q := obj(item)
		name := str(q, "name")
		if len(q) != len(pick(q, "name", "role")) || strings.TrimSpace(name) == "" || has(q, "role") && (has(a, "role") || !slices.Contains(roles, str(q, "role"))) {
			fail("INVALID_REQUEST", fmt.Sprintf("/batch/%d", i), fmt.Sprintf("--batch 第 %d 项需要 name，可选 role 为 setting、visible、screen、voice，不能重复指定 --role", i+1))
		}
		var k string
		if batch {
			k = l.batchKey(name, i)
		} else {
			k = l.resolve(name)
		}
		p := paths{k: {}}
		if a["exact"] != true {
			p = l.dependencies().consumers(k, related, detail && related)
		}
		queries[i] = query{key: k, role: cmp.Or(str(q, "role"), str(a, "role")), paths: p, found: map[string]map[string]match{}}
		for t := range p {
			consumers[t] = append(consumers[t], i)
		}
	}
	var selected set
	if ep := num(a["episode"]); ep > 0 {
		selected = members(l.episode(ep)...)
		need(l.selection == nil || ep <= num(l.selection["episodes"]), fmt.Sprintf("所选剧本没有第 %d 集", ep))
	}
	l.loadBoards()
	for _, item := range l.usageRows() {
		b := str(data(item), "boardId")
		if selected != nil && !selected[b] || l.selection != nil && !l.chosen[b] {
			continue
		}
		need(l.boards[b] != nil, str(item, "id")+" 的 boardId 无匹配分镜，请用 asset boards 核对")
		matches := map[int][]M{}
		for _, r := range refs(item, roles...) {
			for _, i := range consumers[str(r, "target")] {
				if role := queries[i].role; role == "" || r["kind"] == role {
					matches[i] = append(matches[i], r)
				}
			}
		}
		if len(matches) == 0 {
			continue
		}
		pins := refs(item, "of_shot")
		need(len(pins) == 1, str(item, "id")+" 应有一条 of_shot，请核对镜头绑定")
		for i, used := range matches {
			q := &queries[i]
			if q.found[b] == nil {
				q.boards = append(q.boards, b)
				q.found[b] = map[string]match{}
			}
			q.found[b][str(pins[0], "target")] = match{used, item}
		}
	}
	cache := map[string][]M{}
	results := []M{}
	for _, q := range queries {
		groups, episodes := []M{}, []M{}
		byEp := index{}
		total := 0
		for _, b := range q.boards {
			if cache[b] == nil {
				if detail {
					cache[b] = l.shots(b, "key", "refs", "version", "data")
				} else {
					for _, id := range stringsOf(l.boardRows[b]["children"]) {
						cache[b] = append(cache[b], M{"id": id})
					}
				}
			}
			shots := []any{}
			for i, s := range cache[b] {
				m, ok := q.found[b][str(s, "id")]
				if !ok {
					continue
				}
				if !detail {
					shots = append(shots, i+1)
					continue
				}
				row := l.binding(s, m.item)
				row["no"], row["id"], row["key"], row["review"] = i+1, s["id"], s["key"], len(stringsOf(row["reasons"])) > 0
				names := []string{}
				via := M{}
				for _, r := range m.links {
					t := str(r, "target")
					names = append(names, str(r, "kind")+":"+short(t))
					if related {
						via[short(t)] = q.paths[t]
					}
				}
				row["roles"] = names
				if related {
					row["via"] = via
				}
				shots = append(shots, row)
			}
			need(len(shots) == len(q.found[b]), "关联镜头不在分镜中 "+b)
			info := l.boards[b]
			id := str(info, "episodeId")
			groups = append(groups, M{"episode": info["episode"], "board": b, "shots": shots})
			if byEp[id] == nil {
				byEp[id] = pick(info, "episode", "episodeId")
				episodes = append(episodes, byEp[id])
			}
			add(byEp[id], "count", len(shots))
			add(byEp[id], "boards", 1)
			total += len(shots)
		}
		row := M{"key": short(q.key), "count": total, "episodeCount": len(episodes)}
		if data(l.cards[q.key])["kind"] == "location" && q.role != "setting" {
			row["hint"] = "主拍摄空间请查 --role setting，屏内出现请查 --role screen。"
		}
		order := func(x, y M) int {
			return cmp.Or(num(x["episode"])-num(y["episode"]), strings.Compare(str(x, "episodeId"), str(y, "episodeId")))
		}
		if a["episodes"] == true {
			slices.SortStableFunc(episodes, order)
			row["episodes"] = episodes
		} else if a["count"] != true {
			slices.SortStableFunc(groups, order)
			row["groups"] = groups
		}
		if !batch {
			return row
		}
		row["role"] = nil
		if q.role != "" {
			row["role"] = q.role
		}
		results = append(results, row)
	}
	return results
}
