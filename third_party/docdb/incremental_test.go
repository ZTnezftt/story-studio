package docdb

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"maps"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"
)

func TestSaveScansAndExternalConflicts(t *testing.T) {
	dir := t.TempDir()
	write := func(p, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, p), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(configName, `{"version":1,"collections":{"docs":{"files":"a.json"}},"attachments":["*.bin"]}`)
	write("a.json", `{"id":"a","n":0}`)
	write("clip.bin", "old")
	time.Sleep(3 * time.Millisecond)
	d, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	old, err := d.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	save := func(n int) (Receipt, error) {
		rev, err := d.FileRevision("a.json")
		if err != nil {
			t.Fatal(err)
		}
		return d.Save(Op{Op: "update", ID: "a", IfMatch: rev, Set: Doc{"n": n}})
	}
	reliable := d.stamps["clip.bin"].reliable()
	if res, err := save(1); err != nil || !res.IndexReady || res.Warning != "" {
		t.Fatal(res, err)
	}
	before, after := d.LastSaveScans()
	if before.Read+before.Reused != 3 || after.Read+after.Reused != 3 || after.Read < 2 ||
		reliable && (before.Reused < 1 || after.Reused != 1) {
		t.Fatal(before, after)
	}
	clip := filepath.Join(dir, "clip.bin")
	info, err := os.Stat(clip)
	if err != nil {
		t.Fatal(err)
	}
	write("clip.bin", "new")
	if err := os.Chtimes(clip, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	if _, err = save(2); !errors.Is(err, ErrConflict) {
		t.Fatalf("missed external edit: %v", err)
	}
	if err = d.RefreshCached(); err != nil {
		t.Fatal(err)
	}
	write("extra.bin", "added")
	if _, err = save(2); !errors.Is(err, ErrConflict) {
		t.Fatalf("missed addition: %v", err)
	}
	if err = d.RefreshCached(); err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(filepath.Join(dir, "extra.bin")); err != nil {
		t.Fatal(err)
	}
	if _, err = save(2); !errors.Is(err, ErrConflict) {
		t.Fatalf("missed removal: %v", err)
	}
	if err = d.RefreshCached(); err != nil {
		t.Fatal(err)
	}
	d.fault = func(at string) error {
		if at == "after-save" {
			write("clip.bin", "ext")
		}
		return nil
	}
	if res, err := save(2); err != nil || !res.IndexReady || res.Warning == "" {
		t.Fatal(res, err)
	}
	if b, err := old.Read("clip.bin"); err != nil || string(b) != "old" {
		t.Fatal(string(b), err)
	}
	if string(d.view.files["clip.bin"]) != "ext" {
		t.Fatal("stale post-save index")
	}
	fp := d.view.fingerprint
	if err = d.Rebuild(); err != nil || fp != d.view.fingerprint || d.LastScan().Reused != 0 {
		t.Fatal("full rebuild diverged", err)
	}
}

func TestFindPostings(t *testing.T) {
	f := files{
		configName:    []byte(`{"version":1,"collections":{"docs":{"files":"d*.json","path":"$[*]","parentField":"parent"},"private":{"files":"hidden.json","scope":"internal"}}}`),
		"d1.json":     []byte(`[{"id":"z","parent":"root","key":[["one"],"one"]},{"id":"root"},{"id":"a","parent":"root","key":"one"}]`),
		"d2.json":     []byte(`[{"id":"b","key":"one","parent":"hidden"},{"id":"c","parent":"root","key":3}]`),
		"hidden.json": []byte(`{"id":"hidden","key":"one"}`),
	}
	i, err := build(f, nil)
	if err != nil || len(i.list) != 6 {
		t.Fatal(err)
	}
	public := reader(i, nil, false, nil)
	admin := reader(i, nil, true, nil)
	q := Query{Collection: "docs", Path: "d1.json", Parent: "root", Fields: []string{"key"}, Limit: 1}
	// Readers of the same snapshot share postings, never their permissions.
	var wg sync.WaitGroup
	for n := 0; n < 12; n++ {
		wg.Go(func() {
			r, want := public, 3
			if n%2 == 0 {
				r, want = admin, 4
			}
			p, err := r.Find(Query{Filter: Doc{"key": Doc{"$eq": "one"}}, CountOnly: true})
			if err != nil || p.Total != want {
				t.Error(p, err)
			}
			p, err = r.Find(q)
			if err != nil || p.Total != 2 || len(p.Items) != 1 || p.Items[0]["id"] != "a" || p.Next == "" {
				t.Error(p, err)
				return
			}
			next := q
			next.Cursor = p.Next
			p, err = r.Find(next)
			if err != nil || p.Total != 2 || len(p.Items) != 1 || p.Items[0]["id"] != "z" || p.HasMore {
				t.Error(p, err)
			}
		})
	}
	wg.Wait()
	for _, tc := range []struct {
		q    Query
		want int
	}{
		{Query{Parent: "hidden"}, 0},
		{Query{Filter: Doc{"key": "one"}, Parent: "root"}, 2},
		{Query{Path: "d2.json", Filter: Doc{"key": 3}}, 1},
		{Query{Filter: Doc{"key": Doc{"$ne": "one"}}}, 2},
		{Query{Collection: "private"}, 0},
		{Query{Path: "missing.json"}, 0},
		{Query{Filter: Doc{"key": "missing"}}, 0},
		{Query{}, 5},
	} {
		p, err := public.Find(tc.q)
		if err != nil || p.Total != tc.want {
			t.Error(tc.q, p, err)
		}
	}
	// A gap in a public result must not overwrite a shared ID-ordered list.
	p, err := admin.Find(Query{})
	if err != nil || p.Total != 6 || p.Items[3]["id"] != "hidden" {
		t.Fatal(p, err)
	}
	next := maps.Clone(f)
	next["d2.json"] = []byte(`[{"id":"b","key":"changed","parent":"hidden"}]`)
	updated, err := build(next, i)
	if err != nil {
		t.Fatal(err)
	}
	query := Query{Filter: Doc{"key": "one"}, CountOnly: true}
	now, err := reader(updated, nil, false, nil).Find(query)
	if err != nil || now.Total != 2 {
		t.Fatal(now, err)
	}
	previous, err := public.Find(query)
	if err != nil || previous.Total != 3 {
		t.Fatal(previous, err)
	}
}

func TestKeyPostingCannotRevealRedactedParent(t *testing.T) {
	i, err := build(files{
		configName:    []byte(`{"version":1,"collections":{"docs":{"files":"doc.json","parentField":"key"},"private":{"files":"hidden.json","scope":"internal"}}}`),
		"doc.json":    []byte(`{"id":"doc","key":"secret"}`),
		"hidden.json": []byte(`{"id":"secret"}`),
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		admin bool
		want  int
	}{{true, 1}, {false, 0}} {
		p, err := reader(i, nil, tc.admin, nil).Find(Query{Filter: Doc{"key": "secret"}})
		if err != nil || p.Total != tc.want {
			t.Fatal(p, err)
		}
	}
}

func TestLargeFileRefresh(t *testing.T) {
	old := bytes.Repeat([]byte{42}, 2*len(fileBuffer{})+3)
	read := func(data []byte) []byte {
		t.Helper()
		b, err := readContent(bytes.NewReader(data), int64(len(data)), old)
		if err != nil || !bytes.Equal(b, data) {
			t.Fatal("content mismatch", err)
		}
		return b
	}
	if !sameSlice(read(old), old) {
		t.Fatal("unchanged large file was copied")
	}
	for _, pos := range []int{0, len(fileBuffer{}), len(old) - 1} {
		data := bytes.Clone(old)
		data[pos]++
		if sameSlice(read(data), old) || old[pos] != 42 {
			t.Fatal("previous view was changed")
		}
	}
	read(old[:len(old)-1])
	if _, err := readContent(bytes.NewReader(old[:len(old)-1]), int64(len(old)), old); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatal("short read accepted", err)
	}
}

func TestCachedInventoryMatchesRebuild(t *testing.T) {
	dir := t.TempDir()
	rng := rand.New(rand.NewSource(42))
	write := func(name string, b []byte) {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	conf := func(include bool) {
		cfg := Config{Version: 1, Collections: map[string]Collection{"docs": {Files: "**/*.json"}}, Attachments: []string{"**/*.bin"}}
		if include {
			cfg.Collections["mixed"] = Collection{Files: "mixed.bin"}
		}
		write(configName, encoded(cfg))
	}
	conf(false)
	write("mixed.bin", encoded(Doc{"id": "mixed", "body": "a long enough document"}))
	// Exercise directories on both sides of the sub-root cache boundary.
	for j := 0; j < 36; j++ {
		write(fmt.Sprintf("d%02d/entry.json", j), encoded(Doc{"id": fmt.Sprint(j)}))
	}
	write("clip.bin", make([]byte, 32))
	d, err := OpenWithOptions(dir, OpenOptions{StreamAttachmentsAt: 32})
	if err != nil {
		t.Fatal(err)
	}
	for j := 0; j < 60; j++ {
		n := rng.Intn(36)
		p := fmt.Sprintf("d%02d/entry.json", n)
		body := encoded(Doc{"id": fmt.Sprint(n), "n": j})
		switch j % 8 {
		case 0:
			write("clip.bin", bytes.Repeat([]byte{byte(j)}, 31+rng.Intn(3)))
		case 1:
			conf(j%16 == 1)
		case 2:
			write(p, body)
		case 3:
			write("temp", body)
			if err := os.Rename(filepath.Join(dir, "temp"), filepath.Join(dir, p)); err != nil {
				t.Fatal(err)
			}
		case 4:
			if err := os.Remove(filepath.Join(dir, p)); err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
		case 5:
			write(p, []byte("{"))
		case 6:
			write(p, encoded(Doc{"id": "duplicate"}))
		case 7:
			write("clip.bin", bytes.Repeat([]byte{byte(j)}, 32))
			stamp := time.Unix(1000, 0)
			if err := os.Chtimes(filepath.Join(dir, "clip.bin"), stamp, stamp); err != nil {
				t.Fatal(err)
			}
		}
		if err := d.RefreshCached(); err != nil {
			t.Fatal(j, err)
		}
		full, err := Open(dir)
		if err != nil {
			t.Fatal(j, err)
		}
		if d.view.fingerprint != full.view.fingerprint || !maps.Equal(d.view.revisions, full.view.revisions) ||
			!slices.Equal(d.view.diagnostics, full.view.diagnostics) || !slices.Equal(keys(d.view.objects), keys(full.view.objects)) {
			t.Fatalf("round %d: cached and fresh views diverged: %v / %v", j, d.view.diagnostics, full.view.diagnostics)
		}
		_, clipStreamed := d.view.streamed["clip.bin"]
		if clipStreamed != (len(full.view.files["clip.bin"]) >= 32) {
			t.Fatal("threshold change missed", j)
		}
		if stat := d.LastScan(); stat.Read+stat.Reused != len(full.view.files) {
			t.Fatal(j, stat)
		}
	}
}
