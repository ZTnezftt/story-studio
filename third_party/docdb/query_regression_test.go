package docdb

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestDecimalOrders(t *testing.T) {
	groups := [][]string{
		{"-1e100000000000000000000", "-10e99999999999999999999"},
		{"-1e1000002"}, {"-9e1000001"}, {"-1", "-1.0", "-0.1E+01"},
		{"-1e-1000002"}, {"-0", "0.0", "0e10000000000"},
		{"1e-10000000000000000000"}, {"1e-1000002", "0.1E-1000001"},
		{"0.1", "0.10"}, {"0.1000000001"}, {"1.101"}, {"1.11"},
		{"9007199254740992"}, {"9007199254740993"}, {"18446744073709551615"},
		{"9e1000001"}, {"1e1000002", "100e1000000"},
		{"1e100000000000000000000", "10e99999999999999999999"},
	}
	for i, left := range groups {
		for j, right := range groups {
			for _, a := range left {
				for _, b := range right {
					c := cmpNumber(json.Number(a), json.Number(b))
					if (c < 0) != (i < j) || (c > 0) != (i > j) {
						t.Fatalf("compare(%s,%s) = %d for ranks %d vs %d", a, b, c, i, j)
					}
				}
			}
		}
	}
}

func TestDecimalFilterAndSort(t *testing.T) {
	i := validIndex(t, files{
		configName: []byte(`{"version":1,"collections":{"rows":{"files":"rows","path":"$[*]"}}}`),
		"rows":     []byte(`[{"id":"a","value":1e1000002},{"id":"b","value":9e1000001},{"id":"c","value":10e1000001},{"id":"d","value":-1e-1000002}]`),
	})
	r := reader(i, nil, true, nil)
	for _, test := range []struct {
		filter Doc
		ids    []string
	}{
		{nil, []string{"d", "b", "a", "c"}},
		{Doc{"value": json.Number("1e1000002")}, []string{"a", "c"}},
		{Doc{"value": Doc{"$lt": json.Number("1e1000002")}}, []string{"d", "b"}},
	} {
		page, err := r.Find(Query{Sort: []string{"value"}, Filter: test.filter})
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, row := range page.Items {
			ids = append(ids, str(row["id"]))
		}
		if !slices.Equal(ids, test.ids) {
			t.Fatalf("%v: %v vs %v", test.filter, ids, test.ids)
		}
	}
}

func TestReservedCollectionFields(t *testing.T) {
	for _, c := range []Collection{
		{Files: "a.json", ParentField: "id"},
		{Files: "a.json", ParentField: "refs"},
		{Files: "a.json", ParentField: "parent", Inherit: []string{"parent"}},
		{Files: "a.md", IDField: "text"},
		{Files: "a.md", RefsField: "text"},
		{Files: "a.md", ParentField: "text"},
	} {
		if _, err := config(encoded(Config{Version: 1, Collections: map[string]Collection{"docs": c}})); err == nil {
			t.Errorf("accepted colliding fields in %+v", c)
		}
	}
}

func graphReader(t testing.TB, n int) *Reader {
	t.Helper()
	rows := make([]Doc, n)
	for j := range rows {
		rows[j] = Doc{"id": fmt.Sprintf("n%d", j), "title": fmt.Sprintf("node%d", j)}
		if j > 0 {
			rows[j]["refs"] = []Doc{{"target": fmt.Sprintf("n%d", (j-1)/2), "kind": "edge"}}
		}
	}
	i, err := build(files{configName: []byte(`{"version":1,"collections":{"rows":{"files":"rows","path":"$[*]"}}}`), "rows": encoded(rows)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return reader(i, nil, true, nil)
}

func BenchmarkGraphQueries(b *testing.B) {
	r := graphReader(b, 10000)
	b.Run("refs", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			page, err := r.Refs("n0", RefQuery{Depth: 32, Limit: 10})
			if err != nil || page.Total != 9999 {
				b.Fatal(err, page.Total)
			}
		}
	})
	b.Run("context", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			page, err := r.Context("n5000", 2, "title")
			if err != nil || page.Total != 5 {
				b.Fatal(err, page.Total)
			}
		}
	})
}

