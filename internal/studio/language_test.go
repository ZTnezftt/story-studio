package studio

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReferenceFailurePaths(t *testing.T) {
	s := project(t)
	refs := []M{{"kind": "about", "target": "workspace/missing.md"}}
	for _, test := range []struct {
		req  M
		path string
	}{
		{M{"op": "save", "preview": true, "ops": []M{{"op": "create", "id": "workspace/new.md", "set": M{"text": "note"}, "refs": refs}}}, "/ops/0/refs/0/target"},
		{M{"op": "preview", "mode": "edit", "edits": []M{{"target": "workspace/new.md", "base": 0, "set": M{"text": "note"}, "refs": refs}}}, "/edits/0/refs/0/target"},
	} {
		reply := s.Run(test.req)
		e := as[M](reply["error"])
		if e["code"] != "INVALID_REFERENCE" || e["path"] != test.path {
			t.Errorf("%s", enc(reply))
		}
	}
}

func TestLookupFailurePaths(t *testing.T) {
	s := project(t)
	for _, row := range []struct {
		req  M
		path string
	}{
		{M{"op": "read", "target": "workspace/missing.md"}, "/target"},
		{M{"op": "catalog", "parent": "missing"}, "/parent"},
		{M{"op": "checkout", "target": "missing"}, "/target"},
		{M{"op": "refs", "target": "missing"}, "/target"},
		{M{"op": "export", "target": "missing"}, "/target"},
		{M{"op": "find", "collection": "missing"}, "/collection"},
	} {
		reply := s.Run(row.req)
		e := as[M](reply["error"])
		if e["code"] != "NOT_FOUND" || e["path"] != row.path {
			t.Errorf("%s: %s", row.req["op"], enc(reply))
		}
	}
}

func TestStudioLanguageStrict(t *testing.T) {
	s := project(t)
	d := rawOK(t, s, M{"op": "describe", "collection": "shots"})
	ms := as[M](as[M](d["fields"])["durationMs"])
	if ms["type"] != "integer" || ms["unit"] != "ms" || ms["required"] == true {
		t.Fatal(d)
	}
	totals := func(wantN, wantMS int, opts M) {
		t.Helper()
		opts["op"] = "aggregate"
		opts["collection"] = "shots"
		opts["metrics"] = M{"n": M{"count": true}, "ms": M{"sum": "durationMs"}}
		items := as[[]M](rawOK(t, s, opts)["items"])
		if len(items) != 1 || enc(items[0]["metrics"]) != enc(M{"n": wantN, "ms": wantMS}) {
			t.Fatal(items)
		}
	}
	totals(0, 0, M{})
	a := seed(t, s, false)
	totals(8, 24000, M{})
	where := M{"durationMs": M{">": 3000}}
	totals(2, 8000, M{"where": where, "parent": a.board, "groupBy": []string{"parent", "angle"}})
	rows := as[[]M](rawOK(t, s, M{"op": "find", "collection": "shots", "where": where, "select": []string{"key", "durationMs"}, "sort": []string{"key"}})["items"])
	if len(rows) != 2 || rows[0]["key"] != "m3" || rows[1]["key"] != "m5" || integer(rows[0], "durationMs") != 4000 || len(rows[0]) != 3 {
		t.Fatal(rows)
	}
	for _, q := range []M{
		{"query": M{"collection": "shots", "where": where}}, {"collection": "shots", "filter": where}, {"collection": "shots", "fielDs": []string{"key"}}, {"collection": "shots", "workspace": "creative", "admin": true},
	} {
		q["op"] = "find"
		rawFail(t, s, "UNKNOWN_ARGUMENT", q)
	}
	for _, badField := range []string{"druationMs", "fields.durationMs", "duration"} {
		reply := s.Run(M{"op": "find", "collection": "shots", "where": M{badField: M{">": 3000}}})
		e := as[M](reply["error"])
		if reply["ok"] == true || e["code"] != "UNKNOWN_FIELD" || e["path"] != "/where/"+badField {
			t.Fatal(reply)
		}
	}
	rawFail(t, s, "INVALID_REQUEST", M{"op": "mongo", "find": "shots"})
	if _, err := Parse([]byte("{\"op\":\"find\",\"where\":{},\"where\":{}}")); err == nil {
		t.Fatal("accepted duplicate JSON keys")
	}
}

