package studio

import (
	"slices"
	"strings"
	"testing"
)

func TestEpisodeImpactAndShotLocations(t *testing.T) {
	s := project(t)
	script := fixture(t, "screenplay")
	ep := script["episodes"].([]any)[0].(M)
	first := ep["scenes"].([]any)[0].(M)
	second := as[M](first)
	blocks := first["blocks"].([]any)
	first["blocks"], second["blocks"], second["key"] = blocks[:5], blocks[5:], "s2"
	ep["scenes"] = []M{first, second}
	res := call(t, s, "import", M{"product": script})
	keys := as[map[string]string](res["keys"])
	board := fixture(t, "storyboard")
	for _, row := range board["scenes"].([]any)[0].(M)["shots"].([]any)[4:] {
		row.(M)["links"].([]any)[0].(M)["target"] = "s2"
	}
	b := call(t, s, "submit", M{"product": board, "basis": call(t, s, "checkout", M{"target": keys["e1"]})["basis"]})
	group := M{"groupBy": "episode"}
	if integer(call(t, s, "impact", as[M](group)), "total") != 0 {
		t.Fatal("expected empty summary")
	}
	call(t, s, "submit", edit(t, s, keys["s1"], 1, "location", "新地点"))
	page := call(t, s, "impact", as[M](group))
	rows := as[[]M](page["items"])
	if len(rows) != 1 || rows[0]["episode"] != keys["e1"] || integer(rows[0], "episodeNumber") != 1 || integer(rows[0], "shotCount") != 4 || integer(rows[0], "scene") != 4 {
		t.Fatal(page)
	}
	var numbers []int
	cursor := ""
	for {
		p := call(t, s, "impact", M{"locate": true, "collection": "shots", "limit": 2, "cursor": cursor})
		for _, row := range as[[]M](p["items"]) {
			loc := as[M](row["location"])
			if loc["board"] != b["id"] || loc["episode"] != keys["e1"] || loc["shot"] != row["id"] || loc["key"] != row["key"] {
				t.Fatal(row)
			}
			numbers = append(numbers, integer(loc, "shotNumber"))
		}
		if p["hasMore"] != true {
			break
		}
		cursor = str(p, "next")
		bad(t, s, "CURSOR_INVALID", "impact", M{"collection": "shots", "limit": 2, "cursor": cursor})
	}
	slices.Sort(numbers)
	if !slices.Equal(numbers, []int{1, 2, 3, 4}) {
		t.Fatal(numbers)
	}
	call(t, s, "submit", edit(t, s, keys["b1"], 1, "text", "第一镜的来源变化。"))
	call(t, s, "submit", edit(t, s, keys["b9"], 1, "text", "另一场对白变化。"))
	row := as[[]M](call(t, s, "impact", as[M](group))["items"])[0]
	if integer(row, "scene") != 4 || integer(row, "source") != 1 || integer(row, "audio") != 1 || integer(row, "shotCount") != 5 {
		t.Fatal("double-counted or missed reasons", row)
	}
	a := seed(t, s, false)
	call(t, s, "submit", edit(t, s, a.b9, 1, "text", "第二份剧本。"))
	p := call(t, s, "impact", M{"groupBy": "episode", "limit": 1, "maxBytes": 1024})
	if integer(p, "total") != 2 || p["unit"] != "episode" || integer(p, "totalShots") != 6 || p["hasMore"] != true || len(enc(p))+1 > 1024 {
		t.Fatal(p)
	}
	next := call(t, s, "impact", M{"groupBy": "episode", "limit": 1, "maxBytes": 1024, "cursor": p["next"]})
	if next["hasMore"] == true || enc(p["items"]) == enc(next["items"]) {
		t.Fatal(next)
	}
	if cnt := call(t, s, "impact", M{"groupBy": "episode", "countOnly": true}); integer(cnt, "total") != 2 || enc(cnt["items"]) != "[]" {
		t.Fatal(cnt)
	}
	call(t, s, "submit", edit(t, s, "workspace/private.md", 0, "text", "仅供内部参考"))
	p = call(t, s, "impact", M{"groupBy": "episode", "workspace": "internal"})
	if integer(p, "total") != 0 || strings.Contains(enc(p), keys["e1"]) {
		t.Fatal(p)
	}
	bad(t, s, "INVALID_REQUEST", "impact", M{"groupBy": "episode", "locate": true})
	bad(t, s, "INVALID_REQUEST", "impact", M{"groupBy": "episode", "collection": "blocks"})
}

func TestImpactLocationRespectsProjectVersion(t *testing.T) {
	s := project(t)
	a := seed(t, s, false)
	call(t, s, "submit", edit(t, s, a.b9, 1, "text", "声音变化。"))
	owner := claim(t, s, "agent/manager")
	token := rawOK(t, s, M{"op": "review"})["token"]
	rawOK(t, s, M{"op": "snapshot", "session": owner, "message": "位置核对", "reviewToken": token, "confirm": true})
	rawOK(t, s, M{"op": "unlock", "session": owner})
	order := read(t, s, a.board).Children
	order[6], order[7] = order[7], order[6]
	call(t, s, "submit", M{"mode": "edit", "edits": []M{{"target": a.board, "base": 1, "baseHash": revisionHash(t, s, a.board, 1), "order": order}}})
	for version, want := range map[string]int{"work": 8, "v1": 7} {
		out := call(t, s, "impact", M{"locate": true, "version": version, "collection": "shots"})
		rows := as[[]M](out["items"])
		if len(rows) != 1 || integer(as[M](rows[0]["location"]), "shotNumber") != want {
			t.Fatalf("wrong location for %s: %v", version, out)
		}
	}
}

func TestImpactPageBudgetIncludesSummaries(t *testing.T) {
	s := project(t)
	for i := 0; i < 6; i++ {
		a := seed(t, s, false)
		call(t, s, "submit", edit(t, s, a.b9, 1, "text", "手改台词。"))
	}
	call(t, s, "submit", edit(t, s, "workspace/drafts/剧本/01.json", 0, "text", "{}"))
	for _, grouped := range []bool{false, true} {
		q := M{"workspace": "both"}
		if grouped {
			q["groupBy"] = "episode"
		}
		all := call(t, s, "impact", as[M](q))
		budget := len(enc(all)) // One byte less than the complete page including LF.
		if budget < 1024 || all["hasMore"] == true {
			t.Fatal("fixture must fill more than 1KiB", all)
		}
		q["maxBytes"] = budget
		p := call(t, s, "impact", as[M](q))
		if p["hasMore"] != true || len(enc(p))+1 > budget {
			t.Fatal("first page over budget", p)
		}
		if !grouped && p["draftProgress"] == nil {
			t.Fatal("missing progress")
		}
		if grouped && integer(p, "totalShots") != 6 {
			t.Fatal("missing shot count")
		}
		q["cursor"] = p["next"]
		next := call(t, s, "impact", as[M](q))
		if next["hasMore"] == true || len(enc(next))+1 > budget || next["draftProgress"] != nil ||
			enc(append(as[[]M](p["items"]), as[[]M](next["items"])...)) != enc(all["items"]) {
			t.Fatal("page boundary lost a row", next)
		}
	}
}
