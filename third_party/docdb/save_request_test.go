package docdb

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func applyRequest(t *testing.T, d *DB, actions ...Doc) Receipt {
	t.Helper()
	result, err := d.SaveRequest("", Doc{"op": "save", "ops": actions})
	if err != nil || result["ok"] != true || result["at"] != "work" {
		t.Fatalf("save failed: %v %v %v", actions, result, err)
	}
	receipt := result["data"].(Receipt)
	if !receipt.Saved || !receipt.IndexReady {
		t.Fatal(receipt)
	}
	return receipt
}

// Compare a fresh disk index as well as the live one. A failed operation
// must not publish an earlier action or leave an active journal.
func rejectRequest(t *testing.T, d *DB, code, path string, actions ...Doc) {
	t.Helper()
	original := d.view
	_, err := d.SaveRequest("", Doc{"op": "save", "ops": actions})
	var req *RequestError
	if !errors.As(err, &req) || req.Code != code || req.Path != path {
		t.Fatalf("expected %s %s, got %v for %v", code, path, err, actions)
	}
	if code == "CONFLICT" && !errors.Is(err, ErrConflict) {
		t.Fatal("missing conflict cause", err)
	}
	fresh, e := Open(d.dir)
	if e != nil || d.view != original || fresh.view.fingerprint != original.fingerprint {
		t.Fatalf("failed save changed the database: %v", e)
	}
}

func readRev(t *testing.T, d *DB, id string) string {
	t.Helper()
	got, err := d.Admin().Get(id)
	if err != nil {
		t.Fatal(err)
	}
	return got["revision"].(string)
}

func createDoc(id string) Doc {
	return Doc{"op": "create", "collection": "docs", "path": "docs/" + id, "value": Doc{"id": id, "text": "原文"}}
}