func TestStudioLanguageViews(t *testing.T) {
	s := project(t)
	a := seed(t, s, false)
	base := read(t, s, a.m8).Commit
	call(t, s, "submit", edit(t, s, a.m8, 1, "durationMs", 3500))
	current := read(t, s, a.m8).Commit
	path := "creative/storyboard/" + a.board + ".json"
	raw, err := os.ReadFile(filepath.Join(s.dir, path))
	if err != nil {
		t.Fatal(err)
	}
	var doc []M
	decode(string(raw), &doc)
	doc[len(doc)-1]["fields"].(M)["durationMs"] = 3900
	putFile(t, s, path, enc(doc))
	for _, tc := range []struct {
		at any
		ms int
	}{{nil, 3500}, {current, 3500}, {base, 3000}, {"work", 3900}} {
		q := M{"op": "get", "id": a.m8}
		if tc.at != nil {
			q["at"] = tc.at
		}
		got := rawOK(t, s, q)
		if integer(got, "durationMs") != tc.ms || got["path"] != nil || got["revision"] != nil || (tc.at == "work" || tc.at == base) && got["ifMatch"] != nil {
			t.Fatal(tc, got)
		}
		q["op"] = "aggregate"
		delete(q, "id")
		q["collection"] = "shots"
		q["metrics"] = M{"ms": M{"sum": "durationMs"}}
		row := as[[]M](rawOK(t, s, q)["items"])[0]
		if integer(as[M](row["metrics"]), "ms") != 21000+tc.ms {
			t.Fatal(tc, row)
		}
	}
	old := rawOK(t, s, M{"op": "get", "id": a.m8, "version": 1})
	if integer(old, "durationMs") != 3000 {
		t.Fatal(old)
	}
	rawFail(t, s, "INVALID_REQUEST", M{"op": "get", "id": a.m8, "at": base, "version": 1})
	putFile(t, s, path, "[invalid")
	fresh := rawOK(t, s, M{"op": "get", "id": a.m8})
	if integer(fresh, "durationMs") != 3500 {
		t.Fatal(fresh)
	}
	rawFail(t, s, "INCOMPLETE_VIEW", M{"op": "find", "collection": "shots", "at": "work"})
	if b, _ := os.ReadFile(filepath.Join(s.dir, path)); string(b) != "[invalid" {
		t.Fatal("query changed external file")
	}
}

func TestStudioLanguageOrderAndPins(t *testing.T) {
	s := project(t)
	a := seed(t, s, false)
	orig := read(t, s, a.board)
	ids := append([]string{}, orig.Children...)
	ids[1], ids[7] = ids[7], ids[1]
	call(t, s, "submit", M{"mode": "edit", "edits": []M{{"target": a.board, "base": 1, "baseHash": revisionHash(t, s, a.board, 1), "order": ids}}})
	rows := as[[]M](rawOK(t, s, M{"op": "find", "collection": "shots", "parent": a.board, "select": []string{"position", "key"}})["items"])
	for i, r := range rows {
		if r["id"] != ids[i] || integer(r, "position") != i+1 {
			t.Fatal(rows)
		}
	}
	w := as[[]M](rawOK(t, s, M{"op": "context", "id": a.m8, "select": []string{"key"}, "before": 1, "after": 1})["items"])
	if len(w) != 3 || w[0]["key"] != "m1" || w[2]["key"] != "m3" {
		t.Fatal(w)
	}
	call(t, s, "submit", edit(t, s, a.b10, 1, "text", "新版动作。"))
	b := rawOK(t, s, M{"op": "basis", "from": a.m8, "to": a.b10, "kind": "source"})
	if as[M](b["data"])["text"] != "动作10。" || as[M](b["reference"])["status"] != "changed" {
		t.Fatal(b)
	}
	via := rawOK(t, s, M{"op": "refs", "id": a.b10, "direction": "in", "kind": "source"})
	if integer(via, "total") != 1 || strings.Contains(enc(via), "creative/") || !strings.Contains(enc(via), a.m8) {
		t.Fatal(via)
	}
	at := orig.Commit
	for _, tc := range []struct {
		at int
		n  int
	}{{at, 0}, {read(t, s, a.b10).Commit, 1}} {
		q := M{"op": "find", "collection": "shots", "at": tc.at, "link": M{"direction": "out", "kind": "source", "status": "changed"}}
		if integer(rawOK(t, s, q), "total") != tc.n {
			t.Fatal(q)
		}
	}
}

