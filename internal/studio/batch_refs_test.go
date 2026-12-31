package studio

import (
	"strings"
	"testing"
)

func TestBatchRefsExactHistoricalAndPending(t *testing.T) {
	s := project(t)
	a := seed(t, s, false)
	m7 := read(t, s, a.board).Children[6]
	call(t, s, "submit", edit(t, s, a.b9, 1, "text", "新版。"))
	call(t, s, "submit", M{"mode": "rebind", "target": a.board, "basis": call(t, s, "checkout", M{"target": a.ep})["basis"], "baseAt": 3, "confirm": true})
	call(t, s, "submit", M{"mode": "edit", "edits": []M{
		{"target": "comments/director.md", "base": 0, "set": M{"text": "核对切点"}, "refs": []M{{"target": a.b8, "kind": "about"}, {"target": m7, "kind": "about", "version": 1}}},
		{"target": "workspace/recheck.md", "base": 0, "set": M{"text": "未授权笔记"}, "refs": []M{{"target": a.b8, "kind": "about"}, {"target": m7, "kind": "about"}}},
	}})
	selectors := []M{{"target": a.b8}, {"target": a.b8, "offset": 1}, {"target": m7, "version": 1}, {"target": m7},
		{"target": a.b9, "version": 1}, {"target": a.b9, "version": 2}, {"target": a.b8, "offset": 2}}
	for _, at := range []int{2, 3, 4, 5} {
		for _, space := range []string{"creative", "both"} {
			result := call(t, s, "batch-refs", M{"targets": selectors, "at": at, "workspace": space, "limit": 1})
			rows := as[[]M](result["items"])
			if len(rows) != len(selectors) {
				t.Fatal(result)
			}
			for i, sel := range selectors {
				r := rows[i]
				if i == 5 && at < 3 {
					if r["error"] != "NOT_FOUND" || integer(result, "missingCount") != 1 {
						t.Fatal(result)
					}
					continue
				}
				expected := call(t, s, "refs", M{"target": sel["target"], "at": at, "workspace": space, "version": integer(sel, "version"), "offset": integer(sel, "offset"), "limit": 1})
				for _, field := range []string{"users", "sources", "nextOffset"} {
					if enc(r[field]) != enc(expected[field]) {
						t.Fatal(at, space, sel, r, expected)
					}
				}
			}
		}
	}
	// A pending edit must not change any of the accepted edges or prose.
	_, raw := rawPath(t, s, "comments/director.md")
	putFile(t, s, "comments/director.md", strings.Replace(string(raw), "核对切点", "未审手改", 1))
	batch := call(t, s, "batch-refs", M{"targets": []string{a.b8, "absent", m7}, "direction": "in"})
	rows := as[[]M](batch["items"])
	if integer(batch, "missingCount") != 1 || len(as[[]M](rows[0]["users"])) != 3 || rows[1]["error"] != "NOT_FOUND" || rows[2]["sources"] != nil ||
		strings.Contains(enc(batch), "workspace/") || len(as[[]M](rows[2]["users"])) != 1 {
		t.Fatal(batch)
	}
	report := call(t, s, "shot-context", M{"target": m7, "neighbors": 0})
	if integer(report, "worktreePending") == 0 || !strings.Contains(enc(report), "核对切点") || strings.Contains(enc(report), "未审手改") ||
		strings.Contains(enc(report), "未授权笔记") || !strings.Contains(enc(report), "\"stale\":true") {
		t.Fatal(report)
	}
}

func TestBatchRefsBoundaries(t *testing.T) {
	s := project(t)
	a := seed(t, s, false)
	note := "workspace/private.md"
	call(t, s, "submit", edit(t, s, note, 0, "text", "只限内部"))
	call(t, s, "submit", M{"mode": "edit", "edits": []M{{"target": a.board, "base": 1, "baseHash": revisionHash(t, s, a.board, 1), "refs": []M{{"kind": "style", "target": note}}}}})
	for _, space := range []string{"creative", "both"} {
		r := call(t, s, "batch-refs", M{"targets": []string{a.board, note}, "direction": "out", "workspace": space})
		rows := as[[]M](r["items"])
		if rows[0]["users"] != nil || strings.Contains(enc(rows[0]), note) != (space == "both") || (rows[1]["error"] == "NOT_FOUND") != (space == "creative") {
			t.Fatal(r)
		}
	}
	for _, v := range []any{nil, "invalid", []M{}, []M{{"id": a.board}}, []M{{"target": a.board, "at": 1}}, []M{{"target": a.board, "version": nil}},
		[]M{{"target": a.board, "offset": -1}}, []string{""}, make([]string, 501)} {
		bad(t, s, "INVALID_REQUEST", "batch-refs", M{"targets": v})
	}
	bad(t, s, "INVALID_REQUEST", "batch-refs", M{"targets": []string{a.board}, "direction": "outgoing"})
	bad(t, s, "INVALID_REQUEST", "batch-refs", M{"targets": []M{{"target": a.board, "offset": 0}}, "direction": "out"})
}

func TestShotContextAssetsAndCast(t *testing.T) {
	s := project(t)
	sc := fixture(t, "screenplay")
	scenes := as[[]M](as[[]M](sc["episodes"])[0]["scenes"])
	scene := scenes[0]
	scene["cast"] = []string{"角色甲"}
	blocks := as[[]M](scene["blocks"])
	blocks[0]["text"] = "角色乙推门，手机里写着「角色丁来过」。"
	scene["blocks"] = blocks
	scenes = append(scenes, M{"key": "s2", "location": "门外", "time": "夜", "setting": "外景", "cast": []string{"角色丁"}, "blocks": []M{{"key": "b11", "kind": "action", "text": "门外下雨。"}}})
	sc["episodes"] = []M{{"key": "e1", "title": "一", "scenes": scenes}}
	ep := str(as[M](call(t, s, "submit", M{"product": sc})["keys"]), "e1")
	board := call(t, s, "submit", M{"product": fixture(t, "storyboard"), "basis": call(t, s, "checkout", M{"target": ep})["basis"]})
	shot := str(as[M](board["keys"]), "m1")
	seedAssets(t, s)
	call(t, s, "submit", M{"mode": "edit", "edits": []M{{"target": malletID, "base": 1, "baseHash": revisionHash(t, s, malletID, 1), "refs": []M{
		{"target": shot, "kind": "of_shot"}, {"target": gateID, "kind": "setting"},
	}}}})
	call(t, s, "submit", edit(t, s, shot, 1, "action", "手机屏幕上的字「角色丁」，角色乙探头。"))
	report := oneBoard(t, s, M{"target": shot, "neighbors": 0})
	linked := as[[]M](as[[]M](report["shots"])[0]["related"])
	if len(linked) != 1 || linked[0]["stale"] != true || as[[]Link](linked[0]["assets"])[0].Target != gateID {
		t.Fatal(linked)
	}
	if report["termHits"] != nil || report["hints"] != nil {
		t.Fatal(report)
	}
	search := oneBoard(t, s, M{"target": board["id"], "terms": []string{"角色乙", "角色丁", "角色丙"}})
	hits := enc(search["termHits"])
	for _, term := range []string{"角色乙", "角色丁", "角色丙"} {
		if !strings.Contains(hits, term) {
			t.Fatal(hits)
		}
	}
	if !strings.Contains(hits, "speaker") || !strings.Contains(hits, "cast") || !strings.Contains(hits, "action") {
		t.Fatal(hits)
	}

}
