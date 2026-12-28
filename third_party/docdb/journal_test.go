package docdb

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func testWriteDB(t *testing.T) *DB {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, configName), []byte(`{"version":1,"collections":{"docs":{"files":"docs/**"}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	d, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestUnpublishablePaths(t *testing.T) {
	for _, tc := range []struct{ name, a, b string }{
		{"file as parent", "a", "a/b"},
		{"case alias", "a", "A"},
		{"normalized alias", "café", "cafe\u0301"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := testWriteDB(t)
			if tc.name != "file as parent" {
				probe := t.TempDir()
				if err := os.WriteFile(filepath.Join(probe, tc.a), []byte("probe"), 0600); err != nil {
					t.Fatal(err)
				}
				if _, err := os.Stat(filepath.Join(probe, tc.b)); errors.Is(err, os.ErrNotExist) {
					t.Skip("distinct on this filesystem")
				}
			}
			_, err := d.Save(Op{Op: "create", Path: "docs/" + tc.a, Value: Doc{"id": "first"}}, Op{Op: "create", Path: "docs/" + tc.b, Value: Doc{"id": "second"}})
			if err == nil || errors.Is(err, ErrPending) {
				t.Errorf("incompatible paths should fail before publishing: %v", err)
			}
			if _, err := os.Stat(filepath.Join(d.dir, journalName)); !errors.Is(err, os.ErrNotExist) {
				t.Error("unexpected pending batch")
			}
			if _, err := os.Stat(filepath.Join(d.dir, "docs")); !errors.Is(err, os.ErrNotExist) {
				t.Error("worktree modified")
			}
		})
	}
}

func TestRecoverPublicationBoundary(t *testing.T) {
	for _, tc := range []string{"swap", "epoch"} {
		t.Run(tc, func(t *testing.T) {
			d := testWriteDB(t)
			d.fault = func(at string) error {
				if at == "after-intent" {
					return errors.New("interrupted")
				}
				return nil
			}
			if _, err := d.Save(Op{Op: "create", Path: "docs/a", Value: Doc{"id": "first"}}); !errors.Is(err, ErrPending) {
				t.Fatal(err)
			}
			data, err := os.ReadFile(filepath.Join(d.dir, journalName))
			if err != nil {
				t.Fatal(err)
			}
			var intent intent
			if err := Decode(data, &intent); err != nil {
				t.Fatal(err)
			}
			switch tc {
			case "swap":
				// A process exit while constructing the copy for rename must
				// never strand partial bytes at the authoritative swap path.
				slot := filepath.Join(d.dir, intent.part(0, "swap"))
				if _, err := os.Stat(slot); os.IsNotExist(err) {
					if err := os.WriteFile(slot, []byte("{"), 0600); err != nil {
						t.Fatal(err)
					}
				}
			case "epoch":
				if err := os.WriteFile(filepath.Join(d.dir, intent.dir(), "epoch"), nil, 0600); err != nil {
					t.Fatal(err)
				}
			}
			if err := Recover(d.dir); err != nil {
				t.Fatal(err)
			}
			b, err := os.ReadFile(filepath.Join(d.dir, ".docdb", "epoch"))
			if err != nil || string(b) != intent.ID {
				t.Fatalf("incomplete epoch %q, %v", b, err)
			}
			if err := d.Refresh(); err != nil {
				t.Fatal(err)
			}
			if _, err := d.Reader().Get("first"); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestRecoveryMissingOrForeignSwap(t *testing.T) {
	for _, foreign := range []bool{false, true} {
		d := testWriteDB(t)
		d.fault = func(at string) error {
			if at == "after-intent" {
				return errors.New("interrupted")
			}
			return nil
		}
		if _, err := d.Save(Op{Op: "create", Path: "docs/a", Value: Doc{"id": "a"}}); !errors.Is(err, ErrPending) {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(d.dir, journalName))
		if err != nil {
			t.Fatal(err)
		}
		var tx intent
		if err := Decode(data, &tx); err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(d.dir, tx.part(0, "swap"))
		if foreign {
			if err := os.WriteFile(p, []byte("other"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := Recover(d.dir); !errors.Is(err, ErrPending) {
				t.Fatal("did not stop on unrelated content", err)
			}
			if b, err := os.ReadFile(p); err != nil || string(b) != "other" {
				t.Fatal("lost unrelated content")
			}
			continue
		}
		if err := os.Remove(p); err != nil {
			t.Fatal(err)
		}
		if err := Recover(d.dir); err != nil {
			t.Fatal(err)
		}
		if err := d.Refresh(); err != nil {
			t.Fatal(err)
		}
		if _, err := d.Reader().Get("a"); err != nil {
			t.Fatal(err)
		}
	}
}

func TestExistingFolderAlias(t *testing.T) {
	d := testWriteDB(t)
	if err := os.Mkdir(filepath.Join(d.dir, "Docs"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(d.dir, "docs")); os.IsNotExist(err) {
		t.Skip("distinct directory names")
	}
	res, err := d.Save(Op{Op: "create", Path: "docs/file", Value: Doc{"id": "a"}})
	if !errors.Is(err, ErrConflict) || errors.Is(err, ErrPending) || res.Saved {
		t.Fatalf("write went to the wrong directory: %+v %v", res, err)
	}
}

func TestRecoveryAfterReturningToOriginal(t *testing.T) {
	for _, op := range []string{"update", "delete"} {
		t.Run(op, func(t *testing.T) {
			d := testWriteDB(t)
			if _, err := d.Save(Op{Op: "create", Path: "docs/a", Value: Doc{"id": "a", "text": "original"}}); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(d.dir, "docs/a")
			initial := d.view.files["docs/a"]
			edit := Op{Op: op, ID: "a", IfMatch: digest(initial)}
			if op == "update" {
				edit.Set = Doc{"text": "replacement"}
			}
			d.fault = func(at string) error {
				if at == "after-file-1" {
					return errors.New("stop after installation")
				}
				return nil
			}
			if _, err := d.Save(edit); !errors.Is(err, ErrPending) {
				t.Fatal(err)
			}
			// A manual repair may put the exact old content back at its path.
			// A third version must still be preserved and block recovery.
			if err := os.WriteFile(path, []byte("external"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := Recover(d.dir); !errors.Is(err, ErrConflict) {
				t.Fatal(err)
			}
			if b, err := os.ReadFile(path); err != nil || string(b) != "external" {
				t.Fatal("external bytes lost", err)
			}
			if err := os.WriteFile(path, initial, 0600); err != nil {
				t.Fatal(err)
			}
			if err := Recover(d.dir); err != nil {
				t.Fatal(err)
			}
			if err := Recover(d.dir); err != nil {
				t.Fatal("recovery not idempotent", err)
			}
			if err := d.Refresh(); err != nil {
				t.Fatal(err)
			}
			x := d.view.objects["a"]
			if op == "delete" && x != nil || op == "update" && (x == nil || x.data["text"] != "replacement") {
				t.Fatal("wrong result", x)
			}
		})
	}
}

func TestIndependentJournalCopies(t *testing.T) {
	for _, which := range []string{"old", "new", "swap", "work"} {
		t.Run(which, func(t *testing.T) {
			db := testWriteDB(t)
			for _, id := range []string{"a", "b"} {
				if _, err := db.Save(Op{Op: "create", Path: "docs/" + id, Value: Doc{"id": id, "v": 1}}); err != nil {
					t.Fatal(err)
				}
			}
			initial := db.view.files
			db.fault = func(at string) error {
				if at == "after-intent" {
					return errors.New("stop")
				}
				return nil
			}
			var ops []Op
			for _, id := range []string{"a", "b"} {
				ops = append(ops, Op{Op: "update", ID: id, IfMatch: db.view.revision("docs/" + id), Set: Doc{"v": 2}})
			}
			if _, err := db.Save(ops...); !errors.Is(err, ErrPending) {
				t.Fatal(err)
			}
			raw, err := os.ReadFile(filepath.Join(db.dir, journalName))
			if err != nil {
				t.Fatal(err)
			}
			var tx intent
			if err := Decode(raw, &tx); err != nil || len(tx.Entries) != 2 {
				t.Fatal(tx, err)
			}
			second := tx.Entries[1]
			path := func(name string) string {
				if name == "work" {
					return filepath.Join(db.dir, second.Path)
				}
				return filepath.Join(db.dir, tx.part(1, name))
			}
			read := func(p string) []byte {
				t.Helper()
				b, err := os.ReadFile(p)
				if err != nil {
					t.Fatal(err)
				}
				return b
			}
			original := read(path(which))
			if err := os.WriteFile(path(which), []byte("foreign"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := Recover(db.dir); !errors.Is(err, ErrPending) || !errors.Is(err, ErrConflict) {
				t.Fatalf("accepted changed %s: %v", which, err)
			}
			// Corruption in the second entry must stop the entire batch before
			// changing the first. Editing one copy cannot change another.
			first := tx.Entries[0].Path
			if digest(read(filepath.Join(db.dir, first))) != digest(initial[first]) {
				t.Fatal("first destination already replaced")
			}
			for k, want := range map[string]string{"old": second.Before, "new": second.After, "work": second.Before, "swap": second.After} {
				if k == which {
					want = digest([]byte("foreign"))
				}
				if digest(read(path(k))) != want {
					t.Fatalf("unexpected content in %s", k)
				}
			}
			if err := os.WriteFile(path(which), original, 0600); err != nil {
				t.Fatal(err)
			}
			if err := Recover(db.dir); err != nil {
				t.Fatal(err)
			}
			for _, x := range tx.Entries {
				if digest(read(filepath.Join(db.dir, x.Path))) != x.After {
					t.Fatalf("incorrect restored content in %s", x.Path)
				}
			}
		})
	}
}
