package studio

import (
	"strings"
	"testing"
)

func attachPlan(t *testing.T, s *Store, target, label string) {
	t.Helper()
	note := "workspace/plan-" + label + ".md"
	call(t, s, "submit", edit(t, s, note, 0, "text", "分镜说明"+label))
	o := read(t, s, target)
	call(t, s, "submit", M{"mode": "edit", "edits": []M{{"target": target, "base": o.Version, "baseHash": o.Hash(),
		"refs": []M{{"kind": "about", "target": note}}}}})
}

func TestDeliveryFollowsSelectedBoards(t *testing.T) {
	s := project(t)
	a := seed(t, s, false)
	b := seed(t, s, false)
	attachPlan(t, s, a.board, "A")
	attachPlan(t, s, b.board, "B")
	sa, sb := read(t, s, a.ep).Parent, read(t, s, b.ep).Parent
	bad(t, s, "AMBIGUOUS", "export", M{"format": "zip"})
	for _, tc := range []struct{ root, ok, other string }{{sa, "A", "B"}, {sb, "B", "A"}} {
		files := delivered(t, s, M{"target": tc.root})
		if !strings.Contains(enc(files), "分镜说明"+tc.ok) || strings.Contains(enc(files), "分镜说明"+tc.other) {
			t.Errorf("wrong note scope for %s", tc.ok)
		}
	}
	before := call(t, s, "export", M{"target": sa, "format": "zip", "preview": true})
	newBoard := fixture(t, "storyboard")
	newBoard["scenes"].([]any)[0].(M)["shots"].([]any)[0].(M)["action"] = "备选稿专用画面"
	alt := str(call(t, s, "submit", M{"basis": a.input["basis"], "product": newBoard}), "id")
	attachPlan(t, s, alt, "C")
	r := s.Run(M{"op": "export", "target": sa, "format": "zip", "preview": true})
	if f, ok := r["error"].(Failure); !ok || f.Code != "AMBIGUOUS" || !strings.Contains(enc(f.Details), alt) || strings.Contains(enc(f.Details), b.board) {
		t.Fatal("missing scoped choices", r["error"])
	}
	pick := M{a.ep: alt}
	pre := call(t, s, "export", M{"format": "zip", "preview": true, "target": sa, "boardByEpisode": pick})
	if enc(pre["boardByEpisode"]) != enc(pick) {
		t.Fatal(pre)
	}
	files := delivered(t, s, M{"target": sa, "boardByEpisode": pre["boardByEpisode"], "at": pre["at"]})
	if !strings.Contains(enc(files), "备选稿专用画面") || !strings.Contains(enc(files), "分镜说明C") || strings.Contains(enc(files), "分镜说明A") || strings.Contains(enc(files), "分镜说明B") {
		t.Fatal("mixed drafts")
	}
	for _, name := range as[[]string](pre["files"]) {
		if _, ok := files[name]; !ok {
			t.Fatal(name)
		}
	}
	old := delivered(t, s, M{"target": sa, "at": before["at"]})
	if !strings.Contains(enc(old), "分镜说明A") || strings.Contains(enc(old), "备选稿专用画面") {
		t.Fatal("changed prior cut")
	}
	for _, badPick := range []M{{a.ep: b.board}, {a.ep: "missing"}, {b.ep: b.board, a.ep: alt}} {
		bad(t, s, "INVALID_REFERENCE", "export", M{"format": "zip", "target": sa, "boardByEpisode": badPick})
	}
	bad(t, s, "INVALID_REFERENCE", "export", M{"target": sa, "format": "zip", "boardByEpisode": pick, "at": before["at"]})
	bad(t, s, "INVALID_REQUEST", "export", M{"target": sa, "format": "md", "boardByEpisode": pick})
}

