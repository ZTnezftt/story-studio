package studio

import (
	"strings"
	"testing"
)

func TestSpeechBoundaries(t *testing.T) {
	for _, pair := range []struct {
		source, query string
		match         bool
	}{
		{"价格3.5元。", "价格35元。", false}, {"3.5元。", "5元", false}, {"2026/12/30", "20261230", false},
		{"9:30", "930", false}, {"A-17", "A17", false}, {"型号A-17", "17", false}, {"1,250", "1250", false},
		{"can, not", "cannot", false}, {"3. 5元", "35元", false}, {"3..5元", "35元", false},
		{"版本1 . 2", "版本12", false}, {"A    B", "A B", true}, {"长…… 句", "长句", true},
		{"cannot", "can not", false}, {"can not", "cannot", false}, {"can not", "not", true}, {"other", "the", false},
		{"A B", "AB", false}, {"C++", "C", false}, {"第一章", "第一章", true}, {"听，门外。", "听！门外", true},
		{"「开门」", "开门", true}, {"号码７．５", "号码７５", false}, {"去 吧 。", "去吧", true},
		{"-5元", "5元", false}, {"速度5%", "速度5", false},
	} {
		text, _ := normalized(pair.source)
		query, _ := normalized(pair.query)
		run := speechRun{text: text, points: make([]textPoint, len(text))}
		found := false
		for range run.find(query) {
			found = true
			break
		}
		if found != pair.match {
			t.Errorf("%q => %q, got %v", pair.source, pair.query, found)
		}
	}
}

func TestShotSceneSelectionAndSuggestedLocations(t *testing.T) {
	s := project(t)
	say := func(key, text string) M { return M{"key": key, "kind": "dialogue", "text": text, "speaker": "甲"} }
	script := M{"format": "screenplay/1", "title": "核对", "episodes": []M{{"key": "ep", "scenes": []M{
		{"key": "lab", "location": "实验室", "time": "夜", "setting": "内", "cast": []string{"甲"}, "blocks": []M{say("price", "价格3.5元。")}},
		{"key": "other", "blocks": []M{say("spare", "回去吧。")}},
	}}}}
	keys := as[M](call(t, s, "submit", M{"product": script})["keys"])
	basis := call(t, s, "checkout", M{"target": keys["ep"]})["basis"]
	scene := func(title, text string) M {
		return M{"scene": title, "shots": []M{{"action": "她没有转身", "move": "固定，不推不拉", "duration": 3, "audio": []M{{"text": text, "speaker": "甲", "note": "轻声"}}}}}
	}
	line := "价格3.5元。"
	excluded := scene("实验室", line)
	excluded["scriptScenes"] = []string{}
	forced := scene("实验室外走廊", line)
	forced["scriptScenes"] = []string{"lab"}
	linked := scene("实验室外走廊", "价格35元。")
	linked["shots"].([]M)[0]["links"] = []M{{"kind": "scene", "target": "lab"}, {"kind": "audio", "cue": 0, "target": "price"}}
	board := call(t, s, "submit", M{"basis": basis, "product": v2Product(
		scene("实验室外走廊", line), scene("实验室", "价格35元。"), scene("实验室 · 夜内", line),
		scene("实验室 · 日外", line), excluded, forced, linked)})
	id := str(board, "id")
	report := oneBoard(t, s, M{"target": id, "terms": []string{"甲", "推", "转身", "轻声"}})
	shots := as[[]M](report["shots"])
	if report["hints"] != nil || report["speechDiff"] != nil || !strings.Contains(enc(report["termHits"]), "轻声") ||
		len(as[[]M](report["review"])) != 0 {
		t.Fatal(report)
	}
	for i, origin := range []string{"none", "title", "title", "none", "scriptScenes", "scriptScenes", "link"} {
		r := shots[i]
		if r["sceneSource"] != origin || (len(as[[]M](r["matches"])) != 0) != (i == 2 || i == 5 || i == 6) {
			t.Fatal(i, r)
		}
	}
	if enc(shots[0]["sceneCandidates"]) != "[\"lab\"]" || enc(shots[0]["scriptScenes"]) != "[]" || shots[4]["sceneCandidates"] != nil {
		t.Fatal(shots)
	}
	for _, opts := range []M{{"terms": []string{""}}, {"terms": []string{"甲", "甲"}}, {"terms": []string{"甲"}, "summaryOnly": true}, {"compareSpeech": true, "selection": "affected"}, {"compareSpeech": "true"}, {"compareSpeech": true, "summaryOnly": true}} {
		opts["target"] = id
		bad(t, s, "INVALID_REQUEST", "shot-context", opts)
	}
	call(t, s, "submit", edit(t, s, str(keys, "price"), 1, "text", "价格4.5元。"))
	view := oneBoard(t, s, M{"target": id, "selection": "affected", "neighbors": 0, "outline": true})
	counts := as[M](view["counts"])
	delta := as[[]M](view["pendingScriptChanges"])[0]
	if integer(counts, "pendingShots") != 1 || integer(counts, "pendingSuggestions") != 2 ||
		enc(delta["shots"]) != "[3,6,7]" || enc(delta["suggestedShots"]) != "[3,6]" ||
		len(as[[]M](view["shots"])) != 3 {
		t.Fatal(view)
	}
}

