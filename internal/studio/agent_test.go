package studio

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func TestKeyedEditRejectsDivergentBackup(t *testing.T) {
	s := project(t)
	book := call(t, s, "import", M{"product": fixture(t, "novel")})
	path := filepath.Join(t.TempDir(), "copy")
	call(t, s, "backup", M{"destination": path})
	fork := Open(path)
	defer fork.Close()
	p := str(book["keys"].(M), "p1")
	change := edit(t, s, p, 1, "text", "同一句话。")
	change["actor"] = "human/editor"
	call(t, s, "submit", change)
	call(t, fork, "submit", edit(t, fork, p, 1, "text", "同一句话。"))
	b := call(t, s, "checkout", M{"target": book["id"]})["basis"].(M)
	other := call(t, fork, "checkout", M{"target": book["id"]})["basis"].(M)
	if b["at"] != other["at"] || b["snapshot"] != other["snapshot"] || b["editHead"] == other["editHead"] {
		t.Fatal(b, other)
	}
	req := M{"mode": "edit", "basis": b, "edits": []M{{"key": "p1", "set": M{"text": "另稿。"}}}}
	bad(t, fork, "INPUT_CHANGED", "submit", req)
	bad(t, fork, "INPUT_CHANGED", "locate", M{"basis": b, "keys": []string{"p1"}})
	bad(t, fork, "INPUT_CHANGED", "preview", M{"product": fixture(t, "screenplay"), "basis": other, "sourceBasis": b})
	draft := edit(t, s, "workspace/draft.md", 0, "text", "取材笔记")
	draft["basis"] = b
	bad(t, fork, "INPUT_CHANGED", "submit", draft)
	call(t, fork, "submit", edit(t, fork, "workspace/another.md", 0, "text", "其他笔记"))
	if got := call(t, fork, "checkout", M{"target": book["id"], "at": other["at"]}); enc(got["basis"]) != enc(other) {
		t.Fatal("historical receipt lost its original save identifier")
	}
	req["basis"], req["requestId"] = other, id()
	call(t, fork, "submit", req)
	if !read(t, s, p).Protected || read(t, s, p).Fields["text"] != "同一句话。" {
		t.Fatal("original touched")
	}
}

func twoEpisodes(t *testing.T, s *Store) M {
	t.Helper()
	p := fixture(t, "screenplay")
	eps := as[[]M](p["episodes"])
	eps[0]["title"] = "第一集"
	ep := M{"key": "e2", "title": "第二集", "scenes": []M{
		{"key": "s2", "location": "门口", "time": "夜", "setting": "外", "cast": []string{},
			"blocks": []M{{"key": "b11", "kind": "action", "text": "关门。"}}},
	}}
	p["episodes"] = append(eps, ep)
	return call(t, s, "import", M{"product": p})
}

