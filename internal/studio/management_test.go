package studio

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func rawOK(t *testing.T, s *Store, r M) M {
	t.Helper()
	result := s.Run(r)
	if result["ok"] != true {
		t.Fatalf("%s: %s", str(r, "op"), enc(result))
	}
	return as[M](result["data"])
}
func rawFail(t *testing.T, s *Store, code string, r M) {
	t.Helper()
	result := s.Run(r)
	if result["ok"] == true || str(as[M](result["error"]), "code") != code {
		t.Fatalf("want %s: %s", code, enc(result))
	}
}
func claim(t *testing.T, s *Store, actor string) string {
	t.Helper()
	return str(rawOK(t, s, M{"op": "lock", "actor": actor}), "session")
}
func TestProjectLeaseAndRecovery(t *testing.T) {
	p, q := project(t), project(t)
	other := Open(p.dir)
	defer other.Close()
	key := claim(t, p, "agent/first")
	rawOK(t, p, M{"op": "renew", "session": key, "ttl": 60})
	conflict := as[M](other.Run(M{"op": "lock", "actor": "agent/second"})["error"])
	details := as[M](conflict["details"])
	if details["owner"] != "agent/first" || details["expiresAt"] == nil || strings.Contains(enc(conflict), key) {
		t.Fatal("missing or unsafe lease details")
	}
	for _, actor := range []string{"agent/first", "agent/second", "human/ui"} {
		rawFail(t, other, "PROJECT_LOCKED", M{"op": "lock", "actor": actor})
		for _, op := range []string{"submit", "release", "sync", "restore", "backup", "track", "snapshot", "adopt", "import", "reject"} {
			rawFail(t, other, "PROJECT_LOCKED", M{"op": op, "confirm": true, "actor": actor})
		}
	}
	rawFail(t, other, "SESSION_INVALID", M{"op": "unlock", "session": "wrong"})
	rawFail(t, q, "SESSION_INVALID", M{"op": "submit", "session": key})
	rawFail(t, other, "OWNER_MISMATCH", M{"op": "submit", "session": key, "actor": "human/ui"})
	rawOK(t, other, M{"op": "overview"})
	if strings.Contains(enc(rawOK(t, other, M{"op": "brief"})), key) {
		t.Fatal("leaked session")
	}
	claim(t, q, "agent/unrelated")
	p.Close()
	rawFail(t, other, "PROJECT_LOCKED", M{"op": "lock", "actor": "agent/second"})
	rawOK(t, other, M{"op": "renew", "session": key, "ttl": 1})
	time.Sleep(1100 * time.Millisecond)
	key2 := claim(t, other, "agent/second")
	rawFail(t, other, "SESSION_INVALID", M{"op": "submit", "session": key})
	rawFail(t, other, "SESSION_INVALID", M{"op": "unlock", "session": key})
	rawOK(t, other, M{"op": "unlock", "session": key2})
	rawFail(t, other, "SESSION_REQUIRED", M{"op": "submit"})
}
func TestSingleWriterRacingClaims(t *testing.T) {
	s := project(t)
	ch := make(chan M, 12)
	for range 12 {
		go func() {
			peer := Open(s.dir)
			defer peer.Close()
			ch <- peer.Run(M{"op": "lock", "actor": "agent/qa"})
		}()
	}
	ok := 0
	for range 12 {
		r := <-ch
		if r["ok"] == true {
			ok++
		} else if str(as[M](r["error"]), "code") != "PROJECT_LOCKED" {
			t.Fatal(r)
		}
	}
	if ok != 1 {
		t.Fatal(ok)
	}
}
func TestConfirmedFilesAndPartialSelection(t *testing.T) {
	s := project(t)
	seedAssets(t, s)
	key := claim(t, s, "human/ui")
	note := "workspace/notes/opening.md"
	putFile(t, s, note, "A")
	first := rawOK(t, s, M{"op": "sync", "session": key})
	save := M{"op": "sync", "confirm": true, "session": key, "requestId": "sync-check"}
	rawFail(t, s, "PREVIEW_REQUIRED", save)
	save["previewId"] = first["previewId"]
	putFile(t, s, note, "B")
	rawFail(t, s, "PREVIEW_CHANGED", save)
	putFile(t, s, note, "A")
	putFile(t, s, "assets/location/gate.json", "{")
	rawFail(t, s, "PREVIEW_CHANGED", save)
	rawFail(t, s, "INVALID_BATCH", M{"op": "sync", "session": key})
	if read(t, s, note).Version != 1 {
		t.Fatal("failed batch changed note")
	}
	save["paths"] = []string{note}
	rawFail(t, s, "PREVIEW_CHANGED", save)
	plan := rawOK(t, s, M{"op": "sync", "session": key, "paths": save["paths"]})
	save["previewId"] = plan["previewId"]
	rawOK(t, s, save)
	rawOK(t, s, save)
	if read(t, s, note).Version != 2 || len(as[[]M](call(t, s, "brief", nil)["pendingFiles"])) != 1 {
		t.Fatal("selection not preserved")
	}
}
func TestRestoreTreeAndOrder(t *testing.T) {
	s := project(t)
	a := seed(t, s, true)
	original := read(t, s, a.board)
	order := original.Children
	call(t, s, "submit", M{"mode": "edit", "edits": []M{
		{"target": a.board, "base": 1, "baseHash": revisionHash(t, s, a.board, 1), "order": append([]string{a.m8}, order[:len(order)-1]...)},
		{"target": a.m2, "base": 1, "baseHash": revisionHash(t, s, a.m2, 1), "set": M{"action": "second version"}},
	}})
	key := claim(t, s, "agent/test")
	r := M{"session": key, "op": "restore", "target": a.board, "scope": "tree", "at": 3}
	p := rawOK(t, s, r)
	if integer(p, "changes") != 2 || read(t, s, a.m2).Version != 2 {
		t.Fatal(p)
	}
	r["confirm"] = true
	r["requestId"] = "recover-a"
	rawFail(t, s, "PREVIEW_REQUIRED", r)
	r["previewId"] = p["previewId"]
	rawOK(t, s, r)
	rawOK(t, s, r)
	if enc(read(t, s, a.board).Children) != enc(order) || read(t, s, a.m2).Version != 3 || read(t, s, a.m8).Version != 1 {
		t.Fatal("restore changed unrelated content")
	}
	if readAtObject(t, s, a.m2, 4).Fields["action"] != "second version" {
		t.Fatal("lost V2")
	}
	if enc(call(t, s, "status", nil)["files"]) != "[]" {
		t.Fatal("restore left pending files")
	}
}
func TestRestoreFieldAndStaleProof(t *testing.T) {
	s := project(t)
	seedAssets(t, s)
	target := "assets/prop/mallet.json"
	call(t, s, "submit", edit(t, s, target, 1, "data", M{"name": "独立", "quantity": 8, "continuity": "测试"}))
	r := M{"op": "restore", "version": 1, "target": target, "field": "quantity"}
	plan := rawOK(t, s, r)
	call(t, s, "submit", edit(t, s, "workspace/extra.md", 0, "text", "changed"))
	token := claim(t, s, "agent/test")
	r["session"] = token
	r["previewId"] = plan["previewId"]
	r["confirm"] = true
	r["requestId"] = "restore-field"
	rawFail(t, s, "PREVIEW_CHANGED", r)
	r["confirm"] = false
	r["previewId"] = rawOK(t, s, r)["previewId"]
	r["confirm"] = true
	rawOK(t, s, r)
	v := read(t, s, target)
	data := as[M](v.Fields["data"])
	if integer(data, "quantity") != 1 || data["name"] != "独立" || v.Version != 3 || len(v.Refs) != 2 {
		t.Fatal(v)
	}
}
func TestBranchHashAndHandProtection(t *testing.T) {
	s := project(t)
	a := seed(t, s, true)
	path := filepath.Join(t.TempDir(), "peer")
	call(t, s, "backup", M{"destination": path})
	peer := Open(path)
	defer peer.Close()
	manual := func(db *Store, base int, word string) {
		q := edit(t, db, a.b9, base, "text", word)
		q["actor"] = "human/ui"
		call(t, db, "submit", q)
	}
	manual(s, 1, "A")
	manual(peer, 1, "B")
	q := edit(t, s, a.b9, 2, "text", "C")
	q["actor"] = "human/ui"
	// The version numbers agree but the two saved texts differ. A request
	// checked out from s must fail on peer, without changing either copy.
	bad(t, peer, "VERSION_CONFLICT", "submit", q)
	if read(t, s, a.b9).Fields["text"] != "A" || read(t, peer, a.b9).Fields["text"] != "B" {
		t.Fatal("conflicting write changed a branch")
	}
	manual(peer, 2, "C")
	bad(t, peer, "PROTECTED", "submit", edit(t, peer, a.b9, 3, "text", "D"))
	bad(t, peer, "PROTECTED", "restore", M{"target": a.b9, "version": 1})
	if got := read(t, peer, a.b9); got.Version != 3 || got.Fields["text"] != "C" || read(t, s, a.b9).Fields["text"] != "A" {
		t.Fatal("validated peer write or protection changed the wrong branch")
	}
}
func TestDocDBPrimaryAndVerifiedBackup(t *testing.T) {
	s := project(t)
	seedAssets(t, s)
	if _, err := os.Stat(filepath.Join(s.dir, "project.sqlite")); !os.IsNotExist(err) {
		t.Fatal("SQLite file created")
	}
	if _, err := os.Stat(filepath.Join(s.dir, pointer)); err != nil {
		t.Fatal("missing DocDB project")
	}
	putFile(t, s, "source/original.txt", "validated")
	syncExternal(t, s, M{})
	dest := filepath.Join(t.TempDir(), "copy")
	src := filepath.Join(s.dir, "source/original.txt")
	if err := os.Remove(src); err != nil {
		t.Fatal(err)
	}
	bad(t, s, "BACKUP_INCOMPLETE", "backup", M{"destination": dest})
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatal("partial copy leaked")
	}
	putFile(t, s, "source/original.txt", "unregistered edit")
	bad(t, s, "BACKUP_INCOMPLETE", "backup", M{"destination": dest})
	putFile(t, s, "source/original.txt", "validated")
	key := claim(t, s, "agent/test")
	backup := rawOK(t, s, M{"op": "backup", "session": key, "destination": dest})
	if backup["verified"] != true {
		t.Fatal(backup)
	}
	copy := Open(dest)
	defer copy.Close()
	if call(t, copy, "lock-status", nil)["locked"] != false {
		t.Fatal("copied ownership")
	}
	if enc(call(t, copy, "history", M{"target": "assets/prop/mallet.json"})) != enc(call(t, s, "history", M{"target": "assets/prop/mallet.json"})) {
		t.Fatal("lost history")
	}
	if call(t, s, "lock-status", nil)["locked"] != true {
		t.Fatal("released live project")
	}
}

func TestBackupDestinationAlias(t *testing.T) {
	s := project(t)
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(s.dir, alias); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(alias, "missing", "nested", "copy")
	bad(t, s, "INVALID_REQUEST", "backup", M{"destination": dest})
	if _, err := os.Stat(filepath.Join(s.dir, "missing")); !os.IsNotExist(err) {
		t.Fatalf("rejected backup created directories inside the source: %v", err)
	}
}

func TestBackupRegisteredMedia(t *testing.T) {
	s := project(t)
	const clip = "media/large.bin"
	data := strings.Repeat("binary\x00\xff", 300000)
	putFile(t, s, clip, data)
	syncExternal(t, s, M{})
	dest := filepath.Join(t.TempDir(), "new", "nested", "copy")
	if result := call(t, s, "backup", M{"destination": dest}); result["verified"] != true {
		t.Fatal(result)
	}
	got, err := os.ReadFile(filepath.Join(dest, clip))
	if err != nil || string(got) != data {
		t.Fatal("backup changed registered media", err)
	}
}
