package studio

import (
	"strings"
	"testing"
)

func attachPlan(t *testing.T, s *Store, target, label string) {
	t.Helper()
	note := "workspace/plan-" + label + ".md"
	call(t, s, "submit", edit(note, 0, "text", "分镜说明"+label))
	o := read(t, s, target)
	call(t, s, "submit", M{"mode": "edit", "edits": []M{{"target": target, "base": o.Version,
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
	call(t, s, "submit", edit(a.b9, 1, "text", "改过的对白。"))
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
