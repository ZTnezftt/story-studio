package studio

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func rawPath(t *testing.T, s *Store, id string) (string, []byte) {
	t.Helper()
	p := str(rawOK(t, s, M{"op": "live", "workspace": "both", "target": id}), "path")
	b, e := os.ReadFile(filepath.Join(s.dir, p))
	if e != nil {
		t.Fatal(e)
	}
	return p, b
}

func TestFormatOnlySyncDoesNotInvalidateEvidence(t *testing.T) {
	s := project(t)
	a := seed(t, s, true)
	seedAssets(t, s)
	ids := []string{a.ep, "assets/prop/mallet.json"}
	want := map[string]string{}
	for _, id := range ids {
		path, b := rawPath(t, s, id)
		var value any
		decode(string(b), &value)
		compact := "\n" + enc(value) + "\n\n"
		want[path] = compact
		putFile(t, s, path, compact)
	}
	preview := call(t, s, "sync", nil)
	if integer(preview, "changes") != 2 || len(as[[]string](as[M](preview["plan"])["formatOnly"])) != 2 {
		t.Fatal(preview)
	}
	call(t, s, "sync", M{"previewId": preview["previewId"], "confirm": true})
	for _, id := range ids {
		path, b := rawPath(t, s, id)
		if read(t, s, id).Version != 1 || want[path] != string(b) {
			t.Fatal("format-only sync rewrote content", id)
		}
	}
	brief := call(t, s, "brief", nil)
	if integer(brief, "through") != 5 || len(as[[]M](brief["pendingFiles"])) != 0 || integer(brief, "changedReferences") != 0 {
		t.Fatal(brief)
	}
	call(t, s, "check", nil)
	call(t, s, "review", nil)
}

func TestAgentSyncProtectsExternalWork(t *testing.T) {
	s := project(t)
	a := seed(t, s, true)
	path, b := rawPath(t, s, a.ep)
	var rows []M
	decode(string(b), &rows)
	for _, o := range rows {
		if str(o, "id") == a.b9 {
			o["fields"].(M)["text"] = "人手改了这句话"
		}
	}
	putFile(t, s, path, enc(rows))
	if integer(call(t, s, "impact", M{"collection": "shots"}), "total") != 1 {
		t.Fatal("missing shot")
	}
	syncExternal(t, s, M{})
	o := read(t, s, a.b9)
	if !o.Protected || o.Version != 2 || str(o.Fields, "text") != "人手改了这句话" {
		t.Fatal(o)
	}
	bad(t, s, "PROTECTED", "submit", edit(t, s, a.b9, 2, "text", "不能直接覆盖"))
	call(t, s, "submit", withActor(edit(t, s, a.b9, 2, "text", "人再次确认")))
	if !read(t, s, a.b9).Protected {
		t.Fatal("editor protection lost")
	}
}

func TestSyncProtectedFileOffersSeparatePreview(t *testing.T) {
	s := project(t)
	a := seed(t, s, false)
	call(t, s, "submit", withActor(edit(t, s, a.b9, 1, "text", "保留原话")))
	path, raw := rawPath(t, s, a.ep)
	var rows []M
	decode(string(raw), &rows)
	for _, row := range rows {
		if row["id"] == a.b9 || row["id"] == a.b8 {
			row["fields"].(M)["text"] = "待审"
		}
	}
	putFile(t, s, path, enc(rows))
	const note = "workspace/独立记录.md"
	putFile(t, s, note, "一条独立记录")
	out := s.Run(M{"op": "sync"})
	err := as[M](out["error"])
	detail := as[M](err["details"])
	if err["code"] != "PROTECTED" || detail["path"] != path || detail["id"] != a.b9 ||
		enc(detail["otherPaths"]) != enc([]string{note}) || integer(detail, "protectedPathCount") != 1 {
		t.Fatal(err)
	}
	rawFail(t, s, "PROTECTED", M{"op": "sync", "paths": []string{path}})
	saved := syncExternal(t, s, M{"paths": []string{note}})
	if as[M](saved["summary"])["status"] != "notesOnly" || read(t, s, note).Version != 1 ||
		read(t, s, a.b9).Fields["text"] != "保留原话" || read(t, s, a.b8).Version != 1 {
		t.Fatal(saved)
	}
}

