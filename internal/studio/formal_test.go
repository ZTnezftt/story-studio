package studio

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const characterID = "assets/character/yubao.json"
const gateID = "assets/location/gate.json"
const malletID = "assets/prop/mallet.json"

func approvalRequest(t *testing.T, s *Store, target string, allow bool) M {
	t.Helper()
	p := rawOK(t, s, M{"op": "finalize", "target": target, "allowDraftDependencies": allow})
	plan := as[M](p["plan"])
	if enc(plan["confirmFields"]) != enc([]string{"base", "baseHash", "expectedFormalVersion"}) {
		t.Fatal("missing version preconditions", plan)
	}
	r := as[M](plan["confirmInput"])
	want := M{"target": target, "previewId": p["previewId"], "base": plan["base"], "baseHash": plan["baseHash"],
		"expectedFormalVersion": plan["expectedFormalVersion"], "allowDraftDependencies": allow}
	if enc(r) != enc(want) {
		t.Fatal("finalization handoff must only carry the previewed inputs", r)
	}
	r["op"], r["requestId"], r["reason"], r["confirm"] = "finalize", id(), "审查通过", true
	return r
}
func approve(t *testing.T, s *Store, target string) M {
	t.Helper()
	r := approvalRequest(t, s, target, false)
	r["session"] = claim(t, s, "human/test")
	defer rawOK(t, s, M{"op": "unlock", "session": r["session"]})
	return rawOK(t, s, r)
}
func formalList(t *testing.T, s *Store, target string) M {
	t.Helper()
	return rawOK(t, s, M{"op": "formal-versions", "target": target})
}
func characterEdit(t *testing.T, s *Store, base int, name string) M {
	return edit(t, s, characterID, base, "data", M{"name": name, "age": "十八", "traits": []string{"果断"}})
}

func TestFormalGroupingAndRestore(t *testing.T) {
	s := project(t)
	seedAssets(t, s)
	if read(t, s, characterID).Commit != read(t, s, gateID).Commit {
		t.Fatal("expected shared save")
	}
	for i := 2; i <= 8; i++ {
		call(t, s, "submit", characterEdit(t, s, i-1, strings.Repeat("张", i)))
		if i%2 != 0 {
			obj := read(t, s, characterID)
			got := approve(t, s, characterID)
			if integer(got, "formalVersion") != (i-1)/2 || read(t, s, characterID).Hash() != obj.Hash() {
				t.Fatal(got)
			}
		}
	}
	list := formalList(t, s, characterID)
	if integer(list, "latestFormalVersion") != 3 || integer(as[M](list["draft"]), "fromRevision") != 8 || integer(formalList(t, s, gateID), "latestFormalVersion") != 0 {
		t.Fatal(list)
	}
	for i, row := range as[[]M](list["items"]) {
		v := 3 - i
		h := as[[]M](rawOK(t, s, M{"op": "history", "target": characterID, "formalVersion": v})["items"])
		if integer(row, "number") != v || integer(h[0], "version") != 2*v+1 || integer(h[len(h)-1], "version") != []int{1, 4, 6}[v-1] || len(h) != []int{3, 2, 2}[v-1] {
			t.Fatal(row, h)
		}
	}
	old := rawOK(t, s, M{"op": "formal-versions", "target": characterID, "at": as[[]M](list["items"])[0]["at"], "limit": 1})
	if integer(old, "latestFormalVersion") != 2 || integer(old, "nextOffset") != 1 {
		t.Fatal(old)
	}
	first := rawOK(t, s, M{"op": "catalog", "target": characterID, "formalVersion": 1})
	if integer(as[[]M](first["items"])[0], "version") != 3 {
		t.Fatal(first)
	}
	if integer(approve(t, s, gateID), "formalVersion") != 1 {
		t.Fatal("number shared")
	}
	r := M{"op": "restore", "formalVersion": 1, "target": characterID}
	preview := rawOK(t, s, r)
	r["confirm"], r["session"], r["requestId"], r["previewId"] = true, claim(t, s, "human/test"), id(), preview["previewId"]
	rawOK(t, s, r)
	rawOK(t, s, r)
	rawOK(t, s, M{"op": "unlock", "session": r["session"]})
	if obj := read(t, s, characterID); obj.Version != 9 || integer(formalList(t, s, characterID), "latestFormalVersion") != 3 {
		t.Fatal(obj)
	}
	if got := approve(t, s, characterID); integer(got, "formalVersion") != 4 || integer(got, "revision") != 9 {
		t.Fatal(got)
	}
	if got := approve(t, s, characterID); got["created"] != false || integer(got, "formalVersion") != 4 {
		t.Fatal(got)
	}
	if n := rawOK(t, s, M{"op": "check"}); integer(n, "formalVersions") != 5 {
		t.Fatal(n)
	}
}

