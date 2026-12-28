package docdb

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestInventoryEntriesUseOpenDirectory(t *testing.T) {
	parent := t.TempDir()
	dir := filepath.Join(parent, "docs")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for n := range 80 {
		name := filepath.Join(dir, fmt.Sprintf("文档 %02d.json", n))
		if err := os.WriteFile(name, []byte(fmt.Sprint(n)), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "nested"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("文档 00.json", filepath.Join(dir, "link.json")); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	// A path-based stat would now observe the replacement directory.
	moved := filepath.Join(parent, "moved")
	if err := os.Rename(dir, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	entries, err := inventoryEntries(f)
	if err != nil || len(entries) != 82 {
		t.Fatalf("got %d entries: %v", len(entries), err)
	}
	for j, entry := range entries {
		if entry.err != nil || entry.name == "" || j > 0 && entry.name <= entries[j-1].name {
			t.Fatalf("bad entry at %d: %+v", j, entry)
		}
		info, err := os.Lstat(filepath.Join(moved, entry.name))
		if err != nil {
			t.Fatal(err)
		}
		kind := uint32(unix.S_IFREG)
		if info.Mode()&os.ModeSymlink != 0 {
			kind = unix.S_IFLNK
		} else if info.IsDir() {
			kind = unix.S_IFDIR
		}
		if entry.kind != kind || entry.stamp != stampOf(info) {
			t.Fatalf("incorrect metadata for %q: %+v vs %+v", entry.name, entry, stampOf(info))
		}
	}
}

func TestExternalChanges(t *testing.T) {
	dir := t.TempDir()
	write := func(p, body string) {
		t.Helper()
		if e := os.MkdirAll(filepath.Join(dir, filepath.Dir(p)), 0755); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(filepath.Join(dir, p), []byte(body), 0644); e != nil {
			t.Fatal(e)
		}
	}
	write("docdb.json", `{"version":1,"collections":{"docs":{"files":"docs/*.json"}}}`)
	write("docs/a.json", `{"id":"a","text":"one"}`)
	write("docs/b.json", `{"id":"b","text":"two"}`)
	d, e := Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	fp := d.view.fingerprint
	refresh := func(what string, changed bool) {
		t.Helper()
		// Ensure ctime/mtime move past the reuse cutoff.
		time.Sleep(2 * time.Millisecond)
		if e := d.RefreshCached(); e != nil {
			t.Fatalf("%s: %v", what, e)
		}
		if changed && d.view.fingerprint == fp {
			t.Fatalf("%s: fingerprint unchanged, external change missed", what)
		}
		if !changed && d.view.fingerprint != fp {
			t.Fatalf("%s: fingerprint changed without content change", what)
		}
		fp = d.view.fingerprint
	}
	refresh("unchanged", false)
	// Touch only: same bytes, new mtime.
	p := filepath.Join(dir, "docs/a.json")
	now := time.Now().Add(time.Second)
	if e := os.Chtimes(p, now, now); e != nil {
		t.Fatal(e)
	}
	refresh("touch", false)
	// In-place edit, same size.
	write("docs/a.json", `{"id":"a","text":"ONE"}`)
	refresh("edit", true)
	if got := string(d.view.files["docs/a.json"]); got != `{"id":"a","text":"ONE"}` {
		t.Fatalf("edit content = %s", got)
	}
	// Add.
	write("docs/c.json", `{"id":"c","text":"three"}`)
	refresh("add", true)
	// Rename.
	if e := os.Rename(filepath.Join(dir, "docs/c.json"), filepath.Join(dir, "docs/d.json")); e != nil {
		t.Fatal(e)
	}
	refresh("rename", true)
	if _, ok := d.view.files["docs/c.json"]; ok {
		t.Fatal("renamed-away file still present")
	}
	if _, ok := d.view.files["docs/d.json"]; !ok {
		t.Fatal("renamed file missing")
	}
	// Delete.
	if e := os.Remove(filepath.Join(dir, "docs/b.json")); e != nil {
		t.Fatal(e)
	}
	refresh("delete", true)
	// Replace whole directory with same names/sizes, different content.
	if e := os.RemoveAll(filepath.Join(dir, "docs")); e != nil {
		t.Fatal(e)
	}
	write("docs/a.json", `{"id":"a","text":"ZZZ"}`)
	write("docs/d.json", `{"id":"c","text":"three"}`)
	refresh("dir replace", true)
	if got := string(d.view.files["docs/a.json"]); got != `{"id":"a","text":"ZZZ"}` {
		t.Fatalf("dir replace content = %s", got)
	}
	// Symlink managed file must error, as before.
	if e := os.Symlink("a.json", filepath.Join(dir, "docs/link.json")); e != nil {
		t.Fatal(e)
	}
	time.Sleep(2 * time.Millisecond)
	if e := d.RefreshCached(); e == nil {
		t.Fatal("symlink managed file accepted")
	}
}
