package studio

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func v2Script(t *testing.T, s *Store) (M, M) {
	t.Helper()
	scene := func(key string, blocks ...M) M {
		return M{"key": key, "location": "门厅", "time": "夜", "setting": "内", "cast": []string{"甲", "乙"}, "blocks": blocks}
	}
	spoken := func(key, text string) M { return M{"kind": "dialogue", "key": key, "speaker": "甲", "text": text} }
	script := M{"format": "screenplay/1", "title": "回声", "episodes": []M{{"key": "e", "title": "等一等", "scenes": []M{
		scene("s1", spoken("a", "等等！"), spoken("b", "听，"), spoken("c", "门外。"), spoken("d", "等等！"), M{"kind": "action", "key": "move", "text": "灯亮了。"}),
		scene("s2", spoken("e2", "等等！"), spoken("e3", "别过去。")),
	}}}}
	result := call(t, s, "submit", M{"product": script})
	keys := as[M](result["keys"])
	return as[M](call(t, s, "checkout", M{"target": keys["e"]})["basis"]), keys
}

func v2Product(scenes ...M) M { return M{"format": "storyboard/2", "scenes": scenes} }

func TestStoryboardV2ScenesAndPictures(t *testing.T) {
	s := project(t)
	basis, _ := v2Script(t, s)
	shots := []M{}
	for mask := 1; mask <= 7; mask++ {
		f := M{"duration": json.Number("0.001")}
		for bit, k := range []string{"start", "action", "end"} {
			if mask&(1<<bit) != 0 {
				f[k] = fmt.Sprintf("%s%d", k, mask)
			}
		}
		shots = append(shots, f)
	}
	draft := v2Product(M{"scene": "门厅", "shots": shots}, M{"scene": "门厅", "shots": []M{}}, M{"scene": "门厅", "shots": []M{{}, {"audio": []M{{"text": "啊！"}}}}})
	result := call(t, s, "submit", M{"product": draft, "basis": basis})
	scenes := as[[]M](result["scenes"])
	if len(scenes) != 3 || scenes[0]["key"] == scenes[1]["key"] || integer(scenes[1], "count") != 0 {
		t.Fatal(scenes)
	}
	board := str(result, "id")
	view := oneBoard(t, s, M{"target": board, "targetMs": 60000})
	timing := as[M](view["timing"])
	if integer(timing, "estimatedShots") != 7 || integer(timing, "knownDurationMs") != 7 || timing["durationMs"] != nil || timing["differenceMs"] != nil || integer(timing, "voicedShots") != 1 || integer(timing, "spokenChars") != 1 || integer(timing, "targetMs") != 60000 {
		t.Fatal(timing)
	}
	for _, issue := range []string{"emptyScene", "missingPicture", "missingDuration", "unknownSpeaker"} {
		if !strings.Contains(enc(view["review"]), issue) {
			t.Fatal(issue, view)
		}
	}
	if strings.Contains(enc(view["review"]), "灯亮了") {
		t.Fatal("unlinked actions should not trigger dialogue checks")
	}
	for _, badTarget := range []any{0, -1, false, 1.5, "60"} {
		bad(t, s, "INVALID_REQUEST", "shot-context", M{"target": board, "targetMs": badTarget})
	}
	saved := as[[]M](as[M](call(t, s, "checkout", M{"target": board})["product"])["scenes"])
	if enc(saved[1]["shots"]) != "[]" {
		t.Fatal(saved)
	}
	rows := as[[]M](view["shots"])
	text := str(call(t, s, "export", M{"target": board, "format": "text"}), "content")
	if strings.Count(text, "画面：") != 3 || strings.Contains(text, "→  →") || strings.Contains(text, "固定") {
		t.Fatal(text)
	}
	for i, shot := range as[[]M](saved[0]["shots"]) {
		if shot["key"] != rows[i]["key"] || rows[i]["sceneKey"] != scenes[0]["key"] || integer(rows[i], "endMs") != i+1 {
			t.Fatal(rows[i])
		}
		delete(shot, "key")
		if enc(shot) != enc(shots[i]) {
			t.Fatal(shot, shots[i])
		}
	}
	for _, fmt := range []string{"md", "csv"} {
		body := str(call(t, s, "export", M{"target": board, "format": fmt}), "content")
		for _, shot := range shots {
			if !strings.Contains(body, visualText(shot)) {
				t.Fatal(fmt, body, shot)
			}
		}
	}
}