func TestGraphPathsAndContext(t *testing.T) {
	i := validIndex(t, files{
		configName: []byte(`{"version":1,"collections":{"docs":{"files":"docs","path":"$[*]"},"private":{"files":"private","scope":"internal"}}}`),
		"docs": []byte(`[
			{"id":"a","refs":[{"kind":"use","target":"b"},{"kind":"use","target":"c"},{"kind":"use","target":"hidden"}]},
			{"id":"b","refs":[{"kind":"use","target":"d"}]},
			{"id":"c","refs":[{"kind":"use","target":"d"}]},
			{"id":"d","refs":[{"kind":"use","target":"a"}]}
		]`),
		"private": []byte(`{"id":"hidden","refs":[{"kind":"use","target":"d"}]}`),
	})
	r := reader(i, nil, false, nil)
	for _, tc := range []struct {
		from, direction string
		ids             []string
		path            []string
	}{
		{"a", "outgoing", []string{"b", "c", "d"}, []string{"a-b", "b-d"}},
		{"d", "incoming", []string{"b", "c", "a"}, []string{"b-d", "a-b"}},
	} {
		q := RefQuery{Depth: 32, Limit: 1, Direction: tc.direction, Kinds: []string{"use"}}
		for j, want := range tc.ids {
			page, err := r.Refs(tc.from, q)
			if err != nil || page.Total != 3 || len(page.Items) != 1 || page.Items[0]["id"] != want || page.HasMore != (j < 2) {
				t.Fatal(page, err)
			}
			via := page.Items[0]["via"].([]Link)
			if page.Items[0]["depth"] != len(via) || page.Items[0]["status"] != "untracked" {
				t.Fatal(page)
			}
			if j == 2 {
				var path []string
				for _, edge := range via {
					path = append(path, edge.From+"-"+edge.To)
				}
				if !slices.Equal(path, tc.path) {
					t.Fatal(path)
				}
			}
			via[0].From = "mutated"
			q.Cursor = page.Next
		}
	}
	for _, tc := range []struct {
		id     string
		radius int
		ids    []string
		first  int
	}{
		{"a", 1, []string{"a", "b"}, 0}, {"c", 1, []string{"b", "c", "d"}, -1}, {"d", 0, []string{"d"}, 0}, {"d", 50, []string{"a", "b", "c", "d"}, -3},
	} {
		q := ContextOptions{Radius: tc.radius, PageOptions: PageOptions{Limit: 1}}
		for j, want := range tc.ids {
			page, err := r.ContextPage(tc.id, q)
			if err != nil || page.Total != len(tc.ids) || len(page.Items) != 1 || page.Items[0]["id"] != want || page.Items[0]["offset"] != tc.first+j {
				t.Fatal(page, err)
			}
			q.Cursor = page.Next
		}
	}
}

func TestDiffNestedEmptyKey(t *testing.T) {
	makeIndex := func(n int) *index {
		return validIndex(t, files{configName: []byte(`{"version":1,"collections":{"docs":{"files":"row"}}}`), "row": encoded(Doc{"id": "a", "data": Doc{"": n}})})
	}
	d, err := compareIndexes(makeIndex(1), makeIndex(2), DiffOptions{})
	if err != nil || d.ObjectCount != 1 || !slices.Equal(d.Objects[0].Fields, []string{"data."}) {
		t.Fatalf("nested empty JSON key edit vanished: %+v %v", d, err)
	}
}

