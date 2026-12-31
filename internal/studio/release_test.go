package studio

import (
	"strings"
	"testing"
)

func TestReleaseMakesSelectionAndOutstandingReviewExplicit(t *testing.T) {
	s := project(t)
	a := seed(t, s, false)
	release := func(r M) M {
		r["confirm"], r["target"] = true, a.board
		v := call(t, s, "release", r)
		if got := call(t, s, "release", r); enc(v) != enc(got) {
			t.Fatal("retry did not return original manifest")
		}
		sealed := call(t, s, "released", M{"target": v["id"]})
		if enc(v["manifest"]) != enc(sealed["manifest"]) {
			t.Fatal("release manifest drift")
		}
		return sealed
	}
	original := release(M{})
	first := original["manifest"].(M)
	if first["source"] != "work" || first["hasDraft"] != true || integer(first, "latestFormalVersion") != 0 || !strings.Contains(enc(first["warnings"]), "未定稿") {
		t.Error(first)
	}
	approve(t, s, a.board)
	clean := release(M{})["manifest"].(M)
	if clean["source"] != "work" || clean["hasDraft"] != false || integer(clean, "latestFormalVersion") != 1 {
		t.Error(clean)
	}
	call(t, s, "submit", edit(t, s, a.m2, 1, "action", "新工作稿画面"))
	basis := call(t, s, "checkout", M{"target": a.board})["basis"]
	proposal := M{"mode": "candidate", "basis": basis, "edits": []M{{"key": "m8", "set": M{"action": "未采用的镜头内容"}}}}
	cid := call(t, s, "submit", proposal)["candidate"]
	other := edit(t, s, a.b8, 1, "text", "无关的剧本候选")
	other["mode"] = "candidate"
	call(t, s, "submit", other)
	call(t, s, "submit", edit(t, s, a.b9, 1, "text", "新版对白。"))
	r := M{"target": a.board, "confirm": true}
	v := call(t, s, "release", r)
	work := call(t, s, "released", M{"target": v["id"]})
	m := work["manifest"].(M)
	if m["source"] != "work" || m["hasDraft"] != true || integer(m, "openCandidateCount") != 1 || integer(m, "staleReferenceCount") != 1 || !strings.Contains(enc(m["warnings"]), "剧本已改动") || !strings.Contains(enc(m["warnings"]), "候选") {
		t.Error(m)
	}
	if strings.Contains(enc(work), "未采用的镜头内容") || !strings.Contains(str(work, "content"), "新工作稿画面") || strings.Contains(str(work, "content"), "新版对白") {
		t.Error("mixed proposal or basis")
	}
	approved := release(M{"formalVersion": 1})
	f := approved["manifest"].(M)
	if f["source"] != "formal" || f["hasDraft"] != false || integer(f, "formalVersion") != 1 || integer(f, "openCandidateCount") != 0 || !strings.Contains(str(approved, "content"), "画面2") || strings.Contains(enc(approved), "剧本已改动") {
		t.Error(f)
	}
	h := release(M{"at": 2})
	if h["manifest"].(M)["source"] != "historical" || h["content"] != original["content"] || strings.Contains(enc(h), "剧本已改动") {
		t.Error(h["manifest"])
	}
	call(t, s, "reject", M{"candidate": cid, "reason": "保留工作稿"})
	if enc(work) != enc(call(t, s, "released", M{"target": v["id"]})) || enc(v) != enc(call(t, s, "release", r)) {
		t.Fatal("later resolution changed sealed file")
	}
	if integer(formalList(t, s, a.board), "latestFormalVersion") != 1 {
		t.Fatal("release increased formal number")
	}
}

func TestPreviewShowsContentReferencesOrMetadataOnly(t *testing.T) {
	s := project(t)
	a := seed(t, s, false)
	approve(t, s, a.board)
	plan := func(q M) M { return as[M](call(t, s, "preview", q)["plan"]) }
	for _, value := range []string{"画面2", "另一个画面"} {
		change := edit(t, s, a.m2, 1, "action", value)
		row := as[[]M](plan(change)["written"])[0]
		if row["contentChanged"] != (value != "画面2") || row["referencesChanged"] != false || row["metadataOnly"] != (value == "画面2") {
			t.Error(row)
		}
	}
	r := M{"mode": "rebind", "basis": a.input["basis"], "target": a.board, "baseAt": 3, "confirm": true}
	if v := plan(r); v["contentChanged"] != false || v["referencesChanged"] != false || v["metadataOnly"] != true {
		t.Error(v)
	}
	call(t, s, "submit", r)
	if approve(t, s, a.board)["created"] != false {
		t.Fatal("same basis minted a new formal version")
	}
	r = M{"mode": "rebind", "basis": call(t, s, "checkout", M{"target": a.ep})["basis"], "target": a.board, "baseAt": 4}
	if v := plan(r); v["contentChanged"] != false || v["referencesChanged"] != true || v["metadataOnly"] != false {
		t.Error(v)
	}
}