func TestStudioLanguageSave(t *testing.T) {
	s := project(t)
	a := seed(t, s, false)
	get := func(id string) M { return rawOK(t, s, M{"op": "get", "id": id}) }
	m2, m8 := get(a.m2), get(a.m8)
	update := func(m M, n int) M {
		return M{"op": "update", "id": m["id"], "ifMatch": m["ifMatch"], "set": M{"durationMs": n}}
	}
	change := update(m8, 3500)
	req := M{"op": "save", "ops": []M{change}, "requestId": "edit-1", "preview": true}
	preview := rawOK(t, s, req)
	if integer(preview, "changes") != 1 || preview["preview"] != true || enc(get(a.m8)) != enc(m8) {
		t.Fatal(preview)
	}
	delete(req, "preview")
	rawFail(t, s, "SESSION_REQUIRED", req)
	key := claim(t, s, "agent/test")
	defer rawOK(t, s, M{"op": "unlock", "session": key})
	req["session"] = key
	saved := rawOK(t, s, req)
	after := get(a.m8)
	if integer(after, "durationMs") != 3500 || integer(after, "version") != 2 || after["ifMatch"] != as[[]M](saved["written"])[0]["ifMatch"] || enc(m2) != enc(get(a.m2)) {
		t.Fatal(saved, after)
	}
	// Repeating after a cold start must replay the original result even
	// though the input version is now obsolete.
	again := Open(s.dir)
	defer again.Close()
	if enc(saved) != enc(rawOK(t, again, req)) {
		t.Fatal("retry diverged")
	}
	req["ops"] = []M{update(m8, 3800)}
	rawFail(t, s, "REQUEST_REUSED", req)
	req["requestId"] = "edit-2"
	req["ops"] = []M{update(m2, 1800), update(m8, 3300)}
	rawFail(t, s, "VERSION_CONFLICT", req)
	if enc(get(a.m2)) != enc(m2) {
		t.Fatal("partial write")
	}
	req["ops"] = []M{update(m2, 1800), update(after, -1)}
	rawFail(t, s, "INVALID_FORMAT", req)
	if enc(get(a.m2)) != enc(m2) {
		t.Fatal("invalid batch partially saved")
	}
	req["ops"] = []M{update(m2, 1800)}
	req["requires"] = []M{{"id": a.m8, "ifMatch": m8["ifMatch"]}}
	rawFail(t, s, "INPUT_CHANGED", req)
	req["requires"] = []M{{"id": a.m8, "ifMatch": after["ifMatch"]}}
	rawOK(t, s, req)
	if enc(saved) != enc(rawOK(t, s, M{"op": "receipt", "requestId": "edit-1"})["record"].(M)["data"]) {
		t.Fatal("lost receipt")
	}
	if integer(rawOK(t, s, M{"op": "check"}), "saves") != 4 {
		t.Fatal("expected two new commits")
	}
}

func TestStudioLanguageCreateAndErrors(t *testing.T) {
	s := project(t)
	token := claim(t, s, "agent/test")
	defer rawOK(t, s, M{"op": "unlock", "session": token})
	doc := M{"op": "create", "id": "workspace/draft.md", "set": M{"text": "first"}}
	req := M{"op": "save", "session": token, "ops": []M{doc}, "requestId": "note"}
	rawOK(t, s, req)
	rawFail(t, s, "NOT_FOUND", M{"op": "get", "id": doc["id"]})
	got := rawOK(t, s, M{"op": "get", "id": doc["id"], "workspace": "internal"})
	if got["text"] != "first" {
		t.Fatal(got)
	}
	req["requestId"] = "note2"
	rawFail(t, s, "VERSION_CONFLICT", req)
	req["preview"] = "true"
	rawFail(t, s, "INVALID_REQUEST", req)
	delete(req, "preview")
	doc["op"] = "update"
	rawFail(t, s, "BASE_REQUIRED", req)
	doc["ifMatch"] = got["ifMatch"]
	doc["bogus"] = "x"
	rawFail(t, s, "UNKNOWN_ARGUMENT", req)
	delete(doc, "bogus")
	doc["refs"] = []M{{"kind": "about", "target": doc["id"], "versoin": 1}}
	rawFail(t, s, "UNKNOWN_ARGUMENT", req)
	delete(doc, "refs")
	req["ops"] = []M{doc, doc}
	rawFail(t, s, "INVALID_REQUEST", req)
	if integer(rawOK(t, s, M{"op": "check"}), "saves") != 1 {
		t.Fatal("invalid operation persisted")
	}
}

