package studio

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRecordBatchRollback(t *testing.T) {
	s := project(t)
	novel := call(t, s, "import", M{"product": fixture(t, "novel")})
	b := call(t, s, "checkout", M{"target": novel["id"]})["basis"]
	const path = "workspace/adapt/first.md"
	note := M{"path": path, "text": "private", "sources": []string{"p5"}, "outputs": []string{"b9"}}
	batch := func(m ...M) M {
		return M{"product": fixture(t, "screenplay"), "basis": b, "sourceBasis": b, "records": m}
	}
	for _, tc := range []struct {
		code   string
		record M
	}{
		{"INVALID_REQUEST", M{"path": "comments/info.md", "text": "not internal"}},
		{"INVALID_REQUEST", M{"path": "workspace/../bad.md", "text": "outside"}},
		{"INVALID_REQUEST", M{"path": "workspace/temp.md", "text": "x", "other": "y"}},
		{"INVALID_REFERENCE", M{"path": "workspace/temp.md", "text": "x", "outputs": []string{"unknown"}}},
		{"INVALID_REFERENCE", M{"path": "workspace/temp.md", "text": "x", "sources": []string{"unknown"}}},
		{"VERSION_CONFLICT", note},
	} {
		bad(t, s, tc.code, "submit", batch(note, tc.record))
	}
	mismatched := batch(note)
	changed := as[M](b)
	changed["snapshot"] = "different"
	mismatched["sourceBasis"] = changed
	bad(t, s, "INPUT_CHANGED", "submit", mismatched)
	bad(t, s, "INVALID_REQUEST", "submit", M{"mode": "edit", "records": []M{note}})
	call(t, s, "preview", batch(note))
	bad(t, s, "NOT_FOUND", "read", M{"target": path})
	if _, err := os.Stat(filepath.Join(s.dir, path)); !os.IsNotExist(err) {
		t.Fatal("failed batch or preview published a file")
	}
	if len(as[[]M](call(t, s, "overview", M{"workspace": "both"})["items"])) != 1 {
		t.Fatal("orphaned objects")
	}
	out := call(t, s, "submit", batch(note))
	n := read(t, s, path)
	if n.Version != 1 || len(n.Refs) != 4 || n.Commit != read(t, s, str(out, "id")).Commit {
		t.Fatal(n)
	}
	bad(t, s, "VERSION_CONFLICT", "submit", batch(note))
	if len(as[[]M](call(t, s, "overview", M{"workspace": "both"})["items"])) != 3 {
		t.Fatal("duplicate script")
	}
}

func TestCandidateDependentNote(t *testing.T) {
	s := project(t)
	const earlier = "workspace/prior.md"
	const path = "workspace/board.md"
	call(t, s, "submit", edit(t, s, earlier, 0, "text", "old"))
	n := read(t, s, earlier)
	prior := M{"target": earlier, "version": n.Version, "hash": n.Hash()}
	note := M{"path": path, "text": "private choice", "uses": []M{prior}}
	candidate := M{"mode": "candidate", "product": fixture(t, "screenplay"), "records": []M{note}}
	c := call(t, s, "submit", candidate)["candidate"]
	bad(t, s, "NOT_FOUND", "read", M{"target": path})
	if strings.Contains(enc(call(t, s, "proposal", M{"target": c})), path) ||
		!strings.Contains(enc(call(t, s, "proposal", M{"target": c, "workspace": "both"})), "private choice") {
		t.Fatal("proposal disclosure")
	}
	call(t, s, "submit", edit(t, s, earlier, 1, "text", "new"))
	public := call(t, s, "proposal", M{"target": c})
	if public["stale"] != true || strings.Contains(enc(public), "workspace/") || enc(public["conflicts"]) != enc([]M{{"internal": true}}) {
		t.Fatal("unexpected public conflict", public["conflicts"])
	}
	both := call(t, s, "proposal", M{"target": c, "workspace": "both"})
	if !strings.Contains(enc(both["conflicts"]), earlier) {
		t.Fatal("missing dependency in manager review", both["conflicts"])
	}
	bad(t, s, "INPUT_CHANGED", "adopt", M{"candidate": c, "confirm": true})
	bad(t, s, "NOT_FOUND", "read", M{"target": path})
	if state := call(t, s, "proposal", M{"target": c})["state"]; state != "open" {
		t.Fatal(state)
	}
	call(t, s, "reject", M{"candidate": c})
	prior["version"] = 2
	bad(t, s, "INPUT_CHANGED", "submit", M{"product": fixture(t, "screenplay"), "records": []M{note}})
	prior["hash"] = read(t, s, earlier).Hash()
	call(t, s, "submit", M{"product": fixture(t, "screenplay"), "records": []M{note}})
	if !strings.Contains(enc(read(t, s, path).Refs), earlier) {
		t.Fatal("missing uses")
	}
}

