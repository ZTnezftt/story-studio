package studio

import (
	"strings"
	"testing"
)

func TestRebindProtectedShotsAsOneCandidate(t *testing.T) {
	s := project(t)
	a := seed(t, s, false)
	board := read(t, s, a.board)
	one, two, untouched := board.Children[0], board.Children[6], board.Children[1]
	for i, shot := range []string{one, two, untouched} {
		r := edit(t, s, shot, 1, "durationMs", 3500)
		r["actor"] = []string{"human/a", "human/b", "human/c"}[i]
		call(t, s, "submit", r)
	}
	ep := read(t, s, a.ep)
	block := read(t, s, ep.Children[0]).Children[0]
	call(t, s, "submit", edit(t, s, block, 1, "text", "新动作。"))
	call(t, s, "submit", edit(t, s, a.b9, 1, "text", "新对白。"))
	req := M{"mode": "rebind", "baseAt": 7, "target": a.board, "basis": call(t, s, "checkout", M{"target": a.ep})["basis"], "confirm": true}
	// Include both a requested edit and an update of just the pinned reference.
	req["edits"] = []M{{"target": two, "base": 2, "baseHash": read(t, s, two).Hash(), "set": M{"durationMs": 4200}}}
	for _, op := range []string{"preview", "submit"} {
		out := exercise(s, request(op, as[M](req)))
		f, ok := out["error"].(Failure)
		if !ok || f.Code != "PROTECTED" {
			t.Fatal(op, out)
		}
		d, ok := f.Details.(M)
		if !ok {
			t.Fatalf("missing blocker list: %+v", f)
		}
		rows := as[[]M](d["blockers"])
		if len(rows) != 2 || rows[0]["id"] != one || rows[0]["key"] != "m1" || rows[0]["owner"] != "human/a" || integer(rows[0], "version") != 2 ||
			rows[1]["id"] != two || rows[1]["owner"] != "human/b" || !strings.Contains(enc(d["options"]), "asCandidate") {
			t.Fatal(op, f)
		}
	}
	if read(t, s, one).Version != 2 || read(t, s, two).Version != 2 || read(t, s, a.board).Version != 1 {
		t.Fatal("refusal wrote partial changes")
	}
	delete(req, "confirm")
	req["asCandidate"] = true
	plan := as[M](call(t, s, "preview", as[M](req))["plan"])
	if plan["mode"] != "candidate" || len(as[[]M](plan["proposed"].(M)["protectedTargets"])) != 2 {
		t.Fatal(plan)
	}
	id := call(t, s, "submit", as[M](req))["candidate"]
	if read(t, s, one).Version != 2 || read(t, s, two).Version != 2 || read(t, s, a.board).Version != 1 {
		t.Fatal("candidate changed adopted work")
	}
	p := call(t, s, "proposal", M{"target": id})
	if len(as[[]M](p["protectedTargets"])) != 2 || len(as[[]M](p["conflicts"])) != 0 {
		t.Fatal(p)
	}
	bad(t, s, "INVALID_REQUEST", "adopt", M{"candidate": id})
	adopt := call(t, s, "adopt", M{"candidate": id, "actor": "agent/manager", "reason": "双方确认两处变动", "confirm": true})
	if enc(adopt["updatedShots"]) != enc([]string{one, two}) {
		t.Fatal(adopt)
	}
	left, right, root := read(t, s, one), read(t, s, two), read(t, s, a.board)
	if left.Commit != root.Commit || right.Commit != root.Commit || left.Version != 3 || right.Version != 3 || root.Version != 2 || read(t, s, untouched).Version != 2 ||
		integer(right.Fields, "durationMs") != 4200 || !left.Protected || !right.Protected {
		t.Fatal(left, right, root)
	}
	old := call(t, s, "read", M{"target": two, "at": 7})["object"].(M)
	if integer(old["fields"].(M), "durationMs") != 3500 {
		t.Fatal("lost old shot")
	}
	bad(t, s, "PROTECTED", "submit", edit(t, s, one, 3, "durationMs", 900))
	p = call(t, s, "proposal", M{"target": id, "workspace": "both"})
	if p["proposedBy"] != "agent/test" || p["resolvedBy"] != "agent/manager" || p["reason"] != "双方确认两处变动" || p["state"] != "adopt" || integer(p, "resolvedAt") != root.Commit {
		t.Fatal(p)
	}
	if before := call(t, s, "proposal", M{"target": id, "at": 8}); before["state"] != "open" || before["resolvedBy"] != nil {
		t.Fatal(before)
	}
}

func TestRebindCandidateCannotOutliveItsBaseline(t *testing.T) {
	s := project(t)
	a := seed(t, s, false)
	h := edit(t, s, a.m8, 1, "durationMs", 3200)
	h["actor"] = "human/a"
	call(t, s, "submit", h)
	call(t, s, "submit", edit(t, s, a.b10, 1, "text", "换过的动作。"))
	req := M{"mode": "rebind", "asCandidate": true, "baseAt": 4, "basis": call(t, s, "checkout", M{"target": a.ep})["basis"], "target": a.board}
	c := call(t, s, "submit", req)["candidate"]
	call(t, s, "submit", edit(t, s, a.m2, 1, "durationMs", 4100))
	q := call(t, s, "proposal", M{"target": c})
	if !strings.Contains(enc(q["conflicts"]), a.m2) {
		t.Fatal(q)
	}
	bad(t, s, "VERSION_CONFLICT", "adopt", M{"confirm": true, "candidate": c})
	if read(t, s, a.board).Version != 1 || read(t, s, a.m8).Version != 2 {
		t.Fatal("stale board changed")
	}
}