func TestStudioLanguageScopeAndCursor(t *testing.T) {
	s := project(t)
	seedNoteRefs(t, s)
	notes := rawOK(t, s, M{"op": "find", "collection": "notes", "select": []string{"text"}})
	if integer(notes, "total") != 1 || strings.Contains(enc(notes), "secret") {
		t.Fatal(notes)
	}
	rawFail(t, s, "NOT_FOUND", M{"op": "get", "id": secretNote})
	rawFail(t, s, "NOT_FOUND", M{"op": "describe", "collection": "notesJSON"})
	rawFail(t, s, "NOT_FOUND", M{"op": "basis", "from": heroAsset, "to": secretNote, "kind": "persona"})
	before := read(t, s, heroAsset).Commit - 1
	rawFail(t, s, "NOT_FOUND", M{"op": "find", "collection": "notes", "at": before})
	query := M{"op": "find", "collection": "assets", "limit": 1, "select": []string{"type", "data.name"}}
	first := rawOK(t, s, query)
	if first["next"] == nil {
		t.Fatal(first)
	}
	query["cursor"] = first["next"]
	second := rawOK(t, s, query)
	if enc(first) == enc(second) {
		t.Fatal(first)
	}
	for _, at := range []any{"work", before} {
		query["at"] = at
		rawFail(t, s, "CURSOR_INVALID", query)
	}
	delete(query, "at")
	query["workspace"] = "both"
	rawFail(t, s, "CURSOR_INVALID", query)
	desc := rawOK(t, s, M{"op": "describe", "collection": "assets"})
	if as[M](desc["fields"])["data.name"] == nil {
		t.Fatal(desc)
	}
}

func TestStudioLanguageFormalSnapshotAndRestore(t *testing.T) {
	s := project(t)
	a := seed(t, s, true)
	grant := claim(t, s, "human/test")
	form := approvalRequest(t, s, a.board, true)
	form["session"] = grant
	rawOK(t, s, form)
	token := rawOK(t, s, M{"op": "review"})["token"]
	rawOK(t, s, M{"op": "snapshot", "message": "comparison", "reviewToken": token, "confirm": true, "session": grant})
	rawOK(t, s, M{"op": "unlock", "session": grant})
	call(t, s, "submit", edit(t, s, a.m8, 1, "durationMs", 4500))
	current := read(t, s, a.m8)
	for _, tc := range []struct {
		opts M
		ms   int
	}{
		{M{}, 25500}, {M{"formalVersion": 1}, 24000}, {M{"at": "v1"}, 24000}, {M{"at": "work"}, 25500},
	} {
		q := tc.opts
		q["op"], q["collection"], q["parent"] = "aggregate", "shots", a.board
		q["metrics"] = M{"ms": M{"sum": "durationMs"}}
		out := s.Run(q)
		if out["ok"] != true || integer(out, "commit") != current.Commit {
			t.Fatal(out)
		}
		item := as[[]M](out["data"].(M)["items"])[0]
		if integer(as[M](item["metrics"]), "ms") != tc.ms {
			t.Fatal(q, out)
		}
	}
	rawFail(t, s, "INVALID_REQUEST", M{"op": "find", "collection": "shots", "formalVersion": 1})
	plan := call(t, s, "restore", M{"target": a.board, "formalVersion": 1})
	call(t, s, "restore", M{"target": a.board, "formalVersion": 1, "previewId": plan["previewId"], "confirm": true})
	got := rawOK(t, s, M{"op": "get", "id": a.m8})
	if integer(got, "durationMs") != 3000 || integer(got, "version") != 3 || integer(rawOK(t, s, M{"op": "get", "id": a.m8, "version": 2}), "durationMs") != 4500 {
		t.Fatal(got)
	}
	call(t, s, "check", nil)
}

