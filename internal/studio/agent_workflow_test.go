package studio

import (
	"fmt"
	"strings"
	"testing"
)

func TestChangeSummaryReceipts(t *testing.T) {
	s := project(t)
	a := seed(t, s, false)
	check := func(ids []string, target, space string, expected ...string) []M {
		t.Helper()
		r := M{"requestIds": ids, "actor": "", "workspace": space}
		if target != "" {
			r["target"] = target
		}
		data := call(t, s, "change-summary", r)
		rows := as[[]M](data["items"])
		if len(rows) != len(ids) {
			t.Fatal(data)
		}
		current := 0
		for i, id := range ids {
			if rows[i]["requestId"] != id || rows[i]["status"] != expected[i] {
				t.Fatalf("want %s for %s, got %v", expected[i], id, rows[i])
			}
			if expected[i] == "current" {
				current++
			}
		}
		if integer(data, "currentWrites") != current {
			t.Fatal(data)
		}
		return rows
	}
	before := read(t, s, a.m8).Fields["action"]
	r := edit(t, s, a.m8, 1, "action", "修改八号镜")
	r["requestId"] = "modify"
	call(t, s, "submit", r)
	n := edit(t, s, "workspace/a.md", 0, "text", "已全部改完")
	n["requestId"] = "claim"
	call(t, s, "submit", n)
	check([]string{"nothing", "claim", "modify"}, "", "both", "notFound", "notesOnly", "current")
	if rows := check([]string{"claim"}, "", "creative", "notFound"); strings.Contains(enc(rows), "commit") {
		t.Fatal(rows)
	}
	check([]string{"claim", "modify"}, a.b9, "both", "noTargetWrite", "noTargetWrite")
	h := edit(t, s, a.m8, 2, "action", before)
	h["actor"], h["requestId"] = "human/reviewer", "restore-by-hand"
	call(t, s, "submit", h)
	blocked := edit(t, s, a.m8, 3, "action", "改不动")
	blocked["requestId"] = "blocked"
	bad(t, s, "PROTECTED", "submit", blocked)
	c := edit(t, s, a.m8, 3, "action", "建议修改")
	c["mode"], c["requestId"] = "candidate", "suggestion"
	candidate := call(t, s, "submit", c)
	rows := check([]string{"blocked", "suggestion", "modify", "restore-by-hand"}, a.board, "both", "notFound", "candidate", "superseded", "current")
	if rows[1]["candidate"] != candidate["candidate"] || as[[]M](rows[2]["objects"])[0]["backToBefore"] != true {
		t.Fatal(rows)
	}
	if read(t, s, a.m8).Version != 3 {
		t.Fatal("protected shot changed")
	}
	check([]string{"suggestion"}, a.b9, "both", "noTargetWrite")
	inspect := func() M { return call(t, s, "proposal", M{"target": candidate["candidate"], "workspace": "both"}) }
	first := inspect()
	if first["stale"] != false || len(as[[]M](first["conflicts"])) != 0 {
		t.Fatal(first)
	}
	second := edit(t, s, a.m8, 3, "action", "同一人再次修改")
	second["actor"], second["requestId"] = "human/reviewer", "second-by-hand"
	call(t, s, "submit", second)
	review := inspect()
	if review["stale"] != true || len(as[[]M](review["conflicts"])) != 1 {
		t.Fatal(review)
	}
	bad(t, s, "VERSION_CONFLICT", "adopt", M{"actor": "human/reviewer", "candidate": candidate["candidate"], "confirm": true})
	if read(t, s, a.m8).Version != 4 || inspect()["state"] != "open" {
		t.Fatal("failed adoption lost a version")
	}
	for _, r := range []M{{"requestIds": []string{}}, {"requestIds": []string{"x", "x"}}, {"requestIds": []string{"x"}, "limit": 1}, {"requestIds": []any{1}}} {
		bad(t, s, "INVALID_REQUEST", "change-summary", r)
	}
}

