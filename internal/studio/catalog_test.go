package studio

import (
	"strings"
	"testing"

	js "github.com/santhosh-tekuri/jsonschema/v6"
)

func TestCatalogSnapshotsAndOrder(t *testing.T) {
	s := project(t)
	a := seed(t, s, true)
	seedAssets(t, s)
	page := call(t, s, "list", M{"target": a.board, "limit": 1})
	next := call(t, s, "list", M{"target": a.board, "limit": 1, "offset": page["nextOffset"]})
	if items := as[[]M](next["items"]); len(items) != 1 || items[0]["id"] != a.m2 || integer(items[0], "position") != 2 || str(items[0], "excerpt") == "" {
		t.Fatal(page, next)
	}
	raw := call(t, s, "catalog", nil)
	if len(as[[]M](raw["items"])) != 6 || strings.Contains(enc(raw), "workspace/") || strings.Contains(enc(raw), "types/") {
		t.Fatal(raw)
	}
	board := read(t, s, a.board)
	ids := board.Children
	first := call(t, s, "catalog", M{"parent": a.board, "limit": 1})
	at := integer(first, "at")
	if len(as[[]M](first["items"])) != 1 || integer(first, "nextOffset") != 1 {
		t.Fatal(first)
	}
	call(t, s, "submit", M{"mode": "edit", "edits": []M{
		{"target": a.board, "base": 1, "baseHash": revisionHash(t, s, a.board, 1), "order": append([]string{a.m8}, ids[:len(ids)-1]...)},
		{"target": a.m2, "base": 1, "baseHash": revisionHash(t, s, a.m2, 1), "set": M{"action": "新的画面"}},
	}})
	old := call(t, s, "catalog", M{"parent": a.board, "at": at, "offset": first["nextOffset"], "limit": 1})
	row := as[[]M](old["items"])[0]
	if row["id"] != a.m2 || integer(row, "position") != 2 || integer(row, "version") != 1 || enc(row["data"]) != enc(readAtObject(t, s, a.m2, at).Fields) {
		t.Fatal(row)
	}
	now := as[[]M](call(t, s, "catalog", M{"parent": a.board})["items"])
	if len(now) != 8 || now[0]["id"] != a.m8 || now[2]["id"] != a.m2 || as[M](now[2]["data"])["action"] != "新的画面" {
		t.Fatal(now)
	}
	view := call(t, s, "catalog", M{"target": a.m2, "version": 1})
	if integer(view, "at") != 3 || integer(as[[]M](view["items"])[0], "version") != 1 {
		t.Fatal(view)
	}
	oldRoots := call(t, s, "catalog", M{"at": 1})
	if len(as[[]M](oldRoots["items"])) != 1 || as[[]M](oldRoots["items"])[0]["kind"] != "novel" {
		t.Fatal(oldRoots)
	}
	if enc(call(t, s, "catalog", M{"at": 0})["items"]) != "[]" {
		t.Fatal("future data at zero")
	}
	p := call(t, s, "catalog", M{"type": "prop"})
	prop := as[[]M](p["items"])[0]
	if prop["type"] != "prop" || prop["kind"] != "asset" || integer(as[M](prop["data"]), "quantity") != 1 || len(as[[]M](prop["refs"])) != 2 {
		t.Fatal(p)
	}
	if len(as[[]M](call(t, s, "catalog", M{"kind": "shot"})["items"])) != 8 {
		t.Fatal("kind should include descendants")
	}
	batch := call(t, s, "history", M{"target": a.board, "after": at, "scope": "tree"})
	if len(as[[]M](batch["items"])) != 2 {
		t.Fatal(batch)
	}
}

func readAtObject(t *testing.T, s *Store, id string, at int) *Object {
	t.Helper()
	return as[*Object](call(t, s, "read", M{"target": id, "at": at})["object"])
}

