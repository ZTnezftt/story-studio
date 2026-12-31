package studio

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func request(op string, r M) M {
	if r == nil {
		r = M{}
	}
	r["op"] = op
	if r["requestId"] == nil {
		r["requestId"] = id()
	}
	if r["actor"] == nil && op != "changes" {
		r["actor"] = "agent/test"
	}
	return r
}

// Normal feature tests use real short-lived grants. Ownership and invalid
// credentials are exercised separately with raw Run calls.
func exercise(s *Store, r M) M {
	op := str(r, "op")
	switch op {
	case "submit", "release", "import", "reject", "adopt", "restore", "sync":
	default:
		return s.Run(r)
	}
	grant := s.Run(M{"op": "lock", "actor": r["actor"]})
	if grant["ok"] != true {
		return grant
	}
	key := grant["data"].(M)["session"]
	defer s.Run(M{"op": "unlock", "session": key})
	r["session"] = key
	return s.Run(r)
}
func call(t *testing.T, s *Store, op string, r M) M {
	t.Helper()
	out := exercise(s, request(op, r))
	if out["ok"] != true {
		t.Fatalf("%s: %s", op, enc(out))
	}
	return as[M](out["data"])
}
func bad(t *testing.T, s *Store, code, op string, r M) {
	t.Helper()
	out := exercise(s, request(op, r))
	if out["ok"] == true || str(as[M](out["error"]), "code") != code {
		t.Fatalf("expected %s, got %s", code, enc(out))
	}
}
func file(t *testing.T, p string) string {
	t.Helper()
	b, e := os.ReadFile("../../" + p)
	if e != nil {
		t.Fatal(e)
	}
	return string(b)
}
func fixture(t *testing.T, name string) M {
	var m M
	decode(file(t, "examples/fixture/"+name+".json"), &m)
	return m
}
func project(t *testing.T) *Store {
	t.Helper()
	s := Open(t.TempDir())
	t.Cleanup(s.Close)
	call(t, s, "init", M{"title": "格式测试"})
	return s
}

// Build valid fixtures at the point where the test reads its input.
// The request runner must never repair missing hashes or preview IDs.
func revisionHash(t *testing.T, s *Store, target any, version int) string {
	t.Helper()
	return str(rawOK(t, s, M{"op": "read", "target": target, "version": version}), "hash")
}

func edit(t *testing.T, s *Store, target string, base int, field string, value any) M {
	t.Helper()
	e := M{"target": target, "base": base, "set": M{field: value}}
	if base > 0 {
		e["baseHash"] = revisionHash(t, s, target, base)
	}
	return M{"mode": "edit", "edits": []M{e}}
}

func syncExternal(t *testing.T, s *Store, params M) M {
	t.Helper()
	preview := call(t, s, "sync", params)
	params["previewId"], params["confirm"] = preview["previewId"], true
	return call(t, s, "sync", params)
}

func read(t *testing.T, s *Store, target string) *Object {
	return as[*Object](call(t, s, "read", M{"target": target})["object"])
}

type sample struct {
	ep, board, b8, b9, b10, m2, m8 string
	input                          M
}

