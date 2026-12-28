package docdb

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"testing"
)

func TestBoundaryTwoSources(t *testing.T) {
	dir := t.TempDir()
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	must(os.WriteFile(filepath.Join(dir, "docdb.json"), []byte(`{"version":1,"collections":{"sources":{"files":"sources/*.json"},"details":{"files":"details/*.md","scope":"internal","exposeOnRef":true}}}`), 0600))
	must(Init(dir))
	d, e := Open(dir)
	must(e)
	s, e := AcquireSession(dir, SessionOptions{})
	must(e)
	defer ReleaseSession(dir, s.SessionToken)
	v, e := d.Worktree()
	must(e)
	prep := func(text string) PreparedEvidence {
		ev, e := v.PrepareEvidence("item", "details", Doc{"id": "item", "text": text})
		must(e)
		return ev
	}
	a, b := prep("approved"), prep("other")
	src := func(id, key string) FileWrite {
		return FileWrite{IfMatch: "absent", Data: []byte(fmt.Sprintf(`{"id":%q,"refs":[{"kind":"uses","target":"item","basis":%q}]}`, id, key))}
	}
	_, e = d.SaveFilesInSession(s.SessionToken, v, FileBatch{Files: map[string]FileWrite{
		"sources/a.json": src("a", a.Digest()), "sources/b.json": src("b", b.Digest()),
		"details/item.md": {IfMatch: "absent", Data: []byte("<!-- docdb {\"id\":\"item\"} -->\napproved")},
	}, Evidence: []PreparedEvidence{a, b}})
	must(e)
	v, e = d.Worktree()
	must(e)
	read := func(allow bool) *Reader {
		return v.ReaderWithApprovedRefs(func(_ string, l Link) bool { return allow && l.From == "a" && l.Basis == a.Digest() })
	}
	t.Run("no_approval", func(t *testing.T) {
		if _, e := read(false).Basis("b", "item", "uses"); !errors.Is(e, ErrNotFound) {
			t.Fatal(e)
		}
	})
	t.Run("approved_source", func(t *testing.T) {
		m, e := read(true).Basis("a", "item", "uses")
		if e != nil || m["data"].(Doc)["text"] != "approved" {
			t.Fatal(m, e)
		}
	})
	t.Run("other_source", func(t *testing.T) {
		m, e := read(true).Basis("b", "item", "uses")
		if !errors.Is(e, ErrNotFound) {
			t.Errorf("unapproved second source returned data=%v, err=%v", m["data"], e)
		}
	})
	r := read(true)
	m, e := r.Get("b")
	must(e)
	if m["references"] != nil || string(encoded(m["data"].(Doc)["refs"])) != "[]" {
		t.Fatal(m)
	}
	ids, e := r.IncomingIDs("item", PageOptions{})
	must(e)
	if ids.Total != 1 || ids.Items[0] != "a" {
		t.Fatal(ids)
	}
	stats, e := r.Stats()
	must(e)
	if stats.References != 1 || stats.Objects != 3 {
		t.Fatal(stats)
	}
	for _, depth := range []int{1, 3} {
		out, e := r.Refs("b", RefQuery{Direction: "outgoing", Depth: depth})
		must(e)
		if out.Total != 0 {
			t.Fatal(out)
		}
		in, e := r.Refs("item", RefQuery{Depth: depth})
		must(e)
		if in.Total != 1 {
			t.Fatal(in)
		}
	}
	q := Query{Filter: Doc{"$refsChanged": true}}
	hidden, e := r.Find(q)
	must(e)
	if hidden.Total != 0 {
		t.Fatal(hidden)
	}
	other := v.ReaderWithApprovedRefs(func(_ string, l Link) bool { return l.From == "b" })
	pinned, e := other.Basis("b", "item", "uses")
	must(e)
	if pinned["data"].(Doc)["text"] != "other" {
		t.Fatal(pinned)
	}
	changed, e := other.Find(q)
	must(e)
	if changed.Total != 1 || changed.Items[0]["id"] != "b" {
		t.Fatal(changed)
	}
	p, e := r.Find(Query{Limit: 1})
	must(e)
	if _, e = other.Find(Query{Limit: 1, Cursor: p.Next}); !errors.Is(e, ErrInvalidCursor) {
		t.Fatal(e)
	}
	review, e := d.Review()
	must(e)
	_, e = d.CommitInSession(s.SessionToken, review.Token, "snapshot")
	must(e)
	history, e := d.At("v1")
	must(e)
	if _, e = history.Get("item"); !errors.Is(e, ErrNotFound) {
		t.Fatal(e)
	}
	old, e := d.WorktreeAt("v1")
	must(e)
	grant := old.ReaderWithApprovedRefs(func(_ string, l Link) bool { return l.From == "a" })
	_, e = grant.Basis("a", "item", "uses")
	must(e)
	if _, e = grant.Basis("b", "item", "uses"); !errors.Is(e, ErrNotFound) {
		t.Fatal(e)
	}
	if _, e = d.SaveFilesInSession(s.SessionToken, old, FileBatch{}); !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
	must(os.WriteFile(filepath.Join(dir, "details/item.md"), []byte("<!-- docdb {\"id\":\"item\"} -->\nprivate change"), 0600))
	diff, e := d.ScopedDiff(DiffOptions{From: "v1", To: "work"})
	must(e)
	if diff.ObjectCount != 0 || diff.FileCount != 0 {
		t.Fatal(diff)
	}

	// Reusing the exact pin under another kind does not reuse its grant.
	raw := fmt.Sprintf(`{"id":"a","refs":[{"kind":"uses","target":"item","basis":%q},{"kind":"other","target":"item","basis":%q},{"kind":"self","target":"a"},{"kind":"next","target":"b"}]}`, a.Digest(), a.Digest())
	must(os.WriteFile(filepath.Join(dir, "sources/a.json"), []byte(raw), 0600))
	d, e = Open(dir)
	must(e)
	v, e = d.Worktree()
	must(e)
	limited := v.ReaderWithApprovedRefs(func(_ string, l Link) bool { return l.From == "a" && l.Kind == "uses" })
	if _, e = limited.Basis("a", "item", "other"); !errors.Is(e, ErrNotFound) {
		t.Fatal(e)
	}
	_, e = limited.Basis("a", "item", "")
	must(e)
	hops, e := limited.Refs("a", RefQuery{Direction: "outgoing", Depth: 3, Kinds: []string{"other", "self", "next", "uses"}})
	must(e)
	if hops.Total != 2 {
		t.Fatal(hops)
	}
	restricted, e := limited.Refs("a", RefQuery{Direction: "outgoing", Depth: 3, Kinds: []string{"other", "self", "next"}})
	must(e)
	if restricted.Total != 1 || restricted.Items[0]["id"] != "b" {
		t.Fatal(restricted)
	}
}
