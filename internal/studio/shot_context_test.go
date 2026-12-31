package studio

import (
	"maps"
	"slices"
	"strings"
	"testing"
)

func oneBoard(t *testing.T, s *Store, params M) M {
	t.Helper()
	result := call(t, s, "shot-context", params)
	boards := as[[]M](result["items"])
	if len(boards) != 1 {
		t.Fatal(result)
	}
	return boards[0]
}

func TestShotContextUsesEachBoardsBasis(t *testing.T) {
	s := project(t)
	a, b := seed(t, s, false), seed(t, s, false)
	call(t, s, "submit", edit(t, s, a.b9, 1, "text", "新🌙字！"))
	call(t, s, "submit", edit(t, s, b.b9, 1, "text", "另一个版本。"))
	for i, x := range []sample{a, b} {
		basis := call(t, s, "checkout", M{"target": x.ep})["basis"]
		call(t, s, "submit", M{"mode": "rebind", "target": x.board, "basis": basis, "baseAt": 6 + i, "confirm": true})
	}
	call(t, s, "submit", edit(t, s, a.b9, 2, "text", "这个改动尚未换版"))
	page := call(t, s, "shot-context", M{"after": 6, "at": 8, "limit": 1, "selection": "changed"})
	next := as[M](page["next"])
	if integer(page, "boardCount") != 2 || integer(next, "at") != 8 || integer(next, "after") != 6 {
		t.Fatal(page)
	}
	call(t, s, "submit", edit(t, s, b.m8, 1, "action", "晚于分页，不应该出现"))
	other := call(t, s, "shot-context", next)
	boards := append(as[[]M](page["items"]), as[[]M](other["items"])...)
	if len(boards) != 2 || boards[0]["board"] == boards[1]["board"] || other["next"] != nil {
		t.Fatal(page, other)
	}
	for _, board := range boards {
		basis, previous, text := 6, 1, "新🌙字！"
		if board["board"] == b.board {
			basis, previous, text = 7, 3, "另一个版本。"
		}
		rows := as[[]M](board["shots"])
		if integer(board, "basisAt") != basis || integer(board, "previousBasisAt") != previous || enc(board["pendingScriptChanges"]) != "[]" ||
			len(rows) != 3 || rows[0]["neighbor"] != true || rows[1]["key"] != "m7" || rows[2]["neighbor"] != true || strings.Contains(enc(board), "晚于分页") {
			t.Fatal(board)
		}
		cur := rows[1]
		before := as[M](cur["before"])
		cue := as[[]M](cur["audio"])[0]
		if cur["change"] != "refsOnly" || cur["basisChanged"] != true || cue["text"] != "对白九。" || cue["speaker"] != "角色丙" || cue["note"] != "录音" ||
			!strings.Contains(enc(board["basisChanges"]), text) || as[[]M](cur["matches"])[0]["status"] != "confirmed" || as[[]M](cur["matches"])[0]["ranges"] != nil ||
			enc(before["audio"]) != enc(cur["audio"]) ||
			integer(as[M](board["counts"]), "directShots") != 1 || enc(cur["changedFields"]) != "[]" {
			t.Fatal(cur)
		}
		if as[[]Link](rows[0]["refs"])[0].At != previous {
			t.Fatal("unchanged edge timestamp replaced by board basis", rows[0])
		}
	}
	latest := oneBoard(t, s, M{"after": 8, "at": 9, "selection": "affected", "neighbors": 0})
	rows := as[[]M](latest["shots"])
	if len(rows) != 1 || rows[0]["scriptChanged"] != true || rows[0]["change"] != nil || !strings.Contains(enc(latest["pendingScriptChanges"]), "尚未换版") ||
		strings.Contains(enc(rows), "尚未换版") || as[[]M](rows[0]["audio"])[0]["text"] != "对白九。" {
		t.Fatal(latest)
	}
	single := oneBoard(t, s, M{"target": a.m8})
	if shots := as[[]M](single["shots"]); len(shots) != 2 || shots[1]["key"] != "m8" || shots[1]["neighbor"] != nil {
		t.Fatal(single)
	}
	summary := oneBoard(t, s, M{"target": a.ep, "summaryOnly": true})
	if summary["script"] != nil || summary["shots"] != nil || strings.Contains(enc(summary), "尚未换版") || integer(as[M](summary["counts"]), "pendingShots") != 1 {
		t.Fatal(summary)
	}
	if integer(call(t, s, "brief", nil), "through") != 10 {
		t.Fatal("reader published a change")
	}
}

