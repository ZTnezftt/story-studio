package studio

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const personaNote = "workspace/persona/du.md"
const secretNote = "workspace/persona/secret.md"
const heroAsset = "assets/character/hero.json"

func seedNoteRefs(t *testing.T, s *Store) {
	t.Helper()
	seedAssets(t, s)
	call(t, s, "submit", M{"mode": "edit", "edits": []M{
		{"target": personaNote, "base": 0, "set": M{"text": "# 杜十娘人设\n\n外柔内刚，记账极清。\n"}},
		{"target": secretNote, "base": 0, "set": M{"text": "# 未引用笔记\n\n不应公开。\n"}},
	}})
	note := read(t, s, personaNote)
	call(t, s, "submit", M{"mode": "edit", "edits": []M{
		{"target": heroAsset, "base": 0,
			"set":  M{"data": M{"name": "杜十娘", "age": "十九", "traits": []string{"外柔内刚"}}},
			"refs": []M{{"kind": "persona", "target": personaNote, "hash": note.Hash()}}},
	}})
}

func TestCreativeRefsWorkspaceNote(t *testing.T) {
	s := project(t)
	seedNoteRefs(t, s)

	asset := read(t, s, heroAsset)
	if len(asset.Refs) != 1 || asset.Refs[0].Target != personaNote || asset.Refs[0].Version != 1 {
		t.Fatal(asset.Refs)
	}
	// Read surfaces the cited note at its pinned version.
	out := call(t, s, "read", M{"target": heroAsset})
	rows := as[[]M](out["referencedNotes"])
	if len(rows) != 1 || !strings.Contains(str(rows[0], "text"), "记账极清") || rows[0]["stale"] != false {
		t.Fatal(out)
	}
	// Catalog (public) shows the explicit reference with its hash pin.
	cat := call(t, s, "catalog", M{"target": heroAsset})
	refs := as[[]M](as[[]M](cat["items"])[0]["refs"])
	if len(refs) != 1 || str(refs[0], "target") != personaNote || str(refs[0], "hash") == "" {
		t.Fatal(cat)
	}
	// Graph (default/public scope) reaches the cited note, marked current.
	graph := call(t, s, "graph", M{"target": heroAsset, "direction": "outgoing", "depth": 1})
	items := as[[]M](graph["items"])
	if len(items) != 1 || str(items[0], "id") != personaNote || str(items[0], "status") != "current" {
		t.Fatal(graph)
	}
	// The cited note is visible through public live/find; the unreferenced
	// note is not.
	live := call(t, s, "live", M{"target": personaNote})
	if !strings.Contains(enc(live), "记账极清") {
		t.Fatal(live)
	}
	bad(t, s, "NOT_FOUND", "live", M{"target": secretNote})
	found := call(t, s, "find", M{"query": M{"collection": "notes"}})
	if integer(found, "total") != 1 || !strings.Contains(enc(found), personaNote) || strings.Contains(enc(found), "secret") {
		t.Fatal(found)
	}
	// Evidence for the pinned note is readable in public scope.
	ev := call(t, s, "evidence", M{"target": heroAsset, "source": personaNote})
	if !strings.Contains(enc(ev), "记账极清") {
		t.Fatal(ev)
	}
	// Reverse refs from the note show the citing asset.
	users := as[[]M](call(t, s, "refs", M{"target": personaNote})["users"])
	if len(users) != 1 || str(users[0], "id") != heroAsset {
		t.Fatal(users)
	}
	// Workspace JSON notes and other internal objects stay private.
	call(t, s, "submit", M{"mode": "edit", "edits": []M{
		{"target": "workspace/persona/data.json", "base": 0, "set": M{"text": "{}"}},
	}})
	bad(t, s, "INVALID_REFERENCE", "submit", M{"mode": "edit", "edits": []M{
		{"target": heroAsset, "base": 1, "refs": []M{{"kind": "persona", "target": "workspace/persona/data.json"}}},
	}})
	// Wrong hash pin is rejected as changed input.
	bad(t, s, "INPUT_CHANGED", "submit", M{"mode": "edit", "edits": []M{
		{"target": heroAsset, "base": 1, "refs": []M{{"kind": "persona", "target": personaNote, "hash": strings.Repeat("0", 64)}}},
	}})
	call(t, s, "check", nil)
}