func TestStoryboardV2Decisions(t *testing.T) {
	s := project(t)
	basis, keys := v2Script(t, s)
	line := func(text string) M { return M{"speaker": "甲", "text": text} }
	sound := func(text string) M { return M{"action": "门动了", "duration": 1.5, "audio": []M{line(text)}} }
	joined := sound("听！门外")
	joined["audio"] = []M{line("听！门外"), {"text": "嗯", "speaker": "乙", "note": "电话"}}
	joined["links"] = []M{{"kind": "added", "cue": 1}}
	shot := sound("等等")
	draft := v2Product(M{"scene": "门厅", "shots": []M{shot}}, M{"scene": "门厅", "scriptScenes": []string{"s1"}, "shots": []M{shot, joined, sound("别过去"), sound("正在改写")}})
	result := call(t, s, "submit", M{"basis": basis, "product": draft})
	board := str(result, "id")
	review := func() []M { return as[[]M](oneBoard(t, s, M{"target": board})["shots"]) }
	rows := review()
	match := func(row M, i int) M { return as[[]M](row["matches"])[i] }
	for _, n := range []int{0, 1, 3, 4} {
		if len(as[[]M](rows[n]["matches"])) != 0 || len(as[[]Link](rows[n]["refs"])) > 0 || len(as[[]M](rows[n]["audio"])) == 0 {
			t.Fatal(rows[n])
		}
	}
	m := match(rows[2], 0)
	if m["status"] != "automatic" || enc(m["targets"]) != enc([]string{"b", "c"}) || match(rows[2], 1)["status"] != "added" || enc(rows[2]["spokenChars"]) != "4" {
		t.Fatal(rows[2])
	}
	if users := call(t, s, "refs", M{"target": keys["c"]})["users"]; len(as[[]M](users)) != 0 {
		t.Fatal(users)
	}
	id := str(rows[1], "id")
	decision := func(target string) []M { return []M{{"kind": "audio", "target": target, "cue": 0}} }
	set := func(field string, v any) {
		call(t, s, "submit", edit(t, s, id, read(t, s, id).Version, field, v))
	}
	set("links", decision("a"))
	if m := match(review()[1], 0); m["status"] != "confirmed" || enc(m["targets"]) != enc([]string{"a"}) {
		t.Fatal(m)
	}
	set("links", decision("d"))
	set("audio", []M{{"speaker": "甲", "text": "等等", "note": "压低声音"}})
	if links := read(t, s, id).Refs; len(links) != 1 || links[0].Target != keys["d"] {
		t.Fatal(links)
	}
	set("audio", []M{{"speaker": "乙", "text": "等等"}})
	if obj := read(t, s, id); len(obj.Refs) != 0 || obj.Fields["links"] != nil || obj.Fields["durationMs"] == nil || obj.Fields["action"] != "门动了" {
		t.Fatal(obj)
	}
	set("links", []M{{"kind": "unlinked", "cue": 0}})
	if m := match(review()[1], 0); m["status"] != "unlinked" || m["candidates"] != nil {
		t.Fatal(m)
	}
	set("links", nil)
	set("duration", nil)
	if row := review()[1]; row["durationMs"] != nil || row["links"] != nil || row["endMs"] != nil || row["audio"] == nil || row["action"] == nil {
		t.Fatal(row)
	}
	set("duration", 1.001)
	if row := review()[1]; integer(row, "durationMs") != 1001 || integer(row, "endMs") != 2501 {
		t.Fatal(row)
	}
	call(t, s, "check", nil)
}
func TestStoryboardV2RejectsInvalidAndAtomic(t *testing.T) {
	s := project(t)
	basis, _ := v2Script(t, s)
	create := func(shot M) M {
		return M{"basis": basis, "product": v2Product(M{"scene": "门厅", "shots": []M{shot}})}
	}
	prefix := "/product/scenes/0/shots/0/"
	for _, test := range []struct {
		shot  M
		field string
	}{
		{M{"duration": -2}, "duration"},
		{M{"duration": 0}, "duration"},
		{M{"duration": 0.0001}, "duration"},
		{M{"duration": "4"}, "duration"},
		{M{"duration": nil}, "duration"},
		{M{"duration": json.Number("9007199254740.992")}, "duration"},
		{M{"durationMs": 4}, "durationMs"},
		{M{"visual": "画面"}, "visual"},
		{M{"subtitles": []M{}}, "subtitles"},
		{M{"sources": []string{"a"}}, "sources"},
		{M{"audio": []M{{"speaker": "乙"}}}, "audio/0/text"},
		{M{"audio": []M{{"text": "在", "speaker": 4}}}, "audio/0/speaker"},
		{M{"audio": []M{{"text": "在", "use": "a"}}}, "audio/0/use"},
		{M{"links": []M{{"kind": "source"}}}, "links/0/target"},
		{M{"links": []M{{"kind": "audio", "cue": 0, "target": "a"}}}, "links/0/cue"},
		{M{"links": []M{{"kind": "source", "target": "other"}}}, "links/0/target"},
		{M{"audio": []M{{"text": "在"}}, "links": []M{{"kind": "audio", "target": "move", "cue": 0}}}, "links/0/target"},
		{M{"audio": []M{{"text": "在"}}, "links": []M{{"kind": "added"}, {"kind": "audio", "target": "a", "cue": 0}}}, "links/1/kind"},
	} {
		response := exercise(s, request("submit", create(test.shot)))
		err := as[M](response["error"])
		if response["ok"] == true || err["path"] != prefix+test.field || err["code"] != "INVALID_FORMAT" && err["code"] != "INVALID_REFERENCE" {
			t.Errorf("%s field %s: %s", enc(test.shot), test.field, enc(response))
		}
	}
	bad(t, s, "INVALID_FORMAT", "submit", M{"basis": basis, "product": M{"format": "storyboard/1", "shots": []M{{"visual": "旧版"}}}})
	bad(t, s, "INVALID_FORMAT", "schema", M{"format": "storyboard/1"})
	bad(t, s, "INVALID_FORMAT", "submit", M{"basis": basis, "product": v2Product(M{"scene": "门厅", "shots": []M{{"duration": json.Number("9007199254740.991")}, {"duration": 0.001}}})})
	if through := integer(call(t, s, "brief", nil), "through"); through != 1 {
		t.Fatalf("failed write changed commit %d", through)
	}
	result := call(t, s, "submit", create(M{"action": "黑场", "duration": 1}))
	id := str(as[[]M](result["shots"])[0], "id")
	board := str(result, "id")
	scene := as[[]M](result["scenes"])[0]
	for _, set := range []M{{"duration": 1, "durationMs": 2}, {"durationMs": 1.5}, {"durationMs": 0}, {"duration": false}, {"audio": []M{{"speaker": "甲"}}}} {
		bad(t, s, "INVALID_FORMAT", "submit", M{"mode": "edit", "edits": []M{
			{"target": board, "base": 1, "baseHash": revisionHash(t, s, board, 1), "set": M{"extra": M{"label": "待撤回"}}},
			{"target": id, "base": 1, "baseHash": revisionHash(t, s, id, 1), "set": set},
		}})
	}
	for _, next := range []M{{"scene": "新", "count": 1}, {"key": scene["key"], "scene": "门厅", "count": 0}, {"key": scene["key"], "scene": "门厅", "count": -1}, {"key": scene["key"], "scene": "门厅", "count": "1"}} {
		bad(t, s, "INVALID_FORMAT", "submit", edit(t, s, board, 1, "scenes", []M{next}))
	}
	bad(t, s, "INVALID_FORMAT", "submit", edit(t, s, board, 1, "scenes", []M{scene, {"scene": "新", "count": 0, "key": read(t, s, id).Key}}))
	bad(t, s, "INVALID_REFERENCE", "submit", edit(t, s, board, 1, "insert", M{"scene": scene["key"], "shots": []M{{}, {"links": []M{{"kind": "scene", "target": "bad"}}}}}))
	if cur := read(t, s, board); cur.Version != 1 || len(cur.Children) != 1 || read(t, s, id).Version != 1 || integer(call(t, s, "brief", nil), "through") != 2 {
		t.Fatal(cur)
	}
	call(t, s, "check", nil)
}

