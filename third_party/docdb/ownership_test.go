package docdb

import (
	"bytes"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func validIndex(t *testing.T, f files) *index {
	t.Helper()
	i, err := build(f, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(i.diagnostics) > 0 {
		t.Fatal(i.diagnostics)
	}
	return i
}

func TestPatchOwnership(t *testing.T) {
	f := files{
		configName:  []byte(`{"version":1,"collections":{"books":{"files":"book.json"},"pages":{"files":"book.json","path":"$.chapter.pages[*]"}}}`),
		"book.json": []byte(`{"id":"book","title":"ok"}`),
	}
	i := validIndex(t, f)
	for _, tc := range []struct {
		name string
		set  Doc
	}{
		{"intervening_field", Doc{"a": Doc{}, "a-": true, "a.b": 1}},
		{"create_mapped_array", Doc{"chapter.pages": []any{Doc{"id": "page"}}}},
		{"create_mapped_container", Doc{"chapter": Doc{"pages": []any{Doc{"id": "page"}}}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := maps.Clone(f)
			err := applyOp(i, f, out, Op{Op: "update", ID: "book", IfMatch: i.revision("book.json"), Set: tc.set})
			if err == nil {
				t.Fatalf("accepted ambiguous or unowned patch: %s", out["book.json"])
			}
		})
	}
	out := maps.Clone(f)
	if err := applyOp(i, f, out, Op{Op: "update", ID: "book", IfMatch: i.revision("book.json"), Set: Doc{"chapter.title": "yes", "a.b": 1, "a.c": 2}}); err != nil {
		t.Fatal(err)
	}
}

func TestRestoreExplicitParent(t *testing.T) {
	const cfg = `{"version":1,"collections":{"pages":{"files":"*.pages","path":"$[*]","parentField":"parent"},"notes":{"files":"*.md","parentField":"parent"}}}`
	t.Run("flat arrays", func(t *testing.T) {
		for _, tc := range []struct{ name, parents, old, now, want string }{
			{"same file", "", `[{"id":"p"},{"id":"x","parent":"p"},{"id":"y","parent":"p"}]`, `[{"id":"p"},{"id":"y","parent":"p"}]`, "p,x,y"},
			{"separate file", `[{"id":"p"}]`, `[{"id":"x","parent":"p"},{"id":"y","parent":"p"}]`, `[{"id":"y","parent":"p"}]`, "x,y"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				f := files{configName: []byte(cfg), "children.pages": []byte(tc.old)}
				if tc.parents != "" {
					f["root.pages"] = []byte(tc.parents)
				}
				old := validIndex(t, f)
				work := maps.Clone(f)
				work["children.pages"] = []byte(tc.now)
				now := validIndex(t, work)
				out := maps.Clone(work)
				if err := restoreObject(old, now, "x", out); err != nil {
					t.Fatal(err)
				}
				got := validIndex(t, out)
				ids := ""
				for _, r := range got.parsed["children.pages"].records {
					if ids != "" {
						ids += ","
					}
					ids += r.id
				}
				if ids != tc.want || !bytes.Equal(work["root.pages"], out["root.pages"]) {
					t.Fatal(ids)
				}
			})
		}
	})
	t.Run("Markdown", func(t *testing.T) {
		f := files{configName: []byte(cfg), "root.pages": []byte(`[{"id":"a"},{"id":"b"}]`), "doc.md": []byte("<!-- docdb {\"id\":\"x\",\"parent\":\"a\"} -->\nold")}
		old := validIndex(t, f)
		work := maps.Clone(f)
		work["doc.md"] = []byte("<!-- docdb {\"id\":\"x\",\"parent\":\"b\"} -->\nnew")
		out := maps.Clone(work)
		if err := restoreObject(old, validIndex(t, work), "x", out); err != nil {
			t.Fatal(err)
		}
		x := validIndex(t, out).objects["x"]
		if x.parent != "b" || x.data["text"] != "old" {
			t.Fatal(x.data)
		}
	})
}

func TestPinPreservesModifiedEvidence(t *testing.T) {
	dir := t.TempDir()
	fixture := files{
		configName:  []byte(`{"version":1,"collections":{"docs":{"files":"docs.json","path":"$[*]"}}}`),
		"docs.json": []byte(`[{"id":"a","refs":[{"target":"b","kind":"use"}]},{"id":"b","text":"original"}]`),
	}
	for p, b := range fixture {
		if err := os.WriteFile(filepath.Join(dir, p), b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	d, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	pin := func() error {
		op, err := d.Admin().PinOp("a", "b", "use")
		if err != nil {
			return err
		}
		_, err = d.Save(op)
		return err
	}
	if err := pin(); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, snapshotDir, d.view.out["a"][0].Basis+".json")
	if err := os.WriteFile(p, []byte("unreviewed"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := d.Refresh(); err != nil {
		t.Fatal(err)
	}
	err = pin()
	b, readErr := os.ReadFile(p)
	if !errors.Is(err, ErrConflict) || readErr != nil || string(b) != "unreviewed" {
		t.Fatalf("pin error %v, evidence %q, read error %v", err, b, readErr)
	}
}

func TestRestoreInterleavedArray(t *testing.T) {
	dir := t.TempDir()
	const config = `{"version":1,"collections":{
		"episodes":{"files":"items","path":"$[*]","match":{"kind":"episode"}},
		"shots":{"files":"items","path":"$[*]","parentField":"parent","match":{"kind":"shot"}}
	}}`
	data := []byte(`[
		{"id":"e1","kind":"episode"},
		{"id":"s1","kind":"shot","parent":"e1"},
		{"id":"e2","kind":"episode"},
		{"id":"s2","kind":"shot","parent":"e2"}
	]`)
	for name, body := range map[string][]byte{configName: []byte(config), "items": data} {
		if err := os.WriteFile(filepath.Join(dir, name), body, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := Init(dir); err != nil {
		t.Fatal(err)
	}
	db, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	review, err := db.Review()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Commit(review.Token, "array"); err != nil {
		t.Fatal(err)
	}
	rev := digest(data)
	if _, err := db.Save(Op{Op: "delete", ID: "s1", IfMatch: rev}, Op{Op: "update", ID: "s2", Set: Doc{"keep": true}, IfMatch: rev}); err != nil {
		t.Fatal(err)
	}
	req := RestoreRequest{Version: "v1", ID: "s1"}
	plan, err := db.PlanRestore(req)
	if err != nil || plan.Preview.ObjectCount != 1 || len(plan.Preview.Objects) != 1 ||
		plan.Preview.Objects[0].After == nil || plan.Preview.Objects[0].After.Pointer != "/1" {
		t.Fatalf("wrong preview: %+v %v", plan.Preview.Objects, err)
	}
	if _, err := db.Restore(req, plan.Token); err != nil {
		t.Fatal(err)
	}
	for j, id := range []string{"e1", "s1", "e2", "s2"} {
		if obj := db.view.objects[id]; obj == nil || obj.order != j {
			t.Fatalf("wrong position for %s, file %s", id, db.view.files["items"])
		}
	}
	if db.view.objects["s2"].data["keep"] != true {
		t.Fatal("lost independent change")
	}
}

func TestRestoreIgnoresMovedNeighbor(t *testing.T) {
	const cfg = `{"version":1,"collections":{
		"groups":{"files":"items","path":"$[*]"},
		"nodes":{"files":"items","path":"$[*].nodes[*]","parentField":"parent"}
	}}`
	old := validIndex(t, files{configName: []byte(cfg), "items": []byte(`[
		{"id":"a","nodes":[{"id":"x","parent":"a"},{"id":"y","parent":"a"},{"id":"z","parent":"a"}]},
		{"id":"b","nodes":[]}
	]`)})
	now := validIndex(t, files{configName: []byte(cfg), "items": []byte(`[
		{"id":"b","nodes":[{"id":"y","parent":"a"}]},
		{"id":"a","nodes":[{"id":"z","parent":"a"}]}
	]`)})
	f := maps.Clone(now.files)
	if err := restoreObject(old, now, "x", f); err != nil {
		t.Fatal(err)
	}
	got := validIndex(t, f)
	if pointer(got.objects["x"].loc) != "/1/nodes/0" || pointer(got.objects["y"].loc) != "/0/nodes/0" {
		t.Fatalf("wrong array: %s", f["items"])
	}
}

func TestUpdateRejectsStaleLocation(t *testing.T) {
	const cfg = `{"version":1,"collections":{"items":{"files":"doc","path":"$[*]","idField":"uid"}}}`
	i := validIndex(t, files{configName: []byte(cfg), "doc": []byte(`[{"uid":"a"},{"uid":"b"}]`)})
	reordered := []byte(`[{"uid":"b"},{"uid":"a"}]`)
	if b, err := update(reordered, i.objects["a"], i.cfg, Op{Set: Doc{"text": "changed"}}); !errors.Is(err, ErrConflict) || b != nil {
		t.Fatalf("stale location edited the wrong record: %q, %v", b, err)
	}
}

// The old full-document patch is an independent oracle for the new
// record-local selection. Compare every byte, including adjacent records.
func FuzzRecordPatch(f *testing.F) {
	f.Add("prefix", "灯亮了", true)
	f.Add("[]{}\"\\", "\n中🪟", false)
	f.Add("", "", true)
	cfg, err := config([]byte(`{"version":1,"collections":{"items":{"files":"doc","path":"$.groups[*].items[*]"}}}`))
	if err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, neighbor, text string, atEnd bool) {
		if len(neighbor)+len(text) > 8192 {
			return
		}
		other := "{\"id\":\"a\",\"marker\":" + encodedString(neighbor) + ",\"n\":-1.23e+045}"
		entry := "{\r\n\"id\" : \"target\", \"meta\":{\"count\": 1.0}, \"old\": 0 }"
		items, pos := entry+" ,\t"+other, "0"
		if atEnd {
			items, pos = other+" ,\t"+entry, "1"
		}
		b := []byte(" { \"skipped\": 1e10000, \"groups\":[{}, {\"key\":0,\"it\\u0065ms\" : [\r\n  " + items + "  ]} ] } \n")
		r := &record{id: "target", col: "items", file: "doc", loc: []string{"groups", "1", "items", pos}}
		op := Op{Set: Doc{"meta.count": 2, "meta.title": text, "new.deep": neighbor}, Unset: []string{"old"}}
		orig := bytes.Clone(b)
		got, err := update(b, r, cfg, op)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(b, orig) {
			t.Fatal("changed the original file buffer")
		}
		want := b
		for _, k := range []string{"meta.count", "meta.title", "new.deep", "old"} {
			value, set := op.Set[k]
			want, err = patch(want, append(slices.Clone(r.loc), strings.Split(k, ".")...), value, !set)
			if err != nil {
				t.Fatal(err)
			}
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("got %q, want %q", got, want)
		}
	})
}
