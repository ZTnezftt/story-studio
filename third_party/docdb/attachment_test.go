package docdb

import (
	"bytes"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func attachmentProject(t testing.TB, b []byte) string {
	t.Helper()
	dir := t.TempDir()
	for p, raw := range map[string][]byte{
		configName:    []byte(`{"version":1,"collections":{"docs":{"files":"docs.json","path":"$[*]","schema":"schema.json"}},"attachments":["**"]}`),
		"schema.json": []byte(`{"type":"object","required":["id"]}`),
		"docs.json":   []byte(`[{"id":"a","refs":[{"kind":"use","target":"b"}]},{"id":"b"}]`),
		"clip.bin":    b,
		"empty.bin":   {},
	} {
		if err := os.WriteFile(filepath.Join(dir, p), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func openStream(t testing.TB, dir string) *DB {
	t.Helper()
	d, err := OpenWithOptions(dir, OpenOptions{StreamAttachmentsAt: 1})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func checkStream(t *testing.T, d *DB, data []byte) *Worktree {
	t.Helper()
	view, err := d.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	ref, err := Open(d.dir)
	if err != nil {
		t.Fatal(err)
	}
	full, err := ref.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	if view.Fingerprint() != full.Fingerprint() || !maps.Equal(view.Revisions(), full.Revisions()) ||
		!slices.Equal(view.Diagnostics(), full.Diagnostics()) || len(view.Diagnostics()) != 0 {
		t.Fatalf("view differs: %v / %v, diagnostics %v", view.Revisions(), full.Revisions(), view.Diagnostics())
	}
	if len(view.i.streamed) > 1 || (len(data) > 0) != (view.i.streamed["clip.bin"].size > 0) || len(view.i.files["clip.bin"]) > 0 {
		t.Fatalf("unexpected retained attachment or deferred document: %v", view.i.streamed)
	}
	for p, b := range full.i.files {
		got, err := view.Read(p)
		if err != nil || !bytes.Equal(got, b) {
			t.Fatalf("read %s: %v, got %d bytes", p, err, len(got))
		}
	}
	return view
}

func TestStreamedSnapshot(t *testing.T) {
	data := bytes.Repeat([]byte{1, 2, 3, 4, 5}, 25001)
	dir := attachmentProject(t, data)
	d := openStream(t, dir)
	if got := d.LastScan(); got.Read != 5 || got.Bytes < int64(len(data)) {
		t.Fatal(got)
	}
	full, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	eager, err := full.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	for _, refresh := range []func() error{d.RefreshCached, d.Refresh, d.Rebuild, func() error { return d.RefreshPath("clip.bin") }} {
		if err := refresh(); err != nil {
			t.Fatal(err)
		}
		checkStream(t, d, data)
	}
	op, err := d.Admin().PinOp("a", "b", "use")
	if err != nil {
		t.Fatal(err)
	}
	if saved, err := d.Save(op); err != nil || !saved.IndexReady || saved.Warning != "" {
		t.Fatal(saved, err)
	}
	view := checkStream(t, d, data)
	path := filepath.Join(dir, "clip.bin")
	changed := bytes.Clone(data)
	changed[len(data)-1]++
	if err := os.WriteFile(path, changed, 0600); err != nil {
		t.Fatal(err)
	}
	if b, err := view.Read("clip.bin"); b != nil || !errors.Is(err, ErrConflict) {
		t.Fatalf("stale read: %d %v", len(b), err)
	}
	if b, err := eager.Read("clip.bin"); err != nil || !bytes.Equal(b, data) {
		t.Fatal("Open lost its original bytes", err)
	}
	if _, err := d.Save(Op{Op: "update", ID: "b", Set: Doc{"n": 1}, IfMatch: view.Revisions()["docs.json"]}); !errors.Is(err, ErrConflict) {
		t.Fatalf("overlooked unrelated change: %v", err)
	}
	if err := d.RefreshCached(); err != nil {
		t.Fatal(err)
	}
	after := checkStream(t, d, changed)
	if after.Fingerprint() == view.Fingerprint() {
		t.Fatal("same-length edit was missed")
	}
	if err := os.Truncate(path, 0); err != nil {
		t.Fatal(err)
	}
	if err := d.RefreshCached(); err != nil {
		t.Fatal(err)
	}
	empty := checkStream(t, d, []byte{})
	if empty.Revisions()["clip.bin"] != digest(nil) {
		t.Fatal("old digest survived truncation")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if b, err := after.Read("clip.bin"); b != nil || !errors.Is(err, ErrConflict) {
		t.Fatalf("deleted stream: %v %v", b, err)
	}
	if err := d.RefreshCached(); err != nil {
		t.Fatal(err)
	}
	if _, err := checkStream(t, d, nil).Read("clip.bin"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}

func TestStreamedJournal(t *testing.T) {
	data := bytes.Repeat([]byte("clip"), 50000)
	dir := attachmentProject(t, data)
	d := openStream(t, dir)
	info, err := AcquireSession(dir, SessionOptions{})
	if err != nil {
		t.Fatal(err)
	}
	token := info.SessionToken
	defer ReleaseSession(dir, token)
	view := checkStream(t, d, data)
	save := func(v *Worktree, rev string, b []byte) (Receipt, error) {
		return d.SaveFilesInSession(token, v, FileBatch{Files: map[string]FileWrite{"clip.bin": {IfMatch: rev, Data: b}}})
	}
	if _, err := save(view, digest(nil), []byte{}); !errors.Is(err, ErrConflict) {
		t.Fatal("accepted an empty digest for a deferred attachment", err)
	}
	if receipt, err := save(view, digest(data), data); err != nil || !receipt.IndexReady || receipt.PathCount != 0 || len(receipt.Paths) != 0 {
		t.Fatal("same-content write", receipt, err)
	}
	stop := errors.New("stop")
	d.fault = func(at string) error {
		if at == "after-intent" {
			return stop
		}
		return nil
	}
	if _, err := save(view, digest(data), []byte{}); !errors.Is(err, ErrPending) || !errors.Is(err, stop) {
		t.Fatal(err)
	}
	matches, err := filepath.Glob(filepath.Join(dir, ".docdb", "tx-*", "*.old"))
	if err != nil || len(matches) != 1 {
		t.Fatal(matches, err)
	}
	if b, err := os.ReadFile(matches[0]); err != nil || !bytes.Equal(b, data) {
		t.Fatal("lost rollback bytes", err)
	}
	if err := RecoverInSession(dir, token); err != nil {
		t.Fatal(err)
	}
	d.fault = nil
	if err := d.Refresh(); err != nil {
		t.Fatal(err)
	}
	view = checkStream(t, d, nil)
	if receipt, err := save(view, digest(nil), data); err != nil || !receipt.IndexReady || receipt.Warning != "" {
		t.Fatal(receipt, err)
	}
	checkStream(t, d, data)
}

func TestStreamedGit(t *testing.T) {
	data := bytes.Repeat([]byte("videoclip"), 22000)
	dir := attachmentProject(t, data)
	if err := Init(dir); err != nil {
		t.Fatal(err)
	}
	d := openStream(t, dir)
	commit := func(want int) {
		t.Helper()
		review, err := d.Review()
		if err != nil || review.Modified != want {
			t.Fatal(review, err)
		}
		diff, err := d.Diff(DiffOptions{ReviewToken: review.Token})
		if err != nil || diff.FileCount != review.Added+review.Modified+review.Deleted {
			t.Fatal(diff, err)
		}
		result, err := d.Commit(review.Token, "test")
		if err != nil || result.Warning != "" {
			t.Fatal(result, err)
		}
		if st, err := d.FullStatus(); err != nil || st.Files != 5 || st.ChangeCount != 0 {
			t.Fatal(st, err)
		}
	}
	commit(0)
	admin, err := d.AdminAt("v1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = admin.Get("a"); err != nil {
		t.Fatal(err)
	}
	v, err := d.WorktreeAt("v1")
	if err != nil || v.i.streamed["clip.bin"].oid == "" {
		t.Fatal("missing historical attachment", err)
	}
	path := filepath.Join(dir, "clip.bin")
	changed := bytes.Clone(data)
	changed[0]++
	if err := os.WriteFile(path, changed, 0600); err != nil {
		t.Fatal(err)
	}
	if err := d.RefreshCached(); err != nil {
		t.Fatal(err)
	}
	if b, err := v.Read("clip.bin"); err != nil || !bytes.Equal(b, data) {
		t.Fatal("historical read followed work file", err)
	}
	if st, err := d.FullStatus(); err != nil || !slices.Equal(st.Changes, []string{"clip.bin"}) {
		t.Fatal(st, err)
	}
	raw, err := d.RawDiff("clip.bin", "v1", "work")
	if err != nil {
		t.Fatal(err)
	}
	for name, b := range map[string][]byte{"before": data, "after": changed} {
		entry, ok := raw[name].(Doc)
		if !ok || entry["bytes"] != len(b) || entry["digest"] != digest(b) || entry["text"] != nil {
			t.Fatal(raw)
		}
	}
	commit(1)
	req := RestoreRequest{Version: "v1", Path: "clip.bin"}
	plan, err := d.PlanRestore(req)
	if err != nil || !slices.Equal(plan.Paths, []string{"clip.bin"}) || plan.Preview.FileCount != 1 {
		t.Fatal(plan, err)
	}
	if receipt, err := d.Restore(req, plan.Token); err != nil || !receipt.IndexReady || receipt.Warning != "" {
		t.Fatal(receipt, err)
	}
	checkStream(t, d, data)
	if b, err := os.ReadFile(path); err != nil || !bytes.Equal(b, data) {
		t.Fatal("wrong restored bytes", err)
	}
	review, err := d.Review()
	if err != nil {
		t.Fatal(err)
	}
	d.fault = func(at string) error {
		if at == "before-publish" {
			return os.WriteFile(path, changed, 0600)
		}
		return nil
	}
	if _, err := d.Commit(review.Token, "stale"); !errors.Is(err, ErrConflict) {
		t.Fatalf("published a stale review: %v", err)
	}
	if versions, err := d.Versions(); err != nil || len(versions) != 2 {
		t.Fatal(versions, err)
	}
}

func BenchmarkOpenMedia(b *testing.B) {
	dir := attachmentProject(b, make([]byte, 32<<20))
	for _, test := range []struct {
		name  string
		limit int64
	}{{"memory", 0}, {"stream", 1 << 20}} {
		b.Run(test.name, func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(32 << 20)
			for b.Loop() {
				d, err := OpenWithOptions(dir, OpenOptions{StreamAttachmentsAt: test.limit})
				if err != nil || d.LastScan().Bytes < 32<<20 {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkRestoreMedia(b *testing.B) {
	data := make([]byte, 16<<20)
	dir := attachmentProject(b, data)
	if err := Init(dir); err != nil {
		b.Fatal(err)
	}
	db := openStream(b, dir)
	review, err := db.Review()
	if err != nil {
		b.Fatal(err)
	}
	if _, err = db.Commit(review.Token, "initial"); err != nil {
		b.Fatal(err)
	}
	data[0]++
	path := filepath.Join(dir, "clip.bin")
	if err := os.WriteFile(path, data, 0600); err != nil {
		b.Fatal(err)
	}
	req := RestoreRequest{Version: "v1", Path: "clip.bin"}
	b.Run("preview", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			plan, err := db.PlanRestore(req)
			if err != nil || plan.Token == "" || len(plan.Paths) != 1 {
				b.Fatal(plan, err)
			}
		}
	})
	b.Run("apply", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			b.StopTimer()
			if err := os.WriteFile(path, data, 0600); err != nil {
				b.Fatal(err)
			}
			plan, err := db.PlanRestore(req)
			if err != nil {
				b.Fatal(err)
			}
			b.StartTimer()
			rec, err := db.Restore(req, plan.Token)
			if err != nil || rec.Warning != "" || rec.PathCount != 1 {
				b.Fatal(rec, err)
			}
		}
	})
}

func TestStreamedRestoreInterrupted(t *testing.T) {
	raw := bytes.Repeat([]byte("archive"), 32768)
	dir := attachmentProject(t, raw)
	if err := Init(dir); err != nil {
		t.Fatal(err)
	}
	d := openStream(t, dir)
	review, err := d.Review()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Commit(review.Token, "archive"); err != nil {
		t.Fatal(err)
	}
	info, err := AcquireSession(dir, SessionOptions{})
	if err != nil {
		t.Fatal(err)
	}
	token := info.SessionToken
	defer ReleaseSession(dir, token)
	view, err := d.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = d.SaveFilesInSession(token, view, FileBatch{Files: map[string]FileWrite{"clip.bin": {IfMatch: digest(raw), Data: []byte{}}}}); err != nil {
		t.Fatal(err)
	}
	empty := checkStream(t, d, nil)
	req := RestoreRequest{Version: "v1", Path: "clip.bin"}
	plan, err := d.PlanRestore(req)
	if err != nil || !slices.Equal(plan.Paths, []string{"clip.bin"}) {
		t.Fatalf("missing change from empty file: %+v, %v", plan, err)
	}
	if b, err := empty.Read("clip.bin"); err != nil || len(b) != 0 {
		t.Fatal("preview mutated existing worktree", err)
	}
	d.fault = func(stage string) error {
		if stage == "after-intent" {
			return errors.New("interrupted")
		}
		return nil
	}
	if _, err := d.RestoreInSession(token, req, plan.Token); !errors.Is(err, ErrPending) {
		t.Fatal(err)
	}
	// Recreate the install slot from the journal without relying on Git or
	// an in-memory attachment in the original process.
	swaps, err := filepath.Glob(filepath.Join(dir, ".docdb", "tx-*", "*.swap"))
	if err != nil || len(swaps) != 1 {
		t.Fatal(swaps, err)
	}
	if err = os.Remove(swaps[0]); err != nil {
		t.Fatal(err)
	}
	if err = RecoverInSession(dir, token); err != nil {
		t.Fatal(err)
	}
	got := checkStream(t, openStream(t, dir), raw)
	if got.Revisions()["clip.bin"] != digest(raw) {
		t.Fatal("recovered the wrong attachment")
	}
}

func TestRawDiffWithCatchAllAttachments(t *testing.T) {
	dir := attachmentProject(t, []byte("also valid UTF-8"))
	d := openStream(t, dir)
	op, err := d.Admin().PinOp("a", "b", "use")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = d.Save(op); err != nil {
		t.Fatal(err)
	}
	eager, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, db := range []*DB{d, eager} {
		for path := range db.view.files {
			result, err := db.RawDiff(path, "empty", "work")
			if err != nil {
				t.Fatal(path, err)
			}
			want, err := os.ReadFile(filepath.Join(dir, path))
			if err != nil {
				t.Fatal(err)
			}
			entry, ok := result["after"].(Doc)
			if !ok || entry["bytes"] != len(want) || entry["digest"] != digest(want) {
				t.Fatal(path, result)
			}
			got, text := entry["text"].(string)
			if path == "clip.bin" || path == "empty.bin" {
				if text {
					t.Errorf("%s returned raw attachment bytes", path)
				}
			} else if !text || got != string(want) {
				t.Errorf("%s lost its document text under a catch-all attachment rule", path)
			}
		}
	}
}

func BenchmarkHistoryMedia(b *testing.B) {
	dir := attachmentProject(b, make([]byte, 16<<20))
	if err := Init(dir); err != nil {
		b.Fatal(err)
	}
	db := openStream(b, dir)
	const versions = 6
	for j := range versions {
		rev, err := db.FileRevision("docs.json")
		if err != nil {
			b.Fatal(err)
		}
		if _, err = db.Save(Op{Op: "update", ID: "a", IfMatch: rev, Set: Doc{"count": j}}); err != nil {
			b.Fatal(err)
		}
		review, err := db.Review()
		if err != nil {
			b.Fatal(err)
		}
		if _, err = db.Commit(review.Token, "edit"); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportAllocs()
	for b.Loop() {
		changes, err := db.History("a")
		if err != nil || len(changes) != versions {
			b.Fatal(changes, err)
		}
	}
}

func TestHistoryTreeAttachmentTransitions(t *testing.T) {
	const media = `{"version":1,"collections":{"docs":{"files":"doc"}},"attachments":["**"]}`
	const both = `{"version":1,"collections":{"docs":{"files":"doc"},"other":{"files":"clip"}},"attachments":["**"]}`
	const old = `{"id":"clip","text":"old"}`
	const changed = `{"id":"clip","text":"new"}`
	dir := t.TempDir()
	put := func(path, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, path), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	put(configName, media)
	if err := Init(dir); err != nil {
		t.Fatal(err)
	}
	db := openStream(t, dir)
	var versions []Version
	for j, tc := range []struct{ cfg, blob string }{
		{media, old}, {media, old}, {both, old}, {both, changed},
		{both, changed}, {media, changed}, {media, ""}, {media, old},
	} {
		put(configName, tc.cfg)
		put("doc", string(encoded(Doc{"id": "d", "n": j})))
		if tc.blob != "" {
			put("clip", tc.blob)
		} else if err := os.Remove(filepath.Join(dir, "clip")); err != nil {
			t.Fatal(err)
		}
		review, err := db.Review()
		if err != nil {
			t.Fatal(err)
		}
		res, err := db.Commit(review.Token, "change")
		if err != nil || res.Warning != "" {
			t.Fatal(res, err)
		}
		versions = append(versions, res.Version)
	}
	g := repository{dir: db.dir}
	for _, options := range []OpenOptions{{}, {StreamAttachmentsAt: 1}} {
		var seen []Version
		err := g.walkTrees(versions, options, func(v Version, f fileSet) error {
			seen = append(seen, v)
			want, err := g.readTree(v.Commit, nil, options)
			if err != nil || !sameFiles(f.files, want.files) || !maps.Equal(f.streamed, want.streamed) {
				t.Fatalf("incorrect shared tree at %s: %v", v.Name, err)
			}
			return nil
		})
		if err != nil || !slices.Equal(seen, versions) {
			t.Fatalf("incomplete history: %v %v", seen, err)
		}
	}
	events, err := db.History("clip")
	if err != nil || len(events) != 3 {
		t.Fatal(events, err)
	}
	for j, want := range []struct{ version, kind string }{{"v3", "added"}, {"v4", "modified"}, {"v6", "deleted"}} {
		if events[j].Name != want.version || !slices.Equal(events[j].Change.Changes, []string{want.kind}) {
			t.Fatalf("wrong history at %d: %+v", j, events[j])
		}
	}
}