func TestSpeechDiffRepetitionsAndEdits(t *testing.T) {
	s := project(t)
	say := func(key, name, text string) M {
		return M{"key": key, "kind": "dialogue", "speaker": name, "text": text}
	}
	blocks := []M{say("a", "甲", "她没有看见。"), say("wait1", "乙", "等一下。"), say("wait2", "乙", "等一下。"),
		say("later", "甲", "我到了。"), say("phone", "乙", "接电话。"), say("end", "甲", "🌙")}
	script := M{"format": "screenplay/1", "title": "比较", "episodes": []M{{"key": "ep", "scenes": []M{{"key": "s", "location": "屋内", "blocks": blocks}}}}}
	keys := as[M](call(t, s, "submit", M{"product": script})["keys"])
	basis := call(t, s, "checkout", M{"target": keys["ep"]})["basis"]
	shot := func(who, words string) M {
		return M{"audio": []M{{"text": words, "speaker": who}}, "duration": 1, "action": "灯亮了"}
	}
	compare := func(shots []M) []M {
		cut := call(t, s, "submit", M{"basis": basis, "product": v2Product(M{"scene": "屋内", "shots": shots})})
		id := cut["id"]
		before := call(t, s, "brief", nil)["through"]
		var changes []M
		for _, outline := range []bool{false, true} {
			item := oneBoard(t, s, M{"target": id, "compareSpeech": true, "outline": outline})
			if n := integer(as[M](item["counts"]), "reviewCount"); n != 0 || len(as[[]M](item["review"])) > 0 {
				t.Fatal(item)
			}
			if outline && enc(item["speechDiff"]) != enc(changes) {
				t.Fatal(item)
			}
			changes = as[[]M](item["speechDiff"])
			noSpeechVerdict(t, item)
		}
		if call(t, s, "brief", nil)["through"] != before {
			t.Fatal("comparison changed project")
		}
		return changes
	}
	clean := []M{shot("甲", "她"), shot("甲", "没有"), shot("甲", "看见。"), shot("乙", "等一下。"), shot("乙", "等一下。"),
		shot("甲", "我到了。"), shot("乙", "接电话。"), shot("甲", "🌙")}
	if diff := compare(clean); len(diff) != 0 {
		t.Fatal(diff)
	}
	altered := []M{clean[0], shot("甲", "已经"), clean[2], clean[3], clean[5], shot("丙", "接电话。"), clean[7]}
	diff := compare(altered)
	if len(diff) != 3 || !strings.Contains(enc(diff[0]["script"]), "没有") || !strings.Contains(enc(diff[0]["audio"]), "已经") ||
		integer(as[[]M](diff[0]["audio"])[0], "shot") != 2 || enc(diff[1]["audio"]) != "[]" || !strings.Contains(enc(diff[1]["script"]), "wait2") ||
		integer(diff[1], "previousShot") != 4 || integer(diff[1], "nextShot") != 5 ||
		!strings.Contains(enc(diff[2]["script"]), "乙") || !strings.Contains(enc(diff[2]["audio"]), "丙") {
		t.Fatal(diff)
	}
	// A transposition is represented by the two ends of the move, not
	// two independent errors. The original repeated lines are still valid.
	swapped := append([]M{}, clean...)
	swapped[5], swapped[6] = swapped[6], swapped[5]
	moves := compare(swapped)
	if len(moves) != 2 || !(enc(moves[0]["audio"]) == "[]" && enc(moves[1]["script"]) == "[]" ||
		enc(moves[0]["script"]) == "[]" && enc(moves[1]["audio"]) == "[]") {
		t.Fatal(moves)
	}
	replay := append(append([]M{}, clean...), clean[len(clean)-1])
	if diff := compare(replay); len(diff) != 1 || enc(diff[0]["script"]) != "[]" || !strings.Contains(enc(diff[0]["audio"]), "🌙") {
		t.Fatal(diff)
	}
}
