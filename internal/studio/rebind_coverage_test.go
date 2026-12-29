package studio

import "testing"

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