func TestShotContextInsertedBlockAndAlternateCuts(t *testing.T) {
	s := project(t)
	a := seed(t, s, false)
	alt := call(t, s, "submit", M{"product": fixture(t, "storyboard"), "basis": a.input["basis"]})
	bad(t, s, "AMBIGUOUS", "shot-context", M{"target": a.ep})
	old := oneBoard(t, s, M{"target": a.ep, "at": 2})
	if old["board"] != a.board {
		t.Fatal(old)
	}
	episode := read(t, s, a.ep)
	scene := read(t, s, episode.Children[0])
	ep := as[[]M](as[M](a.input["product"])["episodes"])[0]
	blocks := as[[]M](as[[]M](ep["scenes"])[0]["blocks"])
	added := M{"key": "new", "kind": "action", "text": "门开了。"}
	call(t, s, "submit", edit(t, s, scene.ID, 1, "blocks", append(blocks, added)))
	report := call(t, s, "shot-context", M{"after": 3})
	boards := as[[]M](report["items"])
	if len(boards) != 2 || boards[1]["board"] != alt["id"] {
		t.Fatal(report)
	}
	for _, b := range boards {
		if b["boardTouched"] != false || b["scriptTouched"] != true || !strings.Contains(enc(b["pendingScriptChanges"]), "门开了") ||
			strings.Contains(enc(b["script"]), "门开了") || integer(as[M](b["counts"]), "revisedShots") != 0 {
			t.Fatal(b)
		}
	}
	call(t, s, "submit", M{"mode": "rebind", "target": a.board, "basis": call(t, s, "checkout", M{"target": a.ep})["basis"], "baseAt": 4, "confirm": true})
	board := oneBoard(t, s, M{"after": 4})
	if !strings.Contains(enc(board["basisChanges"]), "门开了") || len(as[[]M](board["review"])) != 0 ||
		enc(board["pendingScriptChanges"]) != "[]" {
		t.Fatal(board)
	}
	other := call(t, s, "shot-context", M{"target": episode.Parent})
	if integer(other, "boardCount") != 2 {
		t.Fatal(other)
	}
}

func TestShotContextOrderRestoreFormalAndSearch(t *testing.T) {
	s := project(t)
	a := seed(t, s, false)
	board := read(t, s, a.board)
	approve(t, s, a.board)
	ids := slices.Clone(board.Children)
	ids[0], ids[1] = ids[1], ids[0]
	call(t, s, "submit", M{"mode": "edit", "edits": []M{{"target": a.board, "base": 1, "baseHash": revisionHash(t, s, a.board, 1), "order": ids}}})
	changed := oneBoard(t, s, M{"after": 2, "selection": "changed", "neighbors": 0})
	moved := as[[]M](changed["shots"])
	if len(moved) != 2 || moved[0]["key"] != "m2" || integer(moved[0], "previousNumber") != 2 || integer(as[M](changed["counts"]), "revisedShots") != 0 {
		t.Fatal(changed)
	}
	formal := oneBoard(t, s, M{"target": a.board, "formalVersion": 1})
	if as[[]M](formal["shots"])[0]["key"] != "m1" {
		t.Fatal(formal)
	}
	restore := M{"target": a.board, "at": 2, "scope": "tree"}
	restore["previewId"] = call(t, s, "restore", restore)["previewId"]
	restore["confirm"] = true
	call(t, s, "restore", restore)
	call(t, s, "submit", edit(t, s, a.m2, 1, "action", "手机转向窗户，输入「雨🌙雪，A1」后发送。"))
	call(t, s, "submit", edit(t, s, a.m8, 1, "size", read(t, s, a.m8).Fields["size"]))
	call(t, s, "submit", edit(t, s, "workspace/test.md", 0, "text", "不属于本轮正文"))
	hint := as[M](call(t, s, "handoff", nil)["recentBoardHint"])
	if integer(hint, "after") != 5 || integer(hint, "through") != 7 || integer(hint, "shotCount") != 2 || as[M](hint["preceding"])["op"] != "restore" {
		t.Fatal(hint)
	}
	first := call(t, s, "change-summary", M{"target": a.board, "limit": 1})
	if integer(as[[]M](first["items"])[0], "commit") != 7 || integer(as[M](first["next"]), "through") != 8 {
		t.Fatal(first)
	}
	call(t, s, "submit", edit(t, s, a.m2, 2, "size", "全景"))
	page := call(t, s, "change-summary", as[M](first["next"]))
	if integer(as[[]M](page["items"])[0], "commit") != 6 || !strings.Contains(enc(page["items"]), "m2") {
		t.Fatal(page)
	}
	narrowed := oneBoard(t, s, M{"after": 5, "at": 7, "selection": "changed", "neighbors": 0, "terms": []string{"雨🌙雪，A1"}})
	if len(as[[]M](narrowed["shots"])) != 2 || !strings.Contains(enc(narrowed["termHits"]), "雨🌙雪，A1") ||
		!strings.Contains(enc(narrowed["shotChanges"]), "metadataOnly") || strings.Contains(enc(narrowed), "不属于本轮正文") {
		t.Fatal(narrowed)
	}
}