func TestStudioLanguagePublicPins(t *testing.T) {
	s := project(t)
	seedNoteRefs(t, s)
	keys := []M{{"op": "find", "collection": "notes"}, {"op": "get", "id": personaNote}, {"op": "get", "id": secretNote, "version": 1}, {"op": "basis", "from": heroAsset, "to": personaNote, "kind": "persona"}}
	for _, r := range keys {
		out := s.QueryPublic(r)
		if out["ok"] == true || str(as[M](out["error"]), "code") != "NOT_FOUND" {
			t.Fatal(out)
		}
	}
	for _, q := range []M{{"op": "describe"}, {"op": "refs", "id": heroAsset, "direction": "out"}, {"op": "get", "id": heroAsset}, {"op": "find", "collection": "assets", "search": "记账极清"}} {
		out := s.QueryPublic(q)
		if out["ok"] != true || strings.Contains(enc(out), "workspace/") || strings.Contains(enc(out), "记账极清") {
			t.Fatal(out)
		}
	}
	local := rawOK(t, s, M{"op": "get", "id": personaNote})
	if !strings.Contains(enc(local), "记账极清") {
		t.Fatal(local)
	}
	// Reusing the process must not carry local permission into HTTP.
	if s.QueryPublic(keys[1])["ok"] == true {
		t.Fatal("reused a local reader")
	}
}

func TestStudioLanguageDeclaredFieldsAndPatches(t *testing.T) {
	s := project(t)
	d := rawOK(t, s, M{"op": "describe", "collection": "shots"})
	fields := as[M](d["fields"])
	if as[M](fields["audio.text"])["type"] != "string" || as[M](fields["audio.speaker"])["type"] != "string" || as[M](fields["audio.note"])["type"] != "string" || fields["audio.use"] != nil {
		t.Fatal(fields)
	}
	rawOK(t, s, M{"op": "find", "collection": "shots", "where": M{"audio": M{"elem": M{"text": "line"}}}})
	a := seed(t, s, false)
	byKind := rawOK(t, s, M{"op": "aggregate", "collection": "blocks", "groupBy": []string{"kind"}, "metrics": M{"n": M{"count": true}}})
	if integer(byKind, "total") < 2 {
		t.Fatal(byKind)
	}
	w := rawOK(t, s, M{"op": "context", "id": a.m8, "after": 0, "before": 0})
	if as[[]M](w["items"])[0]["excerpt"] != "画面8" {
		t.Fatal(w)
	}
	edit := M{"op": "update", "id": a.m8, "ifMatch": rawOK(t, s, M{"op": "get", "id": a.m8})["ifMatch"]}
	for _, field := range []string{"duratonMs", "id", "format", "fields.durationMs", "version", "parent"} {
		edit["set"] = M{field: nil}
		rawFail(t, s, "UNKNOWN_FIELD", M{"op": "save", "preview": true, "ops": []M{edit}})
	}
	failQuery := s.Run(M{"op": "find", "collection": "shots", "where": M{"druationMs": 0}})
	e := as[M](failQuery["error"])
	if e["unit"] != "ms" || e["expected"] != "integer" || enc(e["suggestions"]) != enc([]string{"durationMs"}) {
		t.Fatal(failQuery)
	}
}

func TestStudioLanguageWorkCacheAndSavedCursor(t *testing.T) {
	s := project(t)
	a := seed(t, s, false)
	saved := rawOK(t, s, M{"op": "get", "id": a.m8})
	path := "creative/storyboard/" + a.board + ".json"
	raw, err := os.ReadFile(filepath.Join(s.dir, path))
	if err != nil {
		t.Fatal(err)
	}
	q := M{"op": "find", "collection": "shots", "parent": a.board, "at": "work", "select": []string{"durationMs"}, "limit": 1}
	first := rawOK(t, s, q)
	work := s.queries.reader
	if enc(rawOK(t, s, q)) != enc(first) || s.queries.reader != work {
		t.Fatal("unchanged work not reused")
	}
	var records []M
	decode(string(raw), &records)
	records[len(records)-1]["fields"].(M)["durationMs"] = 3900
	putFile(t, s, path, enc(records))
	q["cursor"] = first["next"]
	rawFail(t, s, "CURSOR_INVALID", q)
	if s.queries.reader == work || integer(rawOK(t, s, M{"op": "get", "id": a.m8, "at": "work"}), "durationMs") != 3900 {
		t.Fatal("external change hidden by cache")
	}
	after := rawOK(t, s, M{"op": "get", "id": a.m8})
	if after["ifMatch"] != nil || integer(after, "durationMs") != 3000 {
		t.Fatal(after)
	}
	rawFail(t, s, "FILE_CONFLICT", M{"op": "save", "preview": true, "ops": []M{{"op": "update", "id": a.m8, "ifMatch": saved["ifMatch"], "set": M{"durationMs": 3400}}}})
	putFile(t, s, path, string(raw))
	for _, space := range []string{"creative", "both"} {
		q := M{"op": "find", "collection": "shots", "parent": a.board, "workspace": space, "limit": 7, "select": []string{"durationMs"}}
		page := s.Run(q)
		if page["ok"] != true {
			t.Fatal(page)
		}
		q["cursor"] = page["data"].(M)["next"]
		old := read(t, s, a.m8)
		call(t, s, "submit", edit(t, s, a.m8, old.Version, "durationMs", integer(old.Fields, "durationMs")+100))
		rawFail(t, s, "CURSOR_INVALID", q)
		q["at"] = page["at"]
		end := as[[]M](rawOK(t, s, q)["items"])
		if len(end) != 1 || end[0]["id"] != a.m8 || enc(end[0]["durationMs"]) != enc(old.Fields["durationMs"]) {
			t.Fatal(end)
		}
	}
}