func TestFormalGlobalTrees(t *testing.T) {
	s := project(t)
	a := seed(t, s, true)
	script := read(t, s, a.ep).Root
	novel := read(t, s, script).Basis.Target
	chapter := read(t, s, novel).Children[0]
	paragraph := read(t, s, chapter).Children[0]
	scene := read(t, s, a.b9).Parent
	for _, target := range []string{novel, chapter, paragraph, script, a.ep, scene, a.b9, a.board, a.m2} {
		if integer(approve(t, s, target), "formalVersion") != 1 {
			t.Fatal(target)
		}
	}
	old := rawOK(t, s, M{"op": "checkout", "target": a.ep, "formalVersion": 1})
	p := approvalRequest(t, s, a.ep, false)
	call(t, s, "submit", M{"mode": "edit", "edits": []M{
		{"target": paragraph, "base": 1, "baseHash": revisionHash(t, s, paragraph, 1), "set": M{"text": "新段落"}},
		{"target": a.b9, "base": 1, "baseHash": revisionHash(t, s, a.b9, 1), "set": M{"text": "新台词"}},
		{"target": a.m2, "base": 1, "baseHash": revisionHash(t, s, a.m2, 1), "set": M{"action": "新镜头"}},
	}})
	p["session"] = claim(t, s, "human/test")
	rawFail(t, s, "PREVIEW_CHANGED", p)
	rawOK(t, s, M{"op": "unlock", "session": p["session"]})
	for _, target := range []string{novel, chapter, script, a.ep, scene, a.board} {
		if state := formalList(t, s, target); state["hasDraft"] != true || integer(state, "currentRevision") != 1 {
			t.Fatal(state)
		}
		if res := approve(t, s, target); integer(res, "formalVersion") != 2 || integer(res, "revision") != 1 {
			t.Fatal(res)
		}
		delta := rawOK(t, s, M{"op": "formal-diff", "target": target, "from": 1, "to": 2})
		history := rawOK(t, s, M{"op": "history", "target": target, "formalVersion": 2})
		if len(as[[]M](delta["items"])) != 1 || len(as[[]M](history["items"])) != 1 {
			t.Fatal(delta, history)
		}
	}
	if integer(formalList(t, s, a.m2), "latestFormalVersion") != 1 {
		t.Fatal("auto approved child")
	}
	if enc(rawOK(t, s, M{"op": "checkout", "target": a.ep, "formalVersion": 1})) != enc(old) {
		t.Fatal("changed old cut")
	}
	if !strings.Contains(enc(rawOK(t, s, M{"op": "checkout", "target": a.ep, "formalVersion": 2})), "新台词") {
		t.Fatal("missing descendant")
	}
	if strings.Contains(enc(rawOK(t, s, M{"op": "export", "target": a.board, "formalVersion": 1})), "新镜头") {
		t.Fatal("export drift")
	}
	if integer(as[[]M](rawOK(t, s, M{"op": "catalog", "parent": a.board, "formalVersion": 1})["items"])[1], "version") != 1 {
		t.Fatal("wrong historical shot")
	}
	if state := rawOK(t, s, M{"op": "catalog", "target": a.board, "includeFormal": true}); as[M](as[[]M](state["items"])[0]["formal"])["hasDraft"] != false {
		t.Fatal(state)
	}
	r := M{"op": "restore", "target": a.board, "formalVersion": 1}
	plan := rawOK(t, s, r)
	if integer(plan, "changes") != 1 {
		t.Fatal(plan)
	}
	r["session"], r["confirm"], r["previewId"], r["requestId"] = claim(t, s, "human/test"), true, plan["previewId"], id()
	rawOK(t, s, r)
	rawOK(t, s, M{"op": "unlock", "session": r["session"]})
	if read(t, s, a.m2).Version != 3 || read(t, s, a.board).Version != 1 || integer(approve(t, s, a.board), "formalVersion") != 3 {
		t.Fatal("tree restore")
	}
	rawOK(t, s, M{"op": "check"})
}