func TestCheckoutKeyScopeAndCatalogFields(t *testing.T) {
	s := project(t)
	first, second := twoEpisodes(t, s), twoEpisodes(t, s)
	keys := first["keys"].(M)
	old := call(t, s, "catalog", M{"parent": first["id"], "limit": 1, "fields": []string{"key", "position", "title"}})
	if enc(old["items"]) != enc([]M{{"key": "e1", "position": 1, "title": "第一集"}}) || integer(old, "nextOffset") != 1 {
		t.Fatal(old)
	}
	bad(t, s, "INVALID_REQUEST", "catalog", M{"fields": []string{"notAColumn"}})
	bad(t, s, "INVALID_REQUEST", "catalog", M{"fields": []string{}})
	basis := call(t, s, "checkout", M{"target": keys["e1"]})["basis"].(M)
	req := M{"keys": []string{"b4", "s1"}, "basis": basis}
	got := as[[]M](call(t, s, "locate", req)["items"])
	if len(got) != 2 || got[0]["target"] != keys["b4"] || got[1]["target"] != keys["s1"] || got[0]["root"] != first["id"] ||
		got[0]["baseHash"] != read(t, s, str(keys, "b4")).Hash() {
		t.Fatal(got)
	}
	for _, subset := range [][]string{{"b11"}, {"missing"}, {"b4", "b4"}} {
		code := "INVALID_REFERENCE"
		if len(subset) > 1 {
			code = "INVALID_REQUEST"
		}
		bad(t, s, code, "locate", M{"basis": basis, "keys": subset})
	}
	change := func() M {
		return M{"basis": basis, "mode": "edit", "edits": []M{{"key": "b4", "set": M{"text": "改过。"}}}}
	}
	stale := change()
	stale["inputPolicy"] = "pinned"
	bad(t, s, "INVALID_REQUEST", "preview", stale)
	mixed := change()
	mixed["edits"].([]M)[0]["target"] = keys["b4"]
	bad(t, s, "INVALID_REQUEST", "preview", mixed)
	foreign := as[M](change())
	foreign["basis"].(M)["project"] = "different"
	bad(t, s, "INVALID_REFERENCE", "preview", foreign)
	missing := as[M](change())
	delete(missing["basis"].(M), "snapshot")
	bad(t, s, "INVALID_REQUEST", "preview", missing)
	call(t, s, "preview", change())
	original := change()
	written := call(t, s, "submit", original)
	if enc(call(t, s, "submit", original)) != enc(written) {
		t.Fatal("retry failed after key resolution")
	}
	if read(t, s, str(keys, "b4")).Fields["text"] != "改过。" || read(t, s, str(second["keys"].(M), "b4")).Fields["text"] == "改过。" {
		t.Fatal("wrong scope")
	}
	bad(t, s, "INPUT_CHANGED", "submit", change())
	bad(t, s, "INPUT_CHANGED", "locate", req)

	basis = call(t, s, "checkout", M{"target": keys["e1"]})["basis"].(M)
	candidate := change()
	candidate["mode"] = "candidate"
	cid := call(t, s, "submit", candidate)["candidate"]
	call(t, s, "submit", M{"mode": "edit", "edits": []M{{"target": first["id"], "base": 1, "baseHash": revisionHash(t, s, first["id"], 1), "order": []any{keys["e2"], keys["e1"]}}}})
	bad(t, s, "INPUT_CHANGED", "preview", change())
	bad(t, s, "INPUT_CHANGED", "adopt", M{"candidate": cid, "confirm": true})
	if call(t, s, "proposal", M{"target": cid})["state"] != "open" {
		t.Fatal("stale candidate consumed")
	}
	next := call(t, s, "catalog", M{"parent": first["id"], "at": old["at"], "offset": old["nextOffset"], "fields": []string{"key"}})
	if enc(next["items"]) != enc([]M{{"key": "e2"}}) {
		t.Fatal(next)
	}
}

func TestAgentHandoffAndShortKeys(t *testing.T) {
	s := project(t)
	txt := "\ufeff题记\r\n\n正文。\r\n"
	book := call(t, s, "import", M{"title": "测试", "novelText": txt, "shortKeys": true})
	keys := book["keys"].(M)
	if len(keys) != 3 || keys["c1"] == nil || keys["p2"] == nil || call(t, s, "original", M{"target": book["id"]})["content"] != txt {
		t.Fatal(book)
	}
	basis := call(t, s, "checkout", M{"target": book["id"]})["basis"]
	for j := 0; j < 4; j++ {
		call(t, s, "submit", M{"mode": "candidate", "basis": basis,
			"edits": []M{{"key": "p1", "set": M{"text": fmt.Sprintf("第%d案", j)}}}})
	}
	for j := 0; j < 5; j++ {
		putFile(t, s, fmt.Sprintf("workspace/n%d.json", j), "{")
	}
	info := call(t, s, "handoff", M{"limit": 1, "after": 1})
	if integer(info, "openCount") != 4 || integer(info, "pendingCount") != 5 || integer(info, "diagnosticCount") < 5 ||
		info["incomplete"] != true || info["openTruncated"] != true || info["pendingFilesTruncated"] != true ||
		info["diagnosticsTruncated"] != true || len(as[[]M](info["pendingFiles"])) != 1 ||
		info["recentTruncated"] != true || integer(info, "recentCount") != 8 ||
		enc(info["expand"]) != `["status","changes","project-diff","proposal"]` ||
		integer(info["saved"].(M), "commits") != 4 || integer(info, "through") != 5 || info["diff"].(M)["from"] != "empty" {
		t.Fatal(info)
	}
	if strings.Contains(enc(info), "session") || len(as[[]M](call(t, s, "brief", M{"limit": 1})["pendingFiles"])) != 5 {
		t.Fatal("full response changed or session leaked")
	}
	bad(t, s, "CURSOR_INVALID", "handoff", M{"after": 1000})
	bad(t, s, "INVALID_REQUEST", "handoff", M{"workspace": "internal"})
}