func FuzzSiblingChanges(f *testing.F) {
	f.Add([]byte{1, 2, 3, 4}, []byte{8, 1, 4, 3})
	f.Add([]byte{0, 1, 2}, []byte{128, 2, 1, 3})
	f.Add([]byte{4, 8, 3}, []byte{1, 4, 8, 2, 3})
	f.Fuzz(func(t *testing.T, left, right []byte) {
		makeIndex := func(in []byte) *index {
			i := &index{objects: map[string]*record{}, groups: map[string][]*record{}}
			for _, b := range in[:min(len(in), 64)] {
				id := fmt.Sprint(b % 64)
				if i.objects[id] != nil {
					continue
				}
				x := &record{col: "docs", id: id, file: "rows"}
				if b&128 != 0 {
					x.parent = "other"
				}
				if b&64 != 0 {
					x.file = "another"
					x.loc = []string{"list", "0"}
				}
				i.objects[id] = x
				i.groups[x.group()] = append(i.groups[x.group()], x)
			}
			return i
		}
		a, b := makeIndex(left), makeIndex(right)
		rank := func(i, j *index, target *record) int {
			n := 0
			for _, x := range i.groups[target.group()] {
				if x == target {
					return n
				}
				if other := j.objects[x.id]; other != nil && other.group() == x.group() {
					n++
				}
			}
			return -1
		}
		want := map[string]bool{}
		for id, x := range a.objects {
			y := b.objects[id]
			if y != nil && x.group() == y.group() && rank(a, b, x) != rank(b, a, y) {
				want[id] = true
			}
		}
		got := map[string]bool{}
		visitObjectChanges(a, b, DiffOptions{}, func(c ObjectChange, _, _ *record) {
			if slices.Contains(c.Changes, "reordered") {
				got[c.ID] = true
			}
		})
		if !maps.Equal(got, want) {
			t.Fatalf("reordered %v, expected %v", got, want)
		}
		for id := range a.objects {
			found := false
			visitObjectChanges(a, b, DiffOptions{ID: id}, func(c ObjectChange, _, _ *record) {
				if c.ID != id {
					t.Fatal("unexpected change", c)
				}
				found = slices.Contains(c.Changes, "reordered")
			})
			if found != want[id] {
				t.Fatalf("wrong single-object ordering for %s", id)
			}
		}
	})
}

func TestStatsVisiblePagesAndAttachmentRefresh(t *testing.T) {
	dir := t.TempDir()
	cfg := Config{Version: 1, Collections: map[string]Collection{}, Attachments: []string{"clip.bin"}}
	var rows []Doc
	for j := 0; j < 70; j++ {
		name := fmt.Sprintf("category-%02d-long-name", j)
		cfg.Collections[name] = Collection{Files: "rows", Path: "$[*]", Match: Doc{"kind": name}}
		rows = append(rows, Doc{"id": fmt.Sprint(j), "kind": name})
	}
	for p, b := range map[string][]byte{configName: encoded(cfg), "rows": encoded(rows), "clip.bin": []byte("a")} {
		if err := os.WriteFile(filepath.Join(dir, p), b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	s, err := OpenReadOnly(dir)
	if err != nil {
		t.Fatal(err)
	}
	if s.view.fingerprint != openStream(t, dir).view.fingerprint {
		t.Fatal("attachment digest missing from read-only view")
	}
	q := PageOptions{Limit: 500, MaxBytes: 1024}
	before, err := s.Admin().StatsPage(q)
	if err != nil || before.Next == "" {
		t.Fatal(before, err)
	}
	got := map[string]int{}
	original := s.Reader()
	for page := 0; ; page++ {
		st, err := s.Reader().StatsPage(q)
		if err != nil || st.Objects != len(rows) || st.CollectionCount != len(rows) || len(encoded(st))+1 > q.MaxBytes || len(st.Collections) == 0 {
			t.Fatal(st, err)
		}
		for k, v := range st.Collections {
			if got[k] != 0 || v != 1 {
				t.Fatal("incorrect count", k, v)
			}
			got[k] = v
		}
		if !st.HasMore {
			break
		}
		if st.Next == "" || page >= len(rows) {
			t.Fatal("no progress")
		}
		q.Cursor = st.Next
		if page == 0 {
			if err := os.WriteFile(filepath.Join(dir, "clip.bin"), []byte("b"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := s.Refresh(); err != nil {
				t.Fatal(err)
			}
			if s.view.fingerprint != openStream(t, dir).view.fingerprint {
				t.Fatal("stale attachment digest")
			}
			if _, err := s.Admin().StatsPage(PageOptions{Limit: q.Limit, MaxBytes: q.MaxBytes, Cursor: before.Next}); !errors.Is(err, ErrInvalidCursor) {
				t.Fatal("admin cursor not invalidated", err)
			}
			if _, err := original.StatsPage(q); err != nil {
				t.Fatal("old reader changed", err)
			}
		}
	}
	if len(got) != len(rows) {
		t.Fatal("lost page", len(got))
	}
}