func TestFormalNoopRetryAndLease(t *testing.T) {
	s := project(t)
	seedAssets(t, s)
	r := approvalRequest(t, s, characterID, false)
	rawFail(t, s, "SESSION_REQUIRED", r)
	r["session"] = claim(t, s, "agent/editor")
	rawFail(t, s, "APPROVAL_REQUIRED", r)
	rawOK(t, s, M{"op": "unlock", "session": r["session"]})
	if integer(rawOK(t, s, M{"op": "brief"}), "dbVersion") != dbVersion {
		t.Fatal("unexpected project format")
	}
	key := claim(t, s, "agent/manager")
	r["session"] = key
	win := rawOK(t, s, r)
	if enc(rawOK(t, s, r)) != enc(win) {
		t.Fatal("lost receipt")
	}
	r["reason"] = "different"
	rawFail(t, s, "REQUEST_REUSED", r)
	r["requestId"] = id()
	rawFail(t, s, "VERSION_CONFLICT", r)
	rawOK(t, s, M{"op": "unlock", "session": key})
	original := read(t, s, characterID)
	call(t, s, "submit", edit(t, s, characterID, 1, "data", original.Fields["data"]))
	seq := integer(rawOK(t, s, M{"op": "brief"}), "through")
	if x := approve(t, s, characterID); x["created"] != false || integer(x, "formalVersion") != 1 || integer(rawOK(t, s, M{"op": "brief"}), "through") != seq {
		t.Fatal(x)
	}
	if x := rawOK(t, s, M{"op": "changes", "target": characterID}); integer(as[[]M](x["items"])[1], "formalVersion") != 1 {
		t.Fatal(x)
	}
	rawFail(t, s, "INVALID_REQUEST", M{"op": "read", "target": characterID, "formalVersion": 1, "at": 1})
	rawFail(t, s, "NOT_FOUND", M{"op": "finalize", "target": "workspace/notes/opening.md"})
	rawFail(t, s, "NOT_FOUND", M{"op": "finalize", "target": "types/character.json"})
}

func TestFormalExternalEditsAndIndependentPreview(t *testing.T) {
	s := project(t)
	seedAssets(t, s)
	r := approvalRequest(t, s, characterID, false)
	call(t, s, "submit", edit(t, s, "workspace/unrelated.md", 0, "text", "unrelated save"))
	putFile(t, s, gateID, "pending malformed unrelated content")
	r["session"] = claim(t, s, "human/test")
	rawOK(t, s, r)
	rawOK(t, s, M{"op": "unlock", "session": r["session"]})
	if b, err := os.ReadFile(filepath.Join(s.dir, gateID)); err != nil || string(b) != "pending malformed unrelated content" {
		t.Fatal("overwrote unrelated edit")
	}
	rawFail(t, s, "FILE_CONFLICT", M{"op": "finalize", "target": gateID})
	putFile(t, s, characterID, "unconfirmed")
	rawFail(t, s, "FILE_CONFLICT", M{"op": "finalize", "target": characterID})
	rawOK(t, s, M{"op": "read", "target": characterID, "formalVersion": 1})
}

func TestFormalPinnedReferences(t *testing.T) {
	s := project(t)
	seedNoteRefs(t, s)
	approve(t, s, heroAsset)
	call(t, s, "submit", edit(t, s, personaNote, 1, "text", "新笔记内容"))
	pinned := enc(rawOK(t, s, M{"op": "read", "target": heroAsset, "formalVersion": 1}))
	if !strings.Contains(pinned, "记账极清") || strings.Contains(pinned, "新笔记内容") || strings.Contains(pinned, secretNote) {
		t.Fatal(pinned)
	}
	call(t, s, "submit", M{"mode": "edit", "edits": []M{{"target": malletID, "base": 1, "baseHash": revisionHash(t, s, malletID, 1), "refs": []M{{"kind": "component", "target": characterID}}}}})
	r := approvalRequest(t, s, malletID, false)
	r["session"] = claim(t, s, "human/test")
	rawFail(t, s, "DRAFT_DEPENDENCY", r)
	r["allowDraftDependencies"] = true
	rawFail(t, s, "PREVIEW_CHANGED", r)
	override := approvalRequest(t, s, malletID, true)
	override["session"] = r["session"]
	if x := rawOK(t, s, override); integer(x, "draftDependencies") != 1 {
		t.Fatal(x)
	}
	rawOK(t, s, M{"op": "unlock", "session": r["session"]})
	approve(t, s, characterID)
	rawOK(t, s, M{"op": "check"})
}