func TestRecordPendingDiskEdit(t *testing.T) {
	s := project(t)
	const path = "workspace/pending.md"
	f := filepath.Join(s.dir, path)
	if err := os.MkdirAll(filepath.Dir(f), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f, []byte("manual"), 0644); err != nil {
		t.Fatal(err)
	}
	bad(t, s, "FILE_CONFLICT", "submit", M{"product": fixture(t, "screenplay"),
		"records": []M{{"path": path, "text": "different"}}})
	if b, err := os.ReadFile(f); err != nil || string(b) != "manual" {
		t.Fatal("lost disk edit", err)
	}
	if len(as[[]M](call(t, s, "overview", M{"workspace": "both"})["items"])) != 0 {
		t.Fatal("published an incomplete batch")
	}
}

func TestRecordCannotUseExternallyEditedDraft(t *testing.T) {
	s := project(t)
	const id = "workspace/drafts/剧本/01.json"
	call(t, s, "submit", edit(t, s, id, 0, "text", `{"title":"original"}`))
	draft := read(t, s, id)
	pkg := M{"product": fixture(t, "screenplay"), "records": []M{{
		"path": "workspace/assembled.md", "text": "read draft",
		"uses": []M{{"target": id, "version": draft.Version, "hash": draft.Hash()}},
	}}}
	call(t, s, "preview", pkg)
	file := filepath.Join(s.dir, id)
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	changed := strings.Replace(string(raw), "original", "manual", 1)
	if changed == string(raw) {
		t.Fatal("missing draft text")
	}
	if err := os.WriteFile(file, []byte(changed), 0644); err != nil {
		t.Fatal(err)
	}
	bad(t, s, "INPUT_CHANGED", "submit", pkg)
	bad(t, s, "NOT_FOUND", "read", M{"target": "workspace/assembled.md"})
}

func TestEditChecksReadDependenciesAgainAtSubmit(t *testing.T) {
	s := project(t)
	const plan, out = "workspace/plan.md", "workspace/out.md"
	call(t, s, "submit", edit(t, s, plan, 0, "text", "first"))
	req := func(pin M) M {
		r := edit(t, s, out, 0, "text", "draft")
		r["requires"] = []M{pin}
		return r
	}
	pin := M{"target": plan, "version": 1, "hash": read(t, s, plan).Hash()}
	call(t, s, "preview", req(pin))
	call(t, s, "submit", edit(t, s, plan, 1, "text", "new"))
	bad(t, s, "INPUT_CHANGED", "submit", req(pin))
	pin["version"] = 2
	bad(t, s, "INPUT_CHANGED", "preview", req(pin))
	pin["hash"] = read(t, s, plan).Hash()
	candidate := req(pin)
	candidate["mode"] = "candidate"
	bad(t, s, "INVALID_REQUEST", "submit", candidate)
	file := filepath.Join(s.dir, plan)
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	call(t, s, "preview", req(pin))
	if err := os.WriteFile(file, append(raw, '\n'), 0644); err != nil {
		t.Fatal(err)
	}
	bad(t, s, "INPUT_CHANGED", "submit", req(pin))
	bad(t, s, "NOT_FOUND", "read", M{"target": out})
	if err := os.WriteFile(file, raw, 0644); err != nil {
		t.Fatal(err)
	}
	call(t, s, "submit", req(pin))
	if len(read(t, s, out).Refs) != 0 {
		t.Fatal("read preconditions turned into published references")
	}
}
