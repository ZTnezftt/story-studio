package studio

import (
	"strings"
	"testing"
)

func TestRebindCoverageChanges(t *testing.T) {
	s := project(t)
	a := seed(t, s, false)
	board := read(t, s, a.board)
	// The original explicit span covers all four characters, but no longer
	// reaches the end when the same key gains two Unicode characters.
	call(t, s, "submit", edit(board.Children[6], 1, "audio", []M{{"use": "b9", "span": []int{0, 4}}}))
	scene := read(t, s, read(t, s, a.ep).Children[0])
	ep := as[[]M](as[M](a.input["product"])["episodes"])[0]
	blocks := as[[]M](as[[]M](ep["scenes"])[0]["blocks"])
	added := M{"key": "new", "kind": "action", "text": "起身。"}
	call(t, s, "submit", edit(scene.ID, 1, "blocks", append(blocks, added)))
	call(t, s, "submit", edit(a.b9, 1, "text", "对白九。🌙好"))
	input := call(t, s, "read", M{"target": a.ep, "as": "screenplay/1"})
	shot := read(t, s, board.Children[0])
	set := M{"sources": []string{}, "subtitles": []M{
		{"use": "b2", "span": []int{0, 3}}, {"use": "b2", "span": []int{1, 3}}, {"text": "。"},
	}}
	req := M{"mode": "rebind", "target": board.ID, "basis": input["basis"], "baseAt": 5, "confirm": true,
		"edits": []M{{"target": shot.ID, "base": 1, "baseHash": shot.Hash(), "set": set}}}
	want := []M{
		{"key": "b1", "issue": "lostReference"},
		{"key": "b2", "issue": "overlap", "span": []int{1, 3}},
		{"key": "b2", "issue": "gap", "span": []int{3, 4}},
		{"key": "b9", "issue": "gap", "span": []int{4, 6}},
		{"key": "new", "issue": "unused"},
	}
	preview := as[M](call(t, s, "preview", req)["plan"])
	submit := call(t, s, "submit", req)
	for _, result := range []M{preview, submit} {
		if got := enc(result["coverageChanges"]); got != enc(want) {
			t.Fatalf("coverageChanges = %s, want %s", got, enc(want))
		}
	}
	// Existing omissions and repetitions must not reappear as new findings.
	input = call(t, s, "read", M{"target": a.ep, "as": "screenplay/1"})
	next := M{"mode": "rebind", "target": board.ID, "basis": input["basis"], "baseAt": 6}
	plan := as[M](call(t, s, "preview", next)["plan"])
	if got := enc(plan["coverageChanges"]); got != "[]" {
		t.Fatalf("unchanged coverage = %s", got)
	}
}

func TestRebindCueIntervals(t *testing.T) {
	// [1,5), [1,3), [2,4) overlap through position 4. The adjoining
	// intervals [4,5) and [5,6) continue coverage without an internal gap.
	b := blockCoverage{length: 7, delta: map[int]int{1: 2, 2: 1, 3: -1, 4: 0, 5: -1, 6: -1}}
	want := []M{
		{"key": "k", "issue": "gap", "span": []int{0, 1}},
		{"key": "k", "issue": "overlap", "span": []int{1, 5}},
		{"key": "k", "issue": "gap", "span": []int{6, 7}},
	}
	if got := enc(b.cueIssues("k")); got != enc(want) {
		t.Fatalf("cue issues = %s, want %s", got, enc(want))
	}
}

func TestNewCueCoverageInRebindAndDelivery(t *testing.T) {
	s := project(t)
	a := seed(t, s, false)
	board := read(t, s, a.board)
	scene := read(t, s, read(t, s, a.ep).Children[0])
	ep := as[[]M](as[M](a.input["product"])["episodes"])[0]
	blocks := as[[]M](as[[]M](ep["scenes"])[0]["blocks"])
	call(t, s, "submit", edit(scene.ID, 1, "blocks", append(blocks,
		M{"key": "line", "kind": "dialogue", "text": "补充的一句。", "speaker": "角色乙"},
		M{"key": "sub", "kind": "subtitle", "text": "月🌙亮"},
		M{"key": "move", "kind": "action", "text": "落座。"})))
	basis := call(t, s, "checkout", M{"target": a.ep})["basis"]
	first, second := read(t, s, board.Children[6]), read(t, s, board.Children[7])
	patch := func(shot *Object, fields M) M {
		return M{"target": shot.ID, "base": shot.Version, "baseHash": shot.Hash(), "set": fields}
	}
	req := func(lines []M, visual bool) M {
		src := []string{"b8", "move"}
		if visual {
			src = append(src, "line")
		}
		return M{"mode": "rebind", "target": a.board, "basis": basis, "baseAt": 3, "confirm": true,
			"edits": []M{patch(first, M{"audio": append([]M{{"use": "b9"}}, lines...), "sources": src,
				"subtitles": []M{{"use": "sub", "span": []int{0, 2}}}}), patch(second, M{"subtitles": []M{{"use": "sub", "span": []int{2, 3}}}})}}
	}
	full := M{"use": "line"}
	partial := M{"use": "line", "span": []int{0, 1}}
	for _, tc := range []struct {
		audio  []M
		visual bool
		want   []M
	}{
		{[]M{full}, false, []M{}},
		{[]M{full, full}, false, []M{{"key": "line", "issue": "overlap", "span": []int{0, 6}}}},
		{nil, true, []M{{"key": "line", "issue": "missingCue", "channel": "audio"}}},
		{nil, false, []M{{"key": "line", "issue": "unused"}}},
		{[]M{partial}, false, []M{{"key": "line", "issue": "gap", "span": []int{1, 6}}}},
	} {
		q := req(tc.audio, tc.visual)
		p := call(t, s, "preview", q)["plan"].(M)
		if enc(p["coverageChanges"]) != enc(tc.want) {
			t.Errorf("want %s got %s", enc(tc.want), enc(p["coverageChanges"]))
		}
	}
	saved := call(t, s, "submit", req([]M{partial}, false))
	if !strings.Contains(enc(saved["coverageChanges"]), `"span":[1,6]`) {
		t.Error("missing saved issue")
	}
	unchanged := call(t, s, "preview", M{"mode": "rebind", "target": a.board, "basis": basis, "baseAt": 4})
	if enc(unchanged["plan"].(M)["coverageChanges"]) != "[]" {
		t.Fatal("repeated unchanged issues")
	}
	for _, q := range []M{{"preview": true}, {"format": "shotlist", "target": a.board}} {
		out := call(t, s, "export", q)
		var line []M
		for _, issue := range as[[]M](out["coverageIssues"]) {
			if issue["key"] == "line" {
				line = append(line, issue)
			}
		}
		want := []M{{"key": "line", "episode": 1, "shots": []int{7}, "issue": "gap", "span": []int{1, 6}}}
		if enc(line) != enc(want) {
			t.Errorf("missing final issue %v", out["coverageIssues"])
		}
	}
	z := delivered(t, s, M{})
	if !strings.Contains(z["01-剧本.fountain"], "补充的一句。") || strings.Contains(z["02-分镜.csv"], "补充的一句。") {
		t.Fatal("unexpected delivery")
	}
	call(t, s, "submit", edit(first.ID, 2, "audio", []M{{"use": "b9"}, full}))
	if strings.Contains(enc(call(t, s, "export", M{"preview": true})["coverageIssues"]), `"line"`) {
		t.Fatal("fixed cue still flagged")
	}
	if !strings.Contains(delivered(t, s, M{})["02-分镜.csv"], "补充的一句。") {
		t.Fatal("missing restored cue")
	}
}
