package studio

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestEpisodeHandoffIncludesBoardEditsAndPlanChanges(t *testing.T) {
	s := project(t)
	a, b := seed(t, s, false), seed(t, s, false)
	call(t, s, "submit", edit(t, s, "workspace/分集规划.md", 0, "text", "第一行\n第二行"))
	before := integer(call(t, s, "handoff", M{}), "through")
	for _, shot := range []string{a.m2, b.m8} {
		h := edit(t, s, shot, 1, "durationMs", 5200)
		h["actor"] = "human/director"
		call(t, s, "submit", h)
	}
	call(t, s, "submit", edit(t, s, "workspace/分集规划.md", 1, "text", "第一行\n新版不可漏"))
	call(t, s, "submit", edit(t, s, "workspace/other.md", 0, "text", "未引用的私密资料"))
	c := edit(t, s, a.m8, 1, "action", "候选画面")
	c["mode"] = "candidate"
	id := str(call(t, s, "submit", c), "candidate")
	ctx := call(t, s, "episode-context", M{"target": a.ep, "after": before, "planLines": []int{1, 1}})
	if integer(ctx, "humanChangeCount") != 1 || !strings.Contains(enc(ctx["humanChanges"]), a.m2) ||
		strings.Contains(enc(ctx), b.m8) || !strings.Contains(enc(ctx["boards"]), a.board) || !strings.Contains(enc(ctx["candidates"]), id) {
		t.Error(ctx)
	}
	plan := ctx["plan"].(M)
	if plan["changedSinceAfter"] != true || plan["text"] != "第一行" || strings.Contains(enc(ctx), "未引用的私密资料") {
		t.Error(ctx)
	}
	out := call(t, s, "handoff", M{"after": before, "limit": 1})
	saved := as[M](out["saved"])
	if integer(saved, "after") != before || integer(saved, "through") != integer(out, "through") || !strings.Contains(enc(out["planningChanges"]), "分集规划.md") || strings.Contains(enc(out), "未引用的私密资料") {
		t.Error(out)
	}
}

func TestSearchExcerptShowsHitAndPrefersDraftBody(t *testing.T) {
	s := project(t)
	long := strings.Repeat("多字🌙", 75)
	q := "后段命中"
	doc := "workspace/drafts/剧本/01.json"
	body := long + q + "紧接着的对白。"
	draft := M{"basis": M{"project": long + q, "target": long}, "episode": M{"scenes": []M{{"blocks": []M{{"text": body}}}}}}
	call(t, s, "submit", edit(t, s, doc, 0, "text", enc(draft)))
	call(t, s, "submit", edit(t, s, "workspace/plan.md", 0, "text", body))
	if got := call(t, s, "search", M{"q": q}); len(as[[]M](got["items"])) != 0 {
		t.Fatal("private draft leaked")
	}
	for _, space := range []string{"internal", "both"} {
		got := call(t, s, "search", M{"q": q, "workspace": space})
		rows := as[[]M](got["items"])
		if len(rows) != 2 {
			t.Fatal(got)
		}
		for _, row := range rows {
			text := str(row, "excerpt")
			if !strings.Contains(text, q+"紧接着") || !utf8.ValidString(text) || utf8.RuneCountInString(text) > 120 || strings.Contains(text, "basis") {
				t.Errorf("bad excerpt for %s: %s", row["id"], text)
			}
		}
	}
	idOnly := call(t, s, "search", M{"q": "plan.md", "workspace": "internal"})
	if !strings.Contains(enc(as[[]M](idOnly["items"])[0]["excerpt"]), "plan.md") {
		t.Fatal("id-only match hidden")
	}
}

func TestSearchCountAndLocationPages(t *testing.T) {
	s := project(t)
	basis, _ := v2Script(t, s)
	board := call(t, s, "submit", M{"basis": basis, "product": v2Product(M{"scene": "厅", "shots": []M{{"action": "开门"}, {"action": "门门"}}})})["id"]
	call(t, s, "submit", edit(t, s, "workspace/private.md", 0, "text", "关门"))
	c := call(t, s, "search", M{"q": "门", "kind": "shot", "countOnly": true})
	if integer(c, "count") != 2 || c["items"] != nil {
		t.Fatal(c)
	}
	ids := map[string]bool{}
	for i := 0; i < 2; i++ {
		page := call(t, s, "search", M{"q": "门", "root": board, "at": c["at"], "kind": "shot", "summaryOnly": true, "offset": i, "limit": 1})
		row := as[[]M](page["items"])[0]
		loc := as[M](row["location"])
		if row["excerpt"] != nil || row["root"] != board || loc["shotNumber"] == nil || loc["basisAt"] == nil || (page["nextOffset"] != nil) != (i == 0) {
			t.Fatal(page)
		}
		ids[str(row, "id")] = true
	}
	if len(ids) != 2 || integer(call(t, s, "search", M{"q": "关门", "countOnly": true}), "count") != 0 {
		t.Fatal(ids)
	}
	for _, r := range []M{{"countOnly": true, "limit": 1}, {"summaryOnly": true, "duplicates": true}, {"summaryOnly": true, "countOnly": true}} {
		r["q"] = "门"
		bad(t, s, "INVALID_REQUEST", "search", r)
	}
}