func TestLocatedSearchAndFrozenDelivery(t *testing.T) {
	s := project(t)
	a := seed(t, s, true)
	board2 := call(t, s, "submit", M{"product": fixture(t, "storyboard"), "basis": a.input["basis"]})
	board := str(board2, "id")
	keys := as[map[string]string](board2["keys"])
	before := call(t, s, "search", M{"q": "对白九。", "kind": "block"})
	row := as[[]M](before["items"])[0]
	loc := as[M](row["location"])
	if row["id"] != a.b9 || loc["episode"] != a.ep || integer(loc, "episodeNumber") != 1 || integer(loc, "sceneNumber") != 1 || integer(loc, "blockNumber") != 9 || integer(row, "shotCount") != 2 || integer(as[[]M](row["shots"])[0], "shotNumber") != 7 {
		t.Fatal(row)
	}
	r := call(t, s, "search", M{"q": "测试段落 5", "kind": "paragraph"})
	p := as[M](as[[]M](r["items"])[0]["location"])
	if integer(p, "paragraphNumber") != 5 || integer(p, "chapterNumber") != 1 {
		t.Fatal(p)
	}
	g := call(t, s, "search", M{"duplicates": true, "kind": "shot", "limit": 1})
	if integer(g, "total") != 8 || integer(g, "nextOffset") != 1 {
		t.Fatal(g)
	}
	bad(t, s, "INVALID_REQUEST", "search", M{"duplicates": true})
	c := M{"preview": true, "episodeIndex": true}
	bad(t, s, "AMBIGUOUS", "export", c)
	picks := map[string]string{a.ep: board}
	preview := call(t, s, "export", M{"preview": true, "episodeIndex": true, "boardByEpisode": picks})
	index := as[[]M](preview["episodeIndex"])
	if len(index) != 1 || index[0]["board"] != board || integer(index[0], "durationMs") != integer(preview, "durationMs") {
		t.Fatal(preview)
	}
	call(t, s, "submit", edit(t, s, keys["m2"], 1, "durationMs", 3333))
	call(t, s, "submit", edit(t, s, a.b9, 1, "text", "对白4。"))
	latest := call(t, s, "export", M{"preview": true, "boardByEpisode": picks})
	frozen := call(t, s, "export", as[M](preview["selection"]))
	if integer(latest, "durationMs") == integer(frozen, "durationMs") || integer(preview, "durationMs") != integer(frozen, "durationMs") || as[M](frozen["boardByEpisode"])[a.ep] != board {
		t.Fatal("selection drifted")
	}
	line := call(t, s, "search", M{"q": "对白4。", "kind": "block", "root": loc["screenplay"], "limit": 1, "offset": 1})
	if as[[]M](as[[]M](line["items"])[0]["shots"])[0]["olderVersion"] != true {
		t.Fatal(line)
	}
	group := call(t, s, "search", M{"duplicates": true, "kind": "block", "root": loc["screenplay"]})
	if integer(group, "total") != 1 {
		t.Fatal(group)
	}
	history := call(t, s, "search", M{"q": "对白九。", "kind": "block", "at": before["at"]})
	if enc(before) != enc(history) {
		t.Fatal(history)
	}
}

