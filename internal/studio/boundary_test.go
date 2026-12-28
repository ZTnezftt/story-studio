package studio

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBoundaryTwoAssets(t *testing.T) {
	s := project(t)
	seedAssets(t, s)
	const b = "assets/character/second.json"
	call(t, s, "submit", edit(personaNote, 0, "text", "draft-one"))
	names, err := os.ReadDir(filepath.Join(s.dir, ".docdb/snapshots"))
	if err != nil {
		t.Fatal(err)
	}
	var old string
	for _, entry := range names {
		raw, err := os.ReadFile(filepath.Join(s.dir, ".docdb/snapshots", entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		var snap M
		decode(string(raw), &snap)
		if str(snap, "target") == personaNote {
			old = strings.TrimSuffix(entry.Name(), ".json")
		}
	}
	if old == "" {
		t.Fatal("no first revision")
	}
	call(t, s, "submit", edit(personaNote, 1, "text", "approved-two"))
	asset := func(id, name string) M {
		return M{"target": id, "base": 0, "set": M{"data": M{"name": name, "age": "十九", "traits": []string{"勇敢"}}}}
	}
	a := asset(heroAsset, "甲")
	a["refs"] = []M{{"kind": "persona", "target": personaNote}}
	call(t, s, "submit", M{"mode": "edit", "edits": []M{a, asset(b, "乙")}})
	approved := call(t, s, "evidence", M{"target": heroAsset, "source": personaNote})
	if !strings.Contains(enc(approved), "approved-two") {
		t.Fatal("missing approved version")
	}
	bad(t, s, "NOT_FOUND", "evidence", M{"target": b, "source": personaNote})
	data, err := os.ReadFile(filepath.Join(s.dir, b))
	if err != nil {
		t.Fatal(err)
	}
	var pending M
	decode(string(data), &pending)
	pending["refs"] = []M{{"kind": "persona", "target": personaNote, "version": 1, "at": 2, "basis": old}}
	putFile(t, s, b, enc(pending))
	out := s.Run(M{"op": "evidence", "target": b, "source": personaNote})
	if strings.Contains(enc(out), "draft-one") {
		t.Error("pending B returned v1 although A approved only v2")
	}
	if out["ok"] == true {
		t.Error("expected no approved evidence for B")
	}
}

func TestHistoricalApprovalIsLocalToVersion(t *testing.T) {
	s := project(t)
	seedNoteRefs(t, s)
	key := claim(t, s, "agent/test")
	token := rawOK(t, s, M{"op": "review"})["token"]
	rawOK(t, s, M{"op": "snapshot", "session": key, "message": "第一版", "reviewToken": token, "confirm": true})
	rawOK(t, s, M{"op": "unlock", "session": key})
	call(t, s, "submit", M{"mode": "edit", "edits": []M{{"target": heroAsset, "base": 1, "refs": []M{}}}})
	bad(t, s, "NOT_FOUND", "live", M{"target": personaNote})
	ev := call(t, s, "evidence", M{"target": heroAsset, "source": personaNote, "version": "v1"})
	if !strings.Contains(enc(ev), "记账极清") {
		t.Fatal(ev)
	}
	bad(t, s, "NOT_FOUND", "live", M{"target": secretNote, "version": "v1"})
}

func TestLegacyConfigPreviewAndRetry(t *testing.T) {
	s := project(t)
	seedAssets(t, s)
	first := edit(personaNote, 0, "text", "original")
	call(t, s, "submit", first)
	raw := string(pretty(legacyConfig()))
	putFile(t, s, "docdb.json", raw)
	next := edit(personaNote, 1, "text", "replacement")
	call(t, s, "preview", next)
	call(t, s, "submit", first)
	cfg, err := os.ReadFile(filepath.Join(s.dir, "docdb.json"))
	if err != nil || string(cfg) != raw || read(t, s, personaNote).Version != 1 {
		t.Fatal("preview or retry migrated the project", err)
	}
	call(t, s, "submit", next)
	cfg, err = os.ReadFile(filepath.Join(s.dir, "docdb.json"))
	if err != nil || string(cfg) != string(pretty(config())) || read(t, s, personaNote).Version != 2 {
		t.Fatal("expected one migration with the actual edit", err)
	}
}
