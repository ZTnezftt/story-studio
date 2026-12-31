package studio

import (
	"slices"
	"strings"
	"testing"
)

func TestRebindEditsAtomic(t *testing.T) {
	s := project(t)
	a := seed(t, s, false)
	const note = "workspace/director.md"
	call(t, s, "submit", edit(t, s, note, 0, "text", "保留录音。"))
	call(t, s, "submit", M{"mode": "edit", "edits": []M{{"target": a.board, "base": 1, "baseHash": revisionHash(t, s, a.board, 1), "refs": []M{{"kind": "style", "target": note}}}}})
	board := read(t, s, a.board)
	m7 := board.Children[6]
	shot := read(t, s, m7)
	call(t, s, "submit", edit(t, s, a.b9, 1, "text", "对白九加长了一句。"))
	basis := call(t, s, "read", M{"target": a.ep, "as": "screenplay/1"})["basis"]
	// Explicitly revise the board text and confirm its relation to the new block.
	patch := M{"audio": []M{{"speaker": "角色丙", "text": "对白九加长了一句。"}}, "links": []M{{"kind": "audio", "cue": 0, "target": "b9"}}}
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
	noSpeechVerdict(t, plan)
	noSpeechVerdict(t, result)
	if enc(result["updatedShots"]) != enc(plan["updatedShots"]) {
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
		{"INVALID_REFERENCE", M{"target": a.m2, "base": 1, "baseHash": read(t, s, a.m2).Hash(), "set": M{"links": []M{{"kind": "source", "target": "unknown"}}}}},
	} {
		req["edits"] = []any{first, test.second}
		bad(t, s, test.code, "submit", req)
	}
	human := edit(t, s, a.m2, 1, "size", "远景")
	human["actor"] = "human/author"
	call(t, s, "submit", human)
	req["baseAt"] = 4
	req["edits"] = []M{first, {"target": a.m2, "base": 2, "set": M{"size": "近景"}}}
	bad(t, s, "PROTECTED", "submit", req)
	if read(t, s, a.board).Hash() != board.Hash() || read(t, s, a.m8).Hash() != shot.Hash() {
		t.Fatal("partial rebind persisted")
	}
}

// Shortening the script does not invalidate the actual words on the cut.
func TestRebindShorterLineAcrossShots(t *testing.T) {
	s := project(t)
	a := seed(t, s, false)
	board := read(t, s, a.board)
	left, right := board.Children[6], board.Children[7]
	cue := func(text string) []M { return []M{{"speaker": "角色丙", "text": text}} }
	call(t, s, "submit", edit(t, s, left, 1, "audio", cue("对白")))
	call(t, s, "submit", edit(t, s, right, 1, "audio", cue("九。")))
	call(t, s, "submit", edit(t, s, a.b9, 1, "text", "走吧。"))
	req := M{"mode": "rebind", "target": a.board, "basis": call(t, s, "checkout", M{"target": a.ep})["basis"], "baseAt": 5, "confirm": true}
	preview := call(t, s, "preview", as[M](req))
	noSpeechVerdict(t, preview)
	if !strings.Contains(enc(as[M](preview["plan"])["scriptChanges"]), "走吧。") || read(t, s, left).Version != 2 || read(t, s, a.board).Version != 1 {
		t.Fatal(preview)
	}
	patch := func(id, text string) M {
		o := read(t, s, id)
		return M{"target": id, "base": o.Version, "baseHash": o.Hash(), "set": M{"audio": cue(text)}}
	}
	req["edits"] = []M{patch(left, "走"), patch(right, "吧。")}
	plan := as[M](compactWrite(call(t, s, "preview", req), false)["plan"])
	noSpeechVerdict(t, plan)
	if len(as[[]M](plan["written"])) != 2 {
		t.Fatal(plan)
	}
	call(t, s, "submit", req)
	for _, id := range []string{left, right} {
		shot := read(t, s, id)
		if shot.Commit != read(t, s, a.board).Commit || shot.Version != 3 {
			t.Fatal(shot)
		}
	}
}

func TestOrderBeforeInsertKeepsOriginalIdentities(t *testing.T) {
	s := project(t)
	a := seed(t, s, false)
	root := read(t, s, a.board)
	before := slices.Clone(root.Children)
	order := slices.Clone(before)
	order[0], order[1] = order[1], order[0]
	sc := as[[]M](root.Fields["scenes"])[0]
	insert := M{"scene": sc["key"], "before": read(t, s, order[1]).Key, "shots": []M{{"action": "灯灭", "key": "light"}}}
	req := M{"mode": "edit", "edits": []M{{"target": root.ID, "base": 1, "baseHash": root.Hash(), "order": order, "set": M{"insert": insert}}}}
	preview := call(t, s, "preview", req)
	item := as[[]M](as[M](preview["plan"])["written"])[0]
	if enc(as[M](item["before"])["order"]) != enc(before) || integer(as[M](preview["summary"]), "shotsMoved") != 2 ||
		integer(as[M](preview["summary"]), "shotsCreated") != 1 || !slices.Equal(read(t, s, a.board).Children, before) {
		t.Fatal(preview)
	}
	saved := call(t, s, "submit", req)
	add := as[[]M](as[[]M](saved["written"])[0]["inserted"])[0]
	if !slices.Equal(read(t, s, a.board).Children, slices.Insert(slices.Clone(order), 1, str(add, "id"))) {
		t.Fatal(saved)
	}
	script := as[M](call(t, s, "checkout", M{"target": a.ep})["product"])
	stage := read(t, s, read(t, s, a.ep).Children[0])
	rows := as[[]M](as[[]M](as[[]M](script["episodes"])[0]["scenes"])[0]["blocks"])
	revised := slices.Clone(stage.Children)
	revised[0], revised[1] = revised[1], revised[0]
	update := M{"mode": "edit", "edits": []M{{"target": stage.ID, "base": 1, "baseHash": stage.Hash(), "order": revised, "set": M{"blocks": slices.Insert(slices.Clone(rows), 1, M{"kind": "action", "key": "step", "text": "走进来。"})}}}}
	bad(t, s, "INVALID_REQUEST", "submit", update)
	rows[0], rows[1] = rows[1], rows[0]
	blocks := slices.Insert(rows, 1, M{"kind": "action", "key": "step", "text": "走进来。"})
	update["edits"].([]M)[0]["set"] = M{"blocks": blocks}
	call(t, s, "submit", update)
	after := read(t, s, stage.ID).Children
	if read(t, s, after[1]).Key != "step" || !slices.Equal(slices.Delete(after, 1, 2), revised) {
		t.Fatal(after)
	}
	call(t, s, "check", nil)
}