func TestStudioLanguageAssetFieldsAndPrivatePins(t *testing.T) {
	s := project(t)
	grant := claim(t, s, "agent/library")
	create := func(id string, value M) M { return M{"op": "create", "id": id, "set": M{"data": value}} }
	prop := "assets/prop/sword.json"
	schema := M{"type": "object", "additionalProperties": false, "properties": M{
		"id": M{"type": "string"}, "version": M{"type": "integer"}, "quantity": M{"type": "integer"}}}
	info := rawOK(t, s, M{"op": "save", "ops": []M{create("types/prop.json", schema)}, "session": grant, "requestId": "type"})
	if as[[]M](info["written"])[0]["ifMatch"] != nil {
		t.Fatal("immutable type returned an edit token")
	}
	before := rawOK(t, s, M{"op": "describe", "collection": "assets"})
	if as[M](as[M](before["fields"])["data.quantity"])["type"] != "integer" {
		t.Fatal(before)
	}
	rawFail(t, s, "UNKNOWN_FIELD", M{"op": "find", "at": 0, "collection": "assets", "where": M{"data.quantity": 1}})
	asset := create(prop, M{"id": "character-prop", "version": 73, "quantity": 3})
	asset["refs"] = []M{{"kind": "source", "target": personaNote}}
	note := M{"op": "create", "id": personaNote, "set": M{"text": "初始参考"}}
	rawOK(t, s, M{"op": "save", "ops": []M{asset, note}, "session": grant, "requestId": "create"})
	o := rawOK(t, s, M{"op": "get", "id": prop})
	if o["id"] != prop || integer(o, "version") != 1 || as[M](o["data"])["id"] != "character-prop" || integer(as[M](o["data"]), "version") != 73 {
		t.Fatal(o)
	}
	score := rawOK(t, s, M{"op": "aggregate", "collection": "assets", "where": M{"type": "prop"}, "metrics": M{"n": M{"sum": "data.quantity"}}})
	if integer(as[M](as[[]M](score["items"])[0]["metrics"]), "n") != 3 {
		t.Fatal(score)
	}
	b := M{"op": "basis", "from": prop, "to": personaNote, "kind": "source"}
	if as[M](rawOK(t, s, b)["data"])["text"] != "初始参考" {
		t.Fatal(b)
	}
	op := M{"op": "update", "id": prop, "ifMatch": o["ifMatch"], "refs": []M{}}
	req := M{"op": "save", "preview": true, "ops": []M{op}}
	noLeak := func(code string) {
		t.Helper()
		out := s.SavePublic(req, "")
		if out["ok"] != false || str(as[M](out["error"]), "code") != code || strings.Contains(enc(out), "workspace/") || strings.Contains(enc(out), "初始参考") {
			t.Fatal(out)
		}
	}
	noLeak("INVALID_REQUEST")
	delete(op, "refs")
	op["set"] = M{"data": M{"id": "prop", "version": 76, "quantity": 2}}
	if out := s.SavePublic(req, ""); out["ok"] != true || strings.Contains(enc(out), "workspace/") {
		t.Fatal(out)
	}
	orig := rawOK(t, s, M{"op": "get", "id": personaNote})
	rawOK(t, s, M{"op": "save", "session": grant, "requestId": "note", "ops": []M{{"op": "update", "id": personaNote, "ifMatch": orig["ifMatch"], "set": M{"text": "后来参考"}}}})
	noLeak("INPUT_CHANGED")
	if as[M](rawOK(t, s, b)["reference"])["status"] != "changed" {
		t.Fatal("expected changed pin")
	}
	b["at"] = 2
	if as[M](rawOK(t, s, b)["reference"])["status"] != "current" {
		t.Fatal("expected historical pin")
	}
	rawOK(t, s, M{"op": "unlock", "session": grant})
	rawOK(t, s, M{"op": "check"})
}

