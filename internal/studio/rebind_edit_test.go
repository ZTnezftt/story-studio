package studio

import (
	"slices"
	"testing"
)

func TestRebindEditsAtomic(t *testing.T) {
	s := project(t)
	a := seed(t, s, false)
	const note = "workspace/director.md"
	call(t, s, "submit", edit(note, 0, "text", "保留录音。"))
	call(t, s, "submit", M{"mode": "edit", "edits": []M{{"target": a.board, "base": 1, "refs": []M{{"kind": "style", "target": note}}}}})
	board := read(t, s, a.board)
	m7 := board.Children[6]
	shot := read(t, s, m7)
	call(t, s, "submit", edit(a.b9, 1, "text", "对白九加长了一句。"))
	basis := call(t, s, "read", M{"target": a.ep, "as": "screenplay/1"})["basis"]
	// Only the new basis can resolve this span.
	patch := M{"audio": []M{{"use": "b9", "span": []int{4, 8}}}}
	req := M{"mode": "rebind", "target": a.board, "baseAt": 4, "basis": basis, "edits": []M{
		{"target": m7, "base": 1, "baseHash": shot.Hash(), "set": patch},
		{"target": a.m8, "base": 1, "baseHash": read(t, s, a.m8).Hash(), "set": M{"size": "中景"}},
	}}
	preview := call(t, s, "preview", req)
	plan := as[M](preview["plan"])
	items := as[[]M](plan["written"])
	if integer(preview, "changes") != 3 || !slices.Equal(as[[]string](plan["updatedShots"]), []string{m7, a.m8}) || len(items) != 2 || enc(as[M](items[0]["after"])["audio"]) != enc(patch["audio"]) {
		t.Fatal(preview)
	}
	if read(t, s, a.board).Hash() != board.Hash() || read(t, s, m7).Hash() != shot.Hash() {
		t.Fatal("preview persisted")
	}
	bad(t, s, "INVALID_REQUEST", "submit", req)
	req["confirm"] = true
	result := call(t, s, "submit", req)
	if enc(result["coverageChanges"]) != enc(plan["coverageChanges"]) {
		t.Fatal(result)
	}
	now := read(t, s, a.board)
	edited := read(t, s, m7)
	if now.Version != 3 || now.Basis.At != 5 || !slices.Equal(now.Children, board.Children) || !slices.Contains(now.Refs, board.Refs[1]) ||
		edited.Commit != now.Commit || edited.Version != 2 || !slices.Contains(edited.Refs, Link{"audio", a.b9, 2, 5}) ||
		read(t, s, a.m8).Commit != now.Commit || read(t, s, a.m2).Version != 1 {
		t.Fatal(now, edited)
	}
	if as[*Object](call(t, s, "read", M{"target": m7, "at": 4})["object"]).Hash() != shot.Hash() {
		t.Fatal("old shot lost")
	}
	call(t, s, "check", nil)
}

func TestRebindEditGuards(t *testing.T) {
	s := project(t)
	a := seed(t, s, false)
	other := call(t, s, "submit", M{"product": fixture(t, "storyboard"), "basis": a.input["basis"]})
	foreign := str(as[M](other["keys"]), "m8")
	board, shot := read(t, s, a.board), read(t, s, a.m8)
	first := M{"target": a.m8, "base": 1, "baseHash": shot.Hash(), "set": M{"size": "中景"}}
	req := M{"mode": "rebind", "target": a.board, "baseAt": 3, "basis": a.input["basis"], "confirm": true}
	for _, test := range []struct {
		code   string
		second M
	}{
		{"INVALID_REFERENCE", M{"target": foreign}},
		{"INVALID_REFERENCE", M{"target": a.ep}},
		{"INVALID_REQUEST", first},
		{"INVALID_REQUEST", M{"target": a.m2, "base": 1, "refs": []M{}}},
		{"VERSION_CONFLICT", M{"target": a.m2, "base": 1, "baseHash": "wrong", "set": M{"size": "近景"}}},
		{"VERSION_CONFLICT", M{"target": a.m2, "base": 2, "set": M{"size": "近景"}}},
		{"BASE_REQUIRED", M{"target": a.m2, "base": 1, "set": M{"size": "近景"}}},
		{"INVALID_FORMAT", M{"target": a.m2, "base": 1, "baseHash": read(t, s, a.m2).Hash(), "set": M{"durationMs": -1}}},
		{"INVALID_REFERENCE", M{"target": a.m2, "base": 1, "baseHash": read(t, s, a.m2).Hash(), "set": M{"audio": []M{{"use": "b10"}}}}},
	} {
		req["edits"] = []any{first, test.second}
		bad(t, s, test.code, "submit", req)
	}
	human := edit(a.m2, 1, "size", "远景")
	human["actor"] = "human/author"
	call(t, s, "submit", human)
	req["baseAt"] = 4
	req["edits"] = []M{first, {"target": a.m2, "base": 2, "set": M{"size": "近景"}}}
	bad(t, s, "PROTECTED", "submit", req)
	if read(t, s, a.board).Hash() != board.Hash() || read(t, s, a.m8).Hash() != shot.Hash() {
		t.Fatal("partial rebind persisted")
	}
}

// A shorter line can invalidate the entire old board before any per-shot
// edit can run. Its replacement must validate as a unit, even in compact mode.
func TestRebindShorterLineAcrossShots(t *testing.T) {
	s := project(t)
	a := seed(t, s, false)
	board := read(t, s, a.board)
	left, right := board.Children[6], board.Children[7]
	cue := func(lo, hi int) []M { return []M{{"use": "b9", "span": []int{lo, hi}}} }
	call(t, s, "submit", edit(left, 1, "audio", cue(0, 2)))
	call(t, s, "submit", edit(right, 1, "audio", cue(2, 4)))
	call(t, s, "submit", edit(a.b9, 1, "text", "走吧。"))
	input := call(t, s, "checkout", M{"target": a.ep})
	req := M{"mode": "rebind", "target": a.board, "baseAt": 5, "basis": input["basis"], "confirm": true}
	bad(t, s, "INVALID_REFERENCE", "preview", req)
	patch := func(id string, lo, hi int) M {
		o := read(t, s, id)
		return M{"target": id, "base": o.Version, "baseHash": o.Hash(), "set": M{"audio": cue(lo, hi)}}
	}
	req["edits"] = []M{patch(left, 0, 1)}
	bad(t, s, "INVALID_REFERENCE", "submit", as[M](req))
	if read(t, s, left).Version != 2 || read(t, s, a.board).Version != 1 {
		t.Fatal("failed rebind changed history")
	}
	req["edits"] = []M{patch(left, 0, 1), patch(right, 1, 3)}
	pre := call(t, s, "preview", req)
	plan := as[M](compactWrite(pre, false)["plan"])
	if enc(plan["coverageChanges"]) != "[]" || len(as[[]M](plan["written"])) != 2 {
		t.Fatal(pre)
	}
	call(t, s, "submit", req)
	for _, id := range []string{left, right} {
		shot := read(t, s, id)
		if shot.Commit != read(t, s, a.board).Commit || shot.Version != 3 {
			t.Fatal(shot)
		}
	}
}