func TestDeliveryReportsOnlySelectedPendingWork(t *testing.T) {
	s := project(t)
	a := seed(t, s, false)
	b := seed(t, s, false)
	sa, sb := read(t, s, a.ep).Parent, read(t, s, b.ep).Parent
	before := call(t, s, "export", M{"format": "zip", "target": sa, "preview": true})
	for _, x := range []struct{ id, kind string }{{a.ep, "剧本"}, {a.board, "分镜"}} {
		path, orig := rawPath(t, s, x.id)
		putFile(t, s, path, string(orig)+"\n ")
		for _, root := range []string{sa, sb} {
			pre := call(t, s, "export", M{"format": "zip", "target": root, "preview": true})
			if got := strings.Contains(enc(pre["warnings"]), x.kind+"有未同步"); got != (root == sa) {
				t.Fatal(x.kind, pre)
			}
		}
		one := call(t, s, "export", M{"target": x.id})
		if !strings.Contains(enc(one["warnings"]), "未同步") || strings.Contains(enc(one["warnings"]), path) {
			t.Fatal(one["warnings"])
		}
		putFile(t, s, path, string(orig))
	}
	call(t, s, "submit", edit(t, s, a.b9, 1, "text", "改过的对白。"))
	pre := call(t, s, "export", M{"format": "zip", "preview": true, "target": sa, "checklist": true})
	files := delivered(t, s, M{"target": sa, "checklist": true})
	var report string
	for k, v := range files {
		if strings.HasSuffix(k, "核对清单.txt") {
			report = v
		}
	}
	if !strings.Contains(report, "第 1 集") || !strings.Contains(report, "原依据") || strings.Contains(report, "保存号") || strings.Contains(report, a.board) || strings.Contains(report, "workspace/") || len(pre["files"].([]any)) != len(files) {
		t.Fatal(report)
	}
	if strings.Contains(enc(delivered(t, s, M{"target": sa})), "核对清单.txt") {
		t.Fatal("checklist must be opt-in")
	}
	if strings.Contains(enc(call(t, s, "export", M{"target": a.board, "at": before["at"]})["warnings"]), "原依据") {
		t.Fatal("newer edit affected old export")
	}
}

func TestDeliveryExplicitNovelScope(t *testing.T) {
	s := project(t)
	a := seed(t, s, false)
	id := read(t, s, a.ep).Parent
	archive := func() string {
		t.Helper()
		pre := call(t, s, "export", M{"format": "zip", "preview": true, "target": id, "episodeIndex": true})
		if pre["novelId"] != nil || pre["sourceNovelId"] != nil || strings.Contains(enc(pre["warnings"]), "小说") {
			t.Fatal(pre)
		}
		return enc(delivered(t, s, as[M](pre["selection"])))
	}
	before := archive()
	old := call(t, s, "export", M{"preview": true})["at"]
	var ids []string
	for _, ref := range []string{"仅供参考甲。", "仅供参考乙。"} {
		book := str(call(t, s, "import", M{"title": "同名", "novelText": ref}), "id")
		ids = append(ids, book)
		if archive() != before {
			t.Fatal("an unrelated import changed the delivery")
		}
		pre := call(t, s, "export", M{"format": "zip", "preview": true, "episodeIndex": true, "target": id, "novelId": book})
		if pre["novelId"] != book || len(as[[]M](pre["novelChoices"])) != len(ids) {
			t.Fatal(pre)
		}
		if files := delivered(t, s, as[M](pre["selection"])); files["01-小说原文.txt"] != ref || len(files) != 3 {
			t.Fatal(files)
		}
		if files := delivered(t, s, M{"target": book}); len(files) != 1 || files["01-小说原文.txt"] != ref {
			t.Fatal(files)
		}
	}
	bad(t, s, "INVALID_REFERENCE", "export", M{"format": "zip", "target": id, "at": old, "novelId": ids[0]})
	bad(t, s, "INVALID_REFERENCE", "export", M{"format": "zip", "target": id, "novelId": a.board})
	for _, opts := range []M{
		{"target": id, "format": "md", "novelId": ids[0]}, {"target": id, "format": "fountain", "includeAssetNotes": true},
		{"format": "zip", "target": ids[0], "novelId": ids[1]}, {"format": "zip", "novelId": ""},
		{"format": "zip", "includeAssetNotes": "false"}, {"format": "zip", "novelId": true},
	} {
		bad(t, s, "INVALID_REQUEST", "export", opts)
	}
	s = project(t)
	for _, id := range ids {
		call(t, s, "import", M{"title": id, "novelText": id})
	}
	bad(t, s, "AMBIGUOUS", "export", M{"format": "zip"})
	b := seed(t, s, true)
	root := read(t, s, b.ep).Parent
	bound := read(t, s, root).Basis.Target
	pre := call(t, s, "export", M{"preview": true})
	if pre["sourceNovelId"] != bound || pre["novelId"] != nil || len(delivered(t, s, M{})) != 2 {
		t.Fatal(pre)
	}
	other := as[[]M](pre["novelChoices"])[0]["id"]
	wrong := call(t, s, "export", M{"preview": true, "novelId": other})
	if !strings.Contains(enc(wrong["warnings"]), "登记的原著不同") {
		t.Fatal(wrong)
	}
}

