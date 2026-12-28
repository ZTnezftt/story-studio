package studio

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReviewFailedMigration(t *testing.T) {
	s := project(t)
	seedAssets(t, s)
	orig := string(pretty(legacyConfig()))
	putFile(t, s, "docdb.json", orig)
	putFile(t, s, "docdb.json.migrate", "keep")
	out := exercise(s, request("submit", M{"mode": "invalid"}))
	raw, _ := os.ReadFile(filepath.Join(s.dir, "docdb.json"))
	tmp, _ := os.ReadFile(filepath.Join(s.dir, "docdb.json.migrate"))
	if str(as[M](out["error"]), "code") != "INVALID_REQUEST" {
		t.Fatal(out)
	}
	if string(raw) != orig || string(tmp) != "keep" {
		t.Fatalf("config changed=%v, preexisting migrate file preserved=%v", string(raw) != orig, string(tmp) == "keep")
	}
}
func TestReviewBasis(t *testing.T) {
	s := project(t)
	seedNoteRefs(t, s)
	bad(t, s, "INVALID_REFERENCE", "submit", M{"mode": "create", "title": "Novel", "novelText": "p1", "noteRefs": []M{{"kind": "basis", "target": personaNote}}})
	a := seed(t, s, true)
	id := read(t, s, a.ep).Parent
	root := read(t, s, id)
	update := func(kind string) M {
		return M{"mode": "edit", "edits": []M{{"target": id, "base": root.Version, "refs": []M{{"kind": kind, "target": personaNote}}}}}
	}
	bad(t, s, "INVALID_REFERENCE", "submit", update("basis"))
	call(t, s, "submit", update("persona"))
	result := read(t, s, id)
	if len(result.Refs) != 2 || result.Refs[0] != root.Refs[0] || result.Refs[0].Target != root.Basis.Target || result.Refs[1].Target != personaNote {
		t.Fatal(result.Refs)
	}
}
func TestReviewStaleBatch(t *testing.T) {
	s := project(t)
	seedNoteRefs(t, s)
	call(t, s, "submit", edit(personaNote, 1, "text", "second"))
	out := exercise(s, request("submit", M{"mode": "edit", "edits": []M{{"target": personaNote, "base": 2, "set": M{"text": "third"}}, {"target": heroAsset, "base": 1, "set": M{"data": M{"name": "杜十娘", "age": "十九", "traits": []string{"刚烈"}}}}}}))
	if out["ok"] == true {
		t.Fatalf("stale edit accepted; note now v%d, asset pins %v", read(t, s, personaNote).Version, read(t, s, heroAsset).Refs)
	}
	if str(as[M](out["error"]), "code") != "INPUT_CHANGED" || read(t, s, personaNote).Version != 2 {
		t.Fatal(out)
	}
}
func TestReviewPendingRef(t *testing.T) {
	s := project(t)
	seedNoteRefs(t, s)
	raw, _ := os.ReadFile(filepath.Join(s.dir, heroAsset))
	putFile(t, s, heroAsset, strings.ReplaceAll(string(raw), personaNote, secretNote))
	bad(t, s, "NOT_FOUND", "live", M{"target": secretNote})
	// Even a valid, existing digest for the private target is not publication.
	var doc M
	decode(string(raw), &doc)
	edge := doc["refs"].([]any)[0].(M)
	digest := str(edge, "basis")
	entries, err := os.ReadDir(filepath.Join(s.dir, ".docdb/snapshots"))
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(s.dir, ".docdb/snapshots", e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		var snap M
		decode(string(data), &snap)
		if str(snap, "target") == secretNote {
			found = true
			putFile(t, s, heroAsset, strings.NewReplacer(personaNote, secretNote, digest, strings.TrimSuffix(e.Name(), ".json")).Replace(string(raw)))
			break
		}
	}
	if !found {
		t.Fatal("no secret snapshot")
	}
	for _, v := range []string{"", "work"} {
		bad(t, s, "NOT_FOUND", "live", M{"target": secretNote, "version": v})
		bad(t, s, "NOT_FOUND", "evidence", M{"target": heroAsset, "source": secretNote, "version": v})
		for _, op := range []string{"find", "graph"} {
			out := call(t, s, op, M{"target": heroAsset, "direction": "outgoing", "version": v, "query": M{"collection": "notes"}})
			if strings.Contains(enc(out), secretNote) {
				t.Fatal(out)
			}
		}
	}
}