func TestNoteChangeImpactsCitingObject(t *testing.T) {
	s := project(t)
	seedNoteRefs(t, s)
	before := integer(call(t, s, "status", nil), "changedReferences")

	// External edit to the cited note: status/impact/graph show the impact
	// before sync, like a changed basis.
	raw, err := os.ReadFile(filepath.Join(s.dir, personaNote))
	if err != nil {
		t.Fatal(err)
	}
	putFile(t, s, personaNote, strings.Replace(string(raw), "记账极清", "记账极清，绝不赊账", 1))
	status := call(t, s, "status", nil)
	if integer(status, "changedReferences") != before+1 || len(as[[]M](status["files"])) != 1 {
		t.Fatal(status)
	}
	impact := call(t, s, "impact", M{"collection": "assets"})
	if integer(impact, "total") != 1 || !strings.Contains(enc(impact), heroAsset) {
		t.Fatal(impact)
	}
	graph := call(t, s, "graph", M{"target": heroAsset, "direction": "outgoing", "depth": 1})
	if str(as[[]M](graph["items"])[0], "status") != "changed" {
		t.Fatal(graph)
	}
	// Editing the citing object without repinning is INPUT_CHANGED.
	bad(t, s, "INPUT_CHANGED", "submit", edit(heroAsset, 1, "data",
		M{"name": "杜十娘", "age": "十九", "traits": []string{"刚烈"}}))

	// Sync the note, then the pin is stale until explicitly repinned.
	call(t, s, "sync", M{"actor": "human/files", "confirm": true})
	if read(t, s, personaNote).Version != 2 {
		t.Fatal("note sync")
	}
	bad(t, s, "INPUT_CHANGED", "submit", edit(heroAsset, 1, "data",
		M{"name": "杜十娘", "age": "十九", "traits": []string{"刚烈"}}))
	// Export still carries the pinned v1 text and warns.
	out := call(t, s, "export", M{"target": heroAsset})
	if !strings.Contains(str(out, "content"), "记账极清") || strings.Contains(str(out, "content"), "绝不赊账") ||
		len(as[[]string](out["warnings"])) != 1 {
		t.Fatal(out)
	}
	// Repin to v2; impact clears and export carries the new text.
	call(t, s, "submit", M{"mode": "edit", "edits": []M{
		{"target": heroAsset, "base": 1, "set": M{"data": M{"name": "杜十娘", "age": "十九", "traits": []string{"刚烈"}}},
			"refs": []M{{"kind": "persona", "target": personaNote}}},
	}})
	if integer(call(t, s, "status", nil), "changedReferences") != before {
		t.Fatal("impact did not clear")
	}
	out = call(t, s, "export", M{"target": heroAsset})
	if !strings.Contains(str(out, "content"), "绝不赊账") || out["warnings"] != nil {
		t.Fatal(out)
	}
	call(t, s, "check", nil)
}

func TestNoteRefInSameBatchAndOnBasisRoot(t *testing.T) {
	s := project(t)
	seedAssets(t, s)
	// Note and citing asset created in one batch.
	call(t, s, "submit", M{"mode": "edit", "edits": []M{
		{"target": heroAsset, "base": 0,
			"set":  M{"data": M{"name": "杜十娘", "age": "十九", "traits": []string{"外柔内刚"}}},
			"refs": []M{{"kind": "persona", "target": personaNote}}},
		{"target": personaNote, "base": 0, "set": M{"text": "# 人设\n"}},
	}})
	if len(read(t, s, heroAsset).Refs) != 1 {
		t.Fatal("batch note ref")
	}

	// A screenplay root (basis-bound) may add note refs; basis is preserved.
	a := seed(t, s, true)
	script := read(t, s, a.ep).Parent
	root := read(t, s, script)
	call(t, s, "submit", M{"mode": "edit", "edits": []M{
		{"target": script, "base": root.Version,
			"refs": []M{{"kind": "persona", "target": personaNote}}},
	}})
	root = read(t, s, script)
	kinds := map[string]bool{}
	for _, l := range root.Refs {
		kinds[l.Kind] = true
	}
	if !kinds["basis"] || !kinds["persona"] || root.Basis == nil {
		t.Fatal(root.Refs)
	}
	// Non-note refs on a basis root are still rejected.
	bad(t, s, "INVALID_REFERENCE", "submit", M{"mode": "edit", "edits": []M{
		{"target": script, "base": root.Version,
			"refs": []M{{"kind": "see", "target": heroAsset}}},
	}})
	// Delivery ZIP includes the cited note, never the unreferenced one.
	call(t, s, "submit", M{"mode": "edit", "edits": []M{
		{"target": secretNote, "base": 0, "set": M{"text": "# 私密\n"}},
	}})
	preview := call(t, s, "export", M{"preview": true})
	files := strings.Join(as[[]string](preview["files"]), ",")
	if !strings.Contains(files, "引用笔记-persona-du.md") || strings.Contains(files, "secret") {
		t.Fatal(preview)
	}
	call(t, s, "check", nil)
}

func TestLegacyConfigMigratesOnFirstWrite(t *testing.T) {
	s := project(t)
	seedAssets(t, s)
	// Simulate a pre-feature project on disk.
	putFile(t, s, "docdb.json", string(pretty(legacyConfig())))
	s.Close()
	s = Open(s.dir)
	t.Cleanup(s.Close)
	// Reads work and do not migrate.
	call(t, s, "status", nil)
	raw, _ := os.ReadFile(filepath.Join(s.dir, "docdb.json"))
	if strings.Contains(string(raw), "exposeOnRef") {
		t.Fatal("read migrated config")
	}
	// First real write migrates, and note refs work in that same write.
	call(t, s, "submit", M{"mode": "edit", "edits": []M{
		{"target": personaNote, "base": 0, "set": M{"text": "# 人设\n"}},
		{"target": heroAsset, "base": 0,
			"set":  M{"data": M{"name": "杜十娘", "age": "十九", "traits": []string{"外柔内刚"}}},
			"refs": []M{{"kind": "persona", "target": personaNote}}},
	}})
	raw, _ = os.ReadFile(filepath.Join(s.dir, "docdb.json"))
	if !strings.Contains(string(raw), "exposeOnRef") {
		t.Fatal("write did not migrate config")
	}
	graph := call(t, s, "graph", M{"target": heroAsset, "direction": "outgoing"})
	if len(as[[]M](graph["items"])) != 1 {
		t.Fatal(graph)
	}
	call(t, s, "check", nil)
}