func TestKeyedEditsRespectProtection(t *testing.T) {
	s := project(t)
	book := call(t, s, "import", M{"product": fixture(t, "novel")})
	key := book["keys"].(M)["p1"].(string)
	human := edit(t, s, key, 1, "text", "手工修改")
	human["actor"] = "human/user"
	call(t, s, "submit", human)
	basis := call(t, s, "checkout", M{"target": book["id"]})["basis"]
	change := M{"basis": basis, "mode": "edit", "edits": []M{{"key": "p1", "set": M{"text": "建议"}}}}
	bad(t, s, "PROTECTED", "submit", change)
	change["mode"] = "candidate"
	cid := call(t, s, "submit", change)["candidate"]
	if read(t, s, key).Fields["text"] != "手工修改" {
		t.Fatal("candidate overwrote human edit")
	}
	call(t, s, "adopt", M{"candidate": cid, "confirm": true})
	if read(t, s, key).Fields["text"] != "建议" {
		t.Fatal("keyed candidate not adopted")
	}
}

func TestEpisodeBriefEvidenceAndCandidates(t *testing.T) {
	s := project(t)
	call(t, s, "submit", edit(t, s, "workspace/分集规划.md", 0, "text", "总纲\n本集计划\n后续"))
	call(t, s, "submit", edit(t, s, "workspace/创作配置.json", 0, "text", `{"n":2}`))
	book := call(t, s, "import", M{"product": fixture(t, "novel")})
	basis := call(t, s, "checkout", M{"target": book["id"]})["basis"]
	create := M{"basis": basis, "product": fixture(t, "screenplay"),
		"links":   []M{{"owner": "b4", "kind": "adapted_from", "target": "p2"}},
		"records": []M{{"path": "workspace/hello.md", "text": "关联记录", "outputs": []string{"b4"}}}}
	script := call(t, s, "submit", create)
	keys := script["keys"].(M)
	pinned := read(t, s, str(book["keys"].(M), "p2")).Fields["text"]
	change := edit(t, s, book["keys"].(M)["p2"].(string), 1, "text", "改过的新依据。")
	change["actor"] = "human/test"
	call(t, s, "submit", change)
	c := edit(t, s, str(keys, "b4"), 1, "text", "未采用")
	c["mode"] = "candidate"
	proposed := call(t, s, "submit", c)["candidate"]
	unrelated := twoEpisodes(t, s)
	c = edit(t, s, str(unrelated["keys"].(M), "b4"), 1, "text", "无关候选")
	c["mode"] = "candidate"
	call(t, s, "submit", c)
	call(t, s, "submit", edit(t, s, "workspace/private.md", 0, "text", "无关资料"))
	ctx := call(t, s, "episode-context", M{"target": keys["e1"], "planLines": []int{2, 2}})
	source := as[[]M](ctx["sources"])[0]
	if source["stale"] != true || source["text"] != pinned || source["key"] != "p2" ||
		integer(ctx, "openCount") != 2 || integer(ctx, "relatedOpenCount") != 1 ||
		as[[]M](ctx["candidates"])[0]["id"] != proposed || integer(ctx, "humanChangeCount") != 1 ||
		ctx["plan"].(M)["text"] != "本集计划" || as[[]M](ctx["notes"])[0]["text"] != "关联记录" ||
		strings.Contains(enc(ctx), "无关") || strings.Contains(enc(ctx), "未采用") {
		t.Fatal(ctx)
	}
	bad(t, s, "INVALID_REQUEST", "episode-context", M{"target": keys["e1"], "planLines": []int{2, 99}})
	bad(t, s, "INVALID_REQUEST", "episode-context", M{"target": keys["e1"], "number": 1})
	ep := unrelated["keys"].(M)["e2"]
	ctx = call(t, s, "episode-context", M{"target": ep, "textLimit": 2})
	tail := as[[]M](ctx["previous"].(M)["lastBlocks"])
	if len(tail) != 2 || tail[0]["delivery"] != "录音" || tail[0]["truncated"] != true || tail[1]["key"] != "b10" {
		t.Fatal(ctx)
	}
	call(t, s, "submit", edit(t, s, str(keys, "b4"), 1, "text", "又改过。"))
	ctx = call(t, s, "episode-context", M{"target": keys["e1"]})
	if note := as[[]M](ctx["notes"])[0]; note["viaStale"] != true || integer(note, "viaVersion") != 1 {
		t.Fatal("stale link to edited line not identified", note)
	}
}