func TestStrictSaveChecksAndPins(t *testing.T) {
	d := testWriteDB(t)
	link := Doc{"op": "link", "id": "r", "kind": "cites", "to": "s"}
	pin := Doc{"op": "pin", "id": "r", "kind": "cites", "to": "s"}
	res := applyRequest(t, d, createDoc("r"), createDoc("s"), link, pin)
	if res.PathCount != 3 {
		t.Fatal(res)
	}
	old, err := d.Admin().Basis("r", "s", "cites")
	if err != nil || old["data"].(Doc)["text"] != "原文" {
		t.Fatal(old, err)
	}
	r, s := readRev(t, d, "r"), readRev(t, d, "s")
	patch := Doc{"op": "update", "id": "s", "ifMatch": s, "set": Doc{"text": "新原文", "n": json.Number("9007199254740993")}}
	pin["ifMatch"] = r
	pin["targetIfMatch"] = "stale"
	rejectRequest(t, d, "CONFLICT", "/ops/1/targetIfMatch", patch, pin)
	pin["targetIfMatch"] = s
	applyRequest(t, d, patch, pin)
	now, err := d.Admin().Basis("r", "s", "cites")
	if err != nil || now["data"].(Doc)["text"] != "新原文" || now["data"].(Doc)["n"] != json.Number("9007199254740993") {
		t.Fatal(now, err)
	}
	rejectRequest(t, d, "CONFLICT", "/ops/0/ifMatch", patch)
	if !strings.Contains(encodedString(old), "原文") || strings.Contains(encodedString(old), "新原文") {
		t.Fatal("old snapshot changed", old)
	}
	link["ifMatch"] = readRev(t, d, "r")
	rejectRequest(t, d, "CONFLICT", "/ops/0/to", link)
	del := Doc{"op": "delete", "id": "s", "ifMatch": readRev(t, d, "s")}
	rejectRequest(t, d, "REFERENCE_IN_USE", "/ops/0/id", del)
	unlink := Doc{"op": "unlink", "id": "r", "kind": "cites", "to": "s", "ifMatch": readRev(t, d, "r")}
	applyRequest(t, d, del, unlink)
	if _, err := d.Admin().Get("s"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if len(d.view.out["r"]) != 0 || len(d.view.diagnostics) != 0 {
		t.Fatal(d.view.diagnostics)
	}
	unlink["ifMatch"] = readRev(t, d, "r")
	rejectRequest(t, d, "NOT_FOUND", "/ops/0/to", unlink)
}

func TestStrictSaveRejectsInvalidInput(t *testing.T) {
	d := testWriteDB(t)
	applyRequest(t, d, createDoc("a"))
	rev := readRev(t, d, "a")
	for _, x := range []struct {
		action     Doc
		code, path string
	}{
		{Doc{"op": "updat", "id": "a"}, "UNKNOWN_OPERATION", "/op"},
		{Doc{"op": "update", "id": "a", "$set": Doc{"text": "x"}}, "UNKNOWN_ARGUMENT", "/$set"},
		{Doc{"op": "update", "id": "a", "set": Doc{"text": "x"}, "where": Doc{}}, "UNKNOWN_ARGUMENT", "/where"},
		{Doc{"op": "update", "id": "a", "set": Doc{"text": "x"}}, "CONFLICT", "/ifMatch"},
		{Doc{"op": "update", "id": "a", "ifMatch": rev, "set": Doc{}}, "INVALID_ARGUMENT", "/set"},
		{Doc{"op": "update", "id": "a", "ifMatch": rev, "unset": []any{nil}}, "INVALID_ARGUMENT", "/unset/0"},
		{Doc{"op": "update", "id": "a", "ifMatch": rev, "set": Doc{"refs": []any{}}}, "INVALID_ARGUMENT", "/set/refs"},
		{Doc{"op": "update", "id": "a", "ifMatch": rev, "unset": []string{"refs.0.basis"}}, "INVALID_ARGUMENT", "/unset/0"},
		{Doc{"op": "update", "id": "a", "ifMatch": rev, "set": Doc{"id": "b"}}, "INVALID_ARGUMENT", "/set/id"},
		{Doc{"op": "update", "id": "a", "ifMatch": rev, "set": Doc{"meta": Doc{}}, "unset": []string{"meta.text"}}, "INVALID_ARGUMENT", ""},
		{Doc{"op": "update", "id": "a", "ifMatch": rev, "set": Doc{"text": "y"}, "unset": []string{"text"}}, "INVALID_ARGUMENT", ""},
		{Doc{"op": "delete", "id": "a", "cascade": "true", "ifMatch": rev}, "INVALID_ARGUMENT", "/cascade"},
		{Doc{"op": "link", "id": "a", "kind": "test", "to": "missing", "ifMatch": rev}, "NOT_FOUND", "/to"},
		{Doc{"op": "pin", "id": "a", "ifMatch": rev}, "INVALID_ARGUMENT", "/kind"},
		{Doc{"op": "create", "collection": "docs", "path": "docs/c", "value": Doc{"id": "c", "refs": []Doc{{"kind": "x", "target": "a", "basis": "forged"}}}}, "INVALID_ARGUMENT", "/value/refs"},
		{Doc{"op": "create", "collection": "docs", "path": "docs/c", "value": Doc{"id": "a"}}, "CONFLICT", "/value/id"},
		{Doc{"op": "insert", "collection": "docs", "parent": "a", "path": "docs/a", "value": Doc{"id": "c"}}, "INVALID_ARGUMENT", ""},
		{createDoc("a"), "CONFLICT", "/path"},
	} {
		rejectRequest(t, d, x.code, "/ops/0"+x.path, x.action)
	}
	for _, req := range []Doc{
		{"op": "save", "ops": []Doc{}}, {"op": "save", "ops": nil}, {"op": "save", "ops": []int{3}},
		{"op": "save", "ops": []Doc{createDoc("c")}, "at": "work"},
		{"op": "save", "ops": []Doc{createDoc("c")}, "session": "secret"},
		{"op": "save", "ops": []Doc{createDoc("c")}, "format": "agent"},
		{"op": "get", "ops": []Doc{createDoc("c")}},
	} {
		if _, err := d.SaveRequest("", req); err == nil {
			t.Error(req)
		}
	}
	if _, err := d.Admin().Get("c"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}

func TestStrictSaveArrayAndCascade(t *testing.T) {
	p := t.TempDir()
	for name, raw := range map[string]string{
		configName:     `{"version":1,"collections":{"roots":{"files":"books/*.json"},"items":{"files":"books/*.json","path":"$.items[*]","inherit":["chapter"],"schema":"child.schema"},"notes":{"files":"notes/*.md","parentField":"parent"}}}`,
		"child.schema": `{"type":"object","properties":{"n":{"type":"integer"}}}`,
	} {
		if err := os.WriteFile(filepath.Join(p, name), []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
	}
	d, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	create := Doc{"op": "create", "collection": "roots", "path": "books/1.json", "value": Doc{"id": "root", "chapter": 1, "items": []Doc{}}}
	other := Doc{"op": "create", "collection": "roots", "path": "books/2.json", "value": Doc{"id": "root"}}
	rejectRequest(t, d, "CONFLICT", "/ops/1/value/id", create, other)
	other["value"] = Doc{"id": "next", "items": []Doc{{"id": "p", "n": "invalid"}}}
	rejectRequest(t, d, "VALIDATION_FAILED", "/ops/1", create, other)
	rejectRequest(t, d, "INVALID_ARGUMENT", "/ops/1/value/parent", create, Doc{"op": "create", "collection": "notes", "path": "notes/new.md", "value": Doc{"id": "note", "text": "备注", "parent": "missing"}})
	insertA := Doc{"op": "insert", "collection": "items", "parent": "root", "value": Doc{"id": "a", "n": 1, "extra": "test"}}
	applyRequest(t, d, create, insertA)
	rev := readRev(t, d, "root")
	insertB := Doc{"op": "insert", "collection": "items", "path": "books/1.json", "before": "a", "value": Doc{"id": "b", "n": 2}, "ifMatch": rev}
	edit := Doc{"op": "update", "id": "a", "set": Doc{"n": 7, "extra2": nil}, "unset": []string{"extra"}, "ifMatch": rev}
	rejectRequest(t, d, "CONFLICT", "/ops/1/ifMatch", insertB, Doc{"op": "move", "id": "a"})
	rejectRequest(t, d, "VALIDATION_FAILED", "/ops/1", insertB, Doc{"op": "update", "id": "a", "ifMatch": rev, "set": Doc{"n": "bad"}})
	rejectRequest(t, d, "INVALID_ARGUMENT", "/ops/0/set/chapter", Doc{"op": "update", "id": "a", "ifMatch": rev, "set": Doc{"chapter": 2}})
	applyRequest(t, d, insertB, edit, Doc{"op": "move", "id": "a", "before": "b", "ifMatch": rev})
	a := d.view.objects["a"]
	if a.order != 0 || d.view.objects["b"].order != 1 || encodedString(a.data) != `{"extra2":null,"id":"a","n":7}` {
		t.Fatal(a.data)
	}
	rejectRequest(t, d, "CONFLICT", "/ops/0/ifMatch", edit)
	del := Doc{"op": "delete", "id": "root", "ifMatch": readRev(t, d, "root")}
	rejectRequest(t, d, "INVALID_ARGUMENT", "/ops/0/cascade", del)
	del["cascade"] = true
	applyRequest(t, d, Doc{"op": "create", "collection": "notes", "path": "notes/1.md", "value": Doc{"id": "note", "text": "注释", "parent": "root"}})
	rejectRequest(t, d, "INVALID_ARGUMENT", "/ops/0/id", del)
	applyRequest(t, d, Doc{"op": "delete", "id": "note", "ifMatch": readRev(t, d, "note")}, del)
	if len(d.view.objects) != 0 {
		t.Fatal(d.view.objects)
	}
}

func TestStrictSaveRechecksDiskUnderLock(t *testing.T) {
	first := testWriteDB(t)
	applyRequest(t, first, createDoc("x"), createDoc("y"))
	second, err := Open(first.dir)
	if err != nil {
		t.Fatal(err)
	}
	rev := readRev(t, second, "x")
	applyRequest(t, first, Doc{"op": "update", "id": "x", "ifMatch": rev, "set": Doc{"text": "当前版本"}})
	// The stale client's in-memory revision still matches both patches.
	// The shared persistence preflight must catch the intervening edit.
	req := Doc{"op": "save", "ops": []Doc{
		{"op": "update", "id": "y", "ifMatch": readRev(t, second, "y"), "set": Doc{"text": "不得落盘"}},
		{"op": "update", "id": "x", "ifMatch": rev, "set": Doc{"text": "冲突"}},
	}}
	if _, err = second.SaveRequest("", req); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	if err = second.Refresh(); err != nil {
		t.Fatal(err)
	}
	if second.view.objects["x"].data["text"] != "当前版本" || second.view.objects["y"].data["text"] != "原文" {
		t.Fatal("lost concurrent edit")
	}
}

func TestStrictSaveAfterPublication(t *testing.T) {
	for _, stage := range []string{"after-save", "after-intent"} {
		d := testWriteDB(t)
		d.fault = func(at string) error {
			if at == stage {
				return errors.New("test interruption")
			}
			return nil
		}
		req := Doc{"op": "save", "ops": []Doc{createDoc("x"), createDoc("y")}}
		resp, err := d.SaveRequest("", req)
		d.fault = nil
		if stage == "after-save" {
			if err != nil || resp["ok"] != true {
				t.Fatal(err, resp)
			}
			receipt := resp["data"].(Receipt)
			if !receipt.Saved || receipt.IndexReady || receipt.Warning == "" {
				t.Fatal(receipt)
			}
		} else {
			if !errors.Is(err, ErrPending) {
				t.Fatal(err)
			}
			if _, err = Open(d.dir); !errors.Is(err, ErrPending) {
				t.Fatal(err)
			}
			if err = Recover(d.dir); err != nil {
				t.Fatal(err)
			}
		}
		if err = d.Refresh(); err != nil {
			t.Fatal(err)
		}
		if len(d.view.objects) != 2 {
			t.Fatal(d.view.objects)
		}
	}
}

func TestDiffPreservesWorktreeWriteRevision(t *testing.T) {
	dir := t.TempDir()
	if _, err := Demo(dir); err != nil {
		t.Fatal(err)
	}
	d, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	r := d.Reader()
	if _, err = d.Diff(DiffOptions{From: "v1", To: "work"}); err != nil {
		t.Fatal(err)
	}
	if _, err = d.PlanRestore(RestoreRequest{Version: "v1", ID: "p38"}); err != nil {
		t.Fatal(err)
	}
	obj := runRead(t, r, Doc{"op": "get", "id": "p38", "at": "work"})
	if obj["revision"] == nil {
		t.Fatal(obj)
	}
	applyRequest(t, d, Doc{"op": "update", "id": "p38", "ifMatch": obj["revision"], "set": Doc{"text": "修订"}})
	hist, err := d.At("v1")
	if err != nil {
		t.Fatal(err)
	}
	old := runRead(t, hist, Doc{"op": "get", "id": "p38"})
	if old["revision"] != nil || old["data"].(Doc)["text"] == "修订" {
		t.Fatal(old)
	}
}

func TestStrictSaveWholeTree(t *testing.T) {
	dir := t.TempDir()
	const cfg = `{"version":1,"collections":{
		"books":{"files":"books/*.json"},
		"chapters":{"files":"books/*.json","path":"$.chapters[*]"},
		"paragraphs":{"files":"books/*.json","path":"$.chapters[*].paragraphs[*]","refsField":"sources","idField":"key"}
	}}`
	if err := os.WriteFile(filepath.Join(dir, configName), []byte(cfg), 0600); err != nil {
		t.Fatal(err)
	}
	d, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	chapter := func(id string, paragraphs ...Doc) Doc {
		return Doc{"id": id, "paragraphs": paragraphs}
	}
	p := Doc{"key": "p1", "text": "第一段"}
	root := Doc{"id": "book1", "chapters": []Doc{chapter("c1", p, Doc{"key": "p2", "text": "第二段"})}}
	create := Doc{"op": "create", "collection": "books", "path": "books/1.json", "value": root}
	p["sources"] = []Doc{{"kind": "cites", "target": "p2"}}
	rejectRequest(t, d, "INVALID_ARGUMENT", "/ops/0/value/chapters/0/paragraphs/0/sources", create)
	delete(p, "sources")
	p["key"] = "p2"
	rejectRequest(t, d, "VALIDATION_FAILED", "/ops/0", create)
	p["key"] = "p1"
	applyRequest(t, d, create, Doc{"op": "link", "id": "p1", "kind": "cites", "to": "p2"}, Doc{"op": "pin", "id": "p1", "kind": "cites", "to": "p2"})
	if len(d.view.objects) != 4 || d.view.objects["p1"].parent != "c1" || d.view.out["p1"][0].Status != "current" {
		t.Fatal(d.view.objects, d.view.out)
	}
	rev := readRev(t, d, "p1")
	x := Doc{"key": "p3", "text": "第三段"}
	add := Doc{"op": "insert", "collection": "chapters", "parent": "book1", "ifMatch": rev, "value": chapter("c2", x)}
	x["sources"] = []Doc{{"kind": "x", "target": "p1"}}
	rejectRequest(t, d, "INVALID_ARGUMENT", "/ops/0/value/paragraphs/0/sources", add)
	delete(x, "sources")
	applyRequest(t, d, add)
	if d.view.objects["p3"].parent != "c2" || readRev(t, d, "p3") == rev {
		t.Fatal("missing new subtree")
	}
	rejectRequest(t, d, "REFERENCE_IN_USE", "/ops/0/id", Doc{"op": "delete", "id": "p2", "ifMatch": readRev(t, d, "p2")})
	applyRequest(t, d, Doc{"op": "delete", "id": "c1", "cascade": true, "ifMatch": readRev(t, d, "c1")})
	if len(d.view.objects) != 3 || d.view.objects["p1"] != nil || d.view.objects["p2"] != nil || d.view.objects["p3"] == nil {
		t.Fatal("wrong subtree removed")
	}
}