func TestFormalTreeContextAndMembership(t *testing.T) {
	s := project(t)
	a := seed(t, s, false)
	approve(t, s, a.ep)
	script := read(t, s, a.ep).Parent
	call(t, s, "submit", edit(t, s, script, 1, "title", "另一标题"))
	if formalList(t, s, a.ep)["hasDraft"] != true {
		t.Fatal("title missing from approval")
	}
	approve(t, s, a.ep)
	if d := rawOK(t, s, M{"op": "formal-diff", "target": a.ep, "from": 1, "to": 2}); d["contextChange"] == nil {
		t.Fatal(d)
	}
	if strings.Contains(enc(rawOK(t, s, M{"op": "export", "target": a.ep, "formalVersion": 1})), "另一标题") {
		t.Fatal("old context changed")
	}
	sc := read(t, s, a.ep).Children[0]
	ep := rawOK(t, s, M{"op": "read", "target": a.ep, "formalVersion": 2})["tree"].(M)
	blocks := as[[]M](as[[]M](ep["scenes"])[0]["blocks"])
	added := M{"key": "extra", "kind": "action", "text": "她推开窗。"}
	call(t, s, "submit", edit(t, s, sc, 1, "blocks", append([]M{added}, blocks...)))
	approve(t, s, a.ep)
	if diff := rawOK(t, s, M{"op": "formal-diff", "target": a.ep, "from": 2, "limit": 1}); integer(diff, "nextOffset") != 1 {
		t.Fatal(diff)
	}
	if diff := rawOK(t, s, M{"op": "formal-diff", "target": a.ep, "from": 2, "to": 3, "offset": 1}); as[[]M](diff["items"])[0]["before"] != nil {
		t.Fatal(diff)
	}
	rawFail(t, s, "MEMBERSHIP_CHANGED", M{"op": "restore", "target": a.ep, "formalVersion": 2})
	rawFail(t, s, "INVALID_REQUEST", M{"op": "restore", "target": a.ep, "formalVersion": 2, "scope": "object"})
	rawOK(t, s, M{"op": "check"})
}

func TestFormalConcurrentApproval(t *testing.T) {
	s := project(t)
	seedAssets(t, s)
	a, b := approvalRequest(t, s, characterID, false), approvalRequest(t, s, characterID, false)
	key := claim(t, s, "human/test")
	a["session"], b["session"] = key, key
	peer := Open(s.dir)
	defer peer.Close()
	ch := make(chan M, 2)
	go func() { ch <- s.Run(a) }()
	go func() { ch <- peer.Run(b) }()
	wins := 0
	for range 2 {
		reply := <-ch
		if reply["ok"] == true {
			wins++
			continue
		}
		code := str(as[M](reply["error"]), "code")
		if code != "VERSION_CONFLICT" && code != "PROJECT_LOCKED" && code != "RECOVERY_REQUIRED" {
			t.Fatal(reply)
		}
	}
	if wins != 1 || integer(formalList(t, s, characterID), "latestFormalVersion") != 1 {
		t.Fatal(wins)
	}
	rawOK(t, s, M{"op": "check"})
}

