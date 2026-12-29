package docdb

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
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
			report, err := InspectRecovery(d.dir)
			if err != nil || report.State != "conflict" || len(report.Conflicts) != 1 ||
				report.Conflicts[0].Displaced != tx.part(0, "swap") || report.Conflicts[0].External {
				t.Fatal("missing displaced file warning", report, err)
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

// Lookup by path can still succeed after a case-only rename. Verify
// against the exact spellings that a subsequent collection scan will see.
func TestLatePathAlias(t *testing.T) {
	probe := t.TempDir()
	if err := os.Mkdir(filepath.Join(probe, "Docs"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(probe, "docs")); errors.Is(err, os.ErrNotExist) {
		t.Skip("distinct directory names")
	} else if err != nil {
		t.Fatal(err)
	}
	for _, stage := range []string{"after-intent", "recover", "installed-parent", "installed-file"} {
		t.Run(stage, func(t *testing.T) {
			d := testWriteDB(t)
			const target = "docs/part/file"
			original, alias := filepath.Join(d.dir, "docs"), filepath.Join(d.dir, "Docs")
			if stage == "installed-file" {
				original, alias = filepath.Join(d.dir, target), filepath.Join(d.dir, "docs/part/FILE")
			}
			installed := stage == "installed-parent" || stage == "installed-file"
			d.fault = func(at string) error {
				switch {
				case at == "after-intent" && stage == "recover":
					return errors.New("interrupted")
				case at == "after-intent" && stage == "after-intent":
					return os.Mkdir(alias, 0700)
				case at == "after-install-sync" && installed:
					return os.Rename(original, alias)
				}
				return nil
			}
			res, err := d.Save(Op{Op: "create", Path: target, Value: Doc{"id": "a"}})
			if stage == "recover" {
				if !errors.Is(err, ErrPending) {
					t.Fatal(err)
				}
				if err := os.Mkdir(alias, 0700); err != nil {
					t.Fatal(err)
				}
				err = Recover(d.dir)
			}
			if res.Saved || !errors.Is(err, ErrPending) || !errors.Is(err, ErrConflict) {
				t.Fatalf("late alias accepted: saved=%t err=%v", res.Saved, err)
			}
			if _, err := Open(d.dir); !errors.Is(err, ErrPending) {
				t.Fatalf("journal not retained: %v", err)
			}
			if !installed {
				if _, err := os.Stat(filepath.Join(alias, "part")); !errors.Is(err, os.ErrNotExist) {
					t.Fatal("installed into an alias", err)
				}
			}
			if err := os.Rename(alias, original); err != nil {
				t.Fatal(err)
			}
			if err := Recover(d.dir); err != nil {
				t.Fatal(err)
			}
			reopened, err := Open(d.dir)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := reopened.Reader().Get("a"); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestInterruptedDeleteDoesNotEraseAlias(t *testing.T) {
	d := testWriteDB(t)
	const filename = "docs/file"
	original := filepath.Join(d.dir, filename)
	renamed := filepath.Join(d.dir, "docs/FILE")
	if _, err := d.Save(Op{Op: "create", Path: filename, Value: Doc{"id": "keep"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(renamed); errors.Is(err, os.ErrNotExist) {
		t.Skip("distinct filenames")
	} else if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(original)
	if err != nil {
		t.Fatal(err)
	}
	d.fault = func(at string) error {
		if at == "after-intent" {
			return os.Rename(original, renamed)
		}
		return nil
	}
	_, err = d.Save(Op{Op: "delete", ID: "keep", IfMatch: digest(raw)})
	if !errors.Is(err, ErrPending) || !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	if err = Recover(d.dir); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(renamed); err != nil || !bytes.Equal(got, raw) {
		t.Fatal("external file lost", err)
	}
	if err = os.Rename(renamed, original); err != nil {
		t.Fatal(err)
	}
	if err = Recover(d.dir); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(original); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("expected completed deletion", err)
	}
}

func TestInstallNamesAcrossDirectoryChunks(t *testing.T) {
	r, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if err := r.MkdirAll("a/b", 0700); err != nil {
		t.Fatal(err)
	}
	names := installNames{}
	for j := range 520 {
		p := fmt.Sprintf("a/b/%04d", j)
		if err := r.WriteFile(p, nil, 0600); err != nil {
			t.Fatal(err)
		}
		names.require(p)
	}
	if len(names) != 3 || !names["."]["a"] || !names["a"]["b"] || len(names["a/b"]) != 520 {
		t.Fatal("missing directory or leaf names")
	}
	if err := names.check(r, map[string]bool{"a/new/pending": true}); err != nil {
		t.Fatal(err)
	}
	names = installNames{}
	names.require("a/b/OTHER")
	if err := names.check(r, nil); !errors.Is(err, ErrConflict) {
		t.Fatal("accepted missing name", err)
	}
}

func TestPathCollisionBeforeCopies(t *testing.T) {
	d := testWriteDB(t)
	r, err := os.OpenRoot(d.dir)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	for _, paths := range [][]string{{"docs/a", "docs/a/b"}, {"docs/a/b", "docs/a"}} {
		tx := intent{ID: uniqueID(), Entries: make([]journalEntry, len(paths))}
		if err := r.MkdirAll(tx.dir(), 0700); err != nil {
			t.Fatal(err)
		}
		next := &index{files: files{"docs/a": []byte("one"), "docs/a/b": []byte("two")}}
		if _, err := tx.stage(r, paths, d.view, next); !errors.Is(err, ErrConflict) {
			t.Fatalf("path conflict missed: %v", err)
		}
		entries, err := os.ReadDir(filepath.Join(d.dir, tx.dir()))
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if e.Name() != "names" {
				t.Fatalf("journal file %q written before path checks", e.Name())
			}
		}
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
	for _, which := range []string{"old", "new", "swap", "work", "intent"} {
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
				if name == "intent" {
					return filepath.Join(db.dir, tx.dir(), "intent")
				}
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
			if !bytes.Equal(read(filepath.Join(db.dir, journalName)), raw) {
				t.Fatal("editing a recovery file changed the pending manifest")
			}
			for k, want := range map[string]string{"old": second.Before, "new": second.After, "work": second.Before, "swap": second.After, "intent": digest(raw)} {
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

func TestJournalDirectoryBarrier(t *testing.T) {
	tx := intent{ID: "tx", Entries: []journalEntry{
		{Path: "docs/one", Before: "old", After: "new"},
		{Path: "docs/new/child", Before: "absent", After: "new"},
		{Path: "docs/two", Before: "old", After: "absent"},
		{Path: "gone/sub/file", Before: "old", After: "absent"},
		{Path: "!first/file", Before: "absent", After: "new"},
	}}
	var order []string
	err := tx.syncInstalled(func(dir string) error {
		order = append(order, dir)
		if dir == "gone/sub" {
			return os.ErrNotExist // empty directory removed before recovery
		}
		return nil
	})
	want := []string{"gone/sub", "gone", "docs/new", "docs", tx.dir(), "!first", "."}
	if err != nil || !slices.Equal(order, want) {
		t.Fatalf("directory syncs = %v, want %v, err = %v", order, want, err)
	}
	for _, dir := range want {
		cause := os.ErrPermission
		if dir == "docs" || dir == tx.dir() {
			cause = os.ErrNotExist
		}
		err := tx.syncInstalled(func(p string) error {
			if p == dir {
				return cause
			}
			return nil
		})
		if !errors.Is(err, cause) {
			t.Fatalf("ignored sync failure for %q: %v", dir, err)
		}
	}
}

func TestJournalMixedBatchReplay(t *testing.T) {
	for _, stage := range []string{"after-file-17", "after-install-sync"} {
		t.Run(stage, func(t *testing.T) {
			d := testWriteDB(t)
			var initial, ops []Op
			for j := range 20 {
				id := fmt.Sprintf("id%02d", j)
				initial = append(initial, Op{Op: "create", Path: "docs/" + id, Value: Doc{"id": id}})
			}
			if _, err := d.Save(initial...); err != nil {
				t.Fatal(err)
			}
			before := d.view
			for j, item := range initial {
				id := str(item.Value["id"])
				op := Op{Op: "delete", ID: id, IfMatch: before.revision(item.Path)}
				if j%2 == 0 {
					op.Op, op.Set = "update", Doc{"n": j}
				}
				ops = append(ops, op, Op{Op: "create", Path: "docs/new/" + id, Value: Doc{"id": "new-" + id}})
			}
			stop := errors.New("interrupted")
			d.fault = func(at string) error {
				if at == stage {
					return stop
				}
				return nil
			}
			if _, err := d.Save(ops...); !errors.Is(err, stop) || !errors.Is(err, ErrPending) {
				t.Fatal(err)
			}
			if _, err := Open(d.dir); !errors.Is(err, ErrPending) {
				t.Fatalf("read interrupted batch: %v", err)
			}
			r, err := os.OpenRoot(d.dir)
			if err != nil {
				t.Fatal(err)
			}
			defer r.Close()
			raw, err := r.ReadFile(journalName)
			if err != nil {
				t.Fatal(err)
			}
			var tx intent
			if err := Decode(raw, &tx); err != nil || len(tx.Entries) != len(ops) {
				t.Fatalf("unexpected manifest: %v (%d entries)", err, len(tx.Entries))
			}
			for j, x := range tx.Entries {
				if x.Before != before.revision(x.Path) || j > 0 && x.Path <= tx.Entries[j-1].Path {
					t.Fatalf("unstable journal entry %d: %+v", j, x)
				}
				want := x.After
				if stage == "after-file-17" && j >= 17 {
					want = x.Before
				}
				if err := expectFile(r, x.Path, want); err != nil {
					t.Fatal(err)
				}
			}
			if err := Recover(d.dir); err != nil {
				t.Fatal(err)
			}
			if err := Recover(d.dir); err != nil {
				t.Fatal(err)
			}
			for _, x := range tx.Entries {
				if err := expectFile(r, x.Path, x.After); err != nil {
					t.Fatal(err)
				}
			}
			if err := d.Refresh(); err != nil || len(d.view.objects) != 30 {
				t.Fatalf("reopen mixed batch: %v", err)
			}
		})
	}
}

func TestJournalStagingError(t *testing.T) {
	d := testWriteDB(t)
	w, err := d.AcquireWriter()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	next := d.view.fork()
	for j := range 40 {
		p := fmt.Sprintf("docs/%02d", j)
		next.replace(p, encoded(Doc{"id": fmt.Sprint(j)}))
	}
	idx, err := buildIndex(next, d.view, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Simulate a foreign file appearing after the save preflight.
	if err := os.Mkdir(filepath.Join(d.dir, "docs"), 0700); err != nil {
		t.Fatal(err)
	}
	collision := filepath.Join(d.dir, "docs", "11")
	if err := os.WriteFile(collision, []byte("external"), 0600); err != nil {
		t.Fatal(err)
	}
	err = d.persist(d.view, idx, fileChanges(d.view.contents(), next), nil)
	if !errors.Is(err, ErrConflict) || errors.Is(err, ErrPending) {
		t.Fatalf("unexpected error: %v", err)
	}
	if raw, err := os.ReadFile(collision); err != nil || string(raw) != "external" {
		t.Fatalf("foreign file lost: %q %v", raw, err)
	}
	for sub, only := range map[string]string{"docs": "11", ".docdb": filepath.Base(lockName)} {
		entries, err := os.ReadDir(filepath.Join(d.dir, sub))
		if err != nil || len(entries) != 1 || entries[0].Name() != only {
			t.Fatalf("staging leaked to %s: %v %v", sub, entries, err)
		}
	}
}

func TestJournalStagingJoinsWritersOnError(t *testing.T) {
	d := testWriteDB(t)
	r, err := os.OpenRoot(d.dir)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	next := d.view.fork()
	next.replace("docs/a", encoded(Doc{"id": "a"}))
	idx, err := buildIndex(next, d.view, nil)
	if err != nil {
		t.Fatal(err)
	}
	tx := intent{ID: uniqueID(), Config: d.view.revision(configName), Entries: make([]journalEntry, 1)}
	if err := r.MkdirAll(tx.dir(), 0700); err != nil {
		t.Fatal(err)
	}
	// Two concurrent failures must report the first path in write order.
	// No staging worker can still be writing when the caller starts cleanup.
	first := tx.part(0, "new")
	for _, p := range []string{first, tx.dir() + "/publish"} {
		if err := writeSync(r, p, []byte("existing"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	_, err = tx.stage(r, []string{"docs/a"}, d.view, idx)
	var pe *os.PathError
	if !errors.Is(err, os.ErrExist) || !errors.As(err, &pe) || filepath.Base(pe.Path) != filepath.Base(first) {
		t.Fatalf("expected collision at %s, got %v", first, err)
	}
	for p, want := range map[string]string{
		first:                 digest([]byte("existing")),
		tx.dir() + "/publish": digest([]byte("existing")),
		tx.part(0, "swap"):    idx.revision("docs/a"),
		tx.dir() + "/intent":  digest(pretty(tx)),
		journalName:           "absent",
		"docs/a":              "absent",
	} {
		if err := expectFile(r, p, want); err != nil {
			t.Fatal(err)
		}
	}
}

func TestChangedIntentCannotPublishPartialBatch(t *testing.T) {
	for _, stage := range []string{"after-intent", "after-install-sync", "recover", "recover-matching-copies"} {
		t.Run(stage, func(t *testing.T) {
			d := testWriteDB(t)
			p := filepath.Join(d.dir, journalName)
			recovering := stage == "recover" || stage == "recover-matching-copies"
			var original, modified []byte
			change := func() {
				t.Helper()
				var err error
				original, err = os.ReadFile(p)
				if err != nil {
					t.Fatal(err)
				}
				var tx intent
				if err := Decode(original, &tx); err != nil || len(tx.Entries) != 2 {
					t.Fatal(err, tx)
				}
				if stage == "recover-matching-copies" {
					// Simulate two names for a single, initially intact manifest.
					archive := filepath.Join(d.dir, tx.dir(), "intent")
					if err := os.Remove(archive); err != nil {
						t.Fatal(err)
					}
					if err := os.Link(p, archive); err != nil {
						t.Fatal(err)
					}
				}
				// Well-formed JSON and individually valid digests, but the
				// last destination of the approved batch has disappeared.
				tx.Entries = tx.Entries[:1]
				modified = pretty(tx)
				if err := os.WriteFile(p, modified, 0600); err != nil {
					t.Fatal(err)
				}
			}
			d.fault = func(at string) error {
				if at == "after-intent" && recovering {
					return errors.New("interrupted")
				}
				if at == stage {
					change()
				}
				return nil
			}
			_, err := d.Save(
				Op{Op: "create", Path: "docs/a", Value: Doc{"id": "a"}},
				Op{Op: "create", Path: "docs/b", Value: Doc{"id": "b"}},
			)
			if recovering {
				if !errors.Is(err, ErrPending) {
					t.Fatal(err)
				}
				change()
				err = Recover(d.dir)
			}
			if !errors.Is(err, ErrPending) || !errors.Is(err, ErrConflict) {
				t.Fatalf("modified intent was accepted: %v", err)
			}
			if b, err := os.ReadFile(p); err != nil || !bytes.Equal(b, modified) {
				t.Fatal("edited intent lost", err)
			}
			if _, err := Open(d.dir); !errors.Is(err, ErrPending) {
				t.Fatal(err)
			}
			if stage != "after-install-sync" {
				if _, err := os.Stat(filepath.Join(d.dir, "docs")); !os.IsNotExist(err) {
					t.Fatal("installation started without an intact intent")
				}
			}
			if err := os.WriteFile(p, original, 0600); err != nil {
				t.Fatal(err)
			}
			if err := Recover(d.dir); err != nil {
				t.Fatal(err)
			}
			if err := d.Refresh(); err != nil || len(d.view.objects) != 2 {
				t.Fatalf("original batch not recovered: %v", err)
			}
		})
	}
}

func TestRecoveryUnlistedSlots(t *testing.T) {
	r, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	tx := intent{ID: uniqueID(), Entries: make([]journalEntry, 1)}
	if err := r.MkdirAll(tx.dir(), 0700); err != nil {
		t.Fatal(err)
	}
	// Scratch names left by a previous recovery are not numbered slots.
	for _, name := range []string{"intent", "00000.new", "00001.swap-duplicate-x", "00002.swap-tmp", "notes.old"} {
		if err := r.WriteFile(tx.dir()+"/"+name, nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.checkJournalSlots(r); err != nil {
		t.Fatal(err)
	}
	for _, slot := range []string{tx.part(1, "old"), tx.part(33, "new"), tx.part(100000, "swap")} {
		if err := r.WriteFile(slot, nil, 0600); err != nil {
			t.Fatal(err)
		}
		if err := tx.checkJournalSlots(r); !errors.Is(err, ErrConflict) {
			t.Fatalf("unlisted slot %q accepted: %v", slot, err)
		}
		if err := r.Remove(slot); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDamagedManifestBeforePublish(t *testing.T) {
	for _, name := range []string{"intent", "publish"} {
		t.Run(name, func(t *testing.T) {
			d := testWriteDB(t)
			d.fault = func(at string) error {
				if at != "before-intent" {
					return nil
				}
				files, err := filepath.Glob(filepath.Join(d.dir, ".docdb", "tx-*", name))
				if err != nil || len(files) != 1 {
					t.Fatal(err, files)
				}
				return os.WriteFile(files[0], []byte("damaged"), 0600)
			}
			_, err := d.Save(Op{Op: "create", Path: "docs/a", Value: Doc{"id": "a"}})
			if !errors.Is(err, ErrConflict) || errors.Is(err, ErrPending) {
				t.Fatalf("damaged manifest reached publication: %v", err)
			}
			for _, p := range []string{journalName, "docs"} {
				if _, err := os.Stat(filepath.Join(d.dir, p)); !errors.Is(err, os.ErrNotExist) {
					t.Fatal(p, err)
				}
			}
		})
	}
}