func TestHistoryDistinguishesDescendantRevisions(t *testing.T) {
	s := project(t)
	a := seed(t, s, true)
	ep := read(t, s, a.ep)
	historical := call(t, s, "catalog", M{"parent": a.board})
	at := integer(historical, "at")
	call(t, s, "submit", edit(t, s, a.b9, 1, "text", "确认改动"))
	now := call(t, s, "catalog", M{"parent": a.board})
	// The board's basis is an episode, whose own version did not advance.
	if read(t, s, a.ep).Version != ep.Version {
		t.Fatal("edited the wrong level")
	}
	seen := false
	for _, shot := range as[[]M](now["items"]) {
		for _, link := range as[[]M](shot["refs"]) {
			if link["target"] == a.b9 && integer(link, "version") == 1 && integer(link, "observedVersion") == 2 {
				seen = true
			}
		}
	}
	if !seen || enc(historical) != enc(call(t, s, "catalog", M{"parent": a.board, "at": at})) {
		t.Fatal("wrong link at query time", now)
	}
	for _, id := range []string{a.ep, ep.Root, ep.Children[0]} {
		if enc(call(t, s, "history", M{"target": id, "after": at})["items"]) != "[]" {
			t.Fatal("synthetic parent version")
		}
		h := call(t, s, "history", M{"target": id, "scope": "tree", "after": at})
		rows := as[[]M](h["items"])
		if len(rows) != 1 || rows[0]["id"] != a.b9 || integer(rows[0], "version") != 2 || rows[0]["action"] != "edit" {
			t.Fatal(h)
		}
	}
	page := call(t, s, "history", M{"target": a.b9, "limit": 1})
	call(t, s, "submit", edit(t, s, a.b9, 2, "text", "第三版"))
	second := call(t, s, "history", M{"target": a.b9, "at": page["at"], "offset": page["nextOffset"], "limit": 1})
	if integer(as[[]M](second["items"])[0], "version") != 1 || second["nextOffset"] != nil {
		t.Fatal(second)
	}
	past := call(t, s, "history", M{"target": a.ep, "scope": "tree", "at": at})
	if len(as[[]M](past["items"])) != 12 {
		t.Fatal(past)
	}
}

func TestCatalogVisibilityAndErrors(t *testing.T) {
	s := project(t)
	seedAssets(t, s)
	private := "workspace/notes/opening.md"
	bad(t, s, "NOT_FOUND", "catalog", M{"parent": private})
	bad(t, s, "NOT_FOUND", "catalog", M{"target": private})
	bad(t, s, "NOT_FOUND", "history", M{"target": private})
	h := call(t, s, "history", M{"target": private, "workspace": "both"})
	if len(as[[]M](h["items"])) != 1 {
		t.Fatal(h)
	}
	for _, row := range []M{{"version": 1}, {"parent": "x", "target": "y"}, {"target": "x", "at": 1, "version": 1}, {"offset": -1}, {"workspace": "both"}, {"limit": 1001}, {"type": "*"}} {
		bad(t, s, "INVALID_REQUEST", "catalog", row)
	}
	bad(t, s, "INVALID_REQUEST", "history", M{"target": "x", "scope": "all"})
	bad(t, s, "INVALID_REQUEST", "history", M{"target": "x", "after": 2})
	bad(t, s, "NOT_FOUND", "catalog", M{"target": "assets/prop/mallet.json", "version": 2})
	bad(t, s, "NOT_FOUND", "history", M{"target": "assets/prop/mallet.json", "at": 0})
	putFile(t, s, "assets/prop/mallet.json", "not valid")
	if len(as[[]M](call(t, s, "catalog", M{"type": "prop"})["items"])) != 1 {
		t.Fatal("pending files must not replace committed data")
	}
}
func TestReadContractSchemas(t *testing.T) {
	s := project(t)
	a := seed(t, s, true)
	seedAssets(t, s)
	for op, samples := range map[string][]M{
		"catalog": {nil, {"parent": a.board, "limit": 2}, {"type": "prop"}, {"at": 0}},
		"history": {{"target": a.board, "scope": "tree", "limit": 2}, {"target": a.ep}},
	} {
		c := js.NewCompiler()
		uri := "https://local.invalid/" + op + ".json"
		if err := c.AddResource(uri, call(t, s, "schema", M{"format": op + "/1"})); err != nil {
			t.Fatal(err)
		}
		schema, err := c.Compile(uri)
		if err != nil {
			t.Fatal(err)
		}
		for _, q := range samples {
			page := call(t, s, op, q)
			if err := schema.Validate(page); err != nil {
				t.Fatal(err)
			}
			delete(page, "at")
			if err := schema.Validate(page); err == nil {
				t.Fatal("snapshot field should be required")
			}
		}
	}
}
