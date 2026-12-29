package docdb

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestRecoveryInspectionDoesNotCreateOrDeleteFiles(t *testing.T) {
	d := testWriteDB(t)
	// An ordinary backup does not include the original process lock.
	if err := os.Remove(filepath.Join(d.dir, lockName)); err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	empty := ".docdb/tx-" + uniqueID()
	notEmpty := ".docdb/tx-" + uniqueID()
	for _, name := range []string{empty, notEmpty, ".docdb/tx-unrecognized"} {
		if err := os.MkdirAll(filepath.Join(d.dir, name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(d.dir, notEmpty, "file"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(d.dir, ".docdb/tx-"+uniqueID())); err != nil {
		t.Fatal(err)
	}
	info, err := InspectRecovery(d.dir)
	if err != nil || info.Pending || info.Replayed || info.State != "idle" || !slices.Equal(info.EmptyTransactions, []string{empty}) {
		t.Fatal(info, err)
	}
	if _, err := os.Stat(filepath.Join(d.dir, lockName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("preview created lock", err)
	}
	lock, err := lockProject(d.dir)
	if err != nil {
		t.Fatal(err)
	}
	_, err = InspectRecovery(d.dir)
	lock.Close()
	if !errors.Is(err, ErrBusy) {
		t.Fatal("inspection raced active writer", err)
	}
	info, err = RecoverWithReport(d.dir, "")
	if err != nil || info.State != "idle" || info.InstalledCount != 0 || !slices.Equal(info.EmptyTransactions, []string{empty}) {
		t.Fatal(info, err)
	}
	if _, err := os.Stat(filepath.Join(d.dir, empty)); err != nil {
		t.Fatal("removed unrelated directory", err)
	}
}

func TestRecoveryInspectionAndReplay(t *testing.T) {
	for _, tc := range []struct {
		stage   string
		already int
	}{
		{"after-intent", 0}, {"after-file-1", 1}, {"after-install-sync", 3},
	} {
		t.Run(tc.stage, func(t *testing.T) {
			d := testWriteDB(t)
			d.fault = func(at string) error {
				if at == tc.stage {
					return errors.New("interrupted")
				}
				return nil
			}
			var ops []Op
			for _, id := range []string{"a", "b", "c"} {
				ops = append(ops, Op{Op: "create", Path: "docs/" + id, Value: Doc{"id": id}})
			}
			if _, err := d.Save(ops...); !errors.Is(err, ErrPending) {
				t.Fatal(err)
			}
			p, err := InspectRecovery(d.dir)
			if err != nil || p.State != "ready" || !p.Pending || p.AlreadyInstalled != tc.already || p.RemainingCount != 3-tc.already || p.InstalledCount != 0 {
				t.Fatal(p, err)
			}
			if _, err := Open(d.dir); !errors.Is(err, ErrPending) {
				t.Fatal("inspection published work", err)
			}
			if tc.already == 1 {
				// A second editor changes an already installed file and a
				// pending file after the preview. Neither may be overwritten.
				a, c := filepath.Join(d.dir, "docs/a"), filepath.Join(d.dir, "docs/c")
				first, err := os.ReadFile(a)
				if err != nil {
					t.Fatal(err)
				}
				for _, path := range []string{a, c} {
					if err := os.WriteFile(path, []byte("held"), 0600); err != nil {
						t.Fatal(err)
					}
				}
				expect := []RecoveryConflict{{Path: "docs/a", External: true}, {Path: "docs/c", External: true}}
				p, err = InspectRecovery(d.dir)
				if err != nil || p.State != "conflict" || !slices.Equal(p.Conflicts, expect) {
					t.Fatal(p, err)
				}
				p, err = RecoverWithReport(d.dir, "")
				if !errors.Is(err, ErrConflict) || !errors.Is(err, ErrPending) || !slices.Equal(p.Conflicts, expect) || p.InstalledCount != 0 {
					t.Fatal(p, err)
				}
				if _, err := os.Stat(filepath.Join(d.dir, "docs/b")); !errors.Is(err, os.ErrNotExist) {
					t.Fatal("partial installation", err)
				}
				for _, path := range []string{a, c} {
					if b, err := os.ReadFile(path); err != nil || string(b) != "held" {
						t.Fatal("lost edit", err)
					}
				}
				if err := os.WriteFile(a, first, 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.Rename(c, filepath.Join(d.dir, "preserved")); err != nil {
					t.Fatal(err)
				}
			}
			done, err := RecoverWithReport(d.dir, "")
			if err != nil || done.State != "replayed" || !done.Replayed || done.Pending || done.AlreadyInstalled != tc.already || done.InstalledCount != 3-tc.already || done.RemainingCount != 0 {
				t.Fatal(done, err)
			}
			idle, err := RecoverWithReport(d.dir, "")
			if err != nil || idle.State != "idle" || idle.Replayed || idle.EntryCount != 0 {
				t.Fatal(idle, err)
			}
		})
	}
}
