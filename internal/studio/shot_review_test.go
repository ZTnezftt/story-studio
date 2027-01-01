package studio

import (
	"strings"
	"testing"
)

// Check the public result, including nested receipts, not just the warnings.
func noSpeechVerdict(t *testing.T, value any) {
	t.Helper()
	body := enc(value)
	for _, word := range []string{
		"coverageIssues", "coverageChanges", "reviewAudio", "unmatchedDialogue",
		"outOfOrder", "lineOrder", "overlap", "gap", "speechOverrun", "readMs",
		"charsPerSecond", "requiredCharsPerSecond", "overrunShots",
	} {
		if strings.Contains(body, "\""+word+"\"") {
			t.Fatalf("%s leaked into %s", word, body)
		}
	}
}

func TestRebindShowsChangedScriptWithoutScoringSpeech(t *testing.T) {
	s := project(t)
	a := seed(t, s, false)
	call(t, s, "submit", edit(t, s, a.b9, 1, "text", "对白九。🌙好"))
	input := call(t, s, "checkout", M{"target": a.ep})
	req := M{"mode": "rebind", "target": a.board, "basis": input["basis"], "baseAt": 3, "confirm": true}
	preview := call(t, s, "preview", req)
	noSpeechVerdict(t, preview)
	changes := as[[]M](as[M](preview["plan"])["scriptChanges"])
	if len(changes) != 1 || enc(changes[0]["shots"]) != "[7]" || !strings.Contains(enc(changes[0]["after"]), "对白九。🌙好") {
		t.Fatal(changes)
	}
	saved := call(t, s, "submit", req)
	noSpeechVerdict(t, saved)
	if integer(as[M](saved["summary"]), "reviewCount") != 0 {
		t.Fatal(saved)
	}
	current := oneBoard(t, s, M{"target": a.board, "after": 2})
	noSpeechVerdict(t, current)
	if enc(current["review"]) != "[]" || !strings.Contains(enc(current["script"]), "对白九。🌙好") ||
		str(as[[]M](as[[]M](current["shots"])[6]["audio"])[0], "text") != "对白九。" {
		t.Fatal(current)
	}
}

func TestVoiceReviewPreservesWordsAndStructuralChecks(t *testing.T) {
	s := project(t)
	basis, keys := v2Script(t, s)
	line := func(text string) M { return M{"speaker": "甲", "text": text} }
	// Repeated opening, partial line, rewrite and a different speaker.
	// The first shot lasts 1 ms to expose any residual timing heuristic.
	shots := []M{
		{"action": "按下开关", "duration": 0.001, "audio": []M{line("等等"), line("等等"), line("改成一句更长的话。")}},
		{"action": "侧身", "audio": []M{line("听")}},
		{"action": "回头", "duration": 2, "audio": []M{{"speaker": "乙", "text": "门外。"}}},
		{"action": "停住", "duration": 1, "audio": []M{{"text": "嗯。"}}},
	}
	product := v2Product(M{"scene": "门厅", "scriptScenes": []string{"s1"}, "shots": shots})
	req := M{"mode": "create", "basis": basis, "product": product}
	preview := call(t, s, "preview", req)
	saved := call(t, s, "submit", req)
	id := str(saved, "id")
	full := oneBoard(t, s, M{"target": id})
	if enc(as[[]M](full["shots"])[0]["audio"]) != enc(shots[0]["audio"]) ||
		!strings.Contains(enc(full["script"]), "别过去。") || !strings.Contains(enc(full["shots"]), "改成一句更长的话。") {
		t.Fatal(full)
	}
	if users := as[[]M](call(t, s, "refs", M{"target": keys["b"]})["users"]); len(users) != 0 {
		t.Fatal(users)
	}
	outline := oneBoard(t, s, M{"target": id, "outline": true})
	summary := oneBoard(t, s, M{"target": id, "summaryOnly": true})
	if strings.Contains(enc(summary), "改成一句") || strings.Contains(enc(summary), "嗯。") {
		t.Fatal("summary exposed audio", summary)
	}
	for _, out := range []M{as[M](preview["summary"]), as[M](saved["summary"]), full, outline, summary} {
		noSpeechVerdict(t, out)
		timing := as[M](out["timing"])
		if integer(timing, "voicedShots") != 4 || integer(timing, "estimatedShots") != 3 || integer(timing, "knownDurationMs") != 3001 || timing["durationMs"] != nil {
			t.Fatal(timing)
		}
		issues := as[[]M](out["review"])
		if len(issues) != 2 || issues[0]["issue"] != "missingDuration" || issues[1]["issue"] != "unknownSpeaker" {
			t.Fatal(out)
		}
	}
	for _, format := range []string{"text", "md", "csv", "shotlist", "json"} {
		export := call(t, s, "export", M{"target": id, "format": format})
		noSpeechVerdict(t, export)
		if len(as[[]M](export["review"])) != 2 || !strings.Contains(str(export, "content"), "改成一句更长的话。") {
			t.Fatal(export)
		}
	}
	zip := call(t, s, "export", M{"preview": true, "episodeIndex": true, "checklist": true})
	noSpeechVerdict(t, zip)
	if integer(zip, "voicedShots") != 4 || len(as[[]M](zip["review"])) != 2 || integer(as[[]M](zip["episodeIndex"])[0], "reviewCount") != 2 {
		t.Fatal(zip)
	}
	call(t, s, "check", nil)
}