func TestMalformedWorktreeKeepsAcceptedViewAndBlocksSnapshot(t *testing.T) {
	s := project(t)
	a := seed(t, s, true)
	path, b := rawPath(t, s, a.ep)
	old := read(t, s, a.b9)
	putFile(t, s, path, "[{")
	if enc(read(t, s, a.b9)) != enc(old) {
		t.Fatal("broken file leaked into accepted view")
	}
	brief := call(t, s, "brief", nil)
	if integer(brief, "diagnosticCount") == 0 || len(as[[]M](brief["pendingFiles"])) != 1 {
		t.Fatal(brief)
	}
	if call(t, s, "impact", M{"workspace": "both"})["incomplete"] != true {
		t.Fatal("partial graph not marked")
	}
	bad(t, s, "INVALID_FORMAT", "sync", nil)
	bad(t, s, "FILE_CONFLICT", "review", nil)
	bad(t, s, "BACKUP_INCOMPLETE", "backup", M{"destination": filepath.Join(t.TempDir(), "temp")})
	putFile(t, s, path, string(b))
	call(t, s, "check", nil)
}

func TestArchiveRollbackAndEvidenceTamperAreNotSilent(t *testing.T) {
	s := project(t)
	initial, e := os.ReadFile(filepath.Join(s.dir, pointer))
	if e != nil {
		t.Fatal(e)
	}
	a := seed(t, s, true)
	current, e := os.ReadFile(filepath.Join(s.dir, pointer))
	if e != nil {
		t.Fatal(e)
	}
	putFile(t, s, pointer, string(initial))
	bad(t, s, "CORRUPT_ARCHIVE", "brief", nil)
	putFile(t, s, pointer, string(current))
	var h projectHead
	decode(string(current), &h)
	ev, e := os.ReadFile(filepath.Join(s.dir, journalPath(h.Head)))
	if e != nil {
		t.Fatal(e)
	}
	var record event
	decode(string(ev), &record)
	for _, row := range record.Changes {
		if row.ID == a.m2 {
			putFile(t, s, evidencePath(row.Evidence), strings.Repeat(" ", 10))
			bad(t, s, "CORRUPT_ARCHIVE", "read", M{"target": a.m2})
			return
		}
	}
	t.Fatal("missing revision")
}

func TestLegacyDirectoryIsNeverChanged(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "project.sqlite")
	if err := os.WriteFile(old, []byte("legacy"), 0600); err != nil {
		t.Fatal(err)
	}
	s := Open(dir)
	defer s.Close()
	for _, op := range []string{"init", "brief", "overview", "lock", "recover", "rebuild", "status", "sync", "submit", "review", "snapshot"} {
		rawFail(t, s, "LEGACY_PROJECT", M{"op": op, "title": "new", "actor": "agent/test", "confirm": true})
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("unexpected files %v: %v", entries, err)
	}
	if data, err := os.ReadFile(old); err != nil || string(data) != "legacy" {
		t.Fatal("changed original")
	}
}

func TestImpactPagesAndIncomingIDs(t *testing.T) {
	s := project(t)
	const source = "comments/source.md"
	call(t, s, "submit", edit(t, s, source, 0, "text", "铁柜"))
	public := []string{"comments/a.md", "comments/b.md", "comments/c.md", "comments/d.md"}
	var edits []M
	for _, path := range append(public, "workspace/private.md") {
		edits = append(edits, M{"target": path, "base": 0, "set": M{"text": "取材记录"},
			"refs": []M{{"kind": "about", "target": source}}})
	}
	call(t, s, "submit", M{"mode": "edit", "edits": edits})
	all := call(t, s, "refs", M{"target": source, "workspace": "both"})
	if len(as[[]M](all["users"])) != len(public)+1 {
		t.Fatal("direct incoming IDs", all)
	}
	_, raw := rawPath(t, s, source)
	putFile(t, s, source, strings.Replace(string(raw), "铁柜", "木柜", 1))
	const budget = 1024
	var ids []string
	var cursor, firstNext string
	for {
		page := call(t, s, "impact", M{"limit": 10, "maxBytes": budget, "cursor": cursor})
		work := call(t, s, "impact", M{"version": "work", "limit": 10, "maxBytes": budget, "cursor": cursor})
		if enc(work) != enc(page) {
			t.Fatalf("explicit work view lost pending targets or changed pagination: %v vs %v", work, page)
		}
		rows := as[[]M](page["items"])
		if len(rows) == 0 || len(enc(page))+1 > budget || integer(page, "total") != len(public) {
			t.Fatal("incorrect page size or scope", page)
		}
		for _, row := range rows {
			if enc(row["pendingTargets"]) != enc([]string{source}) || len(as[[]M](row["changed"])) != 1 {
				t.Fatal("missing change detail", row)
			}
			ids = append(ids, str(row, "id"))
		}
		if page["hasMore"] != true {
			break
		}
		cursor = str(page, "next")
		if firstNext == "" {
			firstNext = cursor
		}
		if cursor == "" || len(ids) >= len(public) {
			t.Fatal("invalid continuation", page)
		}
	}
	if firstNext == "" || enc(ids) != enc(public) {
		t.Fatal("missing or duplicated references", ids)
	}
	bad(t, s, "CURSOR_INVALID", "impact", M{"workspace": "both", "limit": 10, "maxBytes": budget, "cursor": firstNext})
	syncExternal(t, s, M{})
	all = call(t, s, "impact", M{"workspace": "both"})
	if integer(all, "total") != len(public)+1 || strings.Contains(enc(all), "pendingTargets") {
		t.Fatal("accepted changes lost their old evidence or remained pending", all)
	}
}

