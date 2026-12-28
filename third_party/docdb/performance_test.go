package docdb

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// Each iteration creates the same 100 objects. Only the number of
// independently stored evidence files varies. Time the actual transaction,
// not session setup or fixture generation.
func BenchmarkBatchEvidence(b *testing.B) {
	for _, n := range []int{0, 25, 100} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			objects := make([]Doc, 100)
			for j := range objects {
				objects[j] = Doc{"id": fmt.Sprint("doc", j), "text": "测试段落"}
			}
			body := encoded(objects)
			b.ReportAllocs()
			for b.Loop() {
				b.StopTimer()
				dir := b.TempDir()
				cfg := []byte(`{"version":1,"collections":{"docs":{"files":"one.json","path":"$[*]"}}}`)
				if err := os.WriteFile(filepath.Join(dir, configName), cfg, 0600); err != nil {
					b.Fatal(err)
				}
				session, err := AcquireSession(dir, SessionOptions{})
				if err != nil {
					b.Fatal(err)
				}
				d, err := Open(dir)
				if err != nil {
					b.Fatal(err)
				}
				v, err := d.Worktree()
				if err != nil {
					b.Fatal(err)
				}
				batch := FileBatch{Files: map[string]FileWrite{"one.json": {IfMatch: "absent", Data: body}}}
				for _, obj := range objects[:n] {
					ev, err := v.PrepareEvidence(str(obj["id"]), "docs", obj)
					if err != nil {
						b.Fatal(err)
					}
					batch.Evidence = append(batch.Evidence, ev)
				}
				b.StartTimer()
				receipt, err := d.SaveFilesInSession(session.SessionToken, v, batch)
				b.StopTimer()
				if err != nil || !receipt.IndexReady || receipt.PathCount != n+1 || receipt.Warning != "" {
					b.Fatal(receipt, err)
				}
				if err := ReleaseSession(dir, session.SessionToken); err != nil {
					b.Fatal(err)
				}
				b.StartTimer()
			}
		})
	}
}

func BenchmarkSmallSaveWithMedia(b *testing.B) {
	dir := b.TempDir()
	for name, data := range map[string][]byte{
		"docdb.json": []byte(`{"version":1,"collections":{"docs":{"files":"a.json"}},"attachments":["*.bin"]}`),
		"a.json":     []byte(`{"id":"a","n":0}`),
		"clip.bin":   make([]byte, 32<<20),
	} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			b.Fatal(err)
		}
	}
	n := 0
	db, err := Open(dir)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		n++
		rev, err := db.FileRevision("a.json")
		if err != nil {
			b.Fatal(err)
		}
		res, err := db.Save(Op{Op: "update", ID: "a", Set: Doc{"n": n}, IfMatch: rev})
		if err != nil || !res.IndexReady || len(res.Paths) != 1 || res.Warning != "" {
			b.Fatal(res, err)
		}
	}
}

func BenchmarkRefreshFileStamps(b *testing.B) {
	dir := b.TempDir()
	cfg := []byte(`{"version":1,"collections":{"docs":{"files":"part-*.json"}}}`)
	if err := os.WriteFile(filepath.Join(dir, configName), cfg, 0600); err != nil {
		b.Fatal(err)
	}
	const count = 1000
	for j := range count {
		p := filepath.Join(dir, fmt.Sprintf("part-%04d.json", j))
		if err := os.WriteFile(p, encoded(Doc{"id": fmt.Sprint(j)}), 0600); err != nil {
			b.Fatal(err)
		}
	}
	d, err := Open(dir)
	if err != nil {
		b.Fatal(err)
	}
	if err := d.RefreshCached(); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if err := d.RefreshCached(); err != nil {
			b.Fatal(err)
		}
	}
	stats := d.LastScan()
	if stats.Read+stats.Reused != count+1 || len(d.view.objects) != count {
		b.Fatal(stats)
	}
}

func BenchmarkIndexedFind(b *testing.B) {
	rows := make([]Doc, 10000)
	for j := range rows {
		rows[j] = Doc{"id": fmt.Sprint(j), "key": fmt.Sprintf("k%d", j)}
	}
	idx, err := build(files{configName: []byte(`{"version":1,"collections":{"docs":{"files":"docs/*.json","path":"$[*]"}}}`), "docs/1.json": encoded(rows)}, nil)
	if err != nil || len(idx.list) != len(rows) {
		b.Fatal(err)
	}
	r := reader(idx, nil, true, nil)
	for name, q := range map[string]Query{
		"key":        {Collection: "docs", Filter: Doc{"key": "k150"}, CountOnly: true},
		"first_page": {Collection: "docs", Limit: 10},
	} {
		b.Run(name, func(b *testing.B) {
			page, err := r.Find(q)
			if err != nil || page.Total != map[string]int{"key": 1, "first_page": len(rows)}[name] {
				b.Fatal(page, err)
			}
			b.ReportAllocs()
			for b.Loop() {
				if _, err := r.Find(q); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkDiffDocuments(b *testing.B) {
	rows := make([]Doc, 10000)
	for j := range rows {
		rows[j] = Doc{"id": fmt.Sprint(j), "v": 1}
	}
	config := []byte(`{"version":1,"collections":{"docs":{"files":"docs","path":"$[*]"}}}`)
	before, err := build(files{configName: config, "docs": encoded(rows)}, nil)
	if err != nil {
		b.Fatal(err)
	}
	rows[5000]["v"] = 2
	after, err := build(files{configName: config, "docs": encoded(rows)}, before)
	if err != nil {
		b.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		filter DiffOptions
	}{
		{"single", DiffOptions{ID: "5000"}},
		{"all", DiffOptions{}},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				d, err := compareIndexes(before, after, tc.filter)
				if err != nil || d.ObjectCount != 1 || d.Objects[0].ID != "5000" {
					b.Fatal(d, err)
				}
			}
		})
	}
}

func BenchmarkPatchDocument(b *testing.B) {
	rows := make([]Doc, 2000)
	for j := range rows {
		rows[j] = Doc{"id": fmt.Sprint(j), "text": "灯亮了", "props": Doc{"color": "red", "count": 2}, "old": true}
	}
	f := files{configName: []byte(`{"version":1,"collections":{"rows":{"files":"doc","path":"$.rows[*]"}}}`), "doc": encoded(Doc{"rows": rows})}
	idx, err := build(f, nil)
	if err != nil || len(idx.list) != len(rows) {
		b.Fatal(err)
	}
	r := idx.objects["1500"]
	for _, tc := range []struct {
		name string
		op   Op
	}{
		{"single", Op{Set: Doc{"text": "灯灭了"}}},
		{"multiple", Op{Set: Doc{"text": "灯灭了", "props.count": 12, "props.color": "blue", "extra.x": "left", "extra.y": "right"}, Unset: []string{"old"}}},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				changed, err := update(f["doc"], r, idx.cfg, tc.op)
				if err != nil || len(changed) == 0 {
					b.Fatal(err)
				}
			}
		})
	}
}