func TestStoryboardSwap(t *testing.T) {
	s := project(t)
	a := seed(t, s, false)
	before := read(t, s, a.board)
	tag := rawOK(t, s, M{"op": "get", "id": a.board})["ifMatch"]
	item := M{"op": "update", "id": a.board, "ifMatch": tag, "swap": []string{"m2", "m3"}}
	req := M{"op": "save", "preview": true, "ops": []M{item}}
	rawOK(t, s, req)
	if out := s.SavePublic(req, ""); out["ok"] == true {
		t.Fatal("CLI shortcut exposed to public save")
	}
	if enc(before) != enc(read(t, s, a.board)) {
		t.Fatal("preview mutated current")
	}
	for _, pair := range [][]string{{"m1"}, {"m2", "m2"}, {"m2", "m90"}} {
		item["swap"] = pair
		rawFail(t, s, "INVALID_REQUEST", req)
	}
	item["swap"] = []string{"m2", "m3"}
	item["order"] = before.Children
	rawFail(t, s, "INVALID_REQUEST", req)
	delete(item, "order")
	pkg := call(t, s, "export", M{"preview": true})
	grant := claim(t, s, "agent/test")
	delete(req, "preview")
	req["session"], req["requestId"] = grant, "swap"
	rawOK(t, s, req)
	rawOK(t, s, req)
	req["requestId"] = "stale"
	rawFail(t, s, "VERSION_CONFLICT", req)
	rawOK(t, s, M{"op": "unlock", "session": grant})
	root := read(t, s, a.board)
	if root.Version != 2 || root.Children[1] != before.Children[2] || root.Children[2] != a.m2 {
		t.Fatal(root)
	}
	changes := call(t, s, "shot-context", M{"target": a.board, "outline": true, "after": before.Commit})
	moves := as[[]M](as[[]M](changes["items"])[0]["orderChanges"])
	if len(moves) != 2 || integer(moves[0], "to") != 2 {
		t.Fatal(moves)
	}
	after := call(t, s, "export", M{"preview": true})
	csv := str(call(t, s, "export", M{"target": a.board, "format": "csv"}), "content")
	if integer(pkg, "durationMs") != integer(after, "durationMs") || !strings.Contains(csv, "画面3") || strings.Index(csv, "画面3") > strings.Index(csv, "画面2") {
		t.Fatal(csv)
	}
}

func TestPlanActHeadingBoundary(t *testing.T) {
	for _, heading := range []string{"# 第二幕", "## 第 3 阶段 （夜）", "### 第四篇：转折"} {
		s := selectPlan("第1集 开场\n\n"+heading+"\n@约束 1 保留决定\n第2集 后果", 1, nil)
		if s.issue != "" || s.text != "第1集 开场" || len(s.constraints) != 1 || s.lines[1] != 1 {
			t.Fatal(heading, s)
		}
	}
	for _, text := range []string{"第二幕也要出现", "## 隐线", "## 第二幕\n仍有本集细节"} {
		before := "第1集 开场\n" + text
		if s := selectPlan(before+"\n第2集 后果", 1, nil); s.text != before {
			t.Fatal("lost plan content", s)
		}
	}
}

func TestCoverageBeforeAnyDraft(t *testing.T) {
	s := project(t)
	const path = "workspace/分集规划.md"
	cfg := "workspace/创作配置.json"
	call(t, s, "submit", edit(t, s, cfg, 0, "text", `{"用户要求":{"集数":60}}`))
	plan := ""
	for i := 1; i <= 53; i++ {
		plan += fmt.Sprintf("第%02d集 标题\n", i)
	}
	call(t, s, "submit", edit(t, s, path, 0, "text", plan))
	status := call(t, s, "handoff", nil)
	idx := as[M](status["planProgress"])
	if integer(idx, "unplanned") != 7 || integer(idx, "numbered") != 53 || enc(idx["gaps"]) != "[[54,60]]" || status["draftProgress"] != nil {
		t.Fatal(status)
	}
	call(t, s, "submit", edit(t, s, path, 1, "text", "第0集 无效\n# 第3集 重排\n第03集 重复\n第1集 开场\n第9集 重排\n第61集 额外"))
	idx = as[M](call(t, s, "handoff", M{"limit": 1})["planProgress"])
	if enc(idx["invalidLines"]) != "[1]" || enc(idx["duplicates"]) != "[3]" || enc(idx["outOfRange"]) != "[61]" || integer(idx, "gapCount") != 3 || idx["gapsTruncated"] != true || enc(idx["gaps"]) != "[[2,2]]" || integer(idx, "unplanned") != 57 {
		t.Fatal(idx)
	}
	call(t, s, "submit", edit(t, s, cfg, 1, "text", `{"集数":"未定"}`))
	idx = as[M](call(t, s, "handoff", nil)["planProgress"])
	if idx["expected"] != nil || idx["unplanned"] != nil || enc(idx["gaps"]) != "[[2,2],[4,8],[10,60]]" {
		t.Fatal(idx)
	}
	call(t, s, "submit", edit(t, s, path, 2, "text", "自由规划，长度未定"))
	if call(t, s, "handoff", nil)["planProgress"] != nil {
		t.Fatal("inferred coverage for free-form plan")
	}
}

