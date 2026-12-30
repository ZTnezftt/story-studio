package studio

import (
	"strings"
	"testing"
)

func TestRebindCoverageChanges(t *testing.T) {
	s := project(t)
	a := seed(t, s, false)
	board := read(t, s, a.board)
	// A longer script exposes a gap without modifying the existing cut.
	call(t, s, "submit", edit(a.b9, 1, "text", "对白九。🌙好"))
	input := call(t, s, "checkout", M{"target": a.ep})
	req := M{"mode": "rebind", "target": board.ID, "basis": input["basis"], "baseAt": 3, "confirm": true}
	plan := as[M](call(t, s, "preview", req)["plan"])
	submit := call(t, s, "submit", req)
	for _, result := range []M{plan, submit} {
		issues := as[[]M](result["coverageChanges"])
		if len(issues) != 1 || issues[0]["issue"] != "gap" || issues[0]["key"] != "b9" || enc(issues[0]["span"]) != "[4,6]" {
			t.Fatal(issues)
		}
	}
	next := M{"mode": "rebind", "target": board.ID, "basis": call(t, s, "checkout", M{"target": a.ep})["basis"], "baseAt": 4}
	if got := enc(as[M](call(t, s, "preview", next)["plan"])["coverageChanges"]); got != "[]" {
		t.Fatal(got)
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
	for _, tc := range []struct {
		audio  []M
		visual bool
		want   string
	}{
		{[]M{full}, false, ""},
		{[]M{full, full}, false, "overlap"},
		{nil, true, "unmatchedDialogue"},
		{nil, false, "unmatchedDialogue"},
		{[]M{partial}, false, "gap"},
	} {
		p := call(t, s, "preview", req(tc.audio, tc.visual))["plan"].(M)
		got := as[[]M](p["coverageChanges"])
		if tc.want == "" && len(got) != 0 || tc.want != "" && (len(got) != 1 || got[0]["issue"] != tc.want || got[0]["key"] != "line") {
			t.Fatal(tc.want, got)
		}
	}
	saved := call(t, s, "submit", req([]M{partial}, false))
	if !strings.Contains(enc(saved["coverageChanges"]), "[1,6]") {
		t.Fatal(saved)
	}
	unchanged := call(t, s, "preview", M{"mode": "rebind", "target": a.board, "basis": basis, "baseAt": 4})
	if enc(unchanged["plan"].(M)["coverageChanges"]) != "[]" {
		t.Fatal("repeated unchanged issues")
	}
	for _, q := range []M{{"preview": true}, {"format": "shotlist", "target": a.board}} {
		out := call(t, s, "export", q)
		issues := as[[]M](out["coverageIssues"])
		if len(issues) != 1 || issues[0]["key"] != "line" || enc(issues[0]["shots"]) != "[7]" || enc(issues[0]["span"]) != "[1,6]" {
			t.Fatal(issues)
		}
	}
	z := delivered(t, s, M{})
	if !strings.Contains(z["01-剧本.fountain"], "补充的一句。") || strings.Contains(z["02-分镜.csv"], "补充的一句。") {
		t.Fatal("unexpected delivery")
	}
	call(t, s, "submit", edit(first.ID, 2, "audio", []M{original, full}))
	if strings.Contains(enc(call(t, s, "export", M{"preview": true})["coverageIssues"]), `"line"`) {
		t.Fatal("fixed cue still flagged")
	}
	if !strings.Contains(delivered(t, s, M{})["02-分镜.csv"], "补充的一句。") {
		t.Fatal("missing restored cue")
	}
}
