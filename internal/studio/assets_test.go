package studio

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func putFile(t *testing.T, s *Store, rel, data string) {
	t.Helper()
	p := filepath.Join(s.dir, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(data), 0644); err != nil {
		t.Fatal(err)
	}
}
func seedAssets(t *testing.T, s *Store) {
	t.Helper()
	var input M
	decode(file(t, "examples/assets/seed.json"), &input)
	call(t, s, "submit", input)
}
func TestAssetTypesAndVisibility(t *testing.T) {
	s := project(t)
	seedAssets(t, s)
	if len(as[[]M](call(t, s, "types", nil)["items"])) != 3 {
		t.Fatal("missing schema")
	}
	check := call(t, s, "assets", M{"type": "prop", "field": "quantity", "value": 1})
	if len(as[[]M](check["items"])) != 1 || strings.Contains(enc(check), "表演建议") {
		t.Fatal(check)
	}
	id := "assets/prop/mallet.json"
	if len(as[[]M](call(t, s, "refs", M{"target": id})["users"])) != 0 {
		t.Fatal("private reference visible")
	}
	if len(as[[]M](call(t, s, "refs", M{"target": id, "workspace": "both"})["users"])) != 1 {
		t.Fatal("private reference missing")
	}
	p := M{"name": "棒槌", "quantity": 0, "continuity": "木头"}
	bad(t, s, "INVALID_FORMAT", "submit", edit(t, s, id, 1, "data", p))
	p["quantity"] = 1
	p["private"] = "do not expose"
	bad(t, s, "INVALID_FORMAT", "submit", edit(t, s, id, 1, "data", p))
	bad(t, s, "INVALID_REQUEST", "submit", edit(t, s, "types/mystery.json", 0, "data", M{"type": "object", "additionalProperties": false, "properties": M{"part": M{"$ref": "https://example.invalid/retrieve"}}}))
}
func TestAssetFilterUsesLiteralSchemaKey(t *testing.T) {
	s := project(t)
	target := "assets/hue/coat.json"
	properties := M{}
	for _, field := range []string{"色彩.主色", "face-color", "名称", "label"} {
		properties[field] = M{"type": "string"}
	}
	spec := M{"type": "object", "additionalProperties": false, "properties": properties}
	call(t, s, "submit", edit(t, s, "types/hue.json", 0, "data", spec))
	call(t, s, "submit", edit(t, s, target, 0, "data", M{"色彩.主色": "青", "face-color": "青", "名称": "青", "label": "青"}))
	for key, want := range map[string]int{"色彩.主色": 1, "face-color": 1, "名称": 1, "label": 1, "色彩": 0, "主色": 0, "data.label": 0} {
		got := call(t, s, "assets", M{"field": key, "value": "青"})
		if len(as[[]M](got["items"])) != want {
			t.Fatal(key, got)
		}
	}
	for _, req := range []M{{"field": "", "value": "青"}, {"field": "名称"}, {"value": "青"}} {
		bad(t, s, "INVALID_REQUEST", "assets", req)
	}
	call(t, s, "submit", edit(t, s, target, 1, "data", M{"色彩.主色": "银", "face-color": "红", "名称": "大衣", "label": "外套"}))
	for i, field := range []string{"色彩.主色", "face-color", "名称"} {
		plan := call(t, s, "restore", M{"target": target, "version": 1, "field": field})
		call(t, s, "restore", M{"target": target, "version": 1, "field": field, "confirm": true, "previewId": plan["previewId"]})
		after := read(t, s, target)
		data := as[M](after.Fields["data"])
		if after.Version != 3+i || data[field] != "青" || data["label"] != "外套" {
			t.Fatal(after)
		}
	}
	prior := as[*Object](call(t, s, "read", M{"target": target, "version": 2})["object"])
	if as[M](prior.Fields["data"])["色彩.主色"] != "银" {
		t.Fatal(prior)
	}
	bad(t, s, "NO_CONTENT_CHANGE", "restore", M{"target": target, "version": 1, "field": "主色"})
	call(t, s, "check", nil)
}