func TestShotContextPreservesSpokenOrderAndCounts(t *testing.T) {
	s := project(t)
	a := seed(t, s, false)
	board := read(t, s, a.board)
	call(t, s, "submit", edit(t, s, a.b9, 1, "text", "月🌙乙1"))
	patch := func(n int, audio []M) M {
		shot := read(t, s, board.Children[n-1])
		return M{"target": shot.ID, "base": 1, "baseHash": shot.Hash(), "set": M{"audio": audio}}
	}
	req := M{"mode": "rebind", "target": a.board, "basis": call(t, s, "checkout", M{"target": a.ep})["basis"], "baseAt": 3, "confirm": true,
		"edits": []M{patch(7, []M{{"speaker": "角色丙", "text": "乙1"}}), patch(8, []M{{"speaker": "角色丙", "text": "月🌙"}})}}
	plan := as[M](call(t, s, "preview", req)["plan"])
	result := call(t, s, "submit", req)
	for _, r := range []M{plan, result, call(t, s, "export", M{"preview": true})} {
		noSpeechVerdict(t, r)
	}
	out := oneBoard(t, s, M{"target": a.board})
	noSpeechVerdict(t, out)
	shots := as[[]M](out["shots"])
	if as[[]M](shots[6]["audio"])[0]["text"] != "乙1" || as[[]M](shots[7]["audio"])[0]["text"] != "月🌙" ||
		integer(shots[6], "spokenChars") != 2 || integer(shots[7], "spokenChars") != 1 || len(as[[]M](out["review"])) != 0 {
		t.Fatal(out)
	}
	call(t, s, "submit", edit(t, s, board.Children[6], 2, "audio", []M{{"speaker": "角色丙", "text": "月🌙"}}))
	call(t, s, "submit", edit(t, s, a.m8, 2, "audio", []M{{"speaker": "角色丙", "text": "乙1"}}))
	noSpeechVerdict(t, oneBoard(t, s, M{"target": a.board}))
	// Preserve the chosen order, even inside a single shot. The director
	// sees the original and the cut, including a deliberate reversal.
	call(t, s, "submit", edit(t, s, a.m8, 3, "audio", []M{{"speaker": "角色丙", "text": "1"}, {"speaker": "角色丙", "text": "乙"}}))
	reversed := oneBoard(t, s, M{"target": a.board})
	noSpeechVerdict(t, reversed)
	cues := as[[]M](as[[]M](reversed["shots"])[7]["audio"])
	if len(cues) != 2 || cues[0]["text"] != "1" || cues[1]["text"] != "乙" || !strings.Contains(enc(reversed["script"]), "月🌙乙1") {
		t.Fatal(reversed)
	}
}

func TestShotContextStrictSelectors(t *testing.T) {
	s := project(t)
	a := seed(t, s, false)
	for _, args := range []M{{"neighbors": -1}, {"neighbors": 51}, {"after": 3}, {"after": -1}, {"charsPerSecond": 4}, {"charsPerSecond": nil},
		{"charsPerSecond": "4"}, {"summaryOnly": "false"}, {"selection": "changed"}, {"selection": "alll"}, {"at": "work"}, {"at": 0, "formalVersion": 1}, {"unknown": 1}} {
		r := maps.Clone(args)
		r["target"] = a.board
		bad(t, s, "INVALID_REQUEST", "shot-context", r)
	}
	bad(t, s, "INVALID_REQUEST", "shot-context", M{})
	bad(t, s, "INVALID_REQUEST", "shot-context", M{"target": a.b8})
	bad(t, s, "CURSOR_INVALID", "change-summary", M{"after": 2, "through": 1})
	bad(t, s, "INVALID_REQUEST", "change-summary", M{"at": 1})
	for _, op := range []string{"shot-context", "batch-refs", "change-summary"} {
		if s.QueryPublic(M{"op": op, "target": a.board})["ok"] != false {
			t.Fatal("public read granted", op)
		}
	}
	fields := call(t, s, "describe", M{"collection": "shots"})["fields"]
	if f, ok := fields.(M); !ok || f["durationMs"] == nil {
		t.Fatal("expected named fields", fields)
	}
}