func TestDeliveryAssetNotesAndFinalChecklist(t *testing.T) {
	s := project(t)
	seedNoteRefs(t, s)
	a := seed(t, s, false)
	b := seed(t, s, false)
	attachPlan(t, s, b.board, "另部")
	root := read(t, s, a.ep).Parent
	preview := func(include bool) M {
		return call(t, s, "export", M{"format": "zip", "target": root, "episodeIndex": true, "preview": true, "includeAssetNotes": include, "checklist": true})
	}
	check := func(pre M, expected, available, included int, warned bool) {
		t.Helper()
		counts := as[M](pre["noteCounts"])
		if integer(counts, "selected") != expected || integer(counts, "assetAvailable") != available || integer(counts, "assetIncluded") != included {
			t.Fatal(counts)
		}
		files := delivered(t, s, as[M](pre["selection"]))
		if len(files) != expected+included+3 || strings.Contains(enc(files), "不应公开") || strings.Contains(enc(files), "另部") {
			t.Fatal(files)
		}
		checklist := files["03-核对清单.txt"]
		if checklist == "" || strings.Contains(checklist, "没有待核对提示") == warned || strings.Contains(checklist, "引用笔记") != warned || strings.Contains(enc(pre["warnings"]), personaNote) != warned {
			t.Fatal(checklist, pre["warnings"])
		}
		for _, internal := range []string{"persona", "workspace", heroAsset, root, a.board, "保存号"} {
			if strings.Contains(checklist, internal) {
				t.Fatal(checklist)
			}
		}
		if strings.Contains(enc(files), "记账极清") != (expected+included > 0) || strings.Contains(enc(files), "新内容") || strings.Contains(enc(files), "未存稿") {
			t.Fatal(files)
		}
	}
	first := preview(true)
	check(preview(false), 0, 1, 0, false)
	check(first, 0, 1, 1, false)
	path, body := rawPath(t, s, personaNote)
	putFile(t, s, path, "未存稿")
	check(preview(true), 0, 1, 1, true)
	check(preview(false), 0, 1, 0, false)
	putFile(t, s, path, string(body))
	call(t, s, "submit", edit(t, s, personaNote, 1, "text", "新内容"))
	check(preview(true), 0, 1, 1, true)
	check(preview(false), 0, 1, 0, false)
	check(first, 0, 1, 1, false)
	// The selected manuscript now cites v2, while the global card still
	// cites v1. A distinct revision must not disappear during deduplication.
	call(t, s, "submit", M{"mode": "edit", "edits": []M{{"target": root, "base": read(t, s, root).Version, "baseHash": read(t, s, root).Hash(), "refs": []M{{"kind": "persona", "target": personaNote}}}}})
	pre := preview(true)
	files := delivered(t, s, as[M](pre["selection"]))
	if !strings.Contains(enc(files), "新内容") || !strings.Contains(enc(files), "记账极清") || len(files) != 5 {
		t.Fatal(files)
	}
	call(t, s, "submit", M{"mode": "edit", "edits": []M{{"target": heroAsset, "base": 1, "baseHash": revisionHash(t, s, heroAsset, 1), "refs": []M{{"kind": "persona", "target": personaNote}}}}})
	pre = preview(true)
	if integer(as[M](pre["noteCounts"]), "assetAvailable") != 0 || len(delivered(t, s, as[M](pre["selection"]))) != 4 {
		t.Fatal(pre)
	}
}