func TestEpisodeContextDraftsAndScopedProposals(t *testing.T) {
	s := project(t)
	book := call(t, s, "import", M{"product": fixture(t, "novel")})
	basis := call(t, s, "checkout", M{"target": book["id"]})["basis"].(M)
	draft := func(n int, text string) {
		call(t, s, "submit", edit(t, s, fmt.Sprintf("workspace/drafts/剧本/%02d.json", n), 0, "text", text))
	}
	draft(1, `{"episode":{"scenes":"unfinished"}}`)
	draft(2, enc(M{"basis": basis, "episode": M{"scenes": []M{{"blocks": []M{{"key": "b1", "from": []string{"p1", "p2", "missing"}}}}}}}))
	basis["project"] = "another"
	draft(3, enc(M{"basis": basis, "episode": M{"key": "e3"}}))
	info := call(t, s, "episode-context", M{"number": 2, "limit": 1})
	if info["previous"].(M)["missingEnding"] != true || info["current"].(M)["invalidSources"] != true ||
		info["sourcesTruncated"] != true || integer(info, "sourceCount") != 2 || len(as[[]M](info["sources"])) != 1 {
		t.Fatal(info)
	}
	info = call(t, s, "episode-context", M{"number": 3})
	if info["current"].(M)["invalidBasis"] != true || integer(info, "sourceCount") != 0 {
		t.Fatal(info)
	}
	script := twoEpisodes(t, s)
	full := call(t, s, "checkout", M{"target": script["id"]})["basis"]
	call(t, s, "submit", M{"mode": "candidate", "basis": full, "edits": []M{{"key": "b11", "set": M{"text": "修订第二集。"}}}})
	putFile(t, s, "workspace/分集规划.md", "未确认")
	for k, want := range map[string]int{"e1": 0, "e2": 1} {
		info = call(t, s, "episode-context", M{"target": script["keys"].(M)[k]})
		if integer(info, "relatedOpenCount") != want || info["plan"].(M)["pending"] != true || info["plan"].(M)["missing"] != true {
			t.Fatal(info)
		}
	}
}

func TestProjectDiffScope(t *testing.T) {
	s := project(t)
	book := call(t, s, "import", M{"product": fixture(t, "novel")})
	note := "workspace/private.md"
	call(t, s, "submit", edit(t, s, note, 0, "text", "内部笔记"))
	all := call(t, s, "project-diff", nil)
	if enc(all) != enc(call(t, s, "project-diff", M{"workspace": "both"})) || !strings.Contains(enc(all), note) {
		t.Fatal(all)
	}
	for space, n := range map[string]int{"creative": 7, "internal": 1} {
		d := call(t, s, "project-diff", M{"workspace": space})
		if d["scoped"] != true || integer(d, "objectCount") != n || strings.Contains(enc(d), "studio/meta") ||
			strings.Contains(enc(d), note) != (space == "internal") || strings.Contains(enc(d), str(book, "id")) != (space == "creative") {
			t.Fatal(d)
		}
	}
	bad(t, s, "INVALID_REQUEST", "project-diff", M{"workspace": "unknown"})
	bad(t, s, "INVALID_REQUEST", "project-diff", M{"workspace": "creative", "reviewToken": "no"})
}
