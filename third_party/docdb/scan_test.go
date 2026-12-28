package docdb

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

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