func seed(t *testing.T, s *Store, fromNovel bool) sample {
	t.Helper()
	sc := M{"product": fixture(t, "screenplay")}
	if fromNovel {
		a := call(t, s, "import", M{"product": fixture(t, "novel")})
		sc["basis"] = call(t, s, "read", M{"as": "novel/1", "target": a["id"]})["basis"]
		sc["links"] = []M{{"owner": "b9", "kind": "adapted_from", "target": "p5"}}
	}
	b := call(t, s, "submit", sc)
	keys := as[map[string]string](b["keys"])
	input := call(t, s, "read", M{"as": "screenplay/1", "target": keys["e1"]})
	if enc(input["product"]) != enc(fixture(t, "screenplay")) {
		t.Fatal("script round trip")
	}
	c := call(t, s, "submit", M{"product": fixture(t, "storyboard"), "basis": input["basis"]})
	shots := as[map[string]string](c["keys"])
	return sample{keys["e1"], str(c, "id"), keys["b8"], keys["b9"], keys["b10"], shots["m2"], shots["m8"], input}
}
func TestBothEntryPoints(t *testing.T) {
	for _, novel := range []bool{true, false} {
		s := project(t)
		a := seed(t, s, novel)
		for target, name := range map[string]string{a.ep: "screenplay", a.board: "storyboard"} {
			out := call(t, s, "export", M{"target": target})
			if str(out, "content") != file(t, "examples/fixture/"+name+".md") {
				t.Fatalf("export mismatch: %s", str(out, "content"))
			}
		}
		for key, count := range map[string]int{a.b8: 2, a.b9: 1} {
			links := call(t, s, "refs", M{"target": key})
			if len(as[[]M](links["users"])) != count {
				t.Fatal(links)
			}
		}
		if (len(read(t, s, a.b9).Refs) > 0) != novel {
			t.Fatal("fabricated or missing origin")
		}
		c := call(t, s, "export", M{"target": a.board, "format": "csv"})
		if !strings.Contains(str(c, "content"), "角色丙（录音）：对白九。") {
			t.Fatal("missing dialogue")
		}
	}
}
func TestHistoryAndRetry(t *testing.T) {
	s := project(t)
	a := seed(t, s, false)
	release := call(t, s, "release", M{"target": a.board, "confirm": true})
	r := edit(t, s, a.m2, 1, "durationMs", 5000)
	for _, op := range []string{"validate", "preview"} {
		preview := call(t, s, op, r)
		if preview["preview"] != true || integer(preview, "changes") != 1 || read(t, s, a.m2).Version != 1 {
			t.Fatal(op, preview)
		}
	}
	call(t, s, "submit", r)
	call(t, s, "submit", r)
	if v := read(t, s, a.m2); v.Version != 2 {
		t.Fatal("duplicate", v)
	}
	delta := call(t, s, "diff", M{"target": a.m2, "from": 1, "to": 2})
	before, after := as[Object](delta["before"]), as[Object](delta["after"])
	if integer(before.Fields, "durationMs") != 3000 || integer(after.Fields, "durationMs") != 5000 {
		t.Fatal(delta)
	}
	r["reason"] = "changed"
	bad(t, s, "REQUEST_REUSED", "submit", r)
	if integer(call(t, s, "export", M{"target": a.board}), "durationMs") != 26000 {
		t.Fatal("duration")
	}
	if integer(call(t, s, "export", M{"target": a.board, "at": 2}), "durationMs") != 24000 {
		t.Fatal("history")
	}
	path := filepath.Join(t.TempDir(), "copy")
	call(t, s, "backup", M{"destination": path})
	copy := Open(path)
	defer copy.Close()
	if call(t, copy, "released", M{"target": release["id"]})["content"] != file(t, "examples/fixture/storyboard.md") {
		t.Fatal("changed release")
	}
}
func TestCandidateAndConflict(t *testing.T) {
	s := project(t)
	a := seed(t, s, false)
	r := edit(t, s, a.m8, 1, "action", "角色乙拔钥匙。")
	r["actor"] = "human/director"
	call(t, s, "submit", r)
	bad(t, s, "VERSION_CONFLICT", "submit", edit(t, s, a.m8, 1, "action", "被覆盖"))
	bad(t, s, "PROTECTED", "submit", edit(t, s, a.m8, 2, "action", "被覆盖"))
	p := edit(t, s, a.m8, 2, "action", "角色乙抢先拔走了钥匙。")
	p["mode"] = "candidate"
	candidate := call(t, s, "submit", p)
	if read(t, s, a.m8).Version != 2 {
		t.Fatal("adopted too early")
	}
	call(t, s, "adopt", M{"confirm": true, "candidate": candidate["candidate"], "actor": "human/user"})
	if read(t, s, a.m8).Version != 3 {
		t.Fatal("adopt")
	}
	if read(t, s, a.b10).Version != 1 {
		t.Fatal("unwanted upstream mutation")
	}
	bad(t, s, "INVALID_REQUEST", "adopt", M{"confirm": true, "candidate": candidate["candidate"]})
	call(t, s, "submit", edit(t, s, a.b9, 1, "text", "改稿九。"))
	br := M{"product": fixture(t, "storyboard"), "basis": a.input["basis"]}
	bad(t, s, "INPUT_CHANGED", "submit", br)
	br["inputPolicy"] = "pinned"
	call(t, s, "submit", br)
	if !strings.Contains(str(call(t, s, "export", M{"target": a.board}), "content"), "对白九。") {
		t.Fatal("reference drift")
	}
	bad(t, project(t), "INVALID_REFERENCE", "submit", br)
}
func TestAtomicFailure(t *testing.T) {
	s := project(t)
	a := seed(t, s, true)
	bad(t, s, "INVALID_FORMAT", "submit", M{"mode": "edit", "edits": []M{
		{"target": "workspace/progress.md", "base": 0, "set": M{"text": "未完成"}},
		{"target": a.m2, "base": 1, "baseHash": revisionHash(t, s, a.m2, 1), "set": M{"durationMs": 0}},
	}})
	bad(t, s, "NOT_FOUND", "read", M{"target": "workspace/progress.md"})
	b := fixture(t, "storyboard")
	b["scenes"].([]any)[0].(M)["scriptScenes"] = []string{"bad"}
	bad(t, s, "INVALID_REFERENCE", "submit", M{"product": b, "basis": a.input["basis"]})
	if s.Run(M{"op": "overview"})["commit"] != 3 {
		t.Fatal("partial write")
	}
}
func TestResume(t *testing.T) {
	s := project(t)
	a := seed(t, s, false)
	r := M{"mode": "edit", "edits": []M{{"target": "workspace/progress.md", "base": 0, "set": M{"text": "已读到提交 2。角色乙的动机待确认。"}, "refs": []M{{"kind": "about", "target": a.m8}}}}}
	call(t, s, "submit", r)
	if len(as[[]M](call(t, s, "search", M{"q": "动机"})["items"])) != 0 {
		t.Fatal("private note leaked")
	}
	if len(as[[]M](call(t, s, "refs", M{"target": a.m8, "workspace": "both"})["users"])) != 1 {
		t.Fatal("missing note")
	}
	next := call(t, s, "changes", M{"workspace": "both", "after": 0, "limit": 5})
	through := integer(next, "through")
	call(t, s, "submit", edit(t, s, a.b9, 1, "text", "改稿九。"))
	s.Close()
	count := 0
	for {
		count += len(as[[]M](next["items"]))
		if next["next"] == nil {
			break
		}
		r := as[M](next["next"])
		next = call(t, s, "changes", r)
		if integer(next, "through") != through {
			t.Fatal("cursor drift")
		}
	}
	if count != 23 {
		t.Fatalf("skipped or repeated change %d", count)
	}
	if len(as[[]M](call(t, s, "changes", M{"after": through, "workspace": "both"})["items"])) != 1 {
		t.Fatal("lost concurrent edit")
	}
	if !strings.Contains(str(read(t, s, "workspace/progress.md").Fields, "text"), "待确认") {
		t.Fatal("lost pending")
	}
}
func TestHundredEpisodes(t *testing.T) {
	s := project(t)
	p := fixture(t, "screenplay")
	one := enc(p["episodes"].([]any)[0])
	var episodes []M
	for i := 1; i <= 100; i++ {
		var ep M
		decode(one, &ep)
		ep["key"] = fmt.Sprintf("ep%d", i)
		scene := ep["scenes"].([]any)[0].(M)
		delete(scene, "key")
		for _, block := range scene["blocks"].([]any) {
			delete(block.(M), "key")
		}
		episodes = append(episodes, ep)
	}
	p["episodes"] = episodes
	a := call(t, s, "import", M{"product": p})
	key := as[M](a["keys"])["ep37"]
	data := call(t, s, "read", M{"target": key, "as": "screenplay/1"})
	b, _ := json.Marshal(data)
	if len(b) > 8192 || strings.Count(string(b), "对白九") != 1 {
		t.Fatal("not localized")
	}
	t.Logf("100 episodes, %d objects, episode 37 response %d bytes", integer(a, "count"), len(b))
}
func TestExplicitRebind(t *testing.T) {
	s := project(t)
	a := seed(t, s, false)
	call(t, s, "submit", edit(t, s, a.b9, 1, "text", "改稿九。"))
	input := call(t, s, "read", M{"target": a.ep, "as": "screenplay/1"})
	req := M{"mode": "rebind", "basis": input["basis"], "target": a.board, "baseAt": 2, "confirm": true}
	preview := call(t, s, "preview", req)
	if len(as[[]string](as[M](preview["plan"])["updatedShots"])) != 1 {
		t.Fatal(preview)
	}
	call(t, s, "submit", edit(t, s, a.m8, 1, "size", "中景"))
	bad(t, s, "VERSION_CONFLICT", "submit", req)
	req["baseAt"] = 4
	summary := as[M](call(t, s, "submit", req)["summary"])
	// The board and one implicit shot changed input, without a picture edit.
	if integer(summary, "referencesChanged") != 2 || integer(summary, "shotsChanged") != 1 ||
		integer(summary, "pictureChanged") != 0 || summary["orderChanged"] != false {
		t.Fatal(summary)
	}
	cut := call(t, s, "export", M{"target": a.board})
	if !strings.Contains(str(cut, "content"), "对白九。") || strings.Contains(str(cut, "content"), "改稿九。") || !strings.Contains(enc(oneBoard(t, s, M{"target": a.board})["script"]), "改稿九。") || cut["review"] != nil {
		t.Fatal("rebind replaced dialogue or hid the new source", cut)
	}
	if !strings.Contains(str(call(t, s, "export", M{"target": a.board, "at": 2}), "content"), "对白九。") {
		t.Fatal("history changed")
	}
	if read(t, s, a.m8).Version != 2 {
		t.Fatal("unrelated shot changed")
	}
}
func TestInterleavedEditors(t *testing.T) {
	s := project(t)
	a := seed(t, s, false)
	other := Open(s.dir)
	defer other.Close()
	grant := s.Run(M{"op": "lock", "actor": "agent/test"})["data"].(M)["session"]
	defer s.Run(M{"op": "unlock", "session": grant})
	// Both writers have read the same base before either publishes.
	writes := []M{edit(t, s, a.b10, 1, "text", id()), edit(t, s, a.b10, 1, "text", id())}
	ch := make(chan M, 2)
	for i, store := range []*Store{s, other} {
		q := request("submit", writes[i])
		q["session"] = grant
		go func() { ch <- store.Run(q) }()
	}
	hits := 0
	for range 2 {
		out := <-ch
		if out["ok"] == true {
			hits++
		} else if as[M](out["error"])["code"] != "VERSION_CONFLICT" {
			t.Fatal(out)
		}
	}
	if hits != 1 {
		t.Fatal("concurrent changes overwrote each other")
	}
}
func TestNovelPlainText(t *testing.T) {
	s := project(t)
	src := "第一段\r\n\n第二段\n"
	root := call(t, s, "import", M{"novelText": src, "title": "试读"})
	if call(t, s, "original", M{"target": root["id"]})["content"] != src {
		t.Fatal("original changed")
	}
	if integer(root, "count") != 4 {
		t.Fatal("paragraph indexing")
	}
}
func TestHandoffBasisAndBatchRefs(t *testing.T) {
	s := project(t)
	a := seed(t, s, false)
	call(t, s, "submit", M{"mode": "edit", "edits": []M{
		{"target": "comments/director.md", "base": 0, "set": M{"text": "保留这一镜"}, "refs": []M{{"target": a.m8, "kind": "about"}}},
		{"target": a.m8, "base": 1, "baseHash": revisionHash(t, s, a.m8, 1), "set": M{"action": "角色乙拔钥匙。"}},
	}})
	ref := read(t, s, "comments/director.md").Refs[0]
	if ref.Version != 2 || ref.At != 3 {
		t.Fatal("comment attached to stale shot", ref)
	}
	proposal := edit(t, s, a.b10, 1, "text", "角色乙拔钥匙。")
	proposal["basis"] = call(t, s, "checkout", M{"target": a.board})["basis"]
	proposal["mode"] = "candidate"
	result := call(t, s, "submit", proposal)
	call(t, s, "submit", edit(t, s, a.m8, 2, "action", "角色甲没抬手。"))
	bad(t, s, "INPUT_CHANGED", "adopt", M{"candidate": result["candidate"], "confirm": true})
	if read(t, s, a.b10).Version != 1 {
		t.Fatal("stale candidate adopted")
	}
	stale := edit(t, s, a.m8, 1, "action", "早期备选。")
	stale["mode"] = "candidate"
	saved := call(t, s, "submit", stale)
	bad(t, s, "VERSION_CONFLICT", "adopt", M{"candidate": saved["candidate"], "confirm": true})
	if read(t, s, a.m8).Version != 3 {
		t.Fatal("old candidate changed the shot")
	}
}

// Guard against a test runner silently supplying data a client did not send.
// Keep the same base and payload at all three stages, including real writes.
func TestEditPreconditionsAtEveryStage(t *testing.T) {
	s := project(t)
	a := seed(t, s, false)
	initial := read(t, s, a.b9)
	saves := integer(call(t, s, "check", nil), "saves")
	for _, op := range []string{"validate", "preview", "submit"} {
		for _, mode := range []string{"edit", "candidate"} {
			change := M{"target": a.b9, "base": initial.Version, "set": M{"text": "未保存"}}
			bad(t, s, "BASE_REQUIRED", op, M{"mode": mode, "edits": []M{change}})
			if _, rewritten := change["baseHash"]; rewritten {
				t.Fatal("caller input was rewritten")
			}
			change["baseHash"] = strings.Repeat("0", 64)
			bad(t, s, "VERSION_CONFLICT", op, M{"mode": mode, "edits": []M{change}})
		}
	}
	if read(t, s, a.b9).Hash() != initial.Hash() || integer(call(t, s, "check", nil), "saves") != saves {
		t.Fatal("failed edit changed the saved work")
	}
}