func TestStudioLanguageProtectionAndStrictOptions(t *testing.T) {
	s := project(t)
	a := seed(t, s, false)
	for _, q := range []M{
		{"op": "find", "collection": "shots", "actor": true},
		{"op": "find", "collection": "shots", "requestId": 1},
		{"op": "get", "id": a.m8, "at": nil},
		{"op": "context", "id": a.m8, "version": nil},
	} {
		rawFail(t, s, "INVALID_REQUEST", q)
	}
	for _, op := range []string{"find", "aggregate"} {
		rawFail(t, s, "INVALID_ARGUMENT", M{"op": op, "collection": "assets", "parent": a.board})
	}
	o := rawOK(t, s, M{"op": "get", "id": a.m8})
	item := M{"op": "update", "id": a.m8, "ifMatch": o["ifMatch"], "set": M{"durationMs": 3500}}
	grant := claim(t, s, "human/ui")
	req := M{"op": "save", "requestId": "human-change", "ops": []M{item}}
	if out := s.SavePublic(req, grant); out["ok"] != true {
		t.Fatal(out)
	}
	rawOK(t, s, M{"op": "unlock", "session": grant})
	now := rawOK(t, s, M{"op": "get", "id": a.m8})
	if now["protected"] != true {
		t.Fatal(now)
	}
	item["ifMatch"] = now["ifMatch"]
	item["set"] = M{"durationMs": 3600}
	grant = claim(t, s, "agent/other")
	req["requestId"], req["session"] = "catch-protected", grant
	rawFail(t, s, "PROTECTED", req)
	req["preview"] = true
	rawFail(t, s, "PROTECTED", req)
	if enc(rawOK(t, s, M{"op": "get", "id": a.m8})) != enc(now) {
		t.Fatal("changed protected object")
	}
	rawOK(t, s, M{"op": "unlock", "session": grant})
}

func TestStudioLanguageExactAssetNumbers(t *testing.T) {
	s := project(t)
	const prop = "assets/prop/sword.json"
	const old = 9007199254740993
	grant := claim(t, s, "agent/library")
	typeDef := M{"type": "object", "additionalProperties": false, "properties": M{"quantity": M{"type": "integer"}}}
	rawOK(t, s, M{"op": "save", "session": grant, "requestId": "assets", "ops": []M{
		{"op": "create", "id": "types/prop.json", "set": M{"data": typeDef}},
		{"op": "create", "id": prop, "set": M{"data": M{"quantity": old}}},
	}})
	get := M{"op": "get", "id": prop}
	o := rawOK(t, s, get)
	if integer(as[M](o["data"]), "quantity") != old {
		t.Fatal(o)
	}
	edit := M{"op": "update", "id": prop, "ifMatch": o["ifMatch"], "set": M{"data": M{"quantity": old + 2}}}
	rawOK(t, s, M{"op": "save", "session": grant, "requestId": "edit", "ops": []M{edit}})
	rawOK(t, s, M{"op": "unlock", "session": grant})
	st := Open(s.dir)
	defer st.Close()
	for at, want := range map[int]int{1: old, 2: old + 2} {
		get["at"] = at
		got := rawOK(t, st, get)
		if integer(as[M](got["data"]), "quantity") != want {
			t.Fatal(got)
		}
		agg := rawOK(t, st, M{"op": "aggregate", "at": at, "collection": "assets", "where": M{"data.quantity": want}, "metrics": M{"sum": M{"sum": "data.quantity"}}})
		if integer(as[M](as[[]M](agg["items"])[0]["metrics"]), "sum") != want {
			t.Fatal(agg)
		}
	}
	rawOK(t, st, M{"op": "check"})
}