func TestVoiceReviewSparseSourceLocations(t *testing.T) {
	s := project(t)
	basis, _ := v2Script(t, s)
	// "等等" occurs twice. Only the next cue has a unique automatic location.
	cues := []M{
		{"speaker": "甲", "text": "等等。"},
		{"speaker": "甲", "text": "听，门外。"},
		{"speaker": "乙", "text": "改过的台词。"},
		{"speaker": "甲", "text": "新增！"},
		{"speaker": "甲", "text": "听。"},
	}
	links := []M{
		{"kind": "audio", "cue": 2, "target": "c"},
		{"kind": "added", "cue": 3},
		{"kind": "unlinked", "cue": 4},
	}
	shots := []M{
		{"action": "同时望向门口", "duration": 1, "audio": cues, "links": links},
		{"action": "欲言又止", "duration": 1, "audio": []M{{"speaker": "甲", "text": "……"}}},
	}
	result := call(t, s, "submit", M{"basis": basis, "product": v2Product(M{"scene": "门厅", "scriptScenes": []string{"s1"}, "shots": shots})})
	noSpeechVerdict(t, result)
	for _, outline := range []bool{false, true} {
		view := oneBoard(t, s, M{"target": result["id"], "outline": outline})
		noSpeechVerdict(t, view)
		rows := as[[]M](view["shots"])
		if enc(rows[0]["audio"]) != enc(cues) || enc(view["review"]) != "[]" ||
			integer(as[M](view["timing"]), "voicedShots") != 2 ||
			integer(rows[1], "spokenChars") != 0 || enc(rows[1]["matches"]) != "[]" {
			t.Fatal(rows)
		}
		got := as[[]M](rows[0]["matches"])
		if len(got) != 4 {
			t.Fatal(got)
		}
		for i, status := range []string{"automatic", "confirmed", "added", "unlinked"} {
			if integer(got[i], "cue") != i+1 || got[i]["status"] != status || got[i]["candidates"] != nil {
				t.Fatal(got)
			}
		}
		if enc(got[0]["targets"]) != enc([]string{"b", "c"}) || len(as[[]M](got[0]["ranges"])) != 2 ||
			enc(got[1]["targets"]) != enc([]string{"c"}) || got[1]["ranges"] != nil {
			t.Fatal(got)
		}
	}
}