func TestZipSelectionRejectsOtherHistory(t *testing.T) {
	s := project(t)
	a := seed(t, s, false)
	path := t.TempDir() + "/peer"
	call(t, s, "backup", M{"destination": path})
	peer := Open(path)
	defer peer.Close()
	call(t, s, "submit", edit(t, s, a.m2, 1, "action", "核对过的画面"))
	call(t, peer, "submit", edit(t, peer, a.m2, 1, "action", "同号异稿"))
	pick := as[M](call(t, s, "export", M{"preview": true, "episodeIndex": true})["selection"])
	bad(t, peer, "INPUT_CHANGED", "export", pick)
	bad(t, s, "INVALID_REQUEST", "export", M{"target": a.board, "editHead": pick["editHead"]})
}

func TestContinuityPinComparison(t *testing.T) {
	makeNote := func(pin, note int, location string) *Object {
		return &Object{Kind: "note", Fields: M{"text": fmt.Sprintf(`{"episode":{"scenes":[{"location":%q}]},"planning":{"inputs":{"previous":%d,"memory":%d}}}`, location, pin, note)}}
	}
	first := makeNote(1, 1, "车库")
	before := first.Hash()
	if !onlyContinuityMetadataChanged(first, makeNote(2, 1, "车库"), "previous") || first.Hash() != before {
		t.Fatal("expected non-mutating pin comparison")
	}
	for _, other := range []*Object{nil, makeNote(2, 1, "站台"), makeNote(2, 2, "车库"), makeNote(0, 1, "车库"), {Kind: "note", Fields: M{"text": "{"}}} {
		if onlyContinuityMetadataChanged(first, other, "previous") {
			t.Fatalf("missed change: %v", other)
		}
	}
}

func TestNumberedPlanAndDirectiveBoundaries(t *testing.T) {
	for key, want := range map[string]int{"第02集 起点": 2, "- 第〇二集　起点": 2, "# 第一集：起点": 1, "第十二集": 12, "第两百零五集": 205} {
		res := selectPlan("开头\n"+key+"\n第2集的钥匙不能丢", want, nil)
		if res.issue != "" || !res.numbered || res.text != key+"\n第2集的钥匙不能丢" || res.preamble != "开头" {
			t.Fatal(key, res)
		}
	}
	for _, scope := range []string{"1, 3-5", "1 ,3 - 5", "1，3—5", "1 、 3 – 5"} {
		row := "@约束 " + scope + " 开门"
		for n := 1; n <= 6; n++ {
			res := selectPlan(row+"\n自由规划", n, nil)
			want := n == 1 || n >= 3 && n <= 5
			if res.issue != "" || (len(res.constraints) == 1) != want || want && res.constraints[0] != row {
				t.Fatal(scope, n, res)
			}
		}
	}
	if res := selectPlan("@约束 1 ——保留匿名\n自由规划", 1, nil); res.issue != "" || len(res.constraints) != 1 {
		t.Fatal(res)
	}
	plan := "第1集 起点\n第3集 后来\n@约束 3，4"
	if res := selectPlan(plan, 1, nil); res.issue != "" || len(res.diagnostics) != 1 {
		t.Fatal(res)
	}
	if res := selectPlan(plan, 3, nil); res.issue == "" {
		t.Fatal(res)
	}
	for _, invalid := range []string{"@约束 3-? 错误", "@约束 1 , 错误", "@约束 *", "@约束"} {
		if res := selectPlan(plan+"\n"+invalid, 1, nil); res.issue == "" {
			t.Fatal(invalid, res)
		}
	}
}