func TestFreeNotesAndDynamicFileSync(t *testing.T) {
	s := project(t)
	typ := "types/sound.json"
	asset := "assets/sound/rain.json"
	putFile(t, s, typ, `{"version":0,"data":{"type":"object","properties":{"level":{"type":"integer"}},"additionalProperties":false,"required":["level"]}}`)
	putFile(t, s, asset, `{"version":0,"data":{"level":2}}`)
	putFile(t, s, "workspace/listen.md", "# 雨声\n\n再听一下。\n")
	putFile(t, s, "source/原始.txt", "原文\r\n")
	changes := call(t, s, "changes", M{"workspace": "both"})
	if len(as[[]M](changes["pendingFiles"])) != 4 || len(as[[]M](changes["items"])) != 0 {
		t.Fatal(changes)
	}
	if integer(call(t, s, "sync", nil), "changes") != 4 {
		t.Fatal("wrong preview")
	}
	bad(t, s, "NOT_FOUND", "read", M{"target": asset})
	syncExternal(t, s, M{"actor": "human/files"})
	if read(t, s, asset).Version != 1 || len(as[[]M](call(t, s, "status", nil)["files"])) != 0 {
		t.Fatal("sync failed")
	}
	if !strings.Contains(enc(call(t, s, "assets", nil)), `"level":2`) {
		t.Fatal("asset not indexed")
	}
	putFile(t, s, asset, `{"version":1,"data":{"level":4}}`)
	bad(t, s, "FILE_CONFLICT", "submit", withActor(edit(t, s, asset, 1, "data", M{"level": 7})))
	syncExternal(t, s, M{"actor": "human/files"})
	if read(t, s, asset).Version != 2 {
		t.Fatal("missing update")
	}
	bad(t, s, "PROTECTED", "submit", edit(t, s, asset, 2, "data", M{"level": 1}))
	putFile(t, s, asset, `{"version":1,"data":{"level":8}}`)
	bad(t, s, "VERSION_CONFLICT", "sync", M{"actor": "human/files"})
	bad(t, s, "PREVIEW_REQUIRED", "sync", M{"actor": "human/files", "confirm": true})
	if read(t, s, asset).Version != 2 {
		t.Fatal("failed sync published a revision")
	}
	putFile(t, s, "source/原始.txt", "已改")
	putFile(t, s, "exports/原稿.md", "新导出")
	syncExternal(t, s, M{"paths": []string{"source/原始.txt", "exports/原稿.md"}})
	if len(as[[]M](call(t, s, "changes", M{"workspace": "both", "after": 2})["items"])) != 2 {
		t.Fatal("missing file events")
	}
}
func withActor(q M) M { q["actor"] = "human/files"; return q }
func TestRecoverAndSnapshot(t *testing.T) {
	if _, e := exec.LookPath("git"); e != nil {
		t.Skip("git unavailable")
	}
	s := project(t)
	a := seed(t, s, true)
	seedAssets(t, s)
	c := edit(t, s, a.b9, 1, "text", "替换")
	c["mode"] = "candidate"
	cid := call(t, s, "submit", c)["candidate"]
	call(t, s, "reject", M{"candidate": cid})
	rel := call(t, s, "release", M{"target": a.board, "confirm": true})["id"]
	key := claim(t, s, "agent/test")
	token := rawOK(t, s, M{"op": "review"})["token"]
	shot := rawOK(t, s, M{"op": "snapshot", "session": key, "message": "第一版", "reviewToken": token, "confirm": true})
	if str(shot, "git") == "" {
		t.Fatal(shot)
	}
	for op, args := range map[string]M{"versions": {}, "tree-history": {"target": a.board}} {
		items := as[[]M](call(t, s, op, args)["items"])
		if len(items) != 1 || items[0]["name"] != shot["version"] || items[0]["commit"] != shot["git"] {
			t.Fatal(op, items, shot)
		}
	}
	if rawOK(t, s, M{"op": "snapshot", "session": key, "message": "重复"})["created"] != false {
		t.Fatal("duplicate snapshot")
	}
	rawOK(t, s, M{"op": "unlock", "session": key})
	dir := filepath.Join(t.TempDir(), "clone")
	if out, e := exec.Command("git", "clone", "-q", s.dir, dir).CombinedOutput(); e != nil {
		t.Fatal(e, string(out))
	}
	if _, e := os.Stat(filepath.Join(dir, "project.sqlite")); !os.IsNotExist(e) {
		t.Fatal("database in git")
	}
	next := Open(dir)
	defer next.Close()
	call(t, next, "rebuild", nil)
	for _, r := range []M{{"op": "released", "target": rel}, {"op": "proposal", "target": cid}, {"op": "refs", "target": a.b9}, {"op": "export", "target": a.board}, {"op": "assets"}, {"op": "changes", "workspace": "both"}, {"op": "receipt", "requestId": "opening-assets-1"}} {
		op := str(r, "op")
		if enc(call(t, s, op, r)) != enc(call(t, next, op, r)) {
			t.Fatal("rebuild mismatch", op)
		}
	}
	if call(t, next, "rebuild", nil)["verified"] != true {
		t.Fatal("repeated index rebuild should be safe")
	}
	call(t, next, "submit", edit(t, next, "workspace/after.md", 0, "text", "恢复后写入"))
}
func TestArchiveCorruption(t *testing.T) {
	s := project(t)
	seedAssets(t, s)
	head := str(call(t, s, "track", M{"archive": true}), "head")
	putFile(t, s, journalPath(head), "invalid")
	dir := filepath.Join(t.TempDir(), "broken")
	bad(t, s, "CORRUPT_ARCHIVE", "rebuild", M{"destination": dir})
	if _, e := os.Stat(filepath.Join(dir, "project.sqlite")); !os.IsNotExist(e) {
		t.Fatal("installed incomplete DB")
	}
}
func TestSceneInsertionAndNativeSync(t *testing.T) {
	s := project(t)
	a := seed(t, s, false)
	sc := read(t, s, read(t, s, a.ep).Children[0])
	change := edit(t, s, sc.ID, 1, "blocks", []string{"b1", "b2"})
	invalid := exercise(s, request("preview", change))
	if err, ok := invalid["error"].(Failure); !ok || err.Code != "INVALID_REQUEST" || !strings.Contains(err.Message, "set.blocks") || !strings.Contains(err.Message, "key") {
		t.Fatal("expected block list guidance", invalid["error"])
	}
	old := call(t, s, "export", M{"target": a.board})["content"]
	episode := as[M](call(t, s, "checkout", M{"target": a.ep})["product"])
	scenes := as[[]M](as[[]M](episode["episodes"])[0]["scenes"])
	list := as[[]M](scenes[0]["blocks"])
	added := M{"key": "extra", "kind": "action", "text": "她推开窗。"}
	q := append([]M{added}, list...)
	call(t, s, "submit", edit(t, s, sc.ID, 1, "blocks", q))
	if len(read(t, s, sc.ID).Children) != len(list)+1 || call(t, s, "export", M{"target": a.board})["content"] != old {
		t.Fatal("insertion harmed existing references")
	}
	f := "creative/episode/" + a.ep + ".json"
	raw, err := os.ReadFile(filepath.Join(s.dir, f))
	if err != nil {
		t.Fatal(err)
	}
	putFile(t, s, f, strings.Replace(string(raw), "她推开窗。", "她关上窗。", 1))
	syncExternal(t, s, M{"actor": "human/files"})
	if !strings.Contains(str(call(t, s, "export", M{"target": a.ep}), "content"), "她关上窗。") {
		t.Fatal("native file sync failed")
	}
}