func TestReviewStaleCandidateAndGuardActor(t *testing.T) {
	s := project(t)
	for _, actor := range []string{" human/author", "agent/test　", "human/a\t"} {
		r := s.Run(M{"op": "lock", "actor": actor})
		if r["ok"] == true {
			s.Run(M{"op": "unlock", "session": r["data"].(M)["session"]})
			t.Error("accepted padded actor")
		}
	}
	for _, op := range []string{"proposal", "released", "original"} {
		bad(t, s, "INVALID_REQUEST", op, M{})
	}
	a := seed(t, s, false)
	change := edit(t, s, a.m8, 1, "durationMs", 5000)
	change["actor"] = "human/user"
	call(t, s, "submit", change)
	stale := edit(t, s, a.m8, 1, "durationMs", 2000)
	stale["mode"] = "candidate"
	id := call(t, s, "submit", stale)["candidate"]
	p := call(t, s, "proposal", M{"target": id})
	c := as[[]M](p["conflicts"])
	if p["proposedBy"] != "agent/test" || p["stale"] != true || len(c) != 1 || c[0]["target"] != a.m8 || integer(c[0], "expected") != 1 || integer(c[0], "actual") != 2 || !strings.Contains(enc(p["protectedTargets"]), "human/user") {
		t.Fatal(p)
	}
	bad(t, s, "VERSION_CONFLICT", "adopt", M{"candidate": id, "confirm": true})
	keyed := M{"mode": "candidate", "basis": call(t, s, "checkout", M{"target": a.board})["basis"], "edits": []M{{"key": "m8", "set": M{"durationMs": 4000}}}}
	other := call(t, s, "submit", keyed)["candidate"]
	call(t, s, "submit", edit(t, s, a.m2, 1, "durationMs", 4200))
	p = call(t, s, "proposal", M{"target": other})
	if !strings.Contains(enc(p["protectedTargets"]), a.m8) || !strings.Contains(enc(p["conflicts"]), a.m2) {
		t.Fatal(p)
	}
	bad(t, s, "INPUT_CHANGED", "adopt", M{"candidate": other, "confirm": true})
	call(t, s, "reject", M{"candidate": other, "reason": "另一镜已修改"})
	if call(t, s, "proposal", M{"target": other, "workspace": "both"})["reason"] != "另一镜已修改" {
		t.Fatal("resolution reason missing")
	}
}

func TestProposalChecksTargetAndInputSeparately(t *testing.T) {
	s := project(t)
	a := seed(t, s, false)
	basis := call(t, s, "checkout", M{"target": a.ep})["basis"]
	call(t, s, "submit", edit(t, s, a.b9, 1, "text", "已修订的对白"))
	// The explicit edit is up to date. Its independently declared input
	// still describes the previous version of the very same block.
	req := edit(t, s, a.b9, 2, "text", "提议的对白")
	req["mode"], req["basis"] = "candidate", basis
	id := call(t, s, "submit", req)["candidate"]
	review := call(t, s, "proposal", M{"target": id})
	rows := as[[]M](review["conflicts"])
	if review["stale"] != true || len(rows) != 1 || rows[0]["target"] != a.b9 ||
		integer(rows[0], "expected") != 1 || integer(rows[0], "actual") != 2 {
		t.Fatal("omitted basis conflict", review["conflicts"])
	}
	bad(t, s, "INPUT_CHANGED", "adopt", M{"candidate": id, "confirm": true})
	req = edit(t, s, a.b9, 2, "text", "明确采用旧依据")
	req["mode"], req["basis"], req["inputPolicy"] = "candidate", basis, "pinned"
	pinned := call(t, s, "submit", req)["candidate"]
	if call(t, s, "proposal", M{"target": pinned})["stale"] != false {
		t.Fatal("pinned input treated as a conflict")
	}
	call(t, s, "adopt", M{"candidate": pinned, "confirm": true})
}

func TestProposalReviewsInheritedNoteWithoutExposingIt(t *testing.T) {
	s := project(t)
	seedNoteRefs(t, s)
	change := edit(t, s, heroAsset, 1, "data", M{"name": "杜十娘", "age": "十九", "traits": []string{"刚烈"}})
	change["mode"] = "candidate"
	id := call(t, s, "submit", change)["candidate"]
	call(t, s, "submit", edit(t, s, personaNote, 1, "text", "新的人物说明"))
	review := call(t, s, "proposal", M{"target": id, "workspace": "both"})
	if review["stale"] != true || !strings.Contains(enc(review["conflicts"]), personaNote) {
		t.Fatal("omitted inherited note", review["conflicts"])
	}
	public := call(t, s, "proposal", M{"target": id})
	if public["stale"] != true || strings.Contains(enc(public), "workspace/") || strings.Contains(enc(public), "新的人物说明") {
		t.Fatal("exposed inherited note or hid a conflict", public)
	}
	bad(t, s, "INPUT_CHANGED", "adopt", M{"candidate": id, "confirm": true})
}