func TestRebindAndDeliveryKeepIndependentDialogue(t *testing.T) {
	s := project(t)
	a := seed(t, s, false)
	board := read(t, s, a.board)
	scene := read(t, s, read(t, s, a.ep).Children[0])
	ep := as[[]M](as[M](a.input["product"])["episodes"])[0]
	blocks := as[[]M](as[[]M](ep["scenes"])[0]["blocks"])
	call(t, s, "submit", edit(t, s, scene.ID, 1, "blocks", append(blocks,
		M{"key": "line", "kind": "dialogue", "text": "补充的一句。", "speaker": "角色乙"},
		M{"key": "sub", "kind": "subtitle", "text": "月🌙亮"},
		M{"key": "move", "kind": "action", "text": "落座。"})))
	basis := call(t, s, "checkout", M{"target": a.ep})["basis"]
	first := read(t, s, board.Children[6])
	original := M{"speaker": "角色丙", "text": "对白九。"}
	req := func(lines []M, visual bool) M {
		links := []M{{"kind": "source", "target": "move"}}
		if visual {
			links = append(links, M{"kind": "source", "target": "line"})
		}
		patch := M{"target": first.ID, "base": 1, "baseHash": first.Hash(), "set": M{"audio": append([]M{original}, lines...), "links": links}}
		return M{"mode": "rebind", "target": a.board, "basis": basis, "baseAt": 3, "confirm": true, "edits": []M{patch}}
	}
	full := M{"speaker": "角色乙", "text": "补充的一句。"}
	partial := M{"speaker": "角色乙", "text": "补"}
	for _, r := range []M{req([]M{full}, false), req([]M{full, full}, false), req(nil, true), req(nil, false), req([]M{partial}, false)} {
		out := call(t, s, "preview", r)
		noSpeechVerdict(t, out)
		if !strings.Contains(enc(as[M](out["plan"])["scriptChanges"]), "补充的一句。") {
			t.Fatal(out)
		}
	}
	saved := call(t, s, "submit", req([]M{partial}, false))
	noSpeechVerdict(t, saved)
	unchanged := as[M](call(t, s, "preview", M{"mode": "rebind", "target": a.board, "basis": basis, "baseAt": 4})["plan"])
	if enc(unchanged["scriptChanges"]) != "[]" {
		t.Fatal(unchanged)
	}
	for _, q := range []M{{"preview": true}, {"format": "shotlist", "target": a.board}} {
		out := call(t, s, "export", q)
		noSpeechVerdict(t, out)
		if out["review"] != nil {
			t.Fatal(out)
		}
	}
	z := delivered(t, s, M{})
	if !strings.Contains(z["01-剧本.fountain"], "补充的一句。") || strings.Contains(z["02-分镜.csv"], "补充的一句。") {
		t.Fatal("unexpected delivery")
	}
	call(t, s, "submit", edit(t, s, first.ID, 2, "audio", []M{original, full}))
	noSpeechVerdict(t, call(t, s, "export", M{"preview": true}))
	if !strings.Contains(delivered(t, s, M{})["02-分镜.csv"], "补充的一句。") {
		t.Fatal("missing restored cue")
	}
}