func TestShotKeyAndCrossBlockOrder(t *testing.T) {
	s := project(t)
	a, b := seed(t, s, false), seed(t, s, false)
	for _, x := range []sample{a, b} {
		direct := oneBoard(t, s, M{"target": x.m2})
		scoped := oneBoard(t, s, M{"target": x.board, "shotKey": "m2"})
		if enc(direct) != enc(scoped) {
			t.Fatal(scoped)
		}
	}
	bad(t, s, "NOT_FOUND", "shot-context", M{"target": a.board, "shotKey": "no-such-key"})
	bad(t, s, "INVALID_REQUEST", "shot-context", M{"target": a.ep, "shotKey": "m2"})
	bad(t, s, "INVALID_REQUEST", "shot-context", M{"target": a.m2, "shotKey": "m2"})
	board := read(t, s, a.board)
	ids := board.Children
	ids[2], ids[4] = ids[4], ids[2]
	call(t, s, "submit", M{"mode": "edit", "edits": []M{{"target": a.board, "base": 1, "baseHash": revisionHash(t, s, a.board, 1), "order": ids}}})
	out := oneBoard(t, s, M{"target": a.board, "summaryOnly": true, "after": 4})
	noSpeechVerdict(t, out)
	if len(as[[]M](out["orderChanges"])) != 2 || len(as[[]M](out["review"])) != 0 {
		t.Fatal(out)
	}
}

func TestShotContextTracksNewEdgesAndPinOnly(t *testing.T) {
	s := project(t)
	a := seed(t, s, false)
	call(t, s, "submit", edit(t, s, a.b10, 1, "text", "换道具。"))
	old := oneBoard(t, s, M{"after": 2})
	if integer(as[M](old["counts"]), "pendingShots") != 1 {
		t.Fatal(old)
	}
	board := read(t, s, a.board)
	patch := func(id string, set M) M {
		return M{"target": id, "base": 1, "baseHash": read(t, s, id).Hash(), "set": set}
	}
	rebind := M{"mode": "rebind", "target": a.board, "baseAt": 3, "basis": call(t, s, "checkout", M{"target": a.ep})["basis"], "confirm": true,
		"edits": []M{patch(a.m2, M{"links": []M{{"kind": "source", "target": "b3"}, {"kind": "source", "target": "b10"}}}), patch(board.Children[0], M{"action": "画面1，画面文字“字幕2。”"})}}
	call(t, s, "submit", rebind)
	current := oneBoard(t, s, M{"after": 3, "selection": "changed", "neighbors": 0})
	counts := as[M](current["counts"])
	if integer(counts, "directShots") != 2 || integer(counts, "pinOnly") != 1 || integer(counts, "content") != 1 ||
		integer(counts, "refsOnly") != 1 || integer(counts, "revisedShots") != 3 || integer(counts, "pendingShots") != 0 {
		t.Fatal(counts)
	}
	if got := as[[]M](current["basisChanges"])[0]["shots"]; enc(got) != "[2,8]" {
		t.Fatal(got)
	}
}

func TestSpeechSummaryAcrossCuts(t *testing.T) {
	s := project(t)
	basis, keys := v2Script(t, s)
	lines := []M{{"speaker": "甲", "text": "等🌙等！"}, {"speaker": "乙", "text": "A2。"}, {"text": "啊"}, {"speaker": "甲", "text": "走"}}
	board := call(t, s, "submit", M{"basis": basis, "product": v2Product(M{"scene": "门厅", "shots": []M{{"action": "开门", "audio": lines, "duration": 2}}})})["id"]
	page := call(t, s, "shot-context", M{"speechSummary": true, "targetMs": 3000, "limit": 1})
	got := as[[]M](page["items"])[0]
	want := []M{{"speaker": "甲", "cues": 2, "spokenChars": 3}, {"speaker": "乙", "cues": 1, "spokenChars": 2}, {"speaker": "", "cues": 1, "spokenChars": 1}}
	if enc(as[[]M](got["speakers"])) != enc(want) || integer(as[M](got["timing"]), "differenceMs") != -1000 ||
		got["shots"] != nil || got["script"] != nil || integer(as[M](page["pageCounts"]), "cues") != 4 {
		t.Fatal(page)
	}
	call(t, s, "submit", M{"basis": basis, "product": v2Product(M{"scene": "空", "shots": []M{{"action": "关门"}}})})
	bad(t, s, "AMBIGUOUS", "shot-context", M{"target": keys["e"], "speechSummary": true})
	first := call(t, s, "shot-context", M{"speechSummary": true, "limit": 1})
	next := as[M](first["next"])
	if next["speechSummary"] != true || next["at"] == nil {
		t.Fatal(next)
	}
	second := call(t, s, "shot-context", next)
	if integer(as[M](first["pageCounts"]), "cues")+integer(as[M](second["pageCounts"]), "cues") != 4 {
		t.Fatal(first, second)
	}
	hist := oneBoard(t, s, M{"speechSummary": true, "at": page["at"]})
	if hist["board"] != board || enc(hist["speakers"]) != enc(got["speakers"]) {
		t.Fatal(hist)
	}
	for _, key := range []string{"outline", "compareSpeech"} {
		bad(t, s, "INVALID_REQUEST", "shot-context", M{"speechSummary": true, key: true})
	}
}