func TestCurrentFormatOnly(t *testing.T) {
	for _, name := range []string{"previous", "unknown", "config"} {
		t.Run(name, func(t *testing.T) {
			s := project(t)
			if v := integer(rawOK(t, s, M{"op": "brief"}), "dbVersion"); v != dbVersion {
				t.Fatalf("new project created with format %d", v)
			}
			seedAssets(t, s)
			data := func(path string) string {
				t.Helper()
				b, err := os.ReadFile(filepath.Join(s.dir, path))
				if err != nil {
					t.Fatal(err)
				}
				return string(b)
			}
			code := "UNSUPPORTED_FORMAT"
			if name == "config" {
				code = "UNSUPPORTED_CONFIG"
				cfg := config()
				notes := cfg.Collections["notes"]
				notes.ExposeOnRef = false
				cfg.Collections["notes"] = notes
				putFile(t, s, "docdb.json", string(pretty(cfg)))
			} else {
				var h projectHead
				decode(data(pointer), &h)
				h.Format = dbVersion - 1
				if name == "unknown" {
					h.Format = dbVersion + 1
				}
				putFile(t, s, pointer, string(pretty(h)))
			}
			head, cfg := data(pointer), data("docdb.json")
			for _, op := range []string{"brief", "check", "lock", "submit", "finalize", "recover"} {
				rawFail(t, s, code, M{"op": op, "confirm": true, "target": characterID, "actor": "human/test"})
			}
			if data(pointer) != head || data("docdb.json") != cfg {
				t.Fatal("unsupported project rewritten")
			}
		})
	}
}

func TestLedgerPrefixReuseAndCorruption(t *testing.T) {
	s := project(t)
	const a = "workspace/a.md"
	call(t, s, "submit", edit(t, s, a, 0, "text", "first"))
	first, head := s.cacheLog.events[1], s.cacheHead
	// A different client saves twice between requests to the warm store.
	other := Open(s.dir)
	defer other.Close()
	call(t, other, "submit", edit(t, other, a, 1, "text", "second"))
	call(t, other, "submit", edit(t, other, "workspace/b.md", 0, "text", "another"))
	call(t, s, "check", nil)
	if s.cacheSeq != 3 || s.cacheLog.events[1] != first || s.cacheLog.versions[a][1].seq != 2 {
		t.Fatal("failed to extend verified prefix")
	}
	r := s.Run(M{"op": "receipt", "requestId": first.RequestID})
	r["data"].(M)["record"].(M)["ok"] = false
	if first.Receipt["ok"] != true {
		t.Fatal("mutable receipt leaked from ledger")
	}
	putFile(t, s, a, "external")
	if got := read(t, s, a); got.Version != 2 || s.cacheLog.events[1] != first {
		t.Fatal("pending edit changed accepted history", got)
	}
	// Corruption in the cached prefix must still fail even if the head and
	// the suffix are valid. No partially verified cache may survive.
	for _, p := range []string{journalPath(head), evidencePath(first.Changes[0].Evidence)} {
		data, err := os.ReadFile(filepath.Join(s.dir, p))
		if err != nil {
			t.Fatal(err)
		}
		putFile(t, s, p, string(data)+" ")
		bad(t, s, "CORRUPT_ARCHIVE", "brief", nil)
		if s.cacheLog != nil {
			t.Fatal("corrupt history still cached")
		}
		putFile(t, s, p, string(data))
		call(t, s, "brief", nil)
	}
}