func TestStoryboardV2CopySplitAndMerge(t *testing.T) {
	s := project(t)
	basis, _ := v2Script(t, s)
	original := v2Product(M{"scene": "门厅", "shots": []M{{"key": "old", "action": "门开，灯亮。", "duration": 2.3}}})
	result := call(t, s, "submit", M{"product": original, "basis": basis})
	board := str(result, "id")
	scene := as[[]M](result["scenes"])[0]
	first := read(t, s, str(as[M](result["keys"]), "old"))
	call(t, s, "submit", edit(t, s, board, 1, "scenes", []M{scene, {"scene": "门厅", "count": 0}}))
	secondScene := as[[]M](read(t, s, board).Fields["scenes"])[1]
	copyRequest := func(match string) M {
		return edit(t, s, board, 2, "insert", M{"scene": secondScene["key"], "shots": []M{{"copy": M{"key": "old", "ifMatch": match}}}})
	}
	bad(t, s, "VERSION_CONFLICT", "submit", copyRequest("stale"))
	proposal := copyRequest(matchToken(first))
	proposal["mode"] = "candidate"
	candidate := call(t, s, "submit", proposal)
	if len(read(t, s, board).Children) != 1 {
		t.Fatal("candidate published an insert")
	}
	receipt := call(t, s, "adopt", M{"confirm": true, "candidate": candidate["candidate"]})
	newShot := as[[]M](as[[]M](receipt["written"])[0]["inserted"])[0]
	clone := read(t, s, str(newShot, "id"))
	if clone.ID == first.ID || clone.Key == first.Key || enc(clone.Fields) != enc(first.Fields) || integer(newShot, "number") != 2 {
		t.Fatal(clone)
	}
	own := func(o *Object) M { return M{"target": o.ID, "version": o.Version, "hash": o.Hash()} }
	alternative := func(path string, source []M, shots []M, outputs ...string) M {
		return M{"basis": basis, "product": v2Product(M{"scene": "门厅", "shots": shots}), "records": []M{{"path": path, "text": "拆合来源，重新核对声音和造型", "uses": source, "outputs": outputs}}}
	}
	split := alternative("workspace/split.md", []M{own(first)}, []M{{"key": "left", "action": "门开。"}, {"key": "right", "action": "灯亮。"}}, "left", "right")
	cut := call(t, s, "submit", split)
	keys := as[M](cut["keys"])
	left, right := read(t, s, str(keys, "left")), read(t, s, str(keys, "right"))
	merge := alternative("workspace/merge.md", []M{own(left), own(right)}, []M{{"key": "together", "action": "门刚打开，灯就亮了。"}}, "together")
	merged := call(t, s, "submit", merge)
	for doc, targets := range map[string][]string{"workspace/split.md": {first.ID, left.ID, right.ID}, "workspace/merge.md": {left.ID, right.ID, str(as[M](merged["keys"]), "together")}} {
		refs := read(t, s, doc).Refs
		for _, target := range targets {
			if !strings.Contains(enc(refs), target) {
				t.Fatal(doc, refs)
			}
		}
	}
	if strings.Contains(enc(call(t, s, "export", M{"target": merged["id"], "format": "json"})), "拆合来源") {
		t.Fatal("private evidence in public output")
	}
	call(t, s, "submit", edit(t, s, first.ID, 1, "action", "另一版。"))
	bad(t, s, "INPUT_CHANGED", "submit", alternative("workspace/stale.md", []M{own(first)}, []M{{"key": "again"}}, "again"))
	bad(t, s, "NOT_FOUND", "read", M{"target": "workspace/stale.md"})
	if len(read(t, s, board).Children) != 2 || read(t, s, clone.ID).Version != 1 || read(t, s, first.ID).Version != 2 {
		t.Fatal("original board changed")
	}
	call(t, s, "check", nil)
}
func TestStoryboardV2RebindAfterInsert(t *testing.T) {
	s := project(t)
	basis, keys := v2Script(t, s)
	line := M{"action": "门边有人。", "duration": 1.5, "audio": []M{{"speaker": "甲", "text": "别过去！"}}}
	product := v2Product(M{"scene": "门厅", "scriptScenes": []string{"s2"}, "shots": []M{line}})
	result := call(t, s, "submit", M{"product": product, "basis": basis})
	id := str(result, "id")
	original := as[[]M](result["shots"])[0]
	anchor := str(as[[]M](result["scenes"])[0], "key")
	ref := str(original, "id")
	call(t, s, "submit", edit(t, s, id, 1, "insert", M{"scene": anchor, "before": original["key"], "shots": []M{{"action": "望向窗外。", "duration": 1.2}}}))
	call(t, s, "submit", edit(t, s, str(keys, "e3"), 1, "text", "回来啊。"))
	call(t, s, "submit", edit(t, s, str(keys, "move"), 1, "text", "灯灭了。"))
	changes := func(delta any) {
		t.Helper()
		seen := map[string]M{}
		for _, change := range as[[]M](delta) {
			seen[str(change, "key")] = change
		}
		if seen["e3"]["scope"] != "shots" || enc(seen["e3"]["shots"]) != "[2]" || !strings.Contains(enc(seen["e3"]["before"]), "别过去。") ||
			!strings.Contains(enc(seen["e3"]["after"]), "回来啊。") || seen["move"]["scope"] != "scene" || seen["move"]["scene"] != "s1" {
			t.Fatal(delta)
		}
	}
	changes(oneBoard(t, s, M{"target": id})["pendingScriptChanges"])
	req := M{"mode": "rebind", "baseAt": 5, "target": id, "basis": call(t, s, "checkout", M{"target": keys["e"]})["basis"], "confirm": true}
	plan := as[M](call(t, s, "preview", req)["plan"])
	changes(plan["scriptChanges"])
	if enc(plan["updatedShots"]) != "[]" {
		t.Fatal(plan)
	}
	call(t, s, "submit", req)
	view := oneBoard(t, s, M{"target": id, "after": 2, "selection": "affected", "neighbors": 0, "targetMs": 3000})
	changes(view["basisChanges"])
	if integer(as[M](view["timing"]), "differenceMs") != -300 {
		t.Fatal(view["timing"])
	}
	row := as[[]M](view["shots"])[1]
	if row["id"] != ref || integer(row, "previousNumber") != 1 || row["basisSuggested"] != true || row["basisChanged"] != nil || integer(row, "version") != 1 ||
		!strings.Contains(enc(row["audio"]), "别过去！") || len(as[[]Link](row["refs"])) > 0 {
		t.Fatal(row)
	}
	summary := oneBoard(t, s, M{"target": id, "summaryOnly": true, "after": 2})
	if strings.Contains(enc(summary), "回来啊") || strings.Contains(enc(summary), "别过去") {
		t.Fatal("summary included original dialogue", summary)
	}
	old := oneBoard(t, s, M{"target": id, "at": 2})
	if len(as[[]M](old["shots"])) != 1 || !strings.Contains(enc(old["shots"]), "automatic") {
		t.Fatal(old)
	}
	call(t, s, "check", nil)
}
func TestStoryboardV2MultiBoardDurationLimit(t *testing.T) {
	s := project(t)
	basis, _ := v2Script(t, s)
	create := func() string {
		shots := []M{{"duration": 1}, {"duration": 0.001, "audio": []M{{"text": "甲"}, {"text": "乙"}, {"text": "丙"}, {"text": "丁"}}}}
		result := call(t, s, "submit", M{"basis": basis, "product": v2Product(M{"scene": "门厅", "shots": shots})})
		return str(as[[]M](result["shots"])[0], "id")
	}
	a, b := create(), create()
	batch := func(duration any) M {
		return M{"mode": "edit", "edits": []M{
			{"target": a, "base": 1, "baseHash": revisionHash(t, s, a, 1), "set": M{"action": "不能部分保存"}},
			{"target": b, "base": 1, "baseHash": revisionHash(t, s, b, 1), "set": M{"durationMs": duration}},
		}}
	}
	for _, op := range []string{"validate", "preview", "submit"} {
		for _, mode := range []string{"candidate", "edit"} {
			req := batch(maxDurationMs)
			req["mode"] = mode
			bad(t, s, "INVALID_FORMAT", op, req)
		}
	}
	if read(t, s, a).Version != 1 || read(t, s, b).Version != 1 {
		t.Fatal("partial multi-board save")
	}
	summary := as[M](call(t, s, "submit", batch(maxDurationMs-1))["summary"])
	issues := as[[]M](summary["review"])
	if integer(summary, "reviewCount") != 11 || len(issues) != 10 || issues[0]["board"] == nil || summary["timing"] != nil {
		t.Fatal(summary)
	}
	out := oneBoard(t, s, M{"target": b})
	if integer(as[M](out["timing"]), "durationMs") != maxDurationMs {
		t.Fatal(out)
	}
	call(t, s, "check", nil)
}
func TestStoryboardV2FormalSceneBoundaries(t *testing.T) {
	s := project(t)
	basis, _ := v2Script(t, s)
	product := v2Product(
		M{"scene": "门厅", "scriptScenes": []string{"s1"}, "shots": []M{{"action": "门开。", "duration": 1.001}}},
		M{"scene": "门厅", "scriptScenes": []string{"s2"}, "shots": []M{{"end": "灯灭。"}}},
	)
	result := call(t, s, "submit", M{"basis": basis, "product": product})
	board := str(result, "id")
	approved := call(t, s, "checkout", M{"target": board})["product"]
	approve(t, s, board)
	scenes := as[[]M](result["scenes"])
	first, second := read(t, s, board).Children[0], read(t, s, board).Children[1]
	scenes[0]["count"], scenes[1]["count"] = 0, 2
	call(t, s, "submit", M{"mode": "edit", "edits": []M{
		{"target": board, "base": 1, "baseHash": revisionHash(t, s, board, 1), "order": []string{second, first}, "set": M{"scenes": scenes}},
		{"target": second, "base": 1, "baseHash": revisionHash(t, s, second, 1), "set": M{"duration": 2, "end": nil, "action": "灯亮。"}},
	}})
	current := oneBoard(t, s, M{"target": board})
	rows := as[[]M](current["shots"])
	if rows[0]["id"] != second || rows[1]["sceneKey"] != scenes[1]["key"] || integer(as[M](current["timing"]), "durationMs") != 3001 {
		t.Fatal(current)
	}
	if got := call(t, s, "checkout", M{"target": board, "formalVersion": 1})["product"]; enc(got) != enc(approved) {
		t.Fatal(got)
	}
	req := M{"op": "restore", "formalVersion": 1, "target": board, "scope": "tree"}
	preview := rawOK(t, s, req)
	req["previewId"], req["session"], req["requestId"], req["confirm"] = preview["previewId"], claim(t, s, "agent/test"), id(), true
	rawOK(t, s, req)
	rawOK(t, s, M{"op": "unlock", "session": req["session"]})
	if got := call(t, s, "checkout", M{"target": board})["product"]; enc(got) != enc(approved) {
		t.Fatal(got)
	}
	if read(t, s, second).Version != 3 || read(t, s, first).Version != 1 {
		t.Fatal("unexpected revisions on restore")
	}
	split := call(t, s, "submit", M{"mode": "edit", "edits": []M{{"target": first, "base": 1, "baseHash": revisionHash(t, s, first, 1), "set": M{"action": nil, "start": "门开。"}}}})
	if integer(as[M](split["summary"]), "pictureChanged") != 1 {
		t.Fatal(split)
	}
	call(t, s, "check", nil)
}