func TestFormalSnapshotAndBackup(t *testing.T) {
	s := project(t)
	seedNoteRefs(t, s)
	snapshot := func() {
		key := claim(t, s, "human/test")
		token := rawOK(t, s, M{"op": "review"})["token"]
		rawOK(t, s, M{"op": "snapshot", "session": key, "message": "测试归档", "reviewToken": token, "confirm": true})
		rawOK(t, s, M{"op": "unlock", "session": key})
	}
	snapshot()
	if integer(formalList(t, s, heroAsset), "latestFormalVersion") != 0 {
		t.Fatal("implicit approval")
	}
	approve(t, s, heroAsset)
	snapshot()
	rawOK(t, s, M{"op": "evidence", "target": heroAsset, "source": personaNote, "version": "v1"})
	rawOK(t, s, M{"op": "evidence", "target": heroAsset, "source": personaNote, "version": "v2"})
	released := call(t, s, "release", M{"target": heroAsset, "formalVersion": 1, "confirm": true})
	if integer(as[M](released["manifest"]), "formalVersion") != 1 {
		t.Fatal(released)
	}
	if integer(formalList(t, s, heroAsset), "latestFormalVersion") != 1 {
		t.Fatal("release changed numbering")
	}
	approve(t, s, gateID)
	dir := filepath.Join(t.TempDir(), "clone")
	proof := rawOK(t, s, M{"op": "backup", "destination": dir})
	if integer(proof, "formalVersions") != 2 {
		t.Fatal(proof)
	}
	clone := Open(dir)
	defer clone.Close()
	rawOK(t, clone, M{"op": "rebuild"})
	if enc(formalList(t, s, heroAsset)) != enc(formalList(t, clone, heroAsset)) {
		t.Fatal("lost history")
	}
	// Even a re-addressed record with a consistent pointer must be checked
	// against the original content and dependencies during archive verification.
	var head projectHead
	readJSON := func(path string, v any) {
		b, err := os.ReadFile(filepath.Join(dir, path))
		if err != nil {
			t.Fatal(err)
		}
		decode(string(b), v)
	}
	readJSON(pointer, &head)
	var last event
	readJSON(journalPath(head.Head), &last)
	last.Finalization.ManifestHash = strings.Repeat("f", 64)
	b := pretty(last)
	newHead := sum(b)
	if err := os.Rename(filepath.Join(dir, journalPath(head.Head)), filepath.Join(dir, journalPath(newHead))); err != nil {
		t.Fatal(err)
	}
	head.Head = newHead
	putFile(t, clone, journalPath(head.Head), string(b))
	putFile(t, clone, pointer, string(pretty(head)))
	rawFail(t, clone, "CORRUPT_ARCHIVE", M{"op": "check"})
	rawFail(t, clone, "CORRUPT_ARCHIVE", M{"op": "read", "target": gateID, "formalVersion": 1})
}

func TestFormalReviewHints(t *testing.T) {
	s := project(t)
	a := seed(t, s, true)
	r := approvalRequest(t, s, a.ep, false)
	candidate := edit(t, s, a.b9, 1, "text", "仍待确认的台词")
	candidate["mode"] = "candidate"
	proposal := call(t, s, "submit", candidate)
	p := rawOK(t, s, M{"op": "finalize", "target": a.ep})
	if !strings.Contains(enc(p["plan"]), str(proposal, "candidate")) {
		t.Fatal(p)
	}
	r["session"] = claim(t, s, "human/test")
	rawFail(t, s, "PREVIEW_CHANGED", r)
	rawOK(t, s, M{"op": "unlock", "session": r["session"]})
	approve(t, s, a.ep)
	if got := rawOK(t, s, M{"op": "read", "target": a.ep, "formalVersion": 1}); strings.Contains(enc(got), "仍待确认的台词") {
		t.Fatal(got)
	}
	if got := rawOK(t, s, M{"op": "catalog", "target": a.ep, "formalVersion": 1, "includeFormal": true}); integer(as[M](as[[]M](got["items"])[0]["formal"]), "latestFormalVersion") != 1 {
		t.Fatal(got)
	}
	root := read(t, s, a.ep).Root
	putFile(t, s, "creative/episode/"+a.ep+".json", "pending")
	if formalList(t, s, root)["pendingExternal"] != true || formalList(t, s, a.board)["pendingExternal"] != false {
		t.Fatal("wrong dirty scope")
	}
	rawFail(t, s, "FILE_CONFLICT", M{"op": "finalize", "target": root})
}

func TestFormalFrozenNoteMetadata(t *testing.T) {
	s := project(t)
	seedNoteRefs(t, s)
	approve(t, s, heroAsset)
	for _, op := range []string{"read", "export"} {
		r := M{"op": op, "target": heroAsset, "formalVersion": 1}
		before := rawOK(t, s, r)
		call(t, s, "submit", edit(t, s, personaNote, read(t, s, personaNote).Version, "text", "更新后仅供内部审阅"))
		after := rawOK(t, s, r)
		if enc(before) != enc(after) || strings.Contains(enc(after), "currentHash") {
			t.Fatal(before, after)
		}
	}
}