// Scene hints must not change the structural review count or create references.
func TestSceneWarningsOnWrite(t *testing.T) {
	s := project(t)
	basis, keys := v2Script(t, s) // Two scenes with the same heading.
	shot := M{"action": "她推门。", "duration": 1}
	linked := M{"action": "她推门。", "duration": 1, "links": []M{{"kind": "scene", "target": "s1"}}}
	scene := func(shots ...M) M { return M{"scene": "门厅", "shots": shots} }
	explicit, excluded := scene(shot), scene(shot)
	explicit["scriptScenes"] = []string{"s1", "s2"}
	excluded["scriptScenes"] = []string{}
	missing := M{"scene": "仓库", "shots": []M{shot, shot}}
	added := M{"action": "空镜。", "duration": 1, "links": []M{{"kind": "added"}}}
	req := M{"basis": basis, "product": v2Product(scene(shot, shot), explicit, excluded, scene(linked), scene(linked, shot), missing, scene(added))}
	preview := call(t, s, "preview", req)
	saved := call(t, s, "submit", req)
	for _, result := range []M{preview, saved} {
		summary := as[M](result["summary"])
		warnings := as[[]M](summary["sceneWarnings"])
		if integer(summary, "reviewCount") != 0 || integer(summary, "sceneWarningCount") != 3 || len(warnings) != 3 {
			t.Fatal(summary)
		}
		for i, n := range []int{1, 5} {
			if integer(warnings[i], "sceneNumber") != n || warnings[i]["issue"] != "ambiguousScene" || enc(warnings[i]["sceneCandidates"]) != `["s1","s2"]` {
				t.Fatal(warnings)
			}
		}
		if integer(warnings[2], "sceneNumber") != 6 || warnings[2]["issue"] != "unmatchedScene" || warnings[2]["sceneCandidates"] != nil {
			t.Fatal(warnings)
		}
	}
	id := str(saved, "id")
	view := oneBoard(t, s, M{"target": id})
	if as[[]M](view["shots"])[0]["sceneSource"] != "none" {
		t.Fatal("warning created an association")
	}
	// Editing the upstream location must not change the pinned board's warning.
	call(t, s, "submit", edit(t, s, str(keys, "s2"), 1, "location", "仓库"))
	update := edit(t, s, str(as[[]M](saved["shots"])[0], "id"), 1, "durationMs", 2000)
	after := as[M](call(t, s, "submit", update)["summary"])
	if enc(after["sceneWarnings"]) != enc(as[M](saved["summary"])["sceneWarnings"]) {
		t.Fatal(after)
	}
	for _, op := range []string{"preview", "submit"} {
		bad(t, s, "INVALID_REFERENCE", op, M{"basis": call(t, s, "checkout", M{"target": keys["e"]})["basis"], "product": v2Product(M{"scene": "门厅", "scriptScenes": []string{"missing"}, "shots": []M{shot}})})
	}
	call(t, s, "check", nil)
}

func TestSceneWarningSamplesAndCandidate(t *testing.T) {
	s := project(t)
	basis, _ := v2Script(t, s)
	scenes := make([]M, 11)
	for i := range scenes {
		scenes[i] = M{"scene": "门厅", "shots": []M{{"action": "等。", "duration": 1}}}
	}
	req := M{"mode": "candidate", "basis": basis, "product": v2Product(scenes...)}
	preview := call(t, s, "preview", req)
	submitted := call(t, s, "submit", req)
	adopted := call(t, s, "adopt", M{"candidate": submitted["candidate"], "confirm": true})
	for i, result := range []M{preview, submitted, adopted} {
		summary := as[M](result["summary"])
		if i < 2 && (integer(summary, "objectCount") != 0 || summary["status"] != "candidate") {
			t.Fatal(summary)
		}
		if integer(summary, "sceneWarningCount") != 11 || len(as[[]M](summary["sceneWarnings"])) != 10 {
			t.Fatal(summary)
		}
	}
	call(t, s, "check", nil)
}

func TestSceneWarningMultipleBoards(t *testing.T) {
	s := project(t)
	basis, _ := v2Script(t, s)
	var edits []M
	boards := map[string]bool{}
	for range 2 {
		draft := v2Product(M{"scene": "门厅", "shots": []M{{"action": "等待。", "duration": 1}}})
		saved := call(t, s, "submit", M{"basis": basis, "product": draft})
		boards[str(saved, "id")] = true
		shot := str(as[[]M](saved["shots"])[0], "id")
		edits = append(edits, edit(t, s, shot, 1, "durationMs", 1500)["edits"].([]M)[0])
	}
	req := M{"mode": "edit", "edits": edits}
	preview := as[M](call(t, s, "preview", req)["summary"])
	saved := as[M](call(t, s, "submit", req)["summary"])
	if integer(saved, "sceneWarningCount") != 2 || enc(saved["sceneWarnings"]) != enc(preview["sceneWarnings"]) {
		t.Fatal(saved)
	}
	for _, warning := range as[[]M](saved["sceneWarnings"]) {
		board := str(warning, "board")
		if !boards[board] {
			t.Fatal(warning)
		}
		delete(boards, board)
	}
	if len(boards) != 0 {
		t.Fatal(boards)
	}
}
